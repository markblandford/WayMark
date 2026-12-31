# Proposal

## Why

A page whose last bookmark is removed is kept if it has a note, but it stays in the Pages list alongside real bookmarks, counts towards domains, and turns up in every search. They're leftovers rather than bookmarks, and they make the main list less trustworthy. This is the third of four user-experience changes (popup, setup, removed pages, styling).

## What Changes

- **A separate Removed area** (`/removed`) for pages whose bookmarks are gone but which are kept for their note.
  - It's linked from the Pages sidebar as **Removed (N)**, replacing the "Not bookmarked" filter link.
  - It's ordered most recently removed first, and each entry shows the page's title, address, note (a preview) and when its bookmark was removed.
  - It has its own search box, which searches only removed pages.
  - Nothing in it is ever emptied automatically.
- **Two actions** on each removed page, in the list and on the page's own view:
  - **Bookmark again** saves the address to the WayMark Inbox, so it returns to your browsers and leaves Removed;
  - **Delete** removes the page and its note after a confirmation page.
- **A removed page's view** says "This page's bookmark was removed on …", with both actions. Its note can still be edited.
- **The main views show only bookmarked pages:**
  - the Pages list (the "Not bookmarked" filter goes);
  - Domains counts;
  - search results.

  When removed pages also match a search, a final line says **Also N matches in Removed** and links to those results.
- **The address-bar `wm` suggestions and `GET /api/ext/search`** leave removed pages out, since they're for going to sites.
- **`pages.removed_at`** records when a page lost its last bookmark, and is cleared when it's bookmarked again.

Out of scope:
- bulk actions ("Delete all", "Bookmark all");
- automatic emptying;
- extension changes;
- styling (the last change).

## Capabilities

### New Capabilities

- `removed-pages`: the Removed area, its actions, and the removed page's view.

### Modified Capabilities

- `pages`: "Pages list and filters" lists bookmarked pages only and drops the "not bookmarked" filter, which is replaced by Removed.
- `labels`: "Domains list" counts bookmarked pages only.
- `page-search`: "What search covers" covers bookmarked pages, with the "Also N matches in Removed" line.

## Impact

- **Database:** migration `0013` adds `pages.removed_at` (nullable), backfilled for pages already not bookmarked using their `updated_at`.
- **`internal/pages`:**
  - `SyncTx` sets and clears `removed_at`;
  - `Filter` gains `Removed bool`, which selects removed pages instead of bookmarked ones and replaces `NotBookmarked`;
  - `Search` and `Domains` scope to bookmarked pages unless asked for removed ones;
  - a `CountRemoved` helper and a `Delete` method.
- **`internal/web`:**
  - the `/removed` list and search;
  - `POST /pages/{id}/rebookmark` (via the Inbox) and `GET`/`POST /pages/{id}/delete` (confirm, then delete);
  - templates for the sidebar, page view and results hint.
- **Tests:** Go (store and web) and a Playwright journey.
- **Docs:** `docs/pages.md` ("When a bookmark is removed" becomes the Removed area), `docs/search.md`, `docs/labels.md` (Domains), and a new short section in `docs/pages.md` rather than a new doc.
- **No extension changes.** The extension's search already goes through `GET /api/ext/search`.
