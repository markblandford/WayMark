# Design

## Context

- **History** (`internal/web/history.go`): `/history`, `/history/{version}` and `/history/snapshots/{id}`, with POST restores that redirect back to `/history?restored=N&…`. Restores go through `tree.Store.Restore` / `RestoreSnapshot`, which call the shared `insert` with an `origin`.
- **Versions** (`tree_versions`) have a CHECK that exactly one origin is set: a push (`api_key_id`), an Inbox save (`inbox_via`), or a restore (`restored_from` or `restored_from_snapshot`). Adding an origin needs a table rebuild, as migration 0005 did. The table now also has `tag` (0015) and `pruned_at` (0016).
- **The tree format** is the sync API's (`tree.Roots`, `Decode`, `Validate`, `MaxBodyBytes` = 10 MiB, node and depth limits).
- **Uploads:** the capture API already parses multipart forms with a size limit (`capture.go`). Web POSTs pass `CrossOriginProtection`.
- **The pruner** (`tree.Pruner`) runs at startup and hourly.

## Goals / Non-Goals

**Goals:**
- A file that round-trips exactly: download, then restore, gives the same tree.
- Nothing changes until the user confirms, and a bad file never gets that far.

**Non-Goals:**
- HTML bookmark files, notes, tags or captures in the file.
- Restoring a file from the extension or the API.

## Decisions

### 1. The file

```json
{
  "waymark": 1,
  "kind": "version",
  "number": 42,
  "createdAt": "2027-03-03T09:12:00Z",
  "from": "Laptop Chrome",
  "bookmarks": 1204,
  "folders": 30,
  "roots": { "toolbar": [...], "menu": [...], "other": [...], "mobile": [...] }
}
```

- `waymark` is the file format's version: 1. It's how WayMark recognises its own files, and lets the format change later.
- `kind` is `version` or `snapshot`; `from` is History's wording for the origin ("Laptop Chrome", "WayMark (Inbox)", "a restore"); for a snapshot, the device that saved it.
- **Download:** `GET /history/versions/{version}/download` and `GET /history/snapshots/{id}/download`, with `Content-Type: application/json` and `Content-Disposition: attachment; filename="waymark-version-42-2027-03-03.json"` (the date is the version's, in UTC). It's pretty-printed, so it's readable in a text editor. A pruned one answers 404 "This version was pruned.", as viewing does.
- **Reading a file** (`tree.DecodeFile`): a JSON object of at most 10 MiB with `"waymark": 1` and `roots` that pass the same `Validate` as a push. The counts in the file are only shown for information; WayMark recounts from the tree. Unknown fields are ignored (a later format may add some), unlike the sync API, which is strict.
- **Error messages,** in plain words:
  - not JSON, or no `"waymark": 1`: "This isn't a WayMark file. Download one from History. A browser's bookmarks file (.html) can be imported straight into the browser instead.";
  - a newer format (`waymark` > 1): "This file is from a newer version of WayMark.";
  - too big: "The file is larger than 10 MB.";
  - an invalid tree: the same message a refused sync gives, such as `toolbar[0].children[3]: bookmark has no url`.

### 2. The upload waits on the server

Table `pending_restores (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id), created_at TEXT NOT NULL, label TEXT NOT NULL, bookmarks INTEGER NOT NULL, folders INTEGER NOT NULL, tree_gz BLOB NOT NULL)`.

- `POST /history/file` (multipart, field `file`, body limit 10 MiB plus a little): decode and validate; on success store it and redirect (303) to `GET /history/file/{id}`; on failure re-render History with the message (400) and store nothing.
- **The preview** shows the file's description, its counts, and the current version's counts, with **Restore this file** (`POST /history/file/{id}/restore`) and **Cancel** (`POST /history/file/{id}/cancel`).
- **Restore** calls `Store.RestoreFile(userID, pendingID)`: in one transaction, read the pending row, insert the version with origin `fromFile = label`, delete the pending row. An identical tree creates nothing (as other restores) and the page says so.
- **Cancel** deletes the row and returns to History.
- **Expiry:** the pruner deletes pending rows older than an hour on each run; the preview also refuses one older than an hour ("This upload has expired. Choose the file again.").
- Every query is scoped to the user: another user's pending id is "not found".
- **Why store it rather than re-upload on confirm:** the user chooses the file once; the server has already validated exactly what will be restored; no 10 MB hidden form field.
- **The label** is built when uploading: "version 42 from Laptop Chrome, 3 Mar 2027", or "snapshot from Laptop Chrome, 3 Mar 2027". It's stored on the new version and shown in History as "restored from a file (version 42 from Laptop Chrome, 3 Mar 2027)".

### 3. The new origin

Migration `0017_history_files.sql` rebuilds `tree_versions` with a `restored_from_file TEXT` column and the CHECK extended:

```sql
CHECK (
    (restored_from IS NOT NULL) + (restored_from_snapshot IS NOT NULL) + (restored_from_file IS NOT NULL)
    + (api_key_id IS NOT NULL OR inbox_via IS NOT NULL) = 1
    AND (inbox_via IS NOT 'api' OR api_key_id IS NOT NULL)
    AND (inbox_via IS NOT 'web' OR api_key_id IS NULL)
)
```

- The rebuild copies every row and column (including `tag` and `pruned_at`), keeps the primary key and the foreign keys, and runs with foreign keys deferred as migration 0005 did.
- It also creates `pending_restores`.
- `tree.Version` gains `RestoredFromFile string`; History's origin wording and `versionFrom` (the API's `current.from`) gain "restored from a file" / "a file".

### 4. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Download a version | `TestHistory_DownloadVersion` and `…Snapshot` (headers, file name, JSON fields); `TestHistory_DownloadOtherUser404`; a pruned one answers 404 | Web |
| The file round-trips | `TestFile_RoundTrip` (encode a tree, decode it, identical canonical form); `TestDecodeFile_Bad` (not JSON, no `waymark`, `waymark: 2`, HTML, too big, invalid tree: each gives its message) | Unit |
| Preview, then restore; cancel; the same bookmarks | `TestRestoreFile_PreviewConfirm` (upload: no version, preview text and counts; restore: new version with the file's tree and origin, pending row gone); `TestRestoreFile_Cancel`; `TestRestoreFile_Identical` | Web with a real database |
| Only WayMark files; a damaged file | `TestRestoreFile_Refused` (each bad file re-renders History with its message, 400, and stores nothing) | Web |
| Someone else's upload; expiry | `TestRestoreFile_OtherUser404`; `TestPendingRestores_Expire` (the pruner deletes old ones; the preview refuses an old one) | Web and DB |
| The migration | `TestMigrate_0017HistoryFiles` (rows and columns kept, including tags and pruned ones; the new origin accepted; two origins refused) | DB |
| End to end | Playwright `history-files.spec.ts`: download a version, push a change, upload the file, see the preview, restore, and check the current tree and History's origin | Browser: the real upload and download |

## Risks / Trade-offs

- **[Risk] Rebuilding `tree_versions`.** A table copy at startup; fast for typical sizes, and tested for keeping every column. Backing up before upgrading is already documented.
- **[Trade-off] No notes or tags in the file.** Pages are restored by the normal page sync (a restored version's bookmarks bring their pages back; removed pages keep their notes).
- **[Risk] Someone restores an old file by mistake.** The preview shows what it is and when it's from, and the restore is itself a version that History can undo.

## Migration Plan

Migration 17 rebuilds `tree_versions` and adds `pending_restores`. Rolling back: older builds ignore `pending_restores` and the new column. The only visible difference is that a version restored from a file shows its origin as "an earlier device" in their History.
