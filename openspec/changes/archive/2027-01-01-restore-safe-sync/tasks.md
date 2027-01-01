# Tasks

## 1. Tags on versions

- [x] 1.1 Write `TestMigrate_0015VersionTags` first (existing rows get distinct 12-character lowercase hex tags; `user_version` 15; update `TestMigrate_Idempotent`), then `internal/db/migrations/0015_version_tags.sql`. Verify with `go test ./internal/db/`.
- [x] 1.2 Write the `tree` store tests first (every new version gets a new tag, from pushes, Inbox saves and History restores; `CurrentID`; `Known` for a present, absent and re-created version; `Push` with a matching tag, a wrong tag (`StaleError` with the current tag) and no tag), then the store changes. Verify with `go test ./internal/tree/`.

## 2. API

- [x] 2.1 Write `TestTreeGet_ETagHasTag`, `TestTreeGet_SyncedKnown` and `TestTreePut_BaseTag` first, then `tag`, the `"N.tag"` ETag, `?synced`/`syncedKnown`, `baseTag` and `currentTag` in `tree_api.go`. Verify with those and all existing web tests (the existing ETag tests change to the new form).

## 3. Extension

- [x] 3.1 Write the `node:test` cases first: `api.test.ts` (pull sends `If-None-Match: "N.tag"` and `?synced`, returns `tag` and `syncedKnown`; push sends `baseTag`), `FakeServer` with tags and `restore(n)`, `sync.test.ts` (restored, rebuilt empty, saved since, History restore, choose WayMark's, keep this browser's, identical, no-tag state applying and recording, no-tag state with a lower number asking), `status.test.ts` (the `reset` message). Then implement them in `api.ts`, `sync.ts` and `status.ts`. Verify with `npm test`, `npm run typecheck`, `npm run build` and `npm run lint:firefox` (0 errors, 5 known warnings).

## 4. End to end and docs

- [x] 4.1 Add a Playwright test to `e2e/tests/extension.spec.ts`: after a sync, cut the user's history in the e2e database with `node:sqlite` (delete versions above the one before last), add nothing in the browser, choose Sync now, and check the popup asks (reset message), the browser's bookmarks are unchanged, and Use WayMark's saves a snapshot. Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.
- [x] 4.2 Update `docs/deploy.md` ("What your browsers do afterwards": every browser asks; update extensions before restoring) and `docs/sync-api.md` (the tag, the `"N.tag"` ETag, `?synced` and `syncedKnown`, `baseTag`, `currentTag`). Run the `curl` examples changed in `sync-api.md` against a dev build.

## 5. Integration

- [x] 5.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint, and the full Playwright suite (the user). Run the Firefox checklist's sync steps (the user).
- [ ] 5.2 Manual backup-and-restore run (the user), following `docs/deploy.md`: back up, add a bookmark in one browser and let it sync, restore the backup, then check each browser asks instead of changing, that Use WayMark's leaves a snapshot in History, and that Keep this browser's makes a new version.
