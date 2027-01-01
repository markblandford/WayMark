# Proposal

## Why

After restoring a version, a snapshot or a file in History, the browser you're using only picks up the restore at its next check, so you have to open the extension and select Sync now to see it. WayMark's pages can't reach the extension today. A button on History that asks the extension to sync removes that step.

## What Changes

- **The extension makes itself known to WayMark's own pages.** It registers a small content script for the configured WayMark server only (re-registered when the server address changes, removed when it's cleared), in Chromium and Firefox. The script marks the page as having the extension, and passes one request from the page to the extension: sync now.
- **History offers "Sync this browser now" after a restore,** beside the "Restored…" message, only when the extension is present. Selecting it syncs this browser and shows the outcome in the page:
  - "This browser now has the restored bookmarks.";
  - "This browser has changes of its own. Open the WayMark extension to choose which bookmarks to keep.";
  - or the extension's own error (for example, the device key wasn't accepted).
- **Nothing else is exposed:** the content script forwards only a sync request, and the extension accepts nothing but a sync from a web page, so every existing safeguard applies. Without the extension (another browser, a phone), History is unchanged.
- **Only this browser:** the message still says other browsers pick up the restore at their next check.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `tree-history`: after a restore, History offers to sync the browser you're using, when it has the WayMark extension.
- `bookmark-sync`: the extension accepts a sync request from the configured WayMark server's pages, and nothing else from web pages.

## Impact

- **Extension:**
  - `src/page.ts` (new content script) and its build entry;
  - `browser.ts`: registering and unregistering the content script for an origin; `onMessage` tells the handler whether a message came from a web page;
  - `triggers.ts`: registering on save-settings and at startup; refusing every message type but `sync-now` from a web page;
  - no new permissions (`scripting` and the server's host permission already exist).
- **Server:** `internal/web/static/history.js` (the button's behaviour, served like `search.js`); `history.html` adds the button (hidden until the extension is detected) and an outcome line.
- **Tests:** extension `node:test` (registration follows the settings; page messages other than a sync are refused; the content script only forwards a sync and maps the outcome), Go (the markup after a restore, not otherwise; no inline script), Playwright in the extension project (restore in History, select the button, the bookmarks change, the outcome shows), and a Firefox checklist check.
- **Docs:** `docs/history.md` (the button), `docs/extension.md` (the extension and WayMark's pages), `docs/extension-firefox-checklist.md` (a new check).
