# Tasks

Test names below are `node:test` titles (`extension/test/`), Playwright titles (`e2e/tests/`) or checklist items. Write each test before or with the code it covers.

Docs updated by this change (each written in the group that introduces what it describes; every command added to a doc is run as written):
- `docs/extension.md`: rewritten for sync (how it syncs, conflicts and first sync, Chromium stand-ins, turning off browser bookmark sync)
- `docs/history.md`: "What a restore does to your browsers" now describes restores reaching browsers
- `docs/extension-firefox-checklist.md`: rewritten for sync
- `README.md`: the extension link text

## 1. Foundations

- [x] 1.1 Add `canonical.ts` (`canonical`, `treeHash` with `crypto.subtle`) with tests "same tree hashes equal regardless of key order and added times" and "different trees hash differently"
- [x] 1.2 Add `test/fake-bookmarks.ts`, an in-memory bookmark model with Chromium and Firefox root layouts and the browsers' index rules, with tests "create and remove keep sibling order", "move within the same parent uses the index before removal", and "removeTree removes descendants"
- [x] 1.3 Extend `map.ts` for the Chromium stand-ins and update the mapping tests: "Chromium menu folder maps to the menu root" (by stored ID, and by last-folder title as fallback), "a Bookmarks Menu folder that is not last stays an ordinary folder", and "separator stand-ins map to separators in both browsers"

## 2. Planner and executor

- [x] 2.1 Implement the Chromium target transform and `plan.ts` with tests "unchanged tree plans nothing", "one bookmark moved plans exactly one move", "renamed bookmark is updated in place", "moved across folders keeps identity", "new and removed items", "reordering within a folder", "never touches root folders", and "menu and separators become stand-ins in Chromium and the menu folder is removed when menu is empty"
- [x] 2.2 Implement `apply.ts` (batches of 25 with yields, the `applying` flag, verify by hash) with tests "large apply runs in batches and yields", "own changes do not schedule a push", and "an edit during apply fails verification and records nothing"
- [x] 2.3 Add the property test "random trees: plan and apply reach the target and keep unchanged IDs" (200 seeded pairs, for both Chromium and Firefox layouts); verify it passes with `npm test`

## 3. Sync decisions

- [x] 3.1 Implement `sync.ts` `runSync` with tests:
  - "nothing new";
  - "edit while not running counts as local changes";
  - "applies a newer version when clean" (including a restore);
  - "identical trees record the version";
  - "both sides changed waits for a choice".
- [x] 3.2 Add the first-sync paths with tests "first browser uploads", "second browser waits for a first-sync choice", "second browser already identical records", and "an install paused by the backup-only release goes through first sync"
- [x] 3.3 Add the choice paths with tests "use WayMark's saves a snapshot then applies", "snapshot not needed still applies", "snapshot failure changes nothing and keeps waiting", "keep this browser's pushes on top", and "keep this browser's meeting another change waits again"
- [x] 3.4 Update `backup.ts` and `status.ts` for the modified requirements (status "waiting for your choice", "Sync now" wording, retry on the next check) and update their existing tests to match

## 4. Browser wiring and UI

- [x] 4.1 Extend `browser.ts` (write methods, `onFocusChanged`) and replace the read-only test with "bookmark writes only in browser.ts" and "only apply.ts calls the write methods"
- [x] 4.2 Update `triggers.ts`: the focus throttle (5 minutes, stored `lastCheckAt`), `sync-now`, `choose-waymark` and `choose-mine` messages, and no push scheduling while applying, with tests "focus checks at most once every 5 minutes", "focus never pushes", "startup still only restores the badge", and "choices run forced syncs"
- [x] 4.3 Update the popup and options page (choice buttons, Sync now, the browser-sync tip); verify `npm run typecheck`, `npm run build` and `npm run lint:firefox` (0 errors)

## 5. End-to-end, Firefox checklist and docs

- [x] 5.1 Rewrite `e2e/tests/extension.spec.ts` with:
  - "first sync keeps this browser's bookmarks" (the server has versions, so the choice appears; choose Keep this browser's);
  - "another device's change arrives on Sync now" (push via the API with a second key; bookmarks appear with existing IDs unchanged);
  - "a restore in History reaches the browser";
  - "conflict: use WayMark's saves a snapshot" (a snapshot is listed in History and the bookmarks are replaced);
  - "Firefox menu and separators survive Chromium" (stand-ins appear, an unrelated edit and push keep the menu);
  - "options recommend turning off browser bookmark sync".

  Verify all pass, using the user script outside the sandbox.
- [x] 5.2 Rewrite `docs/extension-firefox-checklist.md` for sync: first sync choice, auto-apply on focus, conflict and both choices, snapshot in History, a separator and the menu round trip from Chromium, and the large-apply responsiveness check. Run it in Firefox, and record the result in the PR description
- [x] 5.3 Rewrite `docs/extension.md` for sync, and update `docs/history.md` ("What a restore does to your browsers") and the `README.md` link text. Verify by following the Chromium setup and first-sync steps against a dev build
- [x] 5.4 Integration check:
  - run `gofmt` and `go vet` (both builds), all Go tests (both builds), the extension tests and typecheck, and the full Playwright suite (via the user script);
  - re-run every command in `docs/extension.md`;
  - confirm the Firefox checklist from 5.2.

  Verify everything passes.

## Workflow follow-up

- Archive the change, which creates `openspec/specs/bookmark-sync` and updates `bookmark-backup`.
- Then remove "(built in the full-sync change)" from the Sync model section of `openspec/config.yaml`, and point that section at `specs/bookmark-sync`.
