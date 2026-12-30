# Proposal

## Why

WayMark's purpose beyond syncing is what native bookmarks lack: notes, tags, screenshots, highlights and search. All of these belong to a **page**, which is a bookmarked web address, not to a position in the tree, so they survive moves, duplicates across folders, and restores. This change introduces pages, with notes and tags. Labels, search and capture build on them in the following changes.

## What Changes

- **Pages from bookmarks.** Every `http:`/`https:` bookmark in the user's current tree has a page, one per **normalised URL**. The normalisation is conservative:
  - lowercase the scheme and host;
  - drop default ports;
  - turn an empty path into `/`;
  - strip known tracking parameters.

  The rule version is stored with each page.
- **Domains:** each page records its exact host and its **registrable domain**, using the Public Suffix List. Listing by domain comes in the next change.
- **Kept in step with the tree.** Every new version (push, restore, snapshot restore, Inbox save) updates the user's pages in the same transaction. Existing users' pages are built once, at startup.
- **When a URL is no longer bookmarked,** its page is kept, marked *not bookmarked*, only if it has content (notes or tags now, later screenshots and more). Otherwise it's deleted. Bookmarking the URL again brings the kept page back.
- **Notes** are plain text: shown as typed, with Markdown syntax not rendered, and web addresses made clickable.
- **Tags** are flat free labels, matched ignoring case.
- **Web view:**
  - a **Pages** list, filterable by tag and by "not bookmarked";
  - a page view with the URL, its domains, the folders it's bookmarked in, and editable notes and tags.
- Out of scope:
  - folder-derived labels, the tree browser and listing by domain (step 2);
  - search (step 3);
  - capture, screenshots and the extension popup (step 4).

## Capabilities

### New Capabilities

- `pages`: page records derived from bookmarks (normalisation, domains, lifecycle), and their notes and tags in the web view.

### Modified Capabilities

None. Tree versions behave exactly as specified; pages are updated alongside them.

## Impact

- **Code:**
  - new `internal/pages` package (normalisation, domains, store, sync);
  - migration `0006_pages.sql`;
  - a hook in the tree store's version insert;
  - a startup backfill;
  - `/pages` and `/pages/{id}` web pages, and a **Pages** nav link.
- **New dependency:** `golang.org/x/net/publicsuffix` (already accepted in the config), for registrable domains.
- **Docs:**
  - new `docs/pages.md`;
  - `README.md` link;
  - `docs/operations.md`: pages in the storage note.
