# Proposal

## Why

WayMark now holds more about each page than a browser does: bookmark and fetched titles, descriptions, notes, tags and folder labels. But the only way to find a page is to browse or filter. Search over all of it is the main reason to keep notes and fetched details at all, and the last piece of "pages, labels, search" before capture.

## What Changes

- **A search box in the nav on every web page.** Submitting it opens the Pages list with the query applied. `/` focuses the box.
- **The query is one more Pages-list filter.** It combines with label, tag, domain and "not bookmarked", shows as a removable chip, and orders results by relevance while it's active.
- **What is searched:** bookmark title, fetched title, URL, domain, notes, tags, labels and fetched description, for pages with or without bookmarks.
- **Query syntax:**
  - every plain word must match, and a word also matches the start of longer words;
  - `"quoted phrases"`, `-word` to exclude, and `OR` between words;
  - case and accents are ignored; there's no word-stem matching;
  - no input ever causes an error.
- **Ranking:** title and tags first, then labels and domain, then description, then notes and URL.
- **Results show why they matched:**
  - matching words are highlighted in the title and description;
  - a short snippet shows any other place that matched (a note extract, a tag, a label, the URL).
- **`GET /api/ext/search?q=`** for device keys returns matching pages as JSON. It's for the later address-bar keyword in the extension.
- **The search index always reflects the current data.** It's updated in the same transactions as the writes it reflects, and built for existing pages on upgrade.

Out of scope:
- the extension's address-bar keyword and popup search (follow-ups);
- LLM or semantic search (a later step; the design keeps search behind one function so a second source can be added);
- searching page text, which isn't fetched yet (capture step).

## Capabilities

### New Capabilities

- `page-search`: searching the user's pages:
  - what is searched;
  - the query syntax;
  - ranking;
  - highlighting and snippets;
  - the nav search box;
  - the search API for device keys;
  - keeping results current.

### Modified Capabilities

- `pages`: "Pages list and filters". The list gains a search filter that combines with the others, shows as a chip, and switches the order to relevance while active.

## Impact

- **Database:** migration `0009` adds an FTS5 index of pages. FTS5 is already in the bundled SQLite (`modernc.org/sqlite`), so there's no new dependency.
- **Writes that change searchable text** also update the index:
  - `internal/pages`: `SyncTx`, `Save`, `RecordFetch`;
  - a startup step reconciles the index with the data, which also fills it on upgrade.
- **Web:**
  - the nav in `layout.html`;
  - the Pages list (`pages.go`, `pages.html`);
  - a small embedded script for the `/` shortcut, because the CSP allows no inline scripts;
  - the new `GET /api/ext/search`.
- **Docs:**
  - new `docs/search.md`;
  - `docs/pages.md`;
  - `docs/sync-api.md`;
  - a `README.md` link.
- **The extension doesn't change.**
