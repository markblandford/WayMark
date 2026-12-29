# Tasks

Test names below are the Go test functions or Playwright test titles each scenario maps to. Write each test before or with the code it covers.

Docs updated by this change (each is written in the group that introduces what it describes, and every command added to a doc is run as written):
- `docs/sync-api.md` (new): the snapshot format and the pull/push API
- `docs/history.md` (new): viewing and restoring versions
- `docs/operations.md`: storage growth of tree history
- `README.md`: links to the two new docs

## 1. Snapshot model

- [x] 1.1 Add `internal/tree` with `Node`/`Roots`, strict decoding (`DisallowUnknownFields`), and validation of node types, fields and limits (nodes, depth, title and URL length). Verify with table-driven `TestValidate` covering: valid tree, unknown root, unknown node type, bookmark without URL, folder with URL, separator with title, 100,001 nodes, depth 26 (and depth 25 accepted), long title, long URL, `javascript:` URL kept
- [x] 1.2 Add the canonical form (re-encode, times in UTC), SHA-256 hash and bookmark/folder counts with `TestCanonical_SameTreeSameHash` (whitespace and key order differ, hash is equal), `TestCanonical_RoundTrip` (nested folders, separators, empty folders, empty titles, added times survive encode/decode), and `TestCounts`

## 2. Version store

- [x] 2.1 Add migration `0003_tree_versions.sql`; verify `TestMigrate_FreshDB` (extended to expect `tree_versions`) and `TestMigrate_Idempotent` (user_version 3) pass
- [x] 2.2 Implement `tree.Store` `Current`, `Push` (immediate transaction, base check, identical-hash no-op, gzip storage) and `Get` with `TestPush_OnTopOfCurrent`, `TestPush_FirstPush`, `TestPush_StaleBase`, `TestPush_NoBaseWithVersions`, `TestPush_IdenticalNoVersion`, `TestPush_RecordsDevice`, and `TestCurrent_EmptyUser`
- [x] 2.3 Add `TestPush_Simultaneous`: two goroutines push different trees with the same base against a real temp SQLite file. Verify exactly one succeeds, the other gets `*StaleError{Current: 8}`, and the test passes 20 times with `-count=20`
- [x] 2.4 Implement `List` (newest first, with device name joined through `api_keys`, including revoked keys) and `Restore` (new version with `restored_from`, identical-hash no-op) with `TestList_NewestFirstWithDeviceNames`, `TestList_RevokedDeviceStillNamed`, `TestRestore_CreatesNewVersion` (earlier versions unchanged), `TestRestore_CurrentIsNoOp`, and `TestRestore_OtherUser404`

## 3. Sync API

- [x] 3.1 Make `apikeys.Store.Authenticate` return the key ID and `auth.APIAuth` put it in the context (`auth.WithDevice`, `auth.DeviceFrom`); verify the existing `apikeys` and `web` tests still pass, plus `TestAPIAuth_DeviceInContext`
- [x] 3.2 Add `GET /api/ext/tree` with `ETag` and `If-None-Match` with `TestTreeAPI_PullCurrent`, `TestTreeAPI_PullEmptyUser`, `TestTreeAPI_NotModified304`, and `TestTreeAPI_ChangedSinceLastPull`
- [x] 3.3 Add `PUT /api/ext/tree` (JSON only, `MaxBytesReader` 10 MiB) with:
  - `TestTreeAPI_PushCreatesVersion`, `TestTreeAPI_PushIdenticalUnchanged`, `TestTreeAPI_PushStale409` (body names the current version), `TestTreeAPI_PushNoBaseWithVersions409`;
  - `TestTreeAPI_PushInvalid400` (no version created), `TestTreeAPI_PushTooLarge413`, `TestTreeAPI_PushWrongContentType415`;
  - `TestTreeAPI_RoundTrip` and `TestTreeAPI_OwnerScoped`.
- [x] 3.4 Write `docs/sync-api.md`: authentication, the snapshot format with an example, root mapping guidance, limits, pull with `If-None-Match`, push with base and every response. Verify by running each documented `curl` example against a dev build with a real device key, and checking that each response (200, 304, 409, 400) matches the doc

## 4. History pages

- [x] 4.1 Add `GET /history` and a **History** nav link with `TestHistoryPage_NewestFirst` (order, current marker, device name, counts) and `TestHistoryPage_NoVersions`
- [x] 4.2 Add `GET /history/{version}` (recursive read-only tree; non-http(s) URLs as text) with `TestHistoryView_ShowsTree`, `TestHistoryView_BookmarkletAsText`, `TestHistoryView_Missing404`, and `TestHistoryView_OtherUser404`
- [x] 4.3 Add `POST /history/{version}/restore` with `TestHistoryRestore_CreatesVersion` (redirect, new current version, "restored from version 4"), `TestHistoryRestore_CurrentNoChange` (message), `TestHistoryRestore_OtherUser404`, `TestHistoryRestore_DevicePicksUp` (old base gets 409, then pull returns the restored tree), and `TestHistoryPage_RevokedDeviceStillNamed`
- [x] 4.4 Write `docs/history.md`: what a version is, reading the list, viewing a version, restoring (creates a new version, can be undone), and how devices pick up a restore. Verify by following each step in a dev build after pushing trees with `curl` as in `docs/sync-api.md`
- [x] 4.5 Add a "Tree history" section to `docs/operations.md`: every changed sync stores a compressed full copy, identical syncs store nothing, a rough size estimate, and no pruning yet. Verify the size estimate by pushing a generated 5,000-bookmark tree and reading the stored `tree_gz` size from the database with the command shown in the doc

## 5. End-to-end and README

- [x] 5.1 Add Playwright test "restore an earlier tree version": create a device key in the UI, push two different trees with `request.put`, restore version 1 from History, then check that History shows version 3 "restored from version 1" and that a pull returns version 1's tree. Verify it passes
- [x] 5.2 Add links to `docs/sync-api.md` and `docs/history.md` in `README.md`; verify every link resolves to an existing file
- [x] 5.3 Integration check:
  - run `gofmt -l .` and `go vet` for both builds;
  - run all Go tests (`go test ./...` and `go test -tags dev ./...`) and Playwright tests (`npx playwright test` in `/e2e`);
  - re-run every command in `docs/sync-api.md`, `docs/history.md` and `docs/operations.md` against the final build.

  Verify everything passes. There is no extension code, so there are no `node:test` or Firefox checks.

## Workflow follow-up

- Archive the change after review, which creates `openspec/specs/tree-sync` and `openspec/specs/tree-history`.
- Then trim the "Sync model" section of `openspec/config.yaml` to its cross-cutting constraints, pointing at those specs.
