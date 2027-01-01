# Proposal

## Why

WayMark's history is kept on the server, pruned after a year, and backed up only by an admin. A user has no copy of their own bookmarks that they control. Downloading a version as a file, and restoring from that file later, gives each user a self-service copy that survives pruning and needs no server access.

## What Changes

- **Download:** each version and saved snapshot in History gets a **Download** link. It saves a WayMark file (JSON) named like `waymark-version-42-2027-03-03.json` or `waymark-snapshot-7-2027-03-03.json`, holding:
  - the bookmark tree, in the same format as the sync API;
  - what it is: version or snapshot, its number, when it was made, the device, and its bookmark and folder counts.

  Pruned versions and snapshots have no bookmarks left, so they can't be downloaded (they aren't listed in History anyway).
- **Restore from a file,** on History:
  1. The user chooses a WayMark file and uploads it.
  2. WayMark checks it with the same rules and limits as a sync (10 MiB, the tree limits), and refuses anything that isn't a WayMark file, saying why.
  3. A preview page shows what the file is ("Version 42, saved 3 March 2027 from Laptop Chrome: 1,204 bookmarks in 30 folders") next to the current bookmarks' counts.
  4. **Restore this file** makes it a new version, recorded as restored from that file; **Cancel** discards it. Nothing changes before the user confirms.
  5. A file identical to the current bookmarks changes nothing, as with any restore.

  Browsers then behave as after any History restore.
- **The uploaded file waits on the server** between the preview and the choice, and is discarded on Cancel, on restore, or after an hour.
- **Not included:** notes, tags and captures (they belong to pages); browsers' HTML bookmark files (browsers import those themselves); the extension.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `tree-history`: downloading versions and snapshots as files; restoring from a file with a preview and confirmation; a new origin, "restored from a file".

## Impact

- **Database:**
  - migration `0017_history_files.sql` rebuilds `tree_versions` to add the origin `restored_from_file` (a short description of the file, such as "version 42 from Laptop Chrome, 3 Mar 2027") to its exactly-one-origin check, keeping every row and column;
  - a `pending_restores` table for uploads awaiting confirmation.
- **Server:**
  - `internal/tree`: the file format (encode and decode), `RestoreFile`, pending uploads (save, get, delete, expire);
  - web routes: `GET /history/versions/{version}/download`, `GET /history/snapshots/{id}/download`, `POST /history/file` (upload), `GET /history/file/{id}` (preview), `POST /history/file/{id}/restore` and `POST /history/file/{id}/cancel`;
  - History: Download links, the upload form, and the new origin's wording;
  - the hourly pruner also discards pending uploads older than an hour.
- **Docs:** `docs/history.md` gains "Downloading and restoring from a file".
- **Tests:** Go (format round trip, bad files, preview, confirm, cancel, expiry, origin, no version before confirming, other users' uploads), Playwright (download, change, restore from the file), and all existing suites.
