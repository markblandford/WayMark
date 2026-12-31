# Proposal

## Why

The popup grew section by section (sync status, capture, then a full note editor) and now feels cramped and unclear. Sync status takes the top, though it rarely needs attention. Editing long notes in a small popup that closes on any outside click needed drafts to be usable at all, and editing works better on the page in WayMark. This is the first of four user-experience changes (popup, setup, kept pages, styling), agreed in that order.

## What Changes

- **A new popup layout:**
  1. **This page** first: the capture thumbnail (if any), the page's title and address, **Save page** or **Update page**, and **Open in WayMark**.
  2. Then the page's **note** and **tags**, read-only.
  3. Then a one-line **Sync** status.
  4. **Options** becomes a cog in the corner.
- **Note and tags are shown, not edited.**
  - A long note shows its first few lines, with **Show all** to expand it in place.
  - **Edit note** (or **Add note**) and **Edit tags** open the page in WayMark in a new tab, ready to type in. **Edit tags** also opens the folded **Tags (optional)** section.
  - On a page that isn't bookmarked, only **Save page** is offered.
  - **BREAKING (extension UI):** the popup's note editor, its drafts and its conflict display are removed. Drafts left in browser storage are deleted on update.
- **The Sync section is one line:** the status and when it last synced. It expands to show **Sync now** and the details (version, counts, messages). It opens by itself when you need to act: a choice to make, or a key that isn't accepted.
- **Sizing:** the popup has a fixed width of about 360 px, and its height follows its content as sections expand and collapse.
- **Unchanged:**
  - the API (`GET`/`PUT /api/ext/pages`, `GET /api/ext/tags`);
  - the edit-count protection in the web view;
  - the 3-second sending of bookmark changes. While a just-made bookmark is being sent, the note area says "Sending this bookmark to WayMark…".

Out of scope:
- the options page and first-run setup (the next change);
- kept pages in the web view;
- the visual style (Open Props, the last of the four changes).

## Capabilities

### New Capabilities

- `extension-popup`: the popup's layout and behaviour:
  - section order;
  - the collapsible Sync line, and when it opens by itself;
  - the Options cog;
  - sizing.

### Modified Capabilities

- `popup-notes`:
  - "Note and tags in the popup" becomes read-only, with edit links;
  - "Bookmarks not synced yet" shows progress, then the read-only values;
  - "Saving does not capture" and "Unsaved text is kept as a draft" are **removed**;
  - the API requirement is unchanged.

## Impact

- **Extension:**
  - `popup.html`, `popup.ts` and `ui.css` are reworked;
  - `notes.ts` is reduced to loading and the note preview;
  - drafts code and tests are removed, with a one-off clean-up of the `drafts` storage key;
  - `api.ts` keeps `page`, and `savePage` and `tags` stay for other clients;
  - no new permissions.
- **Web:** the page view accepts `?edit=note` and `?edit=tags` to focus the field (and open the tags section). Templates only.
- **Tests:**
  - `node:test` for the popup view model (what's shown, the preview, which sections open by themselves);
  - Playwright: the popup shows a note set on the web, and **Edit note** opens the page with the note focused. The old popup-editing journey is replaced.
- **Docs:**
  - `docs/extension.md`, the "Note and tags in the popup" section rewritten;
  - `docs/pages.md`, "Editing in two places" adjusted;
  - the Firefox checklist, steps 30 to 34 replaced.
