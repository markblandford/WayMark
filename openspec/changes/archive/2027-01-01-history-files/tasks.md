# Tasks

## 1. File format and database

- [x] 1.1 Write `TestFile_RoundTrip` and `TestDecodeFile_Bad` first, then `tree.EncodeFile` and `tree.DecodeFile` (design, Decision 1). Verify with `go test ./internal/tree/ -run File`.
- [x] 1.2 Write `TestMigrate_0017HistoryFiles` first, then `internal/db/migrations/0017_history_files.sql` (rebuild `tree_versions` with `restored_from_file`; create `pending_restores`); update `TestMigrate_Idempotent`. Verify with `go test ./internal/db/`.
- [x] 1.3 Write the store tests first (save, get, delete and expire pending uploads, scoped to the user; `RestoreFile` creates a version with the file origin and deletes the pending row in one transaction; identical trees change nothing), then the store code, `Version.RestoredFromFile`, and expiry in the pruner. Verify with `go test ./internal/tree/`.

## 2. Web

- [x] 2.1 Write the download tests first, then the two download routes and the Download links in History. Verify with the tests, `TestIcons_Labelled` and `TestCSP_NoInlineStyles`.
- [x] 2.2 Write the upload, preview, restore, cancel, refusal, other-user and expiry tests first, then the routes, the upload form on History, the preview page, and the "restored from a file" wording in History and in the API's `current.from`. Verify with those and all existing web tests.

## 3. End to end and docs

- [x] 3.1 Write Playwright `e2e/tests/history-files.spec.ts` (download a version, push a change, upload the file, check the preview, restore, check the current tree and History's origin). Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.
- [x] 3.2 Write "Downloading and restoring from a file" in `docs/history.md` (what the file holds and doesn't, the preview, what browsers do afterwards, the error messages, files survive pruning). Check the steps against a dev build.

## 4. Integration

- [x] 4.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint (unchanged), and the full Playwright suite (the user).
- [ ] 4.2 Manual check (the user): download a version in Firefox and Chromium, open the file to see it's readable, restore it from History, and check a synced browser picks it up (or asks, if it has changes of its own). (Not yet done when archived: to check together with sync-after-restore.)
