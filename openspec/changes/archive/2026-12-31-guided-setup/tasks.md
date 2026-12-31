# Tasks

## 1. Server

- [x] 1.1 Add `"current"` to `GET /api/ext/tree`: null, or `bookmarks`, `folders`, `createdAt` and `from` (in History's wording), read with the tree. Verify with `TestAPITreeGet_Current` (no versions, a push from a named device, a web Inbox save, a restore) and the existing tree API tests.
- [x] 1.2 Make the Devices page fill its name field from `?name=` (trimmed, at most 100 characters). Verify with `TestDevices_NameFromQuery`.

## 2. Extension

- [x] 2.1 Write `setup.test.ts` first, then `src/setup.ts`: `setupSteps` (states, complete, browser sync never blocking, a new origin resetting), `firstSyncPreview` (empty, same, choose with a suggestion, unreachable) and `devicesLink`. Add the `current` field to `api.ts` and the pull result. Verify with `npm test` and `npm run typecheck`.
- [x] 2.2 Add the `onInstalled` adapter, and open the options on `install` only, tested with the fake browser. After a successful save, test the connection automatically and store `connected`, and clear it on an origin change (`options.test.ts`). Verify with `npm test`.
- [x] 2.3 Restructure `options.html` and `options.ts` into the five steps plus the "Set up" summary:
  - step states with ✓ and dimmed locked steps;
  - the Devices link;
  - the browser-sync checkbox;
  - the first-sync preview with the suggestion and **Start first sync** (`sync-now`, then the chosen `choose-*` if asked).

  Keep Capture and Sync. Verify with `npm run build`, `npm test` and `npm run lint:firefox` (0 errors, 5 known warnings).
- [x] 2.4 Add the Playwright journey "guided setup to a first sync" in its own fresh extension context: the steps start locked; enter the server; the Devices link opens with a name; create a key and paste it; Save shows "Connected as …" by itself; tick the checkbox; the preview shows both counts and suggests WayMark's for a nearly empty browser; Start first sync; the page folds into "Set up". Update the existing setup test if its selectors change. Verify with the user running `/tmp/claude-1000/e2e-extension.sh`.

## 3. Docs

- [x] 3.1 Update the docs:
  - `docs/extension.md`: rewrite "Setting up" around the five steps, and "First sync" around the preview and suggestion;
  - `docs/sync-api.md`: the `current` field in the pull example;
  - `docs/devices.md`: `?name=` filling the name, if mentioned;
  - `docs/extension-firefox-checklist.md`: rewrite the setup checks (currently 1 to 6) to follow the steps.

  Run the updated `curl` example against a dev build.

## 4. Integration

- [x] 4.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint, and the full Playwright suite (the user runs `/tmp/claude-1000/e2e-extension.sh`). The user runs the rewritten setup checklist in Firefox from a fresh profile, and once in Chromium.

## Workflow follow-up

- Archive the change, syncing the `extension-setup` and `bookmark-sync` specs.
- Update `openspec/config.yaml` if the sync model's "first sync of a device" wording needs the preview.
- Commit with a script the user runs (signed commits).
