# Tasks

## 1. The key and the fake

- [x] 1.1 Write `urlkey.test.ts` first (the measured cases), then `src/urlkey.ts`. Verify with `npm test`.
- [x] 1.2 Give `FakeBookmarks`' Chromium flavour Chromium's rewriting (`rewriteUrls`, on by default), and add a failing `sync.test.ts` case reproducing the report (a first sync in Chromium of un-normalised addresses). Verify the case fails for the reported reason.

## 2. Applying and syncing

- [x] 2.1 Match and update by key in `plan.ts` (with a `plan` test: a rewritten spelling is no update), check by key in `apply.ts` and return the first differing node (`apply.test.ts`). Verify with `npm test`.
- [x] 2.2 Add `urlForms` to `State`: learn after applying and recording, restore after reading the browser's tree, drop entries no longer in WayMark's tree; the new failure message. Tests: the reported case now passes; the next check writes and pushes nothing; a local addition keeps WayMark's spellings; a retyped address is pushed as retyped; the message names the bookmark. Verify with `npm test`, `npm run typecheck`, `npm run build` and `npm run lint:firefox` (0 errors, 5 known warnings).

## 3. End to end and docs

- [x] 3.1 Add the Playwright journey (extension project): rewritten addresses from another device sync in Chromium, and a later push keeps WayMark's spellings. Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.
- [x] 3.2 Update `docs/extension.md` ("What is synced": how browsers rewrite addresses, and that WayMark keeps its own spelling; `about:` addresses in Chromium).

## 4. Integration and release

- [ ] 4.1 Run all tests (the user runs the Playwright suite) and the Firefox checklist's sync checks. (Playwright suite done: 30 passed. Firefox checklist sync checks not yet done when archived.)
- [ ] 4.2 The user: raise the extension version, release it (`ext-v…`), reload it in Chrome and check the first sync completes; check Firefox updated itself (this also completes `extension-releases` task 4.2). (Not yet done when archived: release ext-v0.1.1; the version is already 0.1.1.)
