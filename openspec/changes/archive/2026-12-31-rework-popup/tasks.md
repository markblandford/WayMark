# Tasks

## 1. Server

- [x] 1.1 Add `capture` (kind and date, or null) to `GET /api/ext/pages`, and add `GET /api/ext/pages/{id}/thumb` (device key, owner-scoped, stored type, `nosniff`). Verify with `TestAPIPageGet` (updated) and `TestAPIPageThumb`.
- [x] 1.2 Page view: `?edit=note` autofocuses the note, and `?edit=tags` opens the tags section and autofocuses the tags field. Other values are ignored. Verify with `TestPageView_EditFocus`.

## 2. Extension

- [x] 2.1 Write `popup-view.test.ts` first, then `src/popup-view.ts`: `syncLine` (one line, and expanded when a choice is waiting or the key was rejected), `notePreview` (lines, then a word boundary) and `editLinks` (Edit or Add note, Edit tags, `?edit=` hrefs). Add `api.ts` `pageThumb(id)`. Verify with `npm test` and `npm run typecheck`.
- [x] 2.2 Shrink `notes.ts` to `loadNotes` (with progress) and `pageFields`. Remove `saveNotes`, drafts and tag suggestions, and their tests. Clear the `drafts` storage key on background start, and test that with the fake browser. Verify with `npm test`.
- [x] 2.3 Rewrite `popup.html`, `popup.ts` and the popup CSS:
  - the header with the cog;
  - This page (thumbnail through `pageThumb`, title, address, Save or Update page, Open in WayMark);
  - the note and tags read-only, with Show all and the edit links;
  - the Sync `<details>`, open by itself when action is needed;
  - a fixed 360 px width, and height following content.

  Keep the e2e `?tab=` override. Verify with `npm run build`, `npm test` and `npm run lint:firefox` (0 errors, 5 known warnings).
- [x] 2.4 Playwright, in `e2e/tests/extension.spec.ts`:
  - update "the popup fills in its capture section as soon as it opens": render order, no note on a browser page, and the sync line;
  - replace "popup edits a note…" with "popup shows the note and opens WayMark to edit it": a note set on the web is shown, Show all grows the popup, and Edit note opens `?edit=note` with the note focused.

  Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.

## 3. Docs

- [x] 3.1 Update the docs:
  - `docs/extension.md`: rewrite "Note and tags in the popup" for the read-only view and edit links, describe the popup layout and the Sync line, and note that drafts from the previous version are removed;
  - `docs/pages.md`: "Editing in two places", where the second place is now mainly another tab or computer;
  - `docs/sync-api.md`: the `capture` field and the thumbnail route, with a `curl` example;
  - `docs/extension-firefox-checklist.md`: replace steps 30 to 34.

  Run the new `curl` example against a dev build.

## 4. Integration

- [x] 4.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint, and the full Playwright suite (the user runs `/tmp/claude-1000/e2e-extension.sh`). The user runs the new checklist steps in Firefox, and once in Chromium.

## Workflow follow-up

- Archive the change, syncing the `extension-popup` and `popup-notes` specs. Then edit the `popup-notes` main spec's Purpose to "read" (not "read and edit"), and rename the capability if it reads better.
- Update `openspec/config.yaml`: the popup shows notes and tags read-only, editing happens in WayMark, and the popup is ordered page, then note, then sync.
- Commit with a script the user runs (signed commits).
