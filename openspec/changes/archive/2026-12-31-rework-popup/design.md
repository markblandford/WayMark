# Design

## Context

- **`popup.ts`** (212 lines) has grown in three layers: sync status, then capture, then the note editor (`notes.ts`, with drafts, conflicts and tag suggestions). Twice, an edit put code in the wrong place, and only a Playwright check caught it.
- **`status.ts` `describe(state)`** gives the headline, detail, badge and which buttons apply. It's shared with the options page through `ui.ts` `renderStatus`.
- **The capture section** (`capture-actions.ts` `popupCapture`) decides between Save page, Update page, waiting and unavailable.
- **The capture thumbnail** is served at `/pages/{id}/capture.webp`, a **web** route behind Cloudflare Access, which the popup can't use: it authenticates with a device key, not an Access session.
- **`GET /api/ext/pages?url=`** returns id, url, title, notes, tags, edits and bookmarked.
- **The page view** (`page.html`) has the note textarea `#notes`, and the tags input inside a closed `<details>` unless there are tags.

## Goals / Non-Goals

**Goals:**
- **A thin `popup.ts`:** all decisions in browser-free functions (`popup-view.ts`), so layout logic is tested with `node:test`, and `popup.ts` only renders and wires events.
- **The popup's size** follows its content, with no hidden reserved space.

**Non-Goals:**
- Changing the options page (next change).
- Visual styling beyond layout (the styling change).

## Decisions

### 1. Rewrite `popup.ts` around a view model

`popup-view.ts` (browser-free) exports:
- **`syncLine(state, formatTime)`:** returns `{ line, expanded }`.
  - `line` is `describe(state).headline`, plus a short time when there's one ("Up to date · 10:42").
  - `expanded` is true when `canChoose` or status `key-rejected`: the user must act.
- **`notePreview(note, maxLines = 4, maxChars = 280)`:** returns `{ text, truncated }`. It cuts at line boundaries first, then at a word boundary under `maxChars`.
- **`editLinks(origin, pageId, hasNote)`:** returns `{ note: { label: 'Edit note' | 'Add note', href: '…/pages/ID?edit=note' }, tags: { label: 'Edit tags', href: '…?edit=tags' } }`.

`popup.ts` is rewritten from scratch, around three render functions and their events:
- **`renderPage`:** capture plus thumbnail;
- **`renderNotes`:**
  - read-only;
  - **Show all** toggles a class that removes the preview cut, using the full text kept in memory;
- **`renderSync`:** a `<details>` element, open when `syncLine().expanded`, holding `renderStatus` (shared with options) and the sync and choice buttons.

Writing it fresh, rather than editing the layered file, removes the risk of code landing in the wrong place that bit twice before. A Playwright check covers that the popup renders on open.

**`notes.ts`** shrinks to `loadNotes` (bookmarked check, sync-and-retry with progress) plus `pageFields`. Removed:
- `saveNotes`;
- the drafts functions;
- `suggestTags` and `applySuggestion`;
- their tests.

### 2. Layout and sizing

- **Structure:** `<body>` has a fixed width (`width: 360px`). Height is the content's natural height. Browsers size popups to the document (up to 800 × 600) and resize them when content changes, including expanding `<details>`.
- **No reserved space:** the earlier fix kept invisible fields to avoid a growing popup. With the fields gone, sections are just present or absent in their final state when the popup first renders.
- **Gradual loading:** the page section and the sync line render immediately from local data (tab, bookmark check, stored sync state). The note area shows "Loading…" (one line) until WayMark answers, then grows by a few lines at most, which browsers handle.
- **Header:** "WayMark" and a cog button (`aria-label="Options"`) that calls `openOptions()`.

### 3. The thumbnail through the device-key API

- **`GET /api/ext/pages?url=`** gains `"capture": {"kind": "click" | "auto", "at": "…"}` (or `null`). The change is additive: older clients ignore it.
- **New `GET /api/ext/pages/{id}/thumb`:** the device-key twin of the web thumbnail route. It's owner-scoped, returns 404 otherwise, and sends `nosniff` and the stored type.
- **The popup** fetches it with the key, makes an object URL, and revokes it when the popup closes.

### 4. Edit links in the page view

- **`?edit=note`** adds `autofocus` to `#notes` and puts the cursor at the end.
- **`?edit=tags`** renders the tags `<details>` open, and adds `autofocus` to the tags input.
- Handled in `pageView`: a field `Focus string` set only to `note` or `tags`. Nothing else in the query matters.
- No script is needed: `autofocus` works under the CSP, and the cursor lands at the start, which is fine for an empty note. The "cursor at the end" part is dropped as unnecessary.

### 5. Removing drafts

On extension startup, and once when the popup opens, `storage.local.remove('drafts')` runs. It's idempotent, so no migration flag is needed. The release note in `docs/extension.md` says that drafts from the previous version are removed.

### 6. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| The page comes first; a browser page | `popup-view.test.ts` (which sections show, by state) and Playwright "the popup fills in its capture section as soon as it opens" (updated) | Unit for the logic; Playwright for the real render order |
| Sync status is one line until needed (up to date, a choice waiting) | `popup-view.test.ts`: `syncLine` for each state | Unit |
| Sized to its content (expanding a long note) | Playwright: Show all grows the popup's document height | Browser: only a real layout has a height |
| Note and tags shown; edit links; long note; not bookmarked; markup stays text | `popup-view.test.ts` (`notePreview`, `editLinks`), plus Playwright "popup shows the note and opens WayMark to edit it" (note set on the web, shown in the popup, **Edit note** opens `?edit=note` with `#notes` focused) | Unit and browser |
| Edit tags opens the tags section | `TestPageView_EditFocus` (web: `?edit=tags` renders `<details open>` and an autofocus input; `?edit=note` autofocuses the textarea; other values are ignored) | Web (`httptest`) |
| Bookmarks not synced yet | `notes.test.ts` "syncs once when the page is unknown, saying so" (kept) | Unit |
| The thumbnail through the API | `TestAPIPageThumb` (owner, 404 for another user or no capture, type, `nosniff`); `TestAPIPageGet` (the `capture` field) | Web |
| Drafts removed | `popup-view.test.ts` or the background test: `drafts` key removed at start | Unit with fake storage |
| Both browsers by hand | Firefox checklist steps 30 to 34 replaced: layout, Show all, Edit note and Edit tags, the sync line expanding, the choice opening it by itself | Manual |

## Risks / Trade-offs

- **[Risk] Removing drafts loses someone's unsaved text.** → Drafts were days old at most. The update note says so. Only this extension's own storage is affected.
- **[Trade-off] Editing needs a WayMark tab:** a deliberate choice. The popup is for glancing and capturing, and editing happens where the page has room.
- **[Risk] Popup height limits:** a very long note expanded past 600 px gets a scroll bar inside the note, not the popup (`max-height` on the expanded note).

## Migration Plan

Extension: update and reload. Drafts are cleared on start.

Server: the new thumbnail route and the extra `capture` field. There's no migration.
