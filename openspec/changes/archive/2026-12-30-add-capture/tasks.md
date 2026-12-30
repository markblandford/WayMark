# Tasks

## 1. Server storage and search

- [x] 1.1 Add migration `0011_page_captures.sql`: `page_captures`, plus `page_search` recreated with `content` and its delete trigger (user_version 11). Verify with `TestMigrate`, and check that `TestReconcileSearch_Backfill` refills the new table.
- [x] 1.2 Add capture storage (`SaveCapture` with the click/auto rules in one transaction, `Capture`, `CaptureImage`), `hasContent` reduced to notes only (with the upgrade clean-up in `0011`), `pageCols` with the capture over fetched details, and `Page.Capture`. Verify with `TestCapture_StoreReplace`, `TestSync_CapturesDoNotKeepPage`, `TestSync_PageWithContentKept`, `TestMigrate_0011RemovesTagOnlyPages` and `TestDisplay_CaptureOverFetched`.
- [x] 1.3 Make `indexPages` index the captured title, excerpt and text, use weights `…, 1` and add the "Page text" snippet field. Verify with `TestSearch_CapturedText`, `TestSearch_RankTitleOverPageText`, `TestSearch_PageTextSnippet` and the existing search tests.
- [x] 1.4 Make `IgnoreSite` remove automatic captures and re-index. Verify with `TestIgnoreSite_RemovesAutoCaptures` and the existing ignore tests.

## 2. Server API and web view

- [x] 2.1 Add `POST /api/ext/captures` (multipart, 1 MiB, byte-detected WebP or JPEG, limits, 404, 409 for auto) and `GET /api/ext/captures/needed`. Verify with `TestAPICapture_Upload`, `TestAPICapture_RejectsNonImage`, `TestAPICapture_NoPage`, `TestAPICapture_AutoNeverReplaces`, `TestAPICapture_Limits`, `TestAPICapture_AutoIgnored` and `TestAPICaptureNeeded`.
- [x] 2.2 Add `GET /pages/{id}/capture.webp?size=`, the list thumbnail (80 × 50) and the page-view image with its date and kind. Verify with `TestPagesList_Thumbnail`, `TestPageView_Capture` and `TestCaptureImage_Scoped`.

## 3. Extension

- [x] 3.1 Add `@mozilla/readability` (exact version) and have `build.mjs` copy `Readability.js` to `dist/*/vendor/`. Update the manifest (`scripting`, `activeTab`, optional `http://*/*`) and `manifest.test.ts` (no `tabs`, no required host permissions). Verify with `npm run build`, `npm test`, and `npm run lint:firefox` (0 errors).
- [x] 3.2 Write `capture.test.ts` first, then `src/capture.ts` (screenshot, both sizes, JPEG fallback, re-encode, text extraction and cut, upload), plus `api.ts` `capture()` and `captureNeeded()` and the `browser.ts` adapters (`captureVisibleTab`, image resizing, `executeScript`, `tabs.query`, `bookmarks.search`, `permissions` remove and contains) with fakes. Verify with `npm test` and `npm run typecheck`.
- [x] 3.3 Add the popup's capture section and the background `capture` message: Save page (Inbox, capture, sync) and Update page, with progress, the link, the half-saved message, and no section on non-web pages. Update page on a bookmark not synced yet syncs first and retries once. Verify with `popup-capture.test.ts`.
- [x] 3.4 Write `autocapture.test.ts` first, then `src/autocapture.ts` (the seven checks, the 1.5 s settle and re-check, single flight, the session set), wired only while it's enabled. Add the options switch (request on, remove off, the server-access check with a re-grant button), tested by `options-capture.test.ts`. Verify with `npm test`.
- [x] 3.5 Add the Playwright test "save page captures it" to `e2e/tests/extension.spec.ts`. A routed article page at `https://capture.example/article` is captured through the background handler; the Inbox gets the bookmark; Pages shows a thumbnail; the page view shows the image with "Saved by you"; a search for a word only in the article finds it. Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.

## 4. Docs

- [x] 4.1 Update the docs:
  - write `docs/capture.md`: Save and Update page, automatic capture and its permission, what's captured and where it's shown, keeping pages, ignored sites, private windows, and sizes;
  - `docs/extension.md`: the popup section and permissions;
  - `docs/pages.md`: captures as content, and the page view;
  - `docs/search.md`: page text;
  - `docs/ignored-sites.md`: automatic captures removed;
  - `docs/sync-api.md`: the two capture endpoints, with `curl` examples;
  - `docs/operations.md`: database size, and a size query;
  - `docs/extension-firefox-checklist.md`: Save, Update, the switch with its prompt, decline, off (and server access), automatic capture of a bookmarked page, a private window, an ignored site;
  - `README.md`: a link.

  Run the documented `curl` examples and the size query against a dev build.

## 5. Integration

- [x] 5.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint, and the full Playwright suite (the user runs `/tmp/claude-1000/e2e-extension.sh`). The user runs the Firefox checklist, and the same capture steps once in Chromium.

## Workflow follow-up

- Archive the change, syncing the `page-capture`, `pages`, `page-search` and `ignored-sites` specs.
- Update `openspec/config.yaml` "Content and screenshots" to match what was built (no "favicon" from the extension; sizes; click versus automatic; notes and tags in the popup still to come).
- Commit with a script the user runs (signed commits).
