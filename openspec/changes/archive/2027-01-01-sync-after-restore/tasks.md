# Tasks

## 1. Extension

- [x] 1.1 Write the `triggers.test.ts` cases first (page requests: only `sync-now` runs; registration follows the settings), then `fromPage` in `browser.ts`'s `onMessage`, `registerPageScript`/`unregisterPageScript` (and in the fake browser), and the rules in `triggers.ts`. Verify with `npm test` and `npm run typecheck`.
- [x] 1.2 Write `page.test.ts` first, then `src/page.ts` and its place in the build. Verify with `npm test`, `npm run build` (both `dist/` folders have `page.js`) and `npm run lint:firefox` (0 errors, 5 known warnings).

## 2. Web

- [x] 2.1 Write `TestHistory_SyncButton` first, then the button and result line in `history.html`, `internal/web/static/history.js` and its route. Verify with the test, `TestCSP_NoInlineStyles`, `TestIcons_Labelled` and all web tests.

## 3. End to end and docs

- [x] 3.1 Add the Playwright journeys (extension project: sync after restoring, and with local changes; chromium project: no button without the extension). Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.
- [x] 3.2 Update `docs/history.md` (the button and what each outcome means), `docs/extension.md` (the extension only talks to its own WayMark server's pages, and only to sync), and add a check to `docs/extension-firefox-checklist.md`.

## 4. Integration

- [x] 4.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint, and the full Playwright suite (the user).
- [ ] 4.2 Manual check (the user), in Firefox and Chromium: restore a version and a file in History, select Sync this browser now, see the bookmarks change and the message; with a local change, see the "changes of its own" message; in a browser without the extension, no button. Together with `history-files` task 4.2 (download and restore from a file). (Not yet done when archived.)
