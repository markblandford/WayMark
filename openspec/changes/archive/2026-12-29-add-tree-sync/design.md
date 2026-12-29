# Design

## Context

See proposal.md (Why). This builds on the identity code already in `main`:
- `internal/auth` puts the user in the request context; `/api/ext/*` uses device keys (`auth.APIAuth`, `apikeys.Store.Authenticate`).
- `internal/db` applies embedded migrations, currently 0001 and 0002. Transactions take the write lock at BEGIN (`_txlock=immediate`).
- `internal/web` routes pages and the API with `http.ServeMux` patterns, renders embedded `html/template` files, and has handler tests over a real temp SQLite file with a fake Access server.

There is no extension yet, so the API is exercised by Go handler tests and Playwright's `request` fixture.

## Goals / Non-Goals

**Goals:**
- A snapshot format the extension can map Chromium and Firefox trees onto without loss.
- A version check that cannot be bypassed by races.
- History that makes a bad sync trivially reversible.

**Non-Goals:**
- Diffing or merging trees. Last writer wins; the history is the safety net.
- Stable node IDs across versions. The server never needs to know that a bookmark in version 7 "is" one in version 8; labels and pages will key by URL and folder path.
- Pruning or retention limits. All versions are kept, as decided; see Risks.
- Showing a diff between versions. Counts and the read-only view are enough for now.

## Decisions

### 1. Snapshot JSON

```json
{
  "base": 7,
  "roots": {
    "toolbar": [
      {"type": "folder", "title": "Work", "added": "2025-03-01T10:00:00Z", "children": [
        {"type": "bookmark", "title": "Go", "url": "https://go.dev/", "added": "2025-03-01T10:00:05Z"},
        {"type": "separator"}
      ]}
    ],
    "menu": [], "other": [], "mobile": []
  }
}
```

- **Roots** are fixed keys, so the mapping from browser roots to neutral roots lives in the extension:
  - Chrome's "Bookmarks bar" maps to `toolbar`, "Other bookmarks" to `other` and "Mobile bookmarks" to `mobile`.
  - Firefox's "Bookmarks Toolbar" maps to `toolbar`, "Bookmarks Menu" to `menu`, "Other Bookmarks" to `other` and "Mobile Bookmarks" to `mobile`.
  - Chrome has no menu root. How it shows `menu` is the extension change's decision, not this one's. All four roots are always present in what the server returns.
- **`added`** is optional, in RFC 3339. Browsers record when each bookmark was added, and keeping it means a restore or a cross-browser sync doesn't reset every date.
- **Separators** exist in Firefox and not in Chrome. The format keeps them, and the extension decides what Chrome does with them.
- **No IDs** are stored. Browser node IDs are per-profile and meaningless to other devices.

Go model:

```go
type Node struct {
    Type     string    `json:"type"`               // "folder", "bookmark", "separator"
    Title    string    `json:"title,omitempty"`
    URL      string    `json:"url,omitempty"`
    Added    *time.Time `json:"added,omitempty"`
    Children []Node    `json:"children,omitempty"`  // folders only
}
type Roots struct {
    Toolbar, Menu, Other, Mobile []Node            // tagged "toolbar", ...
}
```

`Roots` is a struct rather than a map, so unknown root names fail decoding. Decoding uses `json.Decoder` with `DisallowUnknownFields`, wrapped in `http.MaxBytesReader` (10 MiB), so an oversized body yields a `*http.MaxBytesError` that maps to 413. Validation then walks the tree, counting nodes and depth and checking each type's fields:
- a folder must not have a URL;
- a bookmark must have a URL and no children;
- a separator has neither a title nor a URL.

Errors name the path, for example `toolbar[0].children[3]: bookmark has no url`.

Explaining `*time.Time`: a pointer makes "absent" distinguishable from the zero time, and `omitempty` drops nil pointers.

### 2. Canonical form, hash and storage

After validation, the tree is re-encoded with `json.Marshal` (struct fields have a fixed order) and times normalised to UTC. That byte string is the canonical form:
- **SHA-256 of it** is stored per version. An upload is "identical" when its hash equals the current version's hash. Hashing the canonical form, rather than the raw body, means whitespace or key order from a client can't create spurious versions.
- **It's stored gzip-compressed** (`compress/gzip`) in a BLOB. Bookmark JSON compresses roughly 5–10×, and it's still one row per version, in the same SQLite file and the same backup.

### 3. Schema (`0003_tree_versions.sql`)

```sql
CREATE TABLE tree_versions (
    user_id        INTEGER NOT NULL REFERENCES users(id),
    version        INTEGER NOT NULL,
    created_at     TEXT    NOT NULL,
    api_key_id     INTEGER REFERENCES api_keys(id),     -- set for pushes
    restored_from  INTEGER,                             -- set for restores
    hash           BLOB    NOT NULL,
    bookmarks      INTEGER NOT NULL,
    folders        INTEGER NOT NULL,
    tree_gz        BLOB    NOT NULL,
    PRIMARY KEY (user_id, version),
    CHECK ((api_key_id IS NULL) <> (restored_from IS NULL))
);
```

- **Version numbers are per user.** The composite primary key also makes "latest version for user" an index lookup.
- **Keys are never deleted, only revoked**, so `api_key_id` always resolves to a name, which satisfies "revoked device still named".
- **Counts are stored**, so the history list never decompresses trees.

### 4. Version check without races

`tree.Store.Push(ctx, userID, keyID, base *int64, roots)`:
1. `BEGIN` takes the write lock at once (`_txlock=immediate`), so concurrent pushes queue here.
2. Read the latest version and hash for the user.
3. Compare the base with the latest version:
   - no base with no versions: accept;
   - no base with existing versions: stale;
   - base equal to latest: accept;
   - anything else: stale.
4. If the hash equals the latest hash, there is no change: commit and return `(latest, changed=false)`.
5. Otherwise insert `latest+1` and commit.

The lock in step 1 is what makes "exactly one of two simultaneous pushes succeeds" true. The primary key is a second guard: a duplicate `(user_id, version)` insert fails rather than overwriting.

A stale push returns a `*StaleError{Current int64}`, which the handler maps to 409. `errors.As` (the type-matching cousin of `errors.Is`) extracts it.

`Restore(ctx, userID, version)` uses the same transaction shape. It reads the stored canonical tree, then inserts with `restored_from` set, and an identical hash means no change.

### 5. API

| Request | Responses |
|---|---|
| `GET /api/ext/tree` | 200 `{"version":7,"roots":{...}}` with `ETag: "7"`. 304 with no body when `If-None-Match: "7"` matches. For a user with no versions: 200 `{"version":0,...}` with empty roots |
| `PUT /api/ext/tree` with body `{"base":7,"roots":{...}}` | 200 `{"version":8,"changed":true}`. 200 `{"version":7,"changed":false}` for an identical tree. 409 `{"error":"stale","current":9}`. 400 `{"error":"<path>: <problem>"}`. 413 |

- **`ETag` and `If-None-Match`** are standard HTTP. Using the version as the ETag gives the cheap "has it changed?" check without a second endpoint.
- **`PUT`** fits because the whole resource is replaced. The body is JSON, and requests without `Content-Type: application/json` get 415.
- **The tree is always returned.** On pull, it comes back decompressed and re-decoded, so roots that are missing in storage are impossible.

### 6. Knowing which device pushed

`apikeys.Store.Authenticate` returns the key ID alongside the user, and `auth.APIAuth` stores it in the context with `auth.WithDevice`. Handlers read it with `auth.DeviceFrom(ctx)`. This is internal only; no device-key behaviour changes.

### 7. Web view

| Route | Page |
|---|---|
| `GET /history` | Table: version, time, origin, bookmarks, folders, "current" marker, "View" link, "Restore" button (not on the current version) |
| `GET /history/{version}` | Read-only tree. Nested `<ul>` per root (empty roots hidden); folders show their title, bookmarks a link (`rel="noopener noreferrer"`), separators an `<hr>` |
| `POST /history/{version}/restore` | 303 to `/history?restored={new}`, or `/history?current=1` when nothing changed. 404 if not the user's version |

- **The read-only view is rendered with `html/template`,** so titles and URLs are escaped. A bookmarklet `javascript:` URL is shown as text, not as a link, because `html/template` refuses unsafe URL schemes in `href` anyway (it replaces them with `#ZgotmplZ`). The view renders bookmarks with a non-http(s) scheme as plain text deliberately.
- **Recursion:** the template calls itself on `children` via `{{template "nodes" .Children}}`.
- **Nav** gains a **History** link.

## Test levels

Unit = Go `testing` with no HTTP. Handler = `httptest` plus a real temp SQLite file. E2E = Playwright against a dev build. There's no extension code, so there are no `node:test` or Firefox checks.

| Spec / scenario | Level | Why |
|---|---|---|
| tree-sync: round trip preserves the tree | Unit (decode, canonical, store, load) + Handler (PUT then GET) | Unit pins the format; handler proves nothing is lost over HTTP |
| tree-sync: unknown root / node type, bookmark without URL | Unit (validation, table-driven) + Handler (one case, for 400 and no version) | Many cases are cheap at unit level; one handler test proves the mapping |
| tree-sync: oversized body | Handler | `MaxBytesReader` only exists at the HTTP layer |
| tree-sync: too deep, bookmarklet kept | Unit (validation) | Pure validation |
| tree-sync: pull current, nothing synced yet | Handler | Response shape is the contract |
| tree-sync: unchanged / changed since last pull | Handler | `ETag`/304 is HTTP behaviour |
| tree-sync: push on top, first push | Unit (store) + Handler | Store logic plus the response shape |
| tree-sync: another device pushed first, no base with versions | Unit (store) + Handler (409 body) | |
| tree-sync: simultaneous pushes | Unit (store, two goroutines, same base) | Needs real concurrency against real SQLite locking |
| tree-sync: periodic sync with no changes | Unit (store: count rows) + Handler (`changed:false`) | |
| tree-sync: push records device, revoked device named | Unit (store) + Handler (history page after revoking) | |
| tree-sync: another user's tree invisible | Handler | Owner scoping must hold at the HTTP surface |
| tree-history: list newest first, no versions | Handler | Page content |
| tree-history: inspect old version, missing version | Handler | Page content and 404 |
| tree-history: undo a bad sync | Unit (store.Restore) + E2E | Store guarantees immutability; E2E is the key user journey |
| tree-history: devices pick up the restore | Handler (restore via page, then PUT with old base, then GET) | Crosses web and API route groups |
| tree-history: restoring the current tree | Unit (store) + Handler (message) | |
| tree-history: another user's version | Handler | Scoping at the HTTP surface |

## Risks / Trade-offs

- [Unbounded growth: every changed sync stores a full compressed tree] → Identical pushes store nothing. As an example, 5,000 bookmarks are roughly 100 KB compressed, so 10 changes a day for a year is roughly 365 MB. Documented in `docs/operations.md`, and pruning can be a later change without a format change.
- [A device with a stale or wiped tree pushes on top of a current base and wins] → That's last-writer-wins by design. History plus restore is the remedy, and the extension change will decide when a device pushes.
- [Large trees make every pull expensive] → The `ETag` check avoids sending the tree when nothing changed. The 10 MiB cap bounds the worst case.
- [JSON canonical form changes if the Go model changes, so equal trees would hash differently] → At worst, one extra version is stored after an upgrade. Harmless.
- [`html/template` and odd URLs] → Covered by rendering non-http(s) URLs as text, with a handler test that includes a `javascript:` bookmark.

## Migration Plan

Migration 0003 adds the new table. Existing data is untouched. To roll back, deploy the previous image: it ignores the new table, and its migration step sees `user_version` 3 as already past its own migrations, so it starts normally.
