# Design

## Context

- **Messaging:** the background's handler (`triggers.ts`) receives `Message`s through `browser.ts`'s `onMessage`, which ignores the sender. The popup and options send `sync-now`, `choose-*`, `save-settings`, `test-connection`, `capture` and others. `sync-now` returns the new `State` (`status` `ok`, `choice`, `key-rejected`, `error`, with `reason` and `message`).
- **Permissions:** the extension has `scripting` (used by capture) and asks for the WayMark server's origin when the settings are saved, as an optional host permission.
- **The web app** serves scripts from `/static/` (`search.js`), with `default-src 'self'` and no inline scripts. History's restore redirects to `/history?restored=N&…` and shows a `role="status"` notice.
- **Build:** `build.mjs` compiles `src/*.ts` with `tsc` and copies files; the Chromium e2e build has `<all_urls>`.

## Goals / Non-Goals

**Goals:**
- One click after a restore syncs the browser you're using, with the outcome shown in place.
- No new permissions, and nothing but a sync reachable from a web page.

**Non-Goals:**
- Syncing other browsers, or syncing automatically.
- The choice itself (Use WayMark's or Keep this browser's) from the web page: it stays in the extension, where it is today.

## Decisions

### 1. A content script registered for the server only

`browser.ts` gains `registerPageScript(origin)` and `unregisterPageScript()`, wrapping `scripting.registerContentScripts` with id `waymark-page`, `matches: [origin + '/*']`, `js: ['page.js']`, `runAt: 'document_start'`, `persistAcrossSessions: true`.

- The background registers it after `save-settings` (unregister, then register the new origin) and at startup when settings exist, and unregisters it when the settings are cleared. Registration failing (for example, the host permission was withdrawn) is logged and otherwise ignored: History simply shows no button.
- **Why a registered script rather than a manifest entry:** the server's address is only known at run time, and the manifest can't list it; a registered script also never runs on any other site.
- **Why not `externally_connectable`:** Firefox doesn't support it for web pages.

### 2. The page and the content script

The content script (`src/page.ts`) is the only bridge:
- **Added during implementation:** match patterns ignore ports, so the script also runs on the server's host at other ports. It first sends `{ type: 'page-hello' }`; the background answers `{ ok: true }` only when the page's exact origin (with port) is the configured server. Only then does the script mark the page. The background applies the same origin check to `sync-now`.
- It then sets `document.documentElement.dataset.waymarkExtension = '1'` and dispatches a `waymark-extension` event on `document`.
- It listens for `window` `message` events where `event.source === window`, `event.origin === location.origin` and `event.data` is exactly `{ waymark: 'sync-request' }`. For each, it sends `{ type: 'sync-now' }` to the extension and posts back `{ waymark: 'sync-result', status, reason?, message? }` to the same window. Anything else is ignored.

The page script (`internal/web/static/history.js`, loaded with `defer` by `history.html`):
- If the page has a restore notice with a `#sync-browser` button, and the extension marker is present (or arrives in the `waymark-extension` event), it removes the button's `hidden` attribute.
- On click: disable the button, set `#sync-browser-result` to "Syncing this browser…", post `{ waymark: 'sync-request' }`, and on the `sync-result` message show:
  - `status: 'ok'`: "This browser now has the restored bookmarks.";
  - `status: 'choice'`: "This browser has changes of its own. Open the WayMark extension to choose which bookmarks to keep.";
  - `status: 'key-rejected'`: "The extension's device key wasn't accepted. Open its options to fix it.";
  - otherwise the extension's `message`, or "The sync didn't complete. Try Sync now in the extension.".

  After 30 seconds without an answer: "The extension didn't answer. Try Sync now in the extension." The result line is `role="status"`.

### 3. Only a sync from a web page

`browser.ts`'s `onMessage` passes `fromPage: boolean` to the handler: true when the sender has a `tab` and its `url` isn't the extension's own (`chrome.runtime.getURL('')`). In `triggers.ts`, a message with `fromPage` is answered only if its type is `sync-now`; anything else gets `{ error: 'not allowed' }` and does nothing.

- This is defence in depth: the content script only ever sends `sync-now`, but the background doesn't rely on that.
- **The page's answer** is the `State`'s `status`, `reason` and `message` only, never bookmarks, settings or the key.

### 4. History's markup

In the restore notice (`history.html`), when `Restored` is set:

```html
<button type="button" id="sync-browser" hidden>{{icon "refresh-cw"}} Sync this browser now</button>
<span id="sync-browser-result" role="status"></span>
```

The notice keeps its sentence about other browsers and their next check. `<script src="/static/history.js" defer></script>` is added to `history.html`; the server serves it like `search.js`.

### 5. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| A sync requested by History; anything but a sync | `triggers.test.ts`: a page `sync-now` runs the sync and answers with the status; a page `save-settings`, `choose-waymark` or `capture` is refused and changes nothing; the same from the extension's own pages still works | Unit, with the fake browser |
| The server address changes; another site | `triggers.test.ts`: saving settings registers the page script for that origin only, re-registers on a new origin, unregisters when cleared; the fake records the `matches` | Unit |
| The content script | `page.test.ts` with a fake window: sets the marker; forwards only an exact `{waymark:'sync-request'}` from the same window and origin; posts back the status fields only | Unit |
| History's markup | `TestHistory_SyncButton`: after a restore, the hidden button, the result line and the script tag; not on a plain History visit; `TestCSP_NoInlineStyles` still passes | Web |
| Sync after restoring; changes of its own | Playwright `extension.spec.ts`: restore a version in History in the extension's browser, see the button, select it, see the bookmarks become the restored ones and "now has the restored bookmarks"; then with a local change, see the "changes of its own" message and the bookmarks unchanged | Browser: the real content script, page script and extension |
| No extension | Playwright (chromium project, no extension): after a restore, no button | Browser |
| Firefox | Firefox checklist check: restore in History, select the button, see the outcome | Manual: Firefox can't be automated here |

## Risks / Trade-offs

- **[Risk] Firefox's registered content scripts.** `scripting.registerContentScripts` with `persistAcrossSessions` is supported in Firefox since version 128; the extension already requires 142. The checklist check covers it.
- **[Trade-off] The outcome only covers this browser.** Stated in the page.
- **[Risk] A page script impersonates a result.** Any script on WayMark's own pages could post a fake `sync-result`, but only to itself; WayMark's pages load only WayMark's scripts (the security policy forbids others).

## Migration Plan

No data changes. Deploy the server (the page script) and update the extensions; an older extension simply never shows the button.
