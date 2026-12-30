# Design

## Context

See proposal.md (Why). Relevant existing code:
- `internal/tree` stores versions as compressed canonical JSON. Every new version, whether a push, a restore, a snapshot restore or an Inbox save, goes through one function, `Store.insert`, inside a transaction that took the write lock at `BEGIN`.
- `tree.Roots` and `tree.Node` model the neutral tree.
- Web pages are server-rendered with `html/template`, behind Access with `CrossOriginProtection`, and scoped to the user from the request context.
- Migrations are embedded SQL files. The latest is 0005.

## Goals / Non-Goals

**Goals:**
- Pages always match the current version, maintained in the same transaction, so there's never a window where they disagree.
- Normalisation and domains as small pure functions with exhaustive table tests.
- Notes and tags editable in the web view, with safe rendering.

**Non-Goals:**
- Labels and the tree browser (step 2), full-text search (step 3), capture (step 4).
- Merging pages when normalisation rules change. The rule version is stored so a later change can re-key pages; nothing re-keys now.
- Tag management, such as renaming or deleting a tag everywhere.

## Decisions

### 1. Package layout and avoiding an import cycle

The new `internal/pages` package holds:
- `normalize.go`: `Key(raw string) (key string, ok bool)`, plus `RuleVersion = 1`;
- `domain.go`: `Domains(key) (host, registrable string)`;
- `store.go`: page queries, notes, tags;
- `sync.go`: `SyncTx(ctx, tx, userID, []Bookmark)`.

`pages` doesn't import `tree`. Instead, `tree` flattens a version into `[]pages.Bookmark{URL, Title, Path []string}` and calls `pages.SyncTx` from `Store.insert`. Dependencies only point from `tree` to `pages`, which Go requires: import cycles don't compile.

### 2. Normalisation (`Key`)

The steps, applied with `net/url`:
1. **Parse.** The scheme must be `http` or `https` (case-insensitive), and there must be a host. Otherwise the result is `ok=false`, meaning no page.
2. **Lowercase** the scheme and host.
3. **Drop the port** if it's `:80` for http or `:443` for https.
4. **An empty path becomes `/`.** Other paths are kept exactly as escaped: `URL.EscapedPath()`, so `%2F` stays `%2F`.
5. **Query:** remove the parameters in a fixed list, keep the rest in their original order, and keep their original encoding. The query is split on `&` by hand rather than with `url.Values`, because `url.Values` sorts keys and re-encodes them. The list is:
   - any name starting with `utm_`;
   - `fbclid`, `gclid`, `gclsrc`, `dclid`, `msclkid`, `mc_cid`, `mc_eid`, `igshid`, `yclid`, `twclid`, `ttclid`, `li_fat_id`, `_hsenc`, `_hsmi`.

   If nothing remains, the `?` is dropped.
6. **The fragment is kept as given** (`RawFragment` when set).
7. **User information** (`user:pass@`) is kept. It's rare, and dropping it could merge distinct addresses.

`RuleVersion = 1` is stored per page. Changing any rule means bumping the version and writing a re-keying migration, which is out of scope.

### 3. Domains

`publicsuffix.EffectiveTLDPlusOne(host)` from `golang.org/x/net/publicsuffix`:
- **IP addresses** (detected with `net.ParseIP`, IPv6 brackets stripped) and hosts the function rejects, such as `localhost` or a bare TLD, use the host itself.
- **The library embeds the Public Suffix List**, so there are no network calls. It's updated by upgrading the module.

The alternative is a hand-maintained list of suffixes. That's wrong for anything beyond a handful of TLDs, and the config already accepts this module.

### 4. Schema (`0006_pages.sql`)

```sql
CREATE TABLE pages (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users (id),
    url_key      TEXT    NOT NULL,
    rule_version INTEGER NOT NULL,
    title        TEXT    NOT NULL,
    host         TEXT    NOT NULL,
    domain       TEXT    NOT NULL,          -- registrable domain
    bookmarked   INTEGER NOT NULL CHECK (bookmarked IN (0, 1)),
    notes        TEXT    NOT NULL DEFAULT '',
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL,
    UNIQUE (user_id, url_key)
);
CREATE INDEX pages_user_domain ON pages (user_id, domain);

CREATE TABLE page_locations (               -- where a page is bookmarked in the current version
    page_id  INTEGER NOT NULL REFERENCES pages (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,              -- tree order
    path     TEXT    NOT NULL,              -- e.g. "Toolbar › Work"
    PRIMARY KEY (page_id, position)
);

CREATE TABLE tags (                          -- a user's tags, matched ignoring case
    id      INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users (id),
    name    TEXT    NOT NULL,
    UNIQUE (user_id, name COLLATE NOCASE)
);
CREATE TABLE page_tags (
    page_id INTEGER NOT NULL REFERENCES pages (id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags (id),
    PRIMARY KEY (page_id, tag_id)
);
```

- **`page_locations`** is rebuilt on every sync. It feeds "where bookmarked" now, and folder-derived labels in step 2.
- **`COLLATE NOCASE`** handles ASCII case only. That's acceptable for tags; full Unicode folding would need more and isn't worth it now.

### 5. Syncing pages (`SyncTx`)

Given all bookmarks of the new version in tree order:
1. **Group by key**, using the first title, all paths in order, and host and domain from the key.
2. **Upsert each key:**
   ```sql
   INSERT … ON CONFLICT (user_id, url_key) DO UPDATE SET title=…, bookmarked=1, updated_at=…
   ```
   Then replace its `page_locations`.
3. **For pages of this user not in the set:**
   - if it has content (notes not empty, or any tags), set `bookmarked=0` and delete its locations;
   - otherwise, delete it.

   "Content" is one SQL predicate in one place (`hasContent`), so screenshots and highlights can be added to it later.

This runs inside the version's transaction, so a failure rolls back both. A 5,000-bookmark tree means roughly 5,000 upserts in one transaction per changed version. With prepared statements that's well under a second, and identical pushes don't create versions, so they don't sync.

**Saving notes or tags on a not-bookmarked page that ends up empty** deletes it immediately, so the "only kept with content" rule holds at every moment.

**Startup backfill:** for each user with versions but no pages, load the current version, flatten it, and run `SyncTx` in one transaction. It's idempotent.

### 6. Web view

| Route | Page |
|---|---|
| `GET /pages` | Table: title (link to the page view), domain, tags, "not bookmarked" marker. `?tag=` (ignoring case) and `?bookmarked=no` filters, with a list of the user's tags as filter links. Sorted by title, then key |
| `GET /pages/{id}` | Title, URL (a link if http/https, which is always true for pages), host, domain, "Bookmarked in" paths or "Not bookmarked", the notes rendered, and an edit form (notes textarea, tags input) |
| `POST /pages/{id}` | Save notes and tags (form fields `notes` and `tags`); 303 back, or 400 with the message re-rendered |

- **Rendering notes:** a template function, `linkify`, splits the text on a regex for `https?://[^\s<>"']+`. It HTML-escapes every piece and wraps the URLs in `<a href rel="noopener noreferrer">`, returning `template.HTML`. Escaping happens before anything becomes HTML, so no input can inject markup.
- **Line breaks** are kept with CSS `white-space: pre-wrap`.
- **Nav** gains **Pages**.

## Test levels

| Spec / scenario | Level | Why |
|---|---|---|
| pages from bookmarks: same page in two folders, bookmarklet | Unit (`SyncTx` on a temp DB) + Handler (page view lists both folders) | |
| normalisation: variants share, different stay different | Unit (`Key`, table-driven with ~30 cases) | Pure function |
| domains | Unit (`Domains`, table-driven) | Pure function |
| follow the tree: new bookmark | Unit (tree store: push, then the page exists in the same transaction) + Handler | The hook is the risky wiring |
| follow the tree: existing data after upgrading | Unit (`Backfill`) | Startup path |
| lifecycle: annotated survives removal and return, empty removed | Unit (`SyncTx` sequence) + Handler (restore brings the page back with its note) | |
| notes: link and Markdown, too long | Unit (`linkify` escaping) + Handler | XSS safety is pure; the limit is HTTP-visible |
| tags: mixed case and spaces | Unit (`ParseTags`, `SetTags`) + Handler | |
| list and filters | Handler | Page content |
| owner scoping | Handler (view and save both 404) | |
| E2E | Playwright (web project): "add a note and tags to a page": push a tree via the API, open Pages, open the page, save a note with a link and tags, filter by tag | Key journey |

## Risks / Trade-offs

- [The sync cost grows with tree size on every changed version] → It's bounded by the tree limits (100,000 nodes). A test with 5,000 bookmarks checks it stays fast. If needed later, only changed keys could be synced.
- [Normalisation merges or splits pages wrongly for some sites] → The rules are conservative by design, and the rule version allows re-keying later.
- [ASCII-only case folding for tags] → Accepted; documented.
- [A page's title follows the first bookmark, so renaming a later duplicate doesn't change it] → Accepted; the page view shows every location.

## Migration Plan

Migration 0006 creates the new tables only, so existing tables are untouched. The startup backfill builds pages for existing users once. Rolling back to the previous image ignores the new tables.
