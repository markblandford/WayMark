# Tasks

Test names below are Go test functions. Write each test before or with the code it covers.

Docs updated by this change (each written in the group that introduces what it describes; every command added to a doc is run as written):
- `docs/sync-api.md`: the snapshot endpoint
- `docs/history.md`: the Saved snapshots section and restoring a snapshot
- `docs/operations.md`: snapshots in the storage section

No extension, Playwright or `README.md` changes: no client uses snapshots yet, and no new doc is added.

## 1. Schema

- [x] 1.1 Add migration `0004_tree_snapshots.sql` (new `tree_snapshots` table; `tree_versions` rebuilt with `restored_from_snapshot` and the "exactly one origin" CHECK) with `TestMigrate_FreshDB` and `TestMigrate_Idempotent` updated (user_version 4), and `TestMigrate_0004KeepsVersions` (versions pushed and restored at schema 3 are identical after migrating, and a row with two origins is rejected)

## 2. Store

- [x] 2.1 Add `DecodeSnapshot` (reason plus roots, strict, same limits) with table-driven `TestDecodeSnapshot` covering: valid, unknown reason, missing reason, `base` present, unknown node type
- [x] 2.2 Implement `SaveSnapshot`, `Snapshots`, `SnapshotInfo` and `GetSnapshot` with `TestSaveSnapshot_StoredNotCurrent`, `TestSaveSnapshot_DoesNotAffectVersionCheck`, `TestSaveSnapshot_IdenticalToCurrentSkipped`, `TestSaveSnapshot_NoVersionsYet`, `TestSnapshots_RecordDeviceAndReason` (also after revoking the key), and `TestSnapshot_OtherUserNotFound`
- [x] 2.3 Implement `RestoreSnapshot` and add the snapshot origin to `Version` and `List` with `TestRestoreSnapshot_CreatesVersion` (snapshot and earlier versions unchanged), `TestRestoreSnapshot_IdenticalNoOp`, and `TestList_RestoredFromSnapshotNamesDevice`

## 3. API

- [x] 3.1 Add `POST /api/ext/snapshots` with `TestSnapshotAPI_Created201`, `TestSnapshotAPI_NotNeeded200`, `TestSnapshotAPI_Invalid400` (no rows), `TestSnapshotAPI_TooLarge413`, `TestSnapshotAPI_WrongContentType415`, `TestSnapshotAPI_NeedsKey401`, and `TestSnapshotAPI_ThenPushWithOldBaseSucceeds`
- [x] 3.2 Add the snapshot endpoint to `docs/sync-api.md` (request, reasons, every response, when a client should use it). Verify by running each documented `curl` against a dev build, checking that 201, 200 not-needed, and 400 for a bad reason match the doc

## 4. History

- [x] 4.1 Add the Saved snapshots section to `/history` and the snapshot origin to version rows with `TestHistoryPage_SnapshotsListed`, `TestHistoryPage_NoSnapshotsSection`, and `TestHistoryPage_VersionRestoredFromSnapshot`
- [x] 4.2 Add `GET /history/snapshots/{id}` with `TestSnapshotView_ShowsTree` and `TestSnapshotView_Missing404` (unknown ID and another user's)
- [x] 4.3 Add `POST /history/snapshots/{id}/restore` with `TestSnapshotRestore_CreatesVersion` (notice names the device, new current version), `TestSnapshotRestore_CurrentNoChange`, `TestSnapshotRestore_OtherUser404`, and `TestSnapshotRestore_CrossSiteRejected`
- [x] 4.4 Update `docs/history.md` (what a snapshot is, the Saved snapshots section, restoring one) and the storage section of `docs/operations.md` (snapshots counted, with the query extended to `tree_snapshots`). Verify by saving snapshots with the documented `curl` from `docs/sync-api.md`, following the History steps in a dev build, and running the updated `sqlite3` query

## 5. Integration

- [x] 5.1 Integration check:
  - run `gofmt` and `go vet` for both builds, and all Go tests (`go test ./...` and `go test -tags dev ./...`);
  - run the extension tests (`npm test` in `/extension`) and Playwright (`npx playwright test` in `/e2e`, via the user script outside the sandbox), to confirm nothing regressed;
  - re-run every command added to `docs/sync-api.md`, `docs/history.md` and `docs/operations.md`.

  Verify everything passes. No Firefox checklist: the extension doesn't change.

## Workflow follow-up

- Archive the change, which creates `openspec/specs/tree-snapshots` and updates `tree-sync` and `tree-history`.
