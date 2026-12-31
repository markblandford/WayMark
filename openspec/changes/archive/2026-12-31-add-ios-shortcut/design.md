# Design

## Context

- **Device keys** (`internal/apikeys`, migration `0002_api_keys.sql`): only a SHA-256 hash is stored. `Create(ctx, userID, name)`, `List`, `Revoke`, and `Authenticate(ctx, key) (users.User, keyID, error)`, which also records the last use.
- **API auth:** `auth.APIAuth` puts the user and key ID in the request context. `web.go` registers 12 routes on the `api` mux under `/api/ext/`, mounted as `root.Handle("/api/ext/", auth.APIAuth(...)(api))`. Errors are JSON `{"error": "..."}`. Access bypasses `/api/ext/*`, so WayMark's own key check is the only gate.
- **Devices page** (`templates/devices.html`): a name field and Create key; the new key is shown once; a table of active keys (name, prefix, created, last used, Revoke).
- **Extension:** `api.ts` maps 401 to `{kind: 'unauthorized'}` and unknown statuses, including 403, to `unreachable` with "The server returned an error (403)". `options-logic.ts` `connectionMessage` turns results into the Test connection text; `sync.ts` maps `unauthorized` to the `key-rejected` status.
- **The Inbox API** (`POST /api/ext/inbox`, `{url, title?}`) returns 201 `{added: true, version, alsoIn}`, 200 `{added: false, reason: "already-in-inbox"}`, or 4xx `{error}`. Without a title, the server fetches it (up to 5 s), except on ignored sites.

## Goals / Non-Goals

**Goals:**
- A key stored in a Shortcut can do nothing but add to the Inbox.
- New API routes are closed to Inbox-only keys unless someone deliberately opens them.

**Non-Goals:**
- General scopes, or editing a key's scope.
- Keeping the key out of the Shortcut (iOS Shortcuts can't use the Keychain).

## Decisions

### 1. Storing the scope

Migration `0014_key_scope.sql`:

```sql
ALTER TABLE api_keys ADD COLUMN scope TEXT NOT NULL DEFAULT 'full' CHECK (scope IN ('full', 'inbox'));
```

Existing rows become `full`. In `apikeys`:
- `type Scope string` with `ScopeFull = "full"` and `ScopeInbox = "inbox"`, and `ErrInvalidScope`;
- `Create(ctx, userID, name, scope)`; `Key` gains `Scope`; `List` returns it;
- `Authenticate` returns the scope too: `(users.User, int64, Scope, error)`. Its only callers are `auth.APIAuth` and tests.

**Why a column, not a separate key type or prefix:** the key string stays `wm_…` and opaque; the server decides what a key may do, so a client can't upgrade a key by changing anything it holds.

### 2. Enforcing it: an allow-list in front of the API

`auth.APIAuth` adds the scope to the context (`auth.WithKeyScope`, `auth.KeyScopeFrom`). In `web.go`, the API mux is wrapped:

```go
// inboxOnly lets an Inbox-only key through to POST /api/ext/inbox and
// nothing else. New routes are closed to these keys by default.
func inboxOnly(next http.Handler) http.Handler
```

- It compares `r.Method` and `r.URL.Path` exactly with `POST` and `/api/ext/inbox`; anything else (including odd spellings of the path) gets `403 {"error": "This key can only save to the Inbox", "reason": "inbox-only-key"}`. It fails closed.
- It runs after authentication, so a revoked or unknown key still gets 401.
- **The route table:** the `api.HandleFunc` calls move into a package-level list (`apiRoutes`, pattern plus handler), used to register the mux. The test iterates the same list, so a route added later is tested against an Inbox-only key automatically.
- **Alternative: a per-handler check.** Rejected: every new handler would have to remember it, and forgetting opens the route.

### 3. The Devices page

- **The form** gains a fieldset "Access" with two radio buttons: **Full** "for the browser extension: sync, search and pages" (checked) and **Inbox only** "for a phone Shortcut: can only save to the Inbox". The value is `scope=full|inbox`; anything else re-renders the form with "Choose Full or Inbox only." (400).
- **The table** gains an **Access** column: "Full" or "Inbox only".
- **After creating an Inbox-only key,** the panel adds: "Use this key in the Save to WayMark Shortcut on your iPhone (see the iOS guide in WayMark's docs). It can only save to your Inbox."

### 4. The extension

- `api.ts`: a 403 whose JSON has `reason: "inbox-only-key"` maps to `{kind: 'unauthorized', inboxOnly: true}`. Every existing handler of `unauthorized` keeps working unchanged (syncing stops with `key-rejected`).
- `connectionMessage`: for `inboxOnly`, "This key can only save to the Inbox (for a phone Shortcut). Create a Full key on the Devices page for this browser."
- A 403 without that reason stays as now.

### 5. The Shortcut (docs/ios.md)

The Shortcut is built by hand in the Shortcuts app; the doc names each action and setting:

1. **Shortcut details:** name "Save to WayMark"; **Show in Share Sheet** on; it receives **URLs** and **Safari web pages**; if there's no input, **Get Clipboard**.
2. **Get URLs from** Shortcut Input.
3. **Get First Item from** the URLs.
4. **Get Contents of URL:** `https://<your WayMark>/api/ext/inbox`, method **POST**, header `Authorization: Bearer wm_…`, request body **JSON** with one text field `url` set to the first item. (Shortcuts sends `Content-Type: application/json` for a JSON body.)
5. **Get Dictionary Value** `added` from the result, then **If** it is `1` (true): **Show Notification** "Saved to WayMark".
6. **Otherwise**, **Get Dictionary Value** `reason`; **If** it is `already-in-inbox`: "Already in your Inbox"; **Otherwise** show the `error` value: "WayMark: <error>".

- **Only the address is sent.** The server fetches the title, as for any untitled Inbox save. Shortcuts can read a Safari page's title, but not for links shared from other apps, and branching on the input type makes the Shortcut much harder to build by hand. This differs from the exploration's working assumption (sending Safari's title), for that reason.
- **Errors:** "Get Contents of URL" doesn't fail on 4xx, so the server's JSON `error` is shown as is ("unauthorized", "This key can only save to the Inbox", a validation message).
- **Key safety** is a section of its own: an Inbox-only key, one per phone, removed from the Shortcut before sharing it (the key is in the Get Contents of URL header), and revoked on Devices when the phone is replaced or lost.

### 6. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Existing keys keep full access | `TestMigration0014` (a key row from before gets `full`; `user_version` 14); the existing extension journeys still pass | DB: the migration is SQL |
| Create an Inbox-only key; unknown access | `apikeys` tests (`Create` with each scope, `ErrInvalidScope`, `List` and `Authenticate` return it); `TestDevices_CreateInboxOnly` (radio, Access column, guidance panel); `TestDevices_InvalidScope` (400, no key) | Unit and web |
| Save from a Shortcut | `TestInboxOnlyKey_Saves` (201, version created) | Web: real handler chain |
| Read the bookmarks with an Inbox-only key | `TestInboxOnlyKey_RefusedElsewhere`: every entry in `apiRoutes` except `POST /api/ext/inbox` gets 403 with the message and reason, and the tree version count is unchanged | Web: iterating the route table covers future routes |
| A revoked Inbox-only key | `TestInboxOnlyKey_Revoked` (401) | Web |
| Paste a Shortcut's key into the extension; sync with it | `node:test`: `api.ts` maps the 403 to `unauthorized` with `inboxOnly`; `connectionMessage` text; `sync` ends in `key-rejected` | Unit, with the fake browser |
| End to end | Playwright `ios-key.spec.ts`: create an Inbox-only key on Devices, save with it through `/api/ext/inbox`, then `GET /api/ext/tree` gets 403 | Browser plus API: the real form and auth chain |
| The Shortcut itself | Manual on an iPhone, following `docs/ios.md`: build it, share from Safari and another app, see the notifications, see the bookmark in a browser, revoke the key and see the error | Manual: Shortcuts can't run here |

## Risks / Trade-offs

- **[Risk] Shortcuts' UI wording changes between iOS versions.** The doc names actions as iOS 18 shows them and says what each does, so a renamed action can still be found by its purpose. The manual run checks it on the user's iPhone.
- **[Risk] A future route is opened to Inbox-only keys by mistake.** The allow-list is a single comparison in one function, and the route-table test fails for any route that lets an Inbox-only key through.
- **[Trade-off] The key is plain text in the Shortcut.** Limited to adding Inbox items, visible in History and revocable; the doc says how to handle it.
- **[Trade-off] No title from Safari.** The server's title fetch covers most pages; pages on ignored sites get their address as the title, as for any untitled save.

## Migration Plan

Migration 14 runs at startup and only adds a column with a default; existing keys keep working. Rollback: the previous build ignores the extra column, and Inbox-only keys would then have full access, so revoke any Inbox-only keys before rolling back (noted in the docs).
