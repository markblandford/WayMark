# Tasks

## 1. List storage and rules

- [x] 1.1 Add migration `0010_ignored_sites.sql` (user_version 10). Verify with `TestMigrate` (the table exists and the version is 10).
- [x] 1.2 Add `ParseIgnoredSite`, `Covers` and the `ignoredSQL` fragment. Write the tests first: `TestParseIgnoredSite` (URL paste, port, `www.`, trailing dot, `www.com`, IPv4, non-ASCII, labels, empty) and `TestCovers`, one case table run against both the Go function and the SQL on a real database. Verify with `go test ./internal/pages/`.
- [x] 1.3 Add `Store.IgnoreSite`, `UnignoreSite`, `IgnoredSites` (with page counts), `IsIgnored` and `CountCovered`. Adding clears fetched details and icons and re-indexes search in one transaction. Verify with `TestIgnoreSite_Covered`, `TestIgnoreSite_ReplacesNarrower`, `TestIgnoreSite_Limit`, `TestIgnoreSite_ClearsFetched` and `TestIgnoredSites_Scoped`.

## 2. Fetching respects the list

- [x] 2.1 Make `Due` skip ignored pages, have `Worker.process` re-check before each request, make `FetchNow` return `ErrIgnored`, and have `RecordFetch` skip ignored pages. Add `Page.Ignored` to `pageCols`. Verify with `TestWorker_SkipsIgnored`, `TestWorker_IgnoredMidBatch`, `TestUnignore_FetchesAgain`, `TestRecordFetch_IgnoredSkipped`, and the existing worker and search tests.
- [x] 2.2 `saveToInbox` skips the title fetch for ignored sites. Verify with `TestInbox_IgnoredSiteNotFetched` and the existing Inbox title tests.

## 3. Web view

- [x] 3.1 Add the `/ignored` page (list with counts, add form, remove), `POST /ignored`, `POST /ignored/remove` (nudging the worker), and `GET /ignored/confirm` (count, Confirm, Cancel with a local-only `return`). Add links from the Pages sidebar and Domains. Verify with `TestIgnoredPage_AddRemove`, `TestIgnoreShortcut_Confirm` (GET changes nothing; a non-local `return` is ignored) and `TestIgnoredSites_Scoped` (web part).
- [x] 3.2 Page view: the ignored note in place of the fetch status and **Fetch again**, and **Ignore host / domain** links otherwise. Domains: an **Ignore** link per row. Verify with `TestPageView_Ignored`, `TestFetchAgain_IgnoredRefused` and `TestIgnoreShortcut_FromDomains`.
- [x] 3.3 Add Playwright `e2e/tests/ignore.spec.ts`: from a page view choose **Ignore ⟨domain⟩**, confirm, see the page's note and the entry with its count on Ignored sites, then remove it. Verify with `npx playwright test --project chromium tests/ignore.spec.ts`.

## 4. Docs

- [x] 4.1 Update the docs:
  - write `docs/ignored-sites.md`: what ignoring does and doesn't do, the matching with examples, adding (including what's removed), removing, shortcuts, limits and international names;
  - `docs/fetching.md`: ignored sites in "When pages are fetched" and the safety section;
  - `docs/inbox.md`: untitled saves for ignored sites;
  - `docs/labels.md`: the Domains **Ignore** link;
  - `README.md`: a link.

  Check every link resolves, and follow the documented steps once on a dev build: add by pasting a URL, see the replacement message, remove.

## 5. Integration

- [x] 5.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests (unchanged), and the full Playwright suite (the user runs `/tmp/claude-1000/e2e-extension.sh`). The extension doesn't change, so the Firefox checklist isn't needed.

## Workflow follow-up

- Archive the change, syncing the `ignored-sites`, `page-fetch` and `tree-inbox` specs.
- Update `openspec/config.yaml`: the ignore list exists (`specs/ignored-sites`), and every automatic outbound request or capture must check it.
- Commit with a script the user runs (signed commits).
