# Tasks

## 1. Manifest and adapters

- [x] 1.1 Add `"omnibox": {"keyword": "wm"}` to `manifest.json`, and `searchTerms` to Firefox's required data collection in `build.mjs`. Write `test/manifest.test.ts` first: the built Chromium and Firefox manifests have the keyword, unchanged `permissions` and `optional_host_permissions`, and Firefox's data list is `bookmarksInfo` plus `searchTerms`. Verify with `npm run build && npm test` in `/extension`.
- [x] 1.2 Add `search(q, limit, signal)` to `api.ts` (`call` combines an extra signal with its timeout), and the omnibox, `openTab` and `openOptions` adapters to `browser.ts`, with `markup` detection. Add matching fakes to `fake-browser.ts`. Verify with `api.test.ts` cases `search returns hits`, `search 401 is unauthorized` and `search aborts on signal`, plus `npm run typecheck`.

## 2. Omnibox logic

- [x] 2.1 Write `test/omnibox.test.ts` with fake timers and a fake search, then implement `src/omnibox.ts` (Decisions 1 and 2) until it passes:
  - `suggests title and address`, `highlights matching words`, `escapes markup`, `plain text without markup`;
  - `chosen suggestion opens the site with its disposition`;
  - `enter opens WayMark search`, `empty text opens pages`, `typed URL is searched, not opened`;
  - `not set up`, `key rejected`, `unreachable and timeout`, `no matches`;
  - `debounces typing`, `drops late answers`, `leaves sync state and badge alone`.

  Verify with `npm test` in `/extension`.
- [x] 2.2 Wire it up in `triggers.ts` or `background.ts`, and expose `globalThis.waymarkOmnibox` for the Playwright check. Add the Playwright test `omnibox is registered and suggests pages` to `e2e/tests/extension.spec.ts`: the manifest keyword is `wm`; driving `inputChanged` in the service worker with a query that matches a synced bookmark returns it, with its URL as the content; an unmatched query leaves "No WayMark pages match" as the default line. Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.

## 3. Docs

- [x] 3.1 Update the docs:
  - `docs/extension.md`: a "Search from the address bar" section covering `wm`, suggestions, what Enter does, the messages, and keyword conflicts;
  - `docs/search.md`: a pointer under "From other clients";
  - `docs/extension-firefox-checklist.md`: steps for suggestions, choosing a suggestion in the current tab and with Alt+Enter, Enter searching WayMark, the "not set up" line with a fresh profile, and the "couldn't be reached" line with the server stopped.

  Run the new checklist steps once in Chromium yourself (the user, via **Load unpacked**) and check that the doc matches.

## 4. Integration

- [x] 4.1 Run `npm run lint:firefox` (0 errors, and no new warnings beyond the three documented ones), the extension tests, all Go tests (unchanged, but run), and the full Playwright suite (the user runs `/tmp/claude-1000/e2e-extension.sh`). The user also runs the Firefox checklist, because the extension changed.

## Workflow follow-up

- Archive the change, syncing the `address-bar-search` spec.
- Update `openspec/config.yaml` if needed: the extension now also has address-bar search, which uses `/api/ext/search` and never touches sync state.
- Commit with a script the user runs (signed commits).
