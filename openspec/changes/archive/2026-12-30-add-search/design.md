# Design

## Context

- **Searchable text** comes from several tables:
  - `pages`: title, `url_key`, host, domain, notes;
  - `page_tags` and `tags`;
  - `page_locations.label_key`: folder names joined by `\x1f`;
  - `page_fetch`: fetched title and description.
- **Where it's written:**
  - `pages.SyncTx` runs inside every version write and creates, updates and deletes pages and locations;
  - `Store.Save` writes notes and tags, and may delete the page;
  - `Store.RecordFetch` writes fetched details.
- **The Pages list** is `Store.List(ctx, userID, Filter)`, rendered by `pagesList`. Its chips and links come from `pagesHref`, which keeps the other filters.
- **The CSP** is `default-src 'self'`, with no inline scripts.
- **The bundled SQLite** (`modernc.org/sqlite`) includes FTS5 with `unicode61 remove_diacritics 2`, prefix indexes, `bm25()` column weights, `highlight()` and `snippet()`. A probe confirmed all of these.

## Goals / Non-Goals

**Goals:**
- All of search sits behind one method, `Store.Search`, so a second source (semantic or LLM) can later be merged there without touching the handlers.
- The index is derived data. It's rebuilt from the source tables on demand and is never authoritative.

**Non-Goals:**
- Search as you type.
- Paging (the Pages list has none either).
- Spelling tolerance.
- Searching page text.

## Decisions

### 1. One FTS5 table, keyed by page id

```
page_search (fts5): title, tags, labels, site, description, notes, url
  rowid = pages.id
  tokenize = 'unicode61 remove_diacritics 2', prefix = '2 3'
```

- **title:** the bookmark title, a newline, then the fetched title.
- **tags:** joined with `, `.
- **labels:** each label's segments joined with ` › `, one label per line.
- **site:** host and domain.

The column order matches the ranking, so the weights read in order: `bm25(page_search, 10, 10, 5, 5, 3, 1, 1)`. Equal scores sort by title.

**Not an external-content table.** FTS5's `content=` option expects a single source table, and this text comes from five. A plain FTS5 table stores its own copy of the text, which is small (titles, short notes) and lets the indexer compare what's stored (Decision 2).

**Deletes use a trigger:** `AFTER DELETE ON pages` deletes the matching `page_search` row. A page is deleted from several places (`SyncTx`, `Save`), and a trigger covers all of them, including future ones. FTS tables can't use foreign-key cascades.

The alternative, a `LIKE` scan over the source tables, has no ranking, no prefix index, no accent folding and no snippets. It was rejected.

### 2. Indexing: one SQL function, only changed rows written

`indexPages(ctx, tx, userID, pageIDs)` builds each page's fresh row with one `SELECT`, using `group_concat` subqueries for tags and labels. An empty `pageIDs` means all of the user's pages. It compares the fresh row with the stored one, which can be read back by `rowid`, then deletes and reinserts only the rows that differ.

Call sites, each inside the transaction that changed the data:
- `SyncTx`: all of the user's pages, because renaming a folder changes many labels at once. When nothing changed, the comparison writes nothing, so the usual push stays cheap. The existing `TestSync_5000BookmarksFast` budget guards this.
- `Save`: the one page.
- `RecordFetch`: the one page.

**Why not triggers on every source table?** Labels and tags are aggregates. Triggers on `page_locations` or `page_tags` would rebuild a page's row once per changed location or tag, and would scatter the definition of "what's searchable" across several triggers. Keeping that definition in one Go and SQL function is easier to follow and to test.

### 3. Backfill: reconcile at every startup

- **Migration `0009_search.sql`** creates `page_search` and the delete trigger, and copies no text, so the definition of a row lives only in `indexPages`.
- **At startup,** `pages.ReconcileSearch` runs `indexPages` for every user, and also deletes index rows whose page no longer exists.

The comparison makes this cheap: a correct index gets no writes. It fills a fresh index after the upgrade, and repairs one left stale by any other cause. One cause: an older binary, run after a rollback, still opens the database (migrations don't refuse a newer `user_version`) but doesn't maintain the index.

This replaces a stored format number (the `page_sync.format` pattern). With reconciliation there's nothing to record. A future change to the tokenizer or columns recreates the table in a migration, and the next startup refills it.

### 4. Query parsing in Go, never raw FTS5

`ParseQuery(string) Query` turns user input into a safe `MATCH` expression:

1. Cut the input to 500 characters, and remove the private-use marker characters used for highlighting (Decision 5).
2. Split it into terms:
   - a `"…"` term is a phrase (an unclosed quote runs to the end);
   - a leading `-` marks an exclusion;
   - a bare `OR`, in capitals, between two terms joins them.
3. Inside each term, every character that isn't a letter or digit becomes a space, which matches what the `unicode61` tokenizer does. So `go.dev` becomes the words `go dev`, and `c++` becomes `c`.
4. Emit a `MATCH` expression:
   - a plain word becomes `"word"*` (quoted, with a prefix search);
   - a word that became several words becomes a quoted phrase, with the last word as a prefix;
   - a quoted phrase becomes `"a b c"`, with no prefix;
   - terms joined by `OR` are bracketed, as `("a"* OR "b"*)`, and the groups are joined with spaces (AND). Explicit brackets avoid relying on FTS5's operator precedence;
   - exclusions are added as `(<positives>) NOT ("x"* OR "y"*)`.
5. **Only exclusions:** use no `MATCH`. Instead the query becomes `p.id NOT IN (SELECT rowid FROM page_search WHERE page_search MATCH '<exclusions>')`.
6. **No words left:** there's no search.

Every word ends up inside double quotes, so FTS5 operators and column filters in the input (`NEAR`, `title:`, `^`, brackets) are always plain text, and the generated syntax can't be malformed. A fuzz test (`FuzzParseQuery`) checks that every generated expression runs without error.

The alternative, passing FTS5 syntax through, was rejected: users would see syntax errors, and the box would be tied to SQLite.

### 5. Highlighting and snippets

- **Title and description:** highlighted in Go, because the displayed title is `DisplayTitle()`, which is chosen in Go between the bookmark and fetched titles. `Query.Highlight(text)` splits the text into words using the same rule as Decision 4. It marks each word that starts with a word from a positive term, accents and case ignored (phrase words are marked one by one).
- **Other fields:** FTS5 `snippet()` gives one extract per column (tags, labels, notes, url), using `U+E000` and `U+E001` as start and end markers. The first one that contains a marker is shown, labelled with its field ("Note", "Tag", "Label", "Address").
- **Markup:** `Highlight` and the snippet renderer both HTML-escape the text first, then turn the markers into `<mark>` and `</mark>`. These two are the only places that produce `template.HTML` for search. The marker characters are removed from indexed text and from queries (Decision 4), so page text can't inject a marker.

### 6. Store API: the single seam

```go
type Filter struct { …; Query string }
type Match struct { Title, Description template.HTML; Snippet *Snippet }
type Snippet struct { Field string; HTML template.HTML }

func (s *Store) Search(ctx, userID, Filter, limit int) ([]Result, error) // Result{Page; Match}
```

- `List` keeps its title order and ignores `Query`.
- `pagesList` calls `Search` when a query is present, and `List` otherwise.
- `Search` applies the same label, tag, domain and not-bookmarked conditions. It shares the condition builder with `List`, moved into one helper.
- A later hybrid search would merge a second ranked list inside `Search`. Nothing outside `internal/pages` would change.

### 7. Web and API

**The nav box:**
- `layout.html` gets `<form action="/pages" role="search"><input type="search" name="q" …></form>`.
- On the Pages list, the form carries the current label, tag, domain and not-bookmarked filters as hidden inputs, so a new search keeps the visible chips. From other pages, it only sends `q`.
- The chip reads `Search: "…"`, and removing it keeps the other filters (`pagesHref`).

**The `/` key:**
- A script embedded at `/static/search.js` (`//go:embed`, `Cache-Control: max-age=3600`) and loaded with `defer`. It's allowed by `default-src 'self'`, with no CSP change.
- It listens for `/` when focus isn't in an input, textarea, select or `contenteditable` element, then calls `preventDefault` and focuses the box.

**The API:**
- `GET /api/ext/search?q=&limit=` on the `api` mux, behind device-key auth.
- Responses:
  - `200 {"results":[{"id","url","title","domain","description","bookmarked"}]}`, where `title` is `DisplayTitle()`;
  - a `limit` that isn't an integer from 1 to 100 gets `400 {"error":"…"}`;
  - an empty or word-less query gets `{"results":[]}`.
- It returns no highlights, because the omnibox follow-up formats its own.

### 8. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| What search covers: note, label and description, kept page, other user | `TestSearch_Fields`, `TestSearch_KeptPage`, `TestSearch_ScopedToUser` | Store, on a real SQLite file: the behaviour lives in the index SQL |
| Query syntax: all five scenarios | `TestParseQuery` (table: input → `MATCH` text), plus `TestSearch_Syntax` (the scenarios run on real data) | Unit, for the translation; store, to prove FTS5 really matches that way (prefixes, no stemming, accents) |
| Any query is accepted | `TestSearch_HostileInput`, `TestSearch_OnlyExclusions`, `TestSearch_EmptyQuery`, `FuzzParseQuery` | Store and fuzz: errors would come from FTS5 itself, so they're run against it |
| Relevance order | `TestSearch_RankTitleOverNote` | Store: `bm25` weights |
| Highlights and snippets, including escaping | `TestHighlight`, `TestSearch_NoteSnippet`, `TestPagesList_SearchEscapesSnippet` | Unit, for the Go highlighter; web (`httptest`), for the rendered HTML and escaping |
| Nav box from another page, query kept | `TestNav_SearchBox` | Web: template output |
| `/` focuses | Playwright `search.spec.ts` | Browser: only a real browser runs the script under the CSP |
| Search API: ok, 401, bad limit | `TestAPISearch`, `TestAPISearch_Unauthorized`, `TestAPISearch_BadLimit` | Web (`httptest`) with device keys, as for the other API tests |
| Stays current: renamed folder, note, deleted page | `TestSearch_FolderRename`, `TestSearch_AfterSave`, `TestSearch_DeletedPage`, `TestSearch_AfterFetch` | Store: each write path, inside its transaction |
| Existing pages after upgrade | `TestReconcileSearch_Backfill`, `TestReconcileSearch_RepairsStale` | Store: empties or corrupts the index, then runs startup reconciliation |
| Pages: search with a label; removing the chip | `TestPagesList_SearchWithLabel`, `TestPagesList_RemoveSearchChip` | Web: chips and links |
| Journey: search from the nav, combine with a label, open a result | Playwright `search.spec.ts` | One key user journey, end to end |

## Risks / Trade-offs

- **[Risk] Reindexing on every push slows large trees.** → Only changed rows are written. The 5,000-bookmark timing test must stay within its budget. If it doesn't, `SyncTx` would pass only the pages whose title or locations changed.
- **[Risk] The highlighter and FTS5 disagree on what matched,** because the Go tokenizer only approximates `unicode61`. → The cost is cosmetic: a missing or extra highlight, never a wrong result. Both split on non-letters and non-digits and fold case and accents (`golang.org/x/text` isn't needed: a small accent-folding table for Latin letters covers it, and anything else just isn't highlighted).
- **[Trade-off] `prefix='2 3'` makes the index bigger,** but it keeps short prefix searches fast. Single-letter prefixes still work, just without the index.
- **[Trade-off] Reconciling at startup costs time every start:** one read of every page's searchable text. This is fine for thousands of pages, and it's logged with its duration so a slow start is visible.
- **[Risk] Every result is listed,** with no paging. → Same as today's list. The API caps its results at 100.

## Migration Plan

1. Migration `0009` runs on startup and creates an empty index.
2. `ReconcileSearch` fills it, in about a second for thousands of pages.
3. **Rollback:** an older binary runs on the upgraded database, ignoring `page_search`, but its writes leave the index stale. The next startup of this version reconciles it, so no manual step is needed. The delete trigger keeps working under the old binary too.
