# Proposal

## Why

Notes and tags are the main reason to have pages in WayMark, but today they can only be edited on a page's view in the web app. You're usually on the page itself when you want to note something about it. The popup already knows the page and offers Save and Update page, so editing the note and tags there is the natural next step. That `config.yaml` has long listed it as part of the popup.

A second place to edit also brings a risk the web view already has, two WayMark tabs on the same page: one save silently replacing another. This change prevents that in both places.

## What Changes

- **Notes and tags in the popup.** On a bookmarked page, the popup shows the page's note and tags, with **Save**. The rules are the same as the web view: a plain-text note of up to 100,000 characters, comma-separated tags, and your existing tags suggested as you type.
  - On an unbookmarked page, **Save page** comes first, then the fields appear.
  - Saving the note doesn't capture the page, and capturing doesn't change the note.
- **No silent overwrites, in the popup and the web view.**
  - Every page gets an edit count, which goes up whenever its note or tags are saved.
  - A save carries the count it started from. If the page changed elsewhere since, the save is refused: the current note and tags are shown, and your text is kept so you can merge by hand, then save again.
- **Drafts in the popup.** Unsaved text is kept per page in this browser only. Reopening the popup on that page restores it as an "Unsaved draft", with **Save** and **Discard**.
  - A draft is cleared when it's saved or discarded, and dropped after 30 days.
  - A draft remembers the count it started from, so saving an old draft is checked too.
- **New bookmarks reach WayMark sooner.** Bookmark changes are sent about 3 seconds after the last change instead of about 30, using a plain timer with the 30-second alarm as a backup. For a page bookmarked moments ago that still hasn't reached WayMark, the popup sends it itself, saying so ("Sending this bookmark to WayMark…"), then loads it. This came out of the Firefox check, where waiting 30 seconds or using Sync now felt clumsy.
- **Without a note to edit,** the popup's fields are invisible (keeping their space), and only a message shows.
- **API for device keys:**
  - `GET /api/ext/pages?url=` returns the page's id, note, tags and edit count;
  - `PUT /api/ext/pages/{id}` saves the note and tags, answering 409 with the current values on a conflict;
  - `GET /api/ext/tags` returns the user's tags.

Out of scope:
- editing labels (they're the bookmark folders);
- rich text or Markdown rendering;
- merging edits automatically;
- notes for pages that aren't bookmarked anywhere.

## Capabilities

### New Capabilities

- `popup-notes`: editing a page's note and tags from the extension popup, with drafts, and the API it uses.

### Modified Capabilities

- `pages`: adds "Edits never silently overwrite each other": the edit count and conflict refusal, which apply to the web view as well.
- `bookmark-backup`: "When backups run". Changes are sent about 3 seconds after the last one, not about 30.

## Impact

- **Database:** migration `0012` adds `pages.edits` (a counter starting at 0).
- **`internal/pages`:** `Save` takes the expected count, bumps it in the same statement, and returns `ErrChanged` with the current values.
- **`internal/web`:**
  - the page view's form carries the count, and re-renders a conflict with the current note and the user's text;
  - three API handlers.
- **Extension:**
  - the popup's note and tags section;
  - drafts in `storage.local`;
  - `api.ts` calls and their fakes;
  - no new permissions.
- **Tests:** Go and `node:test`, one Playwright journey (popup edit, then a conflict with a web edit), and Firefox checklist steps.
- **Docs:** `docs/pages.md`, `docs/extension.md`, `docs/sync-api.md`, the Firefox checklist.
