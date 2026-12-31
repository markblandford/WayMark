# Tasks

## 1. Store

- [x] 1.1 Add migration `0013_removed_at.sql` (backfilled from `updated_at` for unbookmarked pages, user_version 13). `SyncTx` sets `removed_at` and clears it on return, and `Page.RemovedAt` is added. Verify with `TestMigrate` and `TestSync_RemovedAt`.
- [x] 1.2 Replace `Filter.NotBookmarked` with `Filter.Removed`. `filterSQL` always scopes (bookmarked, unless Removed). `List` orders Removed by `removed_at DESC`. Scope `Domains` and `Tags` to bookmarked pages, and add `CountRemoved`, `CountSearch` and `DeleteRemoved`. Verify with `TestList_RemovedOrder`, `TestSearch_RemovedScope`, `TestDomains_ExcludeRemoved`, `TestDeleteRemoved` and the existing store tests (update any that used `NotBookmarked`).

## 2. Web

- [x] 2.1 Add the `/removed` page (list, search, empty state, deleted notice) with a shared `pagerow` template. Add the sidebar's "Removed (N)", remove the "not bookmarked" column and link, and add the "Also N matches in Removed" line on searches. Redirect deleting a note to `/removed?deleted=1`. Verify with `TestRemovedPage_ListAndCount`, `TestRemovedPage_Search`, `TestPagesList_ExcludesRemoved`, `TestPagesList_SearchRemovedHint`, `TestAPISearch_ExcludesRemoved`, and update the existing web tests that relied on not-bookmarked pages in Pages.
- [x] 2.2 Add `POST /pages/{id}/rebookmark`, `GET`/`POST /pages/{id}/delete` (confirmation), and the removed page view's notice and actions. Verify with `TestRebookmark`, `TestDeleteConfirm` and `TestPageView_Removed`.
- [x] 2.3 Add Playwright `e2e/tests/removed.spec.ts`: push a tree, add a note to one page; push a tree without it; Pages doesn't list it; Removed (1) lists it with the note; a search on Pages shows the "Also 1 match in Removed" hint; **Bookmark again** puts it back in Pages and in the tree's Inbox; another removed page is deleted after confirming. Verify with `npx playwright test --project chromium tests/removed.spec.ts`.

## 3. Docs

- [x] 3.1 Update the docs:
  - `docs/pages.md`: "When a bookmark is removed" describes the Removed area, its actions and its search;
  - `docs/search.md`: removed pages and the hint;
  - `docs/labels.md`: Domains counts bookmarked pages;
  - `docs/extension.md`: the address bar doesn't suggest removed pages.

  Check the links.

## 4. Integration

- [x] 4.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests (unchanged), and the full Playwright suite (the user runs `/tmp/claude-1000/e2e-extension.sh`). The extension doesn't change, so the Firefox checklist isn't needed.

## Workflow follow-up

- Archive the change, syncing the `removed-pages`, `pages`, `labels` and `page-search` specs.
- Update `openspec/config.yaml`: pages without bookmarks live in Removed, and lists and search show bookmarked pages unless asked.
- Commit with a script the user runs (signed commits).
