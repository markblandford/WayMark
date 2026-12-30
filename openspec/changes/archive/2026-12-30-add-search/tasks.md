# Tasks

## 1. Index

- [x] 1.1 Add migration `0009_search.sql`, which creates the `page_search` FTS5 table (title, tags, labels, site, description, notes, url; `unicode61 remove_diacritics 2`, `prefix='2 3'`) and the `AFTER DELETE ON pages` trigger. Verify with `TestMigrate` (user_version 9 and the new table exists).
- [x] 1.2 Add `indexPages(ctx, tx, userID, pageIDs)`, which builds fresh rows and rewrites only rows that differ, with marker characters stripped. Call it from `SyncTx` (all of the user's pages), `Save` and `RecordFetch`. Write tests first:
  - `TestSearch_FolderRename`, `TestSearch_AfterSave`, `TestSearch_DeletedPage`, `TestSearch_AfterFetch`;
  - `TestIndex_UnchangedWritesNothing`, which checks the FTS row count of changes on a repeated sync.

  Verify that `TestSync_5000BookmarksFast` still passes within its budget.
- [x] 1.3 Add `ReconcileSearch` (all users, plus orphan rows) and call it in `serve` after `BackfillPages`, logging its duration. Verify with `TestReconcileSearch_Backfill` and `TestReconcileSearch_RepairsStale`.

## 2. Query and results

- [x] 2.1 Add `ParseQuery` (words, prefixes, phrases, `-` exclusions, `OR` groups, 500-character cut, marker stripping, only-exclusions and empty cases). Verify with the table-driven `TestParseQuery` and `FuzzParseQuery`, run with `go test -fuzz=FuzzParseQuery -fuzztime=30s ./internal/pages/`: every generated expression must run against a real FTS5 table without error.
- [x] 2.2 Add `Store.Search(ctx, userID, Filter, limit)`, sharing the filter conditions with `List` (moved into one helper), with `bm25` weights 10, 10, 5, 5, 3, 1, 1 and ties broken by title. Verify with:
  - `TestSearch_Fields`, `TestSearch_KeptPage`, `TestSearch_ScopedToUser`;
  - `TestSearch_Syntax` (every-word and prefix, phrase, exclude, either, accents without stemming);
  - `TestSearch_HostileInput`, `TestSearch_OnlyExclusions`, `TestSearch_EmptyQuery`, `TestSearch_RankTitleOverNote`;
  - the existing `List` tests, which must still pass.
- [x] 2.3 Add `Query.Highlight` and the snippet rendering (escape first, then `<mark>`; the first matching field among tags, labels, notes and URL, labelled). Verify with `TestHighlight` (prefixes, accents, phrase words, escaping, injected marker characters) and `TestSearch_NoteSnippet`.

## 3. Web view and API

- [x] 3.1 Add the search box to the nav in `layout.html`. On the Pages list, it carries the current filters as hidden inputs and shows the current query. Add the `Search: "…"` chip. `pagesList` uses `Search` when `q` is set and renders the highlights and snippet. Verify with `TestNav_SearchBox`, `TestPagesList_SearchWithLabel`, `TestPagesList_RemoveSearchChip` and `TestPagesList_SearchEscapesSnippet`.
- [x] 3.2 Embed `/static/search.js` (the `/` shortcut, skipping text fields) and serve it with a `Cache-Control` header, with no CSP change. Add `e2e/tests/search.spec.ts`: from History, press `/`, type a query and press Enter; see the highlighted result; add a label filter; remove the search chip; open a result. Verify with `npx playwright test --project chromium tests/search.spec.ts`.
- [x] 3.3 Add `GET /api/ext/search` (`q`, `limit` from 1 to 100 with a default of 20, JSON results, 400 on a bad limit). Verify with `TestAPISearch`, `TestAPISearch_Unauthorized` and `TestAPISearch_BadLimit`.

## 4. Docs

- [x] 4.1 Update the docs:
  - write `docs/search.md`: the search box and `/`, what's searched, the syntax with examples, ranking, combining with filters, what highlights and snippets mean, and the limits (no page text, no stemming, no spelling tolerance);
  - `docs/pages.md`: a search section, linking to it;
  - `docs/sync-api.md`: `GET /api/ext/search`, with a `curl` example;
  - `README.md`: a link.

  Run the documented `curl` example against a dev build and check that its output matches the doc.

## 5. Integration

- [x] 5.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests (`npm test` in `/extension`, unchanged but run), and the full Playwright suite (the user runs `/tmp/claude-1000/e2e-extension.sh`). The extension doesn't change, so the Firefox checklist isn't needed.

## Workflow follow-up

- Archive the change, syncing the `page-search` and `pages` specs.
- Update `openspec/config.yaml`: "Pages, labels, search" says search is built (`specs/page-search`), and that every write to searchable text must keep the index current through `indexPages`.
- Commit with a script the user runs (signed commits).
