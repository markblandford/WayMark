# Design

## Context

- **Pages:**
  - `pages.hasContent` (in `sync.go`) is the one place that says what keeps a page; it was notes or tags;
  - `pageCols` and `scanPage` read a page with its fetched details;
  - `DisplayTitle` prefers the bookmark title, unless that's empty or the address, in which case it falls back to the fetched title.
- **Search:**
  - `page_search` is an FTS5 table with the columns title, tags, labels, site, description, notes and url;
  - `indexPages` writes the rows, and `ReconcileSearch` refills the table at startup;
  - `bm25` uses the weights 10, 10, 5, 5, 3, 1, 1.
- **The ignore list:** `IgnoreSite` clears fetched details and icons in one transaction.
- **The extension:**
  - `browser.ts` is the only place that calls browser APIs, and is faked in tests;
  - `api.ts` returns tagged results;
  - the background is a service worker in Chromium and an event page in Firefox;
  - the build is `tsc` plus file copies, with no bundler.
- **The manifest:**
  - permissions are `bookmarks`, `storage` and `alarms`;
  - `optional_host_permissions` are `https://*/*`, `http://localhost/*` and `http://127.0.0.1/*`;
  - the server's origin is requested at runtime.
- **The CSP:** `default-src 'self'`, so images served by WayMark itself are allowed.

## Goals / Non-Goals

**Goals:**
- The full screenshot never leaves the browser.
- The server checks everything it stores (sizes, image bytes) and never trusts the extension's word about types.
- Capture logic in the extension is browser-free and tested with fakes, like sync and the omnibox.

**Non-Goals:**
- Full-page screenshots.
- Keeping a capture history.
- Capturing PDFs.
- Editing notes and tags in the popup.

## Decisions

### 1. Storage: one capture row per page

```sql
CREATE TABLE page_captures (
    page_id     INTEGER PRIMARY KEY REFERENCES pages (id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('click', 'auto')),
    captured_at TEXT NOT NULL,
    title       TEXT NOT NULL DEFAULT '',
    excerpt     TEXT NOT NULL DEFAULT '',
    text        TEXT NOT NULL DEFAULT '',
    image_type  TEXT NOT NULL,          -- image/webp or image/jpeg, detected
    image       BLOB NOT NULL,          -- 500 px wide
    thumb       BLOB NOT NULL           -- 160 px wide
);
```

- **`hasContent`** becomes just `notes <> ''`. Only a note keeps a page without bookmarks; tags and captures, click or automatic, go with the page through the cascades. This was decided while checking the change: the user wants a removed bookmark's page gone unless it has a note. Migration `0011` removes the pages that were kept only for their tags (`DELETE FROM pages WHERE bookmarked = 0 AND notes = ''`), so the rule holds from the upgrade on.
- **Why images aren't in a separate table:** a page has at most one capture and both images are always written together. List queries select only the columns they need, so BLOBs are never read for lists. The images are served by their own routes.

### 2. Search: a `content` column

- **Migration `0011`** drops and recreates `page_search` with an eighth column, `content`, and recreates the delete trigger. `ReconcileSearch` refills the table at the next start, which is the path the search design set aside for column changes.
- **`indexPages`:**
  - `title` adds the captured title;
  - `description` adds the excerpt;
  - `content` is the captured text.
- **Weights:** `bm25(…, 10, 10, 5, 5, 3, 1, 1, 1)`, so page text weighs the same as notes and the URL.
- **Snippets:** the snippet field order becomes tags, labels, notes, page text (`content`), then URL, with "Page text" as its label.
- **The size cost:** 5,000 captured articles averaging 20 KB of text add about 100 MB of text, and roughly the same again for the index. This is documented in `operations.md`.

### 3. Display: the capture before the fetched details

- `pageCols` joins `page_captures` (without the BLOBs) and sets:
  - `Page.FetchedTitle` to `COALESCE(NULLIF(c.title, ''), f.title)`;
  - `Page.Description` to `COALESCE(NULLIF(c.excerpt, ''), f.description)`;
  - `Page.Capture` to `kind` and `captured_at` (nil without a capture).
- `DisplayTitle` stays the same, and so does every template that shows those fields.
- The page view's **From the page** section shows the captured details with "Saved by you" or "Captured automatically", and the fetched ones when there's no capture.

### 4. Server API (device keys)

**`POST /api/ext/captures`** takes `multipart/form-data`, limited to 1 MiB with `MaxBytesReader`:
- the fields `url`, `kind` (`click` or `auto`), `title` (at most 1,000 characters), `excerpt` (at most 2,000) and `text` (at most 200 KB, valid UTF-8);
- the files `image` (at most 200 KB) and `thumb` (at most 50 KB).

Rules:
- **Image types** are detected from the bytes: WebP is `RIFF????WEBP`, JPEG is `FF D8 FF`. Anything else gets a 400.
- **The address** is normalised with `pages.Key`. If the owner has no such page: 404.
- **`auto`** is refused with 409, changing nothing, if a capture already exists or the site is ignored. That check and the insert happen in one transaction, so an automatic capture can never replace a click capture.
- **`click`** always replaces.
- **Search** is re-indexed for the page in the same transaction.
- **Success:** `201 {"pageId": N, "kind": "click"}`.

**Multipart rather than JSON with base64:** it avoids 33% of extra bytes and a decoding step, and Go's `mime/multipart` limits each part.

**`GET /api/ext/captures/needed?url=`** returns `{"needed": true}`, or `{"needed": false, "reason": "no-page" | "captured" | "ignored"}`. It changes nothing, and it's the only time an address is sent for automatic capture.

**Bookmarks that haven't synced yet.** The extension sends bookmark changes about 30 seconds after the last edit, so for half a minute a new bookmark exists only in the browser. Two consequences, found while checking the change, are handled:
- **Update page** gets a 404 for such a page. The extension then syncs straight away (sending the change), and retries the capture once.
- **Automatic capture** gets `reason: "no-page"`. The extension doesn't remember that answer, so the next visit asks again.

**Web routes:** `GET /pages/{id}/capture.webp?size=image|thumb`. It's scoped to the signed-in user (404 otherwise), sends the stored `image_type`, `X-Content-Type-Options: nosniff` and `Cache-Control: private, max-age=86400`, and uses `captured_at` as a cache-busting `v=` query parameter in templates.

### 5. Extension: capture pipeline (`src/capture.ts`, browser-free)

`capturePage(deps, tab, kind)`:
1. `deps.screenshot(windowId)` calls `tabs.captureVisibleTab(windowId, {format: 'png'})` and returns a data URL.
2. **Images:** `deps.resize(dataUrl, 500)` and `deps.resize(dataUrl, 160)`. Each uses `createImageBitmap`, then an `OffscreenCanvas` scaled to that width, then `convertToBlob({type: 'image/webp', quality: 0.8})`. If the browser returns a different type, it tries `image/jpeg` at quality 0.8. Images over the size limit are re-encoded once at quality 0.6.
3. **Text:** `deps.extract(tabId)` injects the vendored Readability, then runs a small extractor function in the page with `scripting.executeScript`. The extractor:
   - clones the document;
   - runs `new Readability(clone).parse()`;
   - returns `{title: document.title, excerpt, text}`, where `text` is `article.textContent` with whitespace collapsed, cut to 200 KB of UTF-8 at a character boundary.

   If Readability finds no article, the text is empty.
4. `deps.upload(...)`: `api.ts`'s `capture()` sends the multipart request.

Every step returns a tagged result. Failures are reported to the popup ("Couldn't capture: …"). Automatic capture failures are only logged, and the page will be tried on the next visit.

**Readability:**
- `@mozilla/readability`, pinned to an exact version, licensed Apache-2.0, with no dependencies.
- Its `Readability.js` is copied by `build.mjs` into `dist/*/vendor/` and injected as a file, so no bundler is needed.
- **Why this dependency is justified:** finding an article's main content reliably is the whole value of the feature, and this is the code Firefox's Reader View uses. Writing our own heuristics would be worse and need far more tests.

### 6. The popup flow

1. When it opens, the popup asks the background for the current tab via `tabs.query({active: true, currentWindow: true})`. Opening the popup grants `activeTab`, so the URL is visible.
2. Not `http(s)`: no capture section.
3. Otherwise it checks the browser's bookmarks (`bookmarks.search({url})`):
   - **not bookmarked:** **Save page**. The background calls `inbox(url, title)`, then `capture(click)`, then a sync;
   - **bookmarked:** **Update page**. The background calls `capture(click)`.
4. Both show progress, then "Saved" with a link to `/pages/{pageId}`.

Popup messages: `{type: 'capture', tabId, windowId, save: boolean}`, handled in the background so the work continues after the popup closes.

**"Nothing half-saved":**
- If the Inbox save fails, nothing is captured.
- If the Inbox save succeeds but the capture upload fails, the popup says "Saved to the Inbox, but the capture failed: try Update page". A bookmark without a capture is a complete state.
- A capture is never stored without its page: the server refuses with 404.

### 7. Automatic capture (`src/autocapture.ts`, browser-free)

**Wiring:** `tabs.onUpdated` (status `complete`), only registered while the switch is on and the all-sites access is held. With host access, the event carries the tab's URL, so the `tabs` permission isn't needed.

**Checks, in order, stopping at the first that fails:**
1. The switch is on.
2. The URL is `http(s)`.
3. The tab isn't `incognito`.
4. The tab is active in a focused window (`windows.getLastFocused`).
5. The URL is bookmarked (`bookmarks.search({url})`).
6. It hasn't already been asked about in this session (an in-memory set, so a page that's reopened often isn't asked about each time).
7. The server says it's `needed`.

**Then:**
- wait 1.5 seconds, so the page can render;
- check again that the same tab is still active with the same URL;
- capture with `kind: 'auto'`.

One capture runs at a time; further triggers are dropped, not queued.

**The switch** (in the options page):
- **On:** `permissions.request({origins: ['https://*/*', 'http://*/*']})`, inside the click handler. The setting is stored only if access is granted.
- **Off:** `permissions.remove` for those two patterns, then `permissions.contains` for the server's origin. If the browser also removed the server's grant, the options page shows **Allow access to your server again**, which needs a click to request it.

**The manifest:**
- `permissions` gains `scripting` and `activeTab`;
- `optional_host_permissions` gains `http://*/*`;
- the manifest test is updated, and asserts there's still no `tabs` permission and no required host permission.

### 8. The ignore list

`IgnoreSite` also deletes `page_captures` rows with `kind = 'auto'` for the pages it covers, then re-indexes them, in its existing transaction.

### 9. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| What a capture holds; recapture replaces; no main content | `TestCapture_StoreReplace`, `TestAPICapture_Upload` (multipart with WebP fixtures) | Store and web: storage and the API contract |
| Upload rules (not an image, no page, auto races click, limits, ignored) | `TestAPICapture_RejectsNonImage`, `TestAPICapture_NoPage`, `TestAPICapture_AutoNeverReplaces`, `TestAPICapture_Limits`, `TestAPICapture_AutoIgnored` | Web (`httptest`) with device keys |
| Server decides which pages need a capture | `TestAPICaptureNeeded` | Web |
| Captured details come first | `TestDisplay_CaptureOverFetched` | Store: `pageCols` |
| Showing captures; another user's image | `TestPagesList_Thumbnail`, `TestPageView_Capture`, `TestCaptureImage_Scoped` | Web |
| Keeping pages | `TestSync_CapturesDoNotKeepPage`, `TestSync_PageWithContentKept` (tags don't keep), `TestMigrate_0011RemovesTagOnlyPages` | Store and migration |
| Search over captured text, ranking, snippet | `TestSearch_CapturedText`, `TestSearch_RankTitleOverPageText`, `TestSearch_PageTextSnippet` | Store |
| Ignore removes automatic captures | `TestIgnoreSite_RemovesAutoCaptures` | Store |
| Capture pipeline (resize sizes, JPEG fallback, re-encode, text cut, failures) | `capture.test.ts` | `node:test` with fakes: deterministic. A tiny real PNG is decoded in Node with fakes for the canvas |
| Popup: save, update, not a web page, server unreachable, half-saved | `popup-capture.test.ts` (the background message handler with a fake browser and API) | `node:test` |
| Automatic capture: the 7 checks, settle and re-check, single flight, no request for unbookmarked or private | `autocapture.test.ts` | `node:test` with fake timers |
| Switch on, declined, off (server access kept) | `options-capture.test.ts`, plus Firefox checklist steps | Unit for the logic; manual for the real prompts |
| Real screenshot, Readability on a real page, upload, list thumbnail | Playwright `extension.spec.ts`: "save page captures it" | Chromium only, against a local test page served by the e2e server's static fixture (no internet) |
| Both browsers, by hand | Firefox checklist: Save, Update, the automatic switch on/off with its prompt, private window, ignored site, the server-access check | Manual |

**The Playwright fixture:** a small article page served by Playwright's `page.route` interception of `https://capture.example/article`, so no network or new server is needed. The extension's `chromium-e2e` build pre-grants `http://127.0.0.1/*`. For **Save page**, `activeTab` is simulated by the test calling the background's capture handler with the tab's ids through the service worker. A real toolbar click can't be automated.

## Risks / Trade-offs

- **[Risk] `permissions.remove` also drops the server's origin** in some browser versions, since `https://*/*` contains it. → Check afterwards and offer re-granting (Decision 7). There's a checklist step in both browsers.
- **[Risk] `captureVisibleTab` captures whatever is visible,** so if the user switches tab during the 1.5 s wait, the wrong page would be captured. → Re-check the active tab and URL right before capturing. A capture that starts on the wrong tab is aborted.
- **[Risk] Database growth:** about 30 to 40 KB of images, plus text, per captured page. → Documented in `operations.md`, with a query to see capture sizes. Capture is opt-in beyond clicks.
- **[Risk] Readability runs inside pages:** it runs in the extension's isolated world on a cloned document, never the page's own JavaScript. Its output is used only as plain text, which the server stores and escapes when shown.
- **[Trade-off] The vendored file is updated by hand:** the build copies it from `node_modules`, so `npm update` and a rebuild update it. The version is pinned in `package.json`.
- **[Risk] Sensitive content in a click capture:** it's the user's deliberate action, it goes only to their own server, and it's deleted with the page or replaced.

## Migration Plan

1. Migration `0011` creates `page_captures` and recreates `page_search` with the new column.
2. The next startup's `ReconcileSearch` refills the index (about a second for thousands of pages).
3. Extension: users reload or update the extension. There's no new install-time warning, and automatic capture stays off until it's turned on.

**Rollback:** an older server binary ignores `page_captures`. Its `indexPages` names its seven columns when inserting, so `content` is left empty. Search keeps working without page text, and captures are neither shown nor removed. Starting this version again reconciles the index. Restoring the pre-upgrade backup also works, as for earlier migrations.
