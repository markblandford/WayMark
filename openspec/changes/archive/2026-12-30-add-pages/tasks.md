# Tasks

Test names below are Go test functions or Playwright titles. Write each test before or with the code it covers.

Docs updated by this change (each written in the group that introduces what it describes; every command added to a doc is run as written):
- `docs/pages.md` (new): what a page is, normalisation, notes, tags, filters, what happens when a bookmark is removed
- `docs/operations.md`: pages in the storage section (the query counts pages)
- `README.md`: link to `docs/pages.md`

No extension changes and no Firefox checklist.

## 1. Normalisation and domains

- [x] 1.1 Add `golang.org/x/net` (for `publicsuffix`) and `internal/pages/normalize.go` with table-driven `TestKey` (scheme and host case, default ports, empty path, tracking params including `utm_*`, kept params and their order and encoding, fragments, http vs https, escaped paths, user info, non-http schemes rejected, missing host rejected)
- [x] 1.2 Add `internal/pages/domain.go` with table-driven `TestDomains` (subdomain, `co.uk`, `github.io`, IPv4, IPv6, localhost, uppercase already normalised)

## 2. Schema, sync and store

- [x] 2.1 Add migration `0006_pages.sql`; update `TestMigrate_FreshDB` and `TestMigrate_Idempotent` (user_version 6)
- [x] 2.2 Implement `SyncTx` with `TestSync_OnePagePerKey` (paths and first title), `TestSync_NonHTTPIgnored`, `TestSync_EmptyPageDeletedWhenUnbookmarked`, `TestSync_PageWithContentKept` (then re-bookmarked, content unchanged), and `TestSync_5000BookmarksFast` (< 1 s)
- [x] 2.3 Implement the store (`List` with filters, `Get`, `SetNotes`, `SetTags`, `ParseTags`, the user's tags list) with `TestParseTags`, `TestSetTags_CaseInsensitiveDisplayFirst`, `TestSetNotes_TooLong`, `TestSave_EmptyUnbookmarkedPageDeleted`, `TestList_Filters`, and `TestPages_OwnerScoped`
- [x] 2.4 Hook `SyncTx` into `tree.Store.insert` (flattening the version with paths) and add the startup `Backfill`, with `TestPush_UpdatesPages`, `TestRestore_BringsBackAnnotatedPage`, `TestInboxSave_CreatesPage`, and `TestBackfill_ExistingVersions` (idempotent)

## 3. Web view

- [x] 3.1 Add `linkify` with `TestLinkify` (links made clickable; `<b>`, quotes and `javascript:` escaped; Markdown untouched)
- [x] 3.2 Add `/pages` (list, tag and not-bookmarked filters, tag links) and the **Pages** nav link with `TestPagesList_Sorted`, `TestPagesList_FilterByTag`, and `TestPagesList_FilterNotBookmarked`
- [x] 3.3 Add `GET`/`POST /pages/{id}` with `TestPageView_ShowsLocationsAndDomains`, `TestPageView_NoteRendering`, `TestPageSave_NotesAndTags`, `TestPageSave_TooLong400`, `TestPageView_OtherUser404`, `TestPageSave_OtherUser404`, and `TestPageSave_CrossSiteRejected`

## 4. Docs and end-to-end

- [x] 4.1 Write `docs/pages.md`, update the storage query in `docs/operations.md` (adds a pages count), and link from `README.md`. Verify by following the steps in a dev build after pushing a tree with the documented `curl` from `docs/sync-api.md`, running the updated `sqlite3` query, and checking every link resolves
- [x] 4.2 Add the Playwright test "add a note and tags to a page" (web project); verify it passes in the sandbox
- [x] 4.3 Integration check:
  - run `gofmt` and `go vet` (both builds), all Go tests (both builds, and with `-race`), the extension tests, and the full Playwright suite (via the user script);
  - re-run every command in `docs/pages.md` and `docs/operations.md`.

  Verify everything passes.

## Workflow follow-up

- Archive the change, which creates `openspec/specs/pages`.
- Then point the "Pages, labels, search" section of `openspec/config.yaml` at `specs/pages`.
