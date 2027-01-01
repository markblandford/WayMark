# Tasks

## 1. Reproduce

- [x] 1.1 Make `FakeBookmarks('chromium')` have no Mobile root by default (`mobileRoot` option), update `seed.ts`, and add a failing `sync.test.ts` case: syncing Mobile bookmarks into such a browser. Verify it fails for the reported reason; note which existing tests change and why.

## 2. The stand-in

- [x] 2.1 Write the `map.test.ts` cases first, then `MOBILE_TITLE`, `findStandIns` and `mobileFolderId` in `map.ts`. Verify with `npm test`.
- [x] 2.2 Write the `plan.test.ts` cases first (created after the menu stand-in; removed when empty; the real-folder case; moving a leftover stand-in's contents), then `plan.ts`, `apply.ts`, `sync.ts` (`State.mobileFolderId`) and the wiring. The reproducing test passes; the property tests cover Mobile contents in Chromium. Verify with `npm test`, `npm run typecheck`, `npm run build` and `npm run lint:firefox` (0 errors, 5 known warnings).

## 3. End to end and docs

- [x] 3.1 Add the Playwright journey (Mobile bookmarks into Chromium and back). Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.
- [x] 3.2 Update `docs/extension.md` ("What is synced": the table's Mobile row and the stand-ins list).

## 4. Release

- [x] 4.1 Raise the extension version to 0.1.2; run all tests (the user runs the Playwright suite).
- [ ] 4.2 The user: release `ext-v0.1.2`; in Chrome, reload the new build and sync (it completes, with "Mobile bookmarks" at the end of Other bookmarks); Firefox updates itself and still syncs. (Not yet done when archived: release ext-v0.1.2; the version is already 0.1.2.)
