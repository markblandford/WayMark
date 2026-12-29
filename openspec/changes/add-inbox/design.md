# Design

## Context

See proposal.md (Why). This builds on existing code:
- `internal/tree`: the neutral `Roots` model, validation and limits, canonical encoding, and the version store. Every write takes the SQLite write lock at `BEGIN`, and versions are numbered per user.
- `tree_versions` currently allows exactly one origin among `api_key_id` (push), `restored_from` and `restored_from_snapshot` (migration 0004).
- Web routes sit behind Access with `CrossOriginProtection`. `/api/ext/*` is authenticated by device key, and `auth.DeviceFrom` gives the key's ID.
- The extension already applies any newer version when the browser is clean, so it needs no change.

## Goals / Non-Goals

**Goals:**
- One tree edit, implemented once as a pure function and used by both entry points.
- The same transactional guarantee as pushes: read the current version, write the next, all under the write lock.

**Non-Goals:**
- Fetching page titles: that's the content-capture change.
- Showing or managing the Inbox's contents in the web view. You triage the Inbox in the browser.
- Any merging with a browser's unpushed edits (see Risks).

## Decisions

### 1. The tree edit is a pure function

```go
// AddToInbox returns roots with the bookmark at the top of the Inbox.
func AddToInbox(r Roots, url, title string) (out Roots, added bool, alsoIn []string)
```

- **Finding the Inbox:** the first direct child folder titled exactly `WayMark Inbox`, in root order toolbar, menu, other, mobile. If there's none, a new folder is inserted at index 0 of the toolbar.
- **Already in the Inbox:** any bookmark under the Inbox, at any depth, with the same URL returns `added=false` and the tree unchanged.
- **`alsoIn`:** the folder paths of every *other* bookmark with the same URL, such as `Toolbar › Work`. They're built from root labels and folder titles; the Inbox itself is excluded.
- **Comparison is exact on the normalised URL string,** after adding the scheme. Proper URL normalisation belongs to the pages change.
- **No `added` time is set.** That's consistent with the extension: the browser stamps the date when it creates the bookmark.
- **Being pure** means the folder rules, duplicates and paths are all testable without a database.

`NormalizeInboxInput(url, title string) (string, string, error)`:
- trims both;
- refuses an empty URL;
- prefixes `https://` if the URL has no scheme, where a scheme is `^[a-zA-Z][a-zA-Z0-9+.-]*:`;
- uses the URL as the title if the title is blank;
- applies the URL and title length limits.

After the edit, the whole tree goes through `Roots.Validate()`, so the node, depth and length limits apply exactly as for pushes.

### 2. Store: `SaveToInbox` in one transaction

```go
func (s *Store) SaveToInbox(ctx, userID int64, via InboxVia, keyID int64, url, title string) (InboxResult, error)
type InboxResult struct { Added bool; Version int64; AlsoIn []string }
```

Inside `inTx`, which takes the write lock at `BEGIN`:
1. Read the latest version and decompress its tree (empty roots if there are no versions).
2. Run `AddToInbox`. If nothing was added, return the current version.
3. Validate, then `insert(…, origin{inbox: via, keyID})`.

Because reading and writing share the transaction, a concurrent push either completes first, in which case the save builds on top of it, or waits and then gets 409 against the new version.

### 3. Recording the origin: migration 0005

`tree_versions` gets `inbox_via TEXT CHECK (inbox_via IN ('api', 'web'))`. It's rebuilt the same way as in migration 0004, because SQLite can't change a CHECK in place, with this constraint:

```sql
CHECK (
  (restored_from IS NOT NULL) + (restored_from_snapshot IS NOT NULL)
  + (api_key_id IS NOT NULL OR inbox_via IS NOT NULL) = 1
  AND (inbox_via IS NOT 'api' OR api_key_id IS NOT NULL)  -- an API save names its device
  AND (inbox_via IS NOT 'web' OR api_key_id IS NULL)      -- a web save has no device
)
```

This means:
- a push is `api_key_id` set with `inbox_via` NULL;
- an API Inbox save is both set;
- a web Inbox save is `inbox_via='web'` only.

`Version` gains `InboxVia string`, and the History template shows:
- "added to Inbox from <device>" for `api`;
- "added to Inbox from the web view" for `web`.

### 4. API: `POST /api/ext/inbox`

The request is `{"url": "...", "title": "..."}`, JSON only, at most 256 KiB (`MaxBytesReader`; room for a maximum-length URL and title), with unknown fields refused.

| Response | When |
|---|---|
| `201 {"added": true, "version": N, "alsoIn": ["Toolbar › Work"]}` | Saved (`alsoIn` may be empty) |
| `200 {"added": false, "reason": "already-in-inbox", "version": V}` | The URL is already in the Inbox |
| `400 {"error": ...}` | Empty URL, too long, or the tree would exceed its limits |
| `401`, `413`, `415` | As for other API calls |

### 5. Web view: `/add`

- **`GET /add?url=&title=`** shows a form with **URL** and **Title (optional)** pre-filled from the query, HTML-escaped by `html/template`. Nothing is saved on GET.
- **`POST /add`** saves the bookmark (with `inbox_via='web'`), then redirects with 303 to `/add?saved=N` (or `?already=1`), plus `also=` for the paths. The page shows "Saved to your Inbox as version N" and any "Also in …" lines.
- **Validation errors** re-render the form with status 400 and the message.
- **Nav** gains **Add bookmark**.
- `CrossOriginProtection` already covers the POST.

## Test levels

| Spec / scenario | Level | Why |
|---|---|---|
| inbox: save from a phone shortcut | Unit (`AddToInbox`, `SaveToInbox`) + Handler (201 body, new version) | Pure edit, store and contract |
| inbox: a browser picks it up | E2E (extension project: save via API, then Sync now, and the bookmark appears in the Inbox folder) | The end-to-end promise |
| inbox: save through the form, pre-filled form | Handler + E2E (web project: open `/add?url=…`, save, see the confirmation, and the tree has it) | Key journey in the web view |
| inbox: first save creates the folder, Inbox moved, nested same-name | Unit (`AddToInbox`, table-driven) | Pure tree rules |
| inbox: saved twice | Unit + Handler (200 `added:false`, no version) | |
| inbox: already bookmarked elsewhere | Unit (`alsoIn` paths) + Handler | |
| inbox: no scheme and no title, missing URL | Unit (`NormalizeInboxInput`) + Handler (API 400, form message) | |
| inbox: device pushes after an Inbox save | Handler (save, then PUT with the old base gets 409; then a pull has the bookmark) | Crosses the existing version check |
| tree-sync: Inbox saves record where they came from | Unit (store `List`) + migration test | |
| history: versions from Inbox saves | Handler (history rows) | |
| migration 0005 keeps every version | Unit (`TestMigrate_0005KeepsVersions`: rows of every existing origin survive, and invalid origin combinations are refused) | The risky step |

## Risks / Trade-offs

- [A browser with unpushed edits when an Inbox save lands gets a conflict choice] → This is inherent to last-writer-wins without merging, and rare: the extension pushes about 30 seconds after edits. The choice keeps everything: "Use WayMark's" snapshots the browser first, and "Keep this browser's" keeps the Inbox version in History. It's documented in `docs/inbox.md`.
- [A first save for a user with no versions creates version 1 with only the Inbox] → A browser that then syncs for the first time gets the first-sync choice. "Keep this browser's" drops the Inbox item from the current tree, though it stays in History. Documented: install the extension before saving from elsewhere.
- [Duplicate detection is an exact string match] → `https://go.dev` and `https://go.dev/` count as different. That's acceptable until the pages change adds URL normalisation.

## Migration Plan

Migration 0005 runs at startup and rebuilds `tree_versions` in one transaction, tested by `TestMigrate_0005KeepsVersions`. To roll back to the previous image: it ignores `inbox_via`, and its CHECK-free reads work as before.
