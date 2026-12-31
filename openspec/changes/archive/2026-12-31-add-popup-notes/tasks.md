# Tasks

## 1. Server: edit count and conflicts

- [x] 1.1 Add migration `0012_page_edits.sql` (`pages.edits`, user_version 12). Make `Save` take the expected count, bump it with the update, and return `*ChangedError` with the current note, tags and count. Write the tests first: `TestSave_EditCountConflict` and `TestSave_SyncDoesNotBump`, and update the existing `Save` callers and tests. Verify with `go test ./internal/pages/ ./internal/db/`.
- [x] 1.2 Web form: add the hidden `edits` field. A missing or bad count is a conflict. On a conflict, re-render with status 409: the current note and tags read-only, the user's text kept, and the new count. Verify with `TestPageSave_Conflict`, `TestPageSave_MissingEditsIsConflict` and the existing page tests, and update `e2e/tests/pages.spec.ts` if needed.
- [x] 1.3 Add `GET /api/ext/pages`, `PUT /api/ext/pages/{id}` (512 KiB limit) and `GET /api/ext/tags`. Verify with `TestAPIPageGet`, `TestAPIPagePut`, `TestAPIPagePut_Conflict`, `TestAPIPage_OtherUser404`, `TestAPIPagePut_TooLong` and `TestAPITags`.

## 2. Extension

- [x] 2.1 Add `api.ts` `page(url)`, `savePage(id, notes, tags, edits)` and `tags()`, with tests in `api.test.ts`. Write `notes.test.ts` first, then `src/notes.ts`: `loadNotes` (with the sync-and-retry), `saveNotes`, `suggestTags`, and drafts (save, restore, discard, 30-day pruning, keeping the draft's own count). Verify with `npm test` and `npm run typecheck`.
- [x] 2.2 Add the popup's note and tags section, present in the HTML from the start, with tag suggestion buttons, "Unsaved draft" plus Discard, the conflict display, messages, and reloading after **Save page**. Add the e2e-only `?tab=` override. Verify with `npm run build`, `npm test` and `npm run lint:firefox` (0 errors, the 5 known warnings).
- [x] 2.3 Add the Playwright test "popup edits a note, and conflicts are refused" to `e2e/tests/extension.spec.ts`. It saves a note and a tag in the popup and checks them on the web; then saves on the web, then in the popup from the old count: refused, current shown, text kept. Then it saves again and succeeds. It also closes and reopens the popup to check the draft. Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.

- [x] 2.4 Send bookmark changes about 3 seconds after the last change (a timer, with the 30-second alarm as a backup), show "Sending this bookmark to WayMark…" while the popup sends a new bookmark itself, and keep the fields invisible on pages without a note. Update the `bookmark-backup` delta, `docs/extension.md` and `docs/capture.md`. Verify with `triggers.test.ts` "a change is sent about 3 seconds later; the alarm is only a backup", `notes.test.ts` "syncs once when the page is unknown, saying so", the Playwright popup check, and the user rerunning checklist steps 30 to 34.

## 3. Docs

- [x] 3.1 Update the docs:
  - `docs/pages.md`: editing from the popup, and what "changed elsewhere" means and how to merge;
  - `docs/extension.md`: the popup section, and drafts;
  - `docs/sync-api.md`: the three endpoints with `curl` examples, including a 409;
  - `docs/extension-firefox-checklist.md`: edit, close and reopen (draft), discard, a conflict with a web edit, and a just-bookmarked page.

  Run the `curl` examples against a dev build.

## 4. Integration

- [x] 4.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint, and the full Playwright suite (the user runs `/tmp/claude-1000/e2e-extension.sh`). The user runs the new Firefox checklist steps, and the same steps once in Chromium.

## Workflow follow-up

- Archive the change, syncing the `popup-notes` and `pages` specs.
- Update `openspec/config.yaml`: notes and tags in the popup are built (`specs/popup-notes`), and every note or tag save must carry the edit count.
- Commit with a script the user runs (signed commits).
