# Design

## Context

- **`page_fetch`** has one row per page: `status` is pending, ok, failed or refused, plus `attempts`, `next_at`, the fetched title and description, and `error`. `Store.Due` selects pending rows, and failed rows that have attempts left.
- **`pages.Worker`** processes due jobs: one request per host at a time, 2 a second overall. `FetchNow` serves **Fetch again**. `Worker.Nudge` wakes it.
- **`favicons`** has one row per `(user_id, host)`.
- **Search:** fetched title and description are in `page_search`. Every write to searchable text must call `indexPages` in the same transaction (`config.yaml`).
- **The Inbox:** `saveToInbox` in `internal/web/tree_api.go` calls `Titler.Title` with a 5-second limit when the title is empty.
- **Hosts:** `pages.host` is the lower-cased host from the normalised URL. `pages.domain` is its registrable domain (Public Suffix List).
- **Dependencies:** punycode conversion would need `golang.org/x/net/idna`, which pulls in `golang.org/x/text`, a new dependency. The spec avoids this: typed entries are ASCII-only, and the shortcuts use stored hosts.

## Goals / Non-Goals

**Goals:**
- One definition of "covered", used by the Go code and the SQL.
- Re-queuing on removal is free: ignored pages are simply left pending.

**Non-Goals:**
- An API for the extension (the capture change adds it).
- Import and export of the list.

## Decisions

### 1. Table and matching

```sql
CREATE TABLE ignored_sites (
    user_id    INTEGER NOT NULL REFERENCES users (id),
    host       TEXT    NOT NULL,   -- normalised entry
    created_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, host)
);
```

**"Covered"** is defined twice and kept in step by one test table (`TestCovers`, which runs both definitions against the same cases):

- **In Go:** `Covers(entry, host string) bool` returns true when `host == entry || strings.HasSuffix(host, "."+entry)`.
- **In SQL:** the fragment `ignoredSQL` is

  ```sql
  EXISTS (SELECT 1 FROM ignored_sites i WHERE i.user_id = p.user_id
          AND (p.host = i.host OR substr(p.host, -length(i.host) - 1) = '.' || i.host))
  ```

  `substr` with a negative start takes the end of the string. That avoids `LIKE`, whose `_` and `%` wildcards could match by accident.

The suffix check needs the dot, so that `notmybank.com` isn't covered by `mybank.com`. Entries are host suffixes rather than registrable domains, so `mail.google.com` stays narrow.

### 2. Normalising entries: `ParseIgnoredSite(input) (string, error)`

1. Trim spaces.
2. If the input contains `://`, parse it as a URL and take `Hostname()`. Otherwise cut at the first `/`, `?` or `#`, then strip any `:port` (`net.SplitHostPort` when there's a colon).
3. Lower-case ASCII. Strip a trailing `.`, then a leading `www.`, but only when something with a dot remains, so `www.com` isn't turned into `com`.
4. Validate. It must be a valid IPv4 address (`netip.ParseAddr`, `Is4`), or 1 to 253 characters of `[a-z0-9.-]` whose labels are 1 to 63 characters, don't start or end with `-`, and aren't empty. Anything else, including non-ASCII, returns a `ValidationError` with the message from the spec.

**Shortcuts** pass `pages.host` (minus `www.`) or `pages.domain` through the same function. Stored hosts are already normalised, so this only strips `www.`. A stored international host, in whatever form the browser sent, then matches exactly.

### 3. Adding: one transaction in `Store.IgnoreSite(ctx, userID, input, now)`

1. Normalise the entry.
2. **Checks:**
   - load the user's entries;
   - if one covers the new entry, return a `ValidationError` naming it ("… is already covered by …");
   - collect the existing entries the new one covers;
   - if the count after replacing them would exceed 500, refuse.
3. Delete the covered entries, then insert the new one.
4. **Clear fetched details.** For pages the new entry covers, use `UPDATE page_fetch SET status='pending', attempts=0, next_at='', fetched_at=NULL, title='', description='', error=''`, then `DELETE FROM favicons WHERE user_id=? AND (host = ? OR substr(...)...)` for icons whose host it covers.
5. `indexPages(ctx, tx, userID, affectedIDs...)`, so search stops matching the removed details.
6. Return `IgnoreResult{Entry, Replaced []string, Pages int}` for the page's message.

Ignored pages stay `pending`, so they're skipped by the queue (Decision 4), not marked as failed. Removing the entry later leaves them due straight away. That's the "fetched again as if new" requirement, with no extra step.

**Removing:** `Store.UnignoreSite(ctx, userID, host)` deletes the row. `ErrNotFound` means the entry isn't the user's. The handler then calls `Worker.Nudge()` if fetching is on.

### 4. The fetcher and the Inbox respect the list

- **`Store.Due`** adds `AND NOT ` + `ignoredSQL` to its `WHERE`.
- **`Worker.process`** re-checks `Store.IsIgnored(ctx, userID, host)` just before requesting. A site ignored while its page was already in a fetched batch is then skipped without a request, and its row stays pending.
- **`FetchNow`** returns `ErrIgnored` for an ignored page. The handler shows the page with the note, and makes no request.
- **`saveToInbox`** checks `Pages.IsIgnored(ctx, userID, hostOf(url))` before calling `Titler.Title`. If the site is ignored, the title stays the URL and there's no wait.

### 5. Page fields and display

- **`Page.Ignored bool`** is added to `pageCols` as the `ignoredSQL` expression.
- **`page.html`:**
  - `{{if .Ignored}}` "Not fetched: on your ignore list (Ignored sites)" comes before the status cases, and **Fetch again** is hidden;
  - when not ignored, the **From the page** section offers "Ignore ⟨host⟩" and, if different, "Ignore ⟨domain⟩", as links to the confirmation page.
- **`domains.html`:** an **Ignore** link per row, and "Ignored sites" in the intro.
- **`pages.html`:** the sidebar's links line gains **Ignored sites**.

### 6. Routes, all under web auth (Cloudflare Access)

| Route | Does |
|---|---|
| `GET /ignored` | List: entries in name order with page counts (one grouped query); add form; any message from the last action |
| `POST /ignored` | Add (`site`); redirects to `/ignored` with the outcome (`?added=…&replaced=…` or `?error=…`); a validation error is re-rendered with status 400 and the input kept |
| `POST /ignored/remove` | Remove (`site`); redirects with `?removed=…` |
| `GET /ignored/confirm?site=…` | Confirmation: "Ignore mybank.com? It covers 3 of your pages." with a **Confirm** button (`POST /ignored`) and **Cancel** (back to where the user came from: `return`, restricted to a local path) |

**No JavaScript.** Confirming is a separate page rather than a `confirm()` dialog, which also works under the CSP. All forms are POST. CSRF protection is as for the other forms: Access, plus the same-site cookie the existing forms rely on.

### 7. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Subdomains covered; narrower entry; pasting a URL; not a host | `TestParseIgnoredSite`, `TestCovers` (Go and SQL against one table) | Unit, plus SQL on a real database: the two matchers must agree |
| Already covered; wider replaces narrower; limit | `TestIgnoreSite_Covered`, `TestIgnoreSite_ReplacesNarrower`, `TestIgnoreSite_Limit` | Store: the rules are in the transaction |
| Fetched details removed; notes stay | `TestIgnoreSite_ClearsFetched` (details, icon, search, notes, title, labels) | Store: one transaction across four tables |
| Removing fetches again | `TestUnignore_FetchesAgain` (worker with a fake fetcher) | Store and worker |
| Ignored site not fetched; skipped mid-batch | `TestWorker_SkipsIgnored`, `TestWorker_IgnoredMidBatch` | Worker with a fake fetcher: no request recorded |
| Ignored page: no Fetch again | `TestPageView_Ignored`, `TestFetchAgain_IgnoredRefused` | Web (`httptest`) |
| Inbox: ignored site saved without a title | `TestInbox_IgnoredSiteNotFetched` | Web, with the fake site: no call recorded, title is the URL |
| Managing the list | `TestIgnoredPage_AddRemove` | Web |
| Shortcuts confirm first; cancelled | `TestIgnoreShortcut_Confirm`, `TestIgnoreShortcut_FromDomains` | Web: the GET changes nothing; the POST does |
| Scoped to owner | `TestIgnoredSites_Scoped` | Store and web |
| Journey: ignore from a page view, see it on the list, remove it | Playwright `ignore.spec.ts` | One key journey (fetching is off in e2e, so it checks the list and the page note, not network effects) |

## Risks / Trade-offs

- **[Risk] Go and SQL disagree on "covered".** → One shared test table runs both.
- **[Risk] Adding a broad entry (`com`) clears a great deal.** → A single label is a valid entry, so this is allowed, but the confirmation and add messages state the page count. The add form shows "Ignored com: 2,345 pages" afterwards.
- **[Trade-off] Typed international names must be in `xn--` form.** → Keeps the code free of a new dependency, and the shortcuts cover the common case.
- **[Risk] A race:** an ignore lands while the worker is mid-request for that host. → The request already sent completes, but the re-check before every request (Decision 4) stops further ones. A result arriving after the ignore would put back details the ignore had just cleared, so `RecordFetch` skips pages that are now ignored, using the same `ignoredSQL` condition in its `INSERT … SELECT`.

## Migration Plan

Migration `0010_ignored_sites.sql` creates the empty table. There's no backfill. Rollback: an older binary ignores the table, and fetching resumes for all sites.
