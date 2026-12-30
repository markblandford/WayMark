# Tasks

Test names below are Go test functions or Playwright titles. Write each test before or with the code it covers.

Docs updated by this change (each written in the group that introduces what it describes; every command added to a doc is run as written):
- `docs/labels.md` (new): labels from folders, filtering, the label tree, Domains, Browse
- `docs/pages.md`: combined filters and chips, tags as optional
- `README.md`: link to `docs/labels.md`

No extension changes and no Firefox checklist.

## 1. Storage and sync

- [x] 1.1 Add migration `0007_labels.sql` (`label_key`, its index, `page_sync`); update `TestMigrate_FreshDB` and `TestMigrate_Idempotent` (user_version 7)
- [x] 1.2 Write `label_key` and `page_sync` (format 2) in `SyncTx` with `TestSync_LabelKeys` (two folders, same path under two roots, directly in a root gives an empty key, a title containing " › " is kept as one segment)
- [x] 1.3 Extend `BackfillPages` to resync users whose format is below 2 with `TestBackfill_AddsLabelsToExistingPages` (pages built without labels gain them; notes and tags kept; running twice changes nothing)

## 2. Queries

- [x] 2.1 Extend `Filter` (`Label`, `Domain`) and `List` with `TestList_LabelIncludesSubfolders` (not `Workshop`), `TestList_LabelExactSegments` ("A › B" versus "A"/"B"), `TestList_CombinedFilters` (label + domain + tag + not bookmarked), and the labels loaded per page
- [x] 2.2 Add `LabelTree` with `TestLabelTree_CountsDistinctPagesIncludingSubfolders` and `TestLabelTree_MergesRootsAndSortsByName`
- [x] 2.3 Add `Domains` (counts, most first) with `TestDomains_Counts`, and `Roots.At` with `TestRootsAt` (roots, nested indexes, out of range)

## 3. Web view

- [x] 3.1 Update `/pages`: label tree sidebar (`<details>`), tags section only once used, Domains link, chips, combined query parameters, with `TestPagesList_LabelSidebar`, `TestPagesList_CombineLabelAndDomain`, `TestPagesList_ChipRemovesOneFilter`, `TestPagesList_NoTagsSectionUntilUsed`, and the existing pages list tests still passing
- [x] 3.2 Add `/domains` with `TestDomainsPage`
- [x] 3.3 Add `/browse/{path...}` with `TestBrowse_Roots`, `TestBrowse_FolderContents` (breadcrumb, folders link deeper, bookmarks link to their pages, separators, bookmarklets as text), and `TestBrowse_Stale404`
- [x] 3.4 Update the page view (labels as filter links; Tags below Notes as optional) and nav (**Browse**, **Domains** inside Pages) with `TestPageView_ShowsLabels`

## 4. Docs and end-to-end

- [x] 4.1 Write `docs/labels.md`, update `docs/pages.md`, and link from `README.md`. Verify by following the steps in a dev build after pushing a tree with nested folders using the documented `curl`, and checking every link resolves
- [x] 4.2 Add the Playwright test "filter pages by label and domain, then browse" (web project); verify it passes in the sandbox
- [x] 4.3 Integration check:
  - run `gofmt` and `go vet` (both builds), all Go tests (both builds, and with `-race`), the extension tests, and the full Playwright suite (via the user script);
  - re-run the commands in `docs/labels.md`.

  Verify everything passes.

## Workflow follow-up

- Archive the change, which creates `openspec/specs/labels` and updates `pages`.
- Then update the "Pages, labels, search" section heading in `openspec/config.yaml` to point at `specs/labels` too.
