# Design

## Context

See proposal.md (Why). Existing code (archived `add-pages`):
- `pages.SyncTx` runs inside every version write. It receives `[]pages.Bookmark{URL, Title, Path}`, where `Path` is the root label followed by folder titles, and it rebuilds `page_locations` with one `path` string per location, joined by `" › "`.
- `pages.Store.List(Filter{Tag, NotBookmarked})` builds a SQL query.
- `tree.Store.BackfillPages` runs at startup, but only for users with no pages.
- The web view's router is `site` in `internal/web/web.go`.

## Goals / Non-Goals

**Goals:**
- Labels derived, never edited: they're recomputed with pages on every version, in the same transaction.
- One SQL query for the combined filter, with the label condition matching the label and everything below it.
- Folder names are compared exactly, whatever characters they contain.

**Non-Goals:**
- Editing labels from WayMark. That would make the server move bookmarks, which goes against the sync model.
- Several labels, or several tags, in one filter (OR).
- Paging for the list. Thousands of rows render fine as plain HTML; paging can come with search.

## Decisions

### 1. Storing labels: `0007_labels.sql`

```sql
ALTER TABLE page_locations ADD COLUMN label_key TEXT NOT NULL DEFAULT '';
CREATE INDEX page_locations_label ON page_locations (label_key);
CREATE TABLE page_sync (user_id INTEGER PRIMARY KEY REFERENCES users (id), format INTEGER NOT NULL);
```

- **`label_key`** is the label's folder names, root excluded, joined by the unit separator `\x1f` (U+001F). That character can't be typed into a bookmark title, which keeps the segment list exact (the "folder names kept exactly" requirement) while still allowing an index and prefix matching. An empty `label_key` means directly in a root, so no label.
- **The `path` column stays** for display ("Bookmarked in"), so the root still shows there.
- **`page_sync.format`** records which version of the sync logic built a user's pages. `SyncTx` writes `format = 2`. At startup, `BackfillPages` now resyncs any user with versions whose format is below 2, or who has no row. That covers both pre-pages data and pages built before labels existed, and it's idempotent.

The alternative was a JSON array column. SQLite's JSON functions could query it, but a prefix match on an indexed text column is simpler and faster.

### 2. Label filter (includes sub-folders)

For a label `k` (its joined key):

```sql
EXISTS (SELECT 1 FROM page_locations l WHERE l.page_id = p.id
        AND (l.label_key = ?k OR substr(l.label_key, 1, length(?k) + 1) = ?k || char(31)))
```

`substr` and the separator avoid `LIKE` and its wildcard escaping. `Work` matches `Work` and `Work␟Go`, but not `Workshop`.

### 3. The combined filter

`pages.Filter` gains `Label []string` and `Domain string`. `List` appends one condition per active filter (label, tag, domain, not bookmarked) with `AND`. The pages in the result carry their labels, loaded with one query per list, like tags.

### 4. The label tree with counts

`Store.LabelTree(userID)` reads `SELECT DISTINCT page_id, label_key FROM page_locations JOIN pages … WHERE user_id = ? AND label_key <> ''`. In Go:
- each label adds its page ID to every prefix (`Work`, `Work › Go`), using a `map[string]map[int64]bool`, so a page counts once per node;
- children are sorted by name (ignoring ASCII case).

The result is a nested `[]LabelNode{Name, Segments, Count, Children}`, rendered recursively by the template.

### 5. URL parameters and chips

- **The label is passed as repeated parameters:** `/pages?label=Work&label=Go`. Each parameter is one folder name, so `/` or `›` in a title need no escaping beyond normal URL encoding.
- **Other filters:** `tag=…`, `domain=…`, `bookmarked=no`.
- **Chips:** each active filter renders as a link to the same URL without that parameter, built in Go (`url.Values` with one key removed) and passed to the template as `[]Chip{Text, Href}`.

### 6. Domains page

`GET /domains` runs `SELECT domain, COUNT(*) FROM pages WHERE user_id = ? GROUP BY domain ORDER BY COUNT(*) DESC, domain` and links each domain to `/pages?domain=…`. Pages that aren't bookmarked count too, since they're still pages.

### 7. Browse

`GET /browse/{path...}`, where the path is a root name followed by **child indexes**, for example `/browse/toolbar/0/3`. Folder titles can repeat and contain anything; indexes into the current version are unambiguous. A stale or out-of-range path (the tree changed) answers 404 with a link back to `/browse`.

- **`/browse`** lists the four roots, with Menu only if it has contents.
- **A folder page** shows a breadcrumb, then its children in order:
  - folders link deeper;
  - bookmarks show their title and URL, and link to their page when one exists (looked up by normalised key in one query for the folder);
  - separators show as `<hr>`.
- **Bookmarklets and other non-web URLs** show as text, as in History.

`tree.Store.Current` already returns the tree; a small `Roots.At(root, idx...)` helper walks it.

### 8. Page view

- **Labels** are listed, each linking to `/pages?label=…`.
- **The Tags field** moves below Notes, with the heading "Tags (optional)".
- **"Bookmarked in"** stays, showing full paths including the root.

## Test levels

| Spec / scenario | Level | Why |
|---|---|---|
| labels: page in two folders, same name under two roots, directly in a root | Unit (`SyncTx` writes `label_key`; `LabelTree`) + Handler (page view shows labels) | |
| labels: separator inside a folder title | Unit (filter with `A › B` versus `A` then `B`) | Exactness is a storage property |
| labels: parent label includes sub-folders (not `Workshop`) | Unit (`List` with label filter) | SQL prefix logic |
| labels: counts include sub-folders | Unit (`LabelTree`) + Handler (sidebar) | |
| labels: pages by domain | Handler (`/domains` and filtered list) | |
| labels: open a folder, folder no longer there | Unit (`Roots.At`) + Handler (`/browse`) | |
| pages (modified): filters, combine, remove one, no tags yet | Unit (`List` combinations) + Handler (chips' links, tag section hidden) | |
| backfill of labels for existing pages | Unit (`BackfillPages` with format 1 data gains labels; idempotent) | Upgrade path |
| E2E | Playwright (web project): "filter pages by label and domain, then browse": push a tree, use the sidebar label, add the domain via Domains, remove a chip, browse to a folder and open a page | Key journey |

## Risks / Trade-offs

- [The sidebar gets long with deep, wide folder trees] → It's collapsed to the top level, with nested labels inside `<details>`, so the browser handles expanding them without JavaScript.
- [Browse paths go stale when the tree changes] → 404 with a link back to the roots; the paths are only for navigating, not bookmarking.
- [Merging the same path across roots hides which root a label came from] → Accepted, as decided; "Bookmarked in" on the page view shows the full path.

## Migration Plan

Migration 0007 adds a column, an index and a table. At the next startup, `BackfillPages` resyncs every user once, which fills `label_key` and writes `page_sync` with format 2. Rolling back to the previous image ignores the new column and table.
