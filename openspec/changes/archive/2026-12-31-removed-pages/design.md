# Design

## Context

- **`pages.bookmarked`** is 0 for pages kept for their note after their last bookmark went. `SyncTx` sets it to 0 (and `updated_at`) when a URL leaves the tree, and back to 1 when it returns.
- **`Filter.NotBookmarked`** (`?bookmarked=no`) is the only way to see those pages today. `List` and `Search` otherwise include both kinds.
- **Other queries:**
  - `Domains` counts all of the user's pages;
  - `Tags` lists all of the user's tags;
  - `LabelTree` comes from `page_locations`, so removed pages already have no labels.
- **Search code:** `Search` is the single seam for search. The web results page, the address-bar keyword (through `/api/ext/search`) and the API all use it.
- **Bookmarking from the web view:** `saveToInbox(r, via "web", 0, url, title)` saves an address to the Inbox (used by `/add`).

## Goals / Non-Goals

**Goals:**
- **One rule, "bookmarked pages unless asked for removed ones",** applied in one place (`filterSQL`), so every list and search agrees.
- **Bookmarking again reuses the Inbox path,** and nothing new touches the tree.

**Non-Goals:**
- Bulk actions.
- Emptying automatically.
- Showing removed pages in the extension.

## Decisions

### 1. `removed_at`

- **Migration `0013`:** `ALTER TABLE pages ADD COLUMN removed_at TEXT`, then `UPDATE pages SET removed_at = updated_at WHERE bookmarked = 0`. The backfill is the best date available for existing pages.
- **`SyncTx`:**
  - the unbookmark statement also sets `removed_at = stamp`;
  - the upsert sets `removed_at = NULL` when the page is bookmarked again.
- **`Page.RemovedAt`** is read in `pageCols`.

### 2. One scope rule

- **`Filter.NotBookmarked` becomes `Filter.Removed bool`.** `filterSQL` always adds `AND p.bookmarked = 0` when `Removed` is set, and `AND p.bookmarked = 1` otherwise.
  - `List` and `Search` both use `filterSQL`, so the Pages list, search, the API and the address bar exclude removed pages, and `/removed` includes only them.
  - The only-exclusions search path already uses `filterSQL`.
- **Order:** for `Removed` with no query, `List` orders by `removed_at DESC`, otherwise by title. `Search` keeps relevance order.
- **`Domains`** adds `AND bookmarked = 1`.
- **`Tags`** (the sidebar) lists tags used by bookmarked pages only, so the tag list never leads to an empty filter. Typing a tag that exists only on removed pages simply matches nothing in Pages.
- **New store methods:**
  - `CountRemoved(userID)` for the sidebar count;
  - `CountSearch(userID, Filter)` for "Also N in Removed": the same `MATCH`, but `COUNT(*)`.
- **`?bookmarked=no`** is ignored now; old links show the Pages list. `/removed` replaces it.

### 3. Routes and pages

| Route | Does |
|---|---|
| `GET /removed[?q=]` | The list, or search results within Removed, with the same highlighting and snippets as Pages. Each row has **Bookmark again** (a form button) and **Delete** (a link to the confirmation). "Nothing has been removed." when empty |
| `POST /pages/{id}/rebookmark` | For a removed page of the user: `saveToInbox(r, "web", 0, page.Key, page.Title)`, then a redirect to `/pages/{id}?rebookmarked=1`. The Inbox save writes a version, whose `SyncTx` marks the page bookmarked, all in the same transaction, so on redirect the page is already out of Removed. A page that's already bookmarked gets a redirect with no change |
| `GET /pages/{id}/delete` | Confirmation: "Delete ⟨title⟩ and its note? This can't be undone." with **Delete** (POST) and **Cancel** (back to `/removed`, or to the page) |
| `POST /pages/{id}/delete` | `Store.DeleteRemoved(userID, id)` runs `DELETE FROM pages WHERE user_id = ? AND id = ? AND bookmarked = 0`. Tags, captures, fetch rows and the search row go through the cascades and the trigger. A bookmarked page gets a 409 page, "Only removed pages can be deleted here.", and no change. Then a redirect to `/removed?deleted=1` |

**Templates:**
- **`pages.html`:** the sidebar's "Not bookmarked" link becomes "Removed (N)". The table's "not bookmarked" column goes. When searching and `CountSearch(Removed)` is more than 0, the list ends with "Also N matches in Removed", linking to `/removed?q=…`.
- **`page.html`:** if not bookmarked, a notice at the top says "This page's bookmark was removed on ⟨date⟩.", with the two actions. The old "Not bookmarked. Kept because it has a note." line is replaced.
- **`removed.html`:** new, reusing the result-row markup from `pages.html` through a shared template block (`{{define "pagerow"}}`), so highlights and snippets look the same.

**The deleted notice:** the existing "That page has no note left…" notice, shown after clearing the note of an unbookmarked page, now redirects to `/removed?deleted=1` and is shown there.

### 4. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| A bookmark with a note is removed (order, `removed_at`, count); nothing removed | `TestSync_RemovedAt` (set, cleared on return), `TestList_RemovedOrder`, `TestRemovedPage_ListAndCount` (web) | Store for the data; web for the page |
| Searching removed pages | `TestSearch_RemovedScope` (store: the Removed filter only finds removed pages; the default only finds bookmarked ones), `TestRemovedPage_Search` (web) | Store and web |
| Bookmark again | `TestRebookmark` (web: Inbox has the URL, page bookmarked, note kept, not in Removed; other user 404; already bookmarked does nothing) | Web: crosses tree and pages |
| Delete after confirming; cancelled; a bookmarked page | `TestDeleteRemoved` (store: cascade, refuses bookmarked), `TestDeleteConfirm` (web: the GET changes nothing; POST deletes; 409 for bookmarked; another user 404) | Store and web |
| A removed page's view | `TestPageView_Removed` | Web |
| Pages list and filters (filter not bookmarked → Removed) | `TestPagesList_ExcludesRemoved` (list, tag sidebar, old `?bookmarked=no` ignored) | Web |
| Domains list counts bookmarked only | `TestDomains_ExcludeRemoved` | Store |
| What search covers (kept page: hint) | `TestPagesList_SearchRemovedHint`, `TestAPISearch_ExcludesRemoved` | Web |
| Journey: remove a bookmark with a note, find it in Removed, bookmark it again; delete another | Playwright `removed.spec.ts` | One key journey, web only |

## Risks / Trade-offs

- **[Risk] Existing removed pages get an approximate `removed_at`:** `updated_at` may be a later note edit. → Shown as a date only. That's acceptable for a one-time backfill.
- **[Trade-off] A note on a removed page is hidden from the main search:** intended. The hint line means it's never silently lost.
- **[Risk] Bookmarking again while a browser is offline:** it's an Inbox save, so a version is written and the page leaves Removed straight away. The bookmark reaches browsers at their next sync, like any Inbox save.

## Migration Plan

Migration `0013` adds the column and backfills it. There are no data changes otherwise. **Rollback:** an older binary ignores the column; pages it unbookmarks have no `removed_at` until this version runs again, and they sort last in Removed.
