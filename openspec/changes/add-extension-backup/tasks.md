# Tasks

Test names below are `node:test` test titles (in `extension/test/`), Playwright test titles (in `e2e/tests/`) or checklist items. Write each test before or with the code it covers.

Docs updated by this change (each written in the group that introduces what it describes; every command added to a doc is run as written):
- `docs/development.md`: building and testing the extension
- `docs/extension.md` (new): installing in Chromium and Firefox, setup, backup behaviour, statuses
- `docs/extension-firefox-checklist.md` (new): the manual Firefox checks
- `docs/devices.md`: point to the extension setup
- `README.md`: links to the new docs

## 1. Toolchain

- [x] 1.1 Create `extension/package.json` (pinned dev deps `typescript`, `@types/chrome`, `web-ext`; scripts `build`, `test`, `typecheck`, `lint:firefox`, `run:firefox`) and `tsconfig.json` (`strict`, `rewriteRelativeImportExtensions`, `erasableSyntaxOnly`); verify `npm ci` and `npm run typecheck` succeed on an empty `src/`
- [x] 1.2 Add `manifest.json`, placeholder icons and `build.mjs` (with `--e2e`); verify `npm run build` writes `dist/chromium`, `dist/firefox` with the per-browser background and gecko keys, and `npm run build -- --e2e` adds `dist/chromium-e2e` with `host_permissions` for `http://127.0.0.1/*`
- [x] 1.3 Add a `node:test` smoke test and verify `npm test` runs it from TypeScript source; add `extension/dist/` and `extension/node_modules/` to `.gitignore`
- [x] 1.4 Add the "Browser extension" section to `docs/development.md` (prerequisites, `npm ci`, `npm run build`, `npm test`, loading the unpacked build); verify by running each command as written from a clean `extension/`

## 2. Mapping and settings logic

- [x] 2.1 Implement `map.ts` with recorded native trees (`test/fixtures/chromium-tree.json`, `firefox-tree.json`) and tests "maps a Chromium tree", "maps Firefox roots and keeps separators", "skips and warns about unknown roots", "converts dateAdded to added", "keeps order, empty titles and empty folders"
- [x] 2.2 Implement `settings.ts` with tests "accepts https and localhost http URLs", "rejects insecure remote URLs", "rejects malformed keys", "stores the origin only"

## 3. API client and backup logic

- [x] 3.1 Implement `api.ts` (`me`, `currentVersion`, `push`, typed results for 200/409/401/400/413/network) with fake-fetch tests "me returns the email", "push maps every response kind", "network failure is reported as unreachable", "a request with no answer is aborted after the timeout"
- [x] 3.2 Implement `backup.ts` `runBackup` with tests "does nothing when unconfigured", "first backup pushes without base", "later backup pushes with base and remembers the new version", "unchanged tree keeps the version", "409 with a base pauses as changed-elsewhere", "409 without a base pauses as existing-bookmarks", "paused state skips unforced attempts", "back up anyway uses the server's current version and resumes", "401 stops backups until settings are saved", "400 shows the server message", "network error is retried next time"
- [x] 3.3 Implement `status.ts` with tests "healthy status text and no badge", "paused badge and messages", "error badge for key-rejected and errors", "unconfigured prompt"

## 4. Browser wiring

- [x] 4.1 Implement `browser.ts` (read-only adapter) and add tests "only browser.ts references chrome.bookmarks" and "no bookmark write API in dist" (grep of `src/` and the built `dist/`)
- [x] 4.2 Implement `background.ts` (listeners, the debounce alarm, single-flight, messages, settings-reset rules) with tests (logic extracted into a pure `triggers.ts`) "bookmark change schedules backup-soon in 0.5 minutes", "repeated changes reuse the same alarm", "no backup on startup or install and no periodic alarm", "import pauses change handling until it ends", "a trigger during a run queues one more run", "changing the server URL clears the base"
- [x] 4.3 Build the options page (settings form, access request on save, decline handling, Test connection, status) and the popup (status, Back up now, Back up this browser anyway, link to options) with tests "save requests the origin and stores nothing when declined" and "test connection messages"; verify `npm run typecheck` and `npm run build` pass
- [x] 4.4 Run `npm run lint:firefox` (`web-ext lint`) on `dist/firefox`; verify no errors (warnings listed in the PR description)

## 5. End-to-end, Firefox checklist and docs

- [x] 5.1 Add `e2e/tests/extension.spec.ts` (Chromium, `launchPersistentContext` with `dist/chromium-e2e`; the Playwright config builds the extension first) with:
  - "configure the extension and back up bookmarks": create a key in the web view, save settings, check that Test connection shows `dev@localhost`, create bookmarks through the service worker, back up now, and check that the server tree and History show them with the device name;
  - "pause after a restore and back up anyway": restore an older version in History, trigger a backup, check the popup shows paused and the browser's bookmark count is unchanged, then back up anyway and check a new version from the device.

  Verify both pass.
- [x] 5.2 Write `docs/extension-firefox-checklist.md`: build, `npx web-ext run --source-dir dist/firefox`, permission prompt allow and decline, Test connection, a bookmark plus a separator backed up, a restore causes a pause, back up anyway. Run the checklist in Firefox and record the result in the PR description
- [x] 5.3 Write `docs/extension.md`:
  - installing in Chromium (load unpacked) and Firefox (temporary add-on, and the signing limitation);
  - setting up with a device key;
  - what is backed up (root mapping);
  - when backups run;
  - every status, and what to do about each.

  Also update `docs/devices.md` to link to it. Verify by following the Chromium install and setup steps against a dev build.
- [x] 5.4 Add links to `docs/extension.md` and `docs/extension-firefox-checklist.md` in `README.md`; verify every link resolves
- [x] 5.5 Integration check:
  - run `gofmt` and `go vet` (both builds), all Go tests (`go test ./...` and `go test -tags dev ./...`), the extension tests (`npm test` and `npm run typecheck` in `/extension`) and Playwright (`npx playwright test` in `/e2e`);
  - re-run every command in `docs/development.md` and `docs/extension.md`;
  - confirm the Firefox checklist from 5.2 was run.

  Verify everything passes.

## Workflow follow-up

- Archive the change after review, which creates `openspec/specs/extension-setup` and `openspec/specs/bookmark-backup`.
- Then update the "Components" and "Testing" sections of `openspec/config.yaml` only if anything in them turned out wrong during implementation.
