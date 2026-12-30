# Design

## Context

See proposal.md (Why). Relevant existing code:
- `pages.SyncTx` creates and updates pages inside every version write.
- `pages.Store` reads pages for the web view.
- `tree.Store.SaveToInbox` builds the Inbox version, and it's called from the API and `/add` through `server.saveToInbox`.
- `serve` starts background work with `ctx` (the key cache refresher is the model).
- `golang.org/x/net` is already a dependency (`publicsuffix`); its `html` package is the HTML parser.
- Today the server's only outbound requests are for the Access signing keys.

## Goals / Non-Goals

**Goals:**
- Never reach a private network, even through DNS tricks or redirects. This is the property that matters most.
- No fetch blocks a request handler, except the deliberate, bounded Inbox title lookup and "Fetch again".
- All fetch rules testable offline, against `httptest` servers, with the address check injectable.

**Non-Goals:**
- Page text and readability extraction (the capture step), and screenshots.
- Charset conversion beyond UTF-8. Bytes that aren't valid UTF-8 are replaced, and titles from legacy encodings may show replacement characters. Converting would need `golang.org/x/text`, which isn't worth it yet.
- Respecting `robots.txt`. This is a single, user-requested fetch per bookmark, not a crawl. Revisit if a site objects.
- Refetching periodically. Details are fetched once, plus "Fetch again".

## Decisions

### 1. The guarded client (`internal/fetch`)

The address check happens **when connecting**, not when resolving names. `net.Dialer.Control` runs for each actual connection attempt with the IP being dialled. That means a name that resolves to a public address for the check and a private one for the connection (DNS rebinding) can't slip through, and every redirect's connection is checked too.

```go
dialer := &net.Dialer{Timeout: 5 * time.Second, Control: func(network, address string, _ syscall.RawConn) error {
    host, _, _ := net.SplitHostPort(address)
    if blocked(netip.MustParseAddr(host)) { return ErrBlocked }
    return nil
}}
```

`blocked` refuses:
- `IsLoopback`, `IsPrivate`, `IsLinkLocalUnicast`, `IsLinkLocalMulticast`, `IsMulticast`, `IsUnspecified`;
- `0.0.0.0/8`, `100.64.0.0/10` (carrier-grade NAT), `192.0.0.0/24`, `198.18.0.0/15`, `fc00::/7`, and IPv4-mapped IPv6 forms of all of these (`Unmap` first).

The client also has:
- **No proxy** (`Proxy: nil`), so a configured proxy can't bypass the check.
- **Redirects:** `CheckRedirect` allows at most 5, and only `http`/`https`.
- **Timeout:** `Timeout: 10s` for the whole request, including the body.
- **User agent:** `WayMark/1 (self-hosted bookmark manager)`.
- **Body limit:** `io.LimitReader(1 MiB)` for HTML, `100 KB` for icons.

Tests construct the client with `allowLoopback: true` (an unexported option set by `fetch.NewForTest`), so `httptest` servers work. There's a separate table-driven test for `blocked` and a test that the production client refuses `127.0.0.1`.

### 2. Parsing the head

The `golang.org/x/net/html` tokenizer reads from the limited body and stops at `<body>` or `</head>`. It collects:
- `<title>` text;
- `meta[name=description]`, `meta[property=og:title]` and `meta[property=og:description]`;
- `link[rel~=icon]` hrefs with their type and sizes.

Whitespace is collapsed, and results are cut to the length limits (title 1,000 characters, description 2,000). Relative icon hrefs are resolved against the final URL after redirects. Only `text/html` and `application/xhtml+xml` content types are parsed.

Using a tokenizer rather than a full DOM parse means streaming, no tree, and stopping early.

### 3. Favicons

The candidate is the first `link rel=icon` or `shortcut icon`, preferring PNG and the size closest to 32 px. If there's none, `/favicon.ico` on the final host.
- **The type is checked from the bytes, not the header:** `http.DetectContentType` must say `image/png`, `image/x-icon`, `image/gif` or `image/jpeg`. SVG is never stored, even when it's offered as the only icon.
- **Size:** at most 100 KB.
- **Stored once per user per host** (`favicons(user_id, host, content_type, data, fetched_at)`), so a host's icon is fetched once, not once per page.
- **Served at** `GET /icons/{host}`, scoped to the signed-in user, with `Cache-Control: private, max-age=86400`, `X-Content-Type-Options: nosniff` and the stored content type. Unknown hosts get 404.
- **Images use `width=16 height=16`.**

### 4. Schema (`0008_page_fetch.sql`)

```sql
CREATE TABLE page_fetch (
    page_id     INTEGER PRIMARY KEY REFERENCES pages (id) ON DELETE CASCADE,
    status      TEXT NOT NULL CHECK (status IN ('pending', 'ok', 'failed', 'refused')),
    attempts    INTEGER NOT NULL DEFAULT 0,
    next_at     TEXT NOT NULL,           -- when it is due (RFC 3339)
    fetched_at  TEXT,
    title       TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    error       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX page_fetch_due ON page_fetch (status, next_at);
CREATE TABLE favicons (
    user_id      INTEGER NOT NULL REFERENCES users (id),
    host         TEXT NOT NULL,
    content_type TEXT NOT NULL,
    data         BLOB NOT NULL,
    fetched_at   TEXT NOT NULL,
    PRIMARY KEY (user_id, host)
);
INSERT INTO page_fetch (page_id, status, next_at) SELECT id, 'pending', '' FROM pages;
```

- **`ON DELETE CASCADE`** removes fetched details with their page, which satisfies the modified lifecycle requirement. `pages.hasContent` is unchanged: notes and tags only.
- **`SyncTx`** inserts a `pending` row for each newly created page (`INSERT OR IGNORE`).
- **Favicons:** fetched once per user and host, and kept while any of that user's pages is on the host.

### 5. The worker

`fetch.Worker.Run(ctx)` is started by `serve` unless `WAYMARK_FETCH=off`. It wakes when nudged (after a version write) or every 30 seconds.
1. It selects due rows: `pending`, or `failed` with fewer than 3 attempts and `next_at` passed, at most 20 at a time, oldest first.
2. It processes them with 4 goroutines, holding a per-host lock so there's one request per host at a time. A token bucket (`time.Ticker`, 500 ms) limits it to 2 requests per second overall.
3. Outcomes:
   - **ok:** store the title and description, and fetch the favicon if the host has none;
   - **refused** (blocked address, 4xx, not HTML, not http/https): no retry;
   - **failed** (network error, 5xx, timeout): `attempts++`, `next_at = now + 1m × 10^attempts`, so 10 minutes, then 100 minutes, then it stops after the third attempt.
4. Results are written in short transactions, never while a request is in flight.

The nudge is a non-blocking send on a buffered channel, which is Go's idiomatic "wake up if you're asleep". `tree.Store` takes an optional `func()` called after committing a version.

### 6. Display rules

`pages.Page` gains `FetchedTitle`, `Description`, `FetchStatus`, `HasIcon`.

- **Display title:** the bookmark title, unless it's empty or equals the page's URL or key, in which case it's the fetched title if there is one. One function, `DisplayTitle()`, is used by the list, the page view and Browse.
- **Pages list:** each row shows the icon, then the title, with the description below it in smaller text, truncated by CSS.
- **Page view:**
  - a **Fetched** section with the title, the description, and the status in words (not yet / fetched on … / couldn't be fetched: reason);
  - a **Fetch again** button, which posts to `/pages/{id}/fetch`, fetches synchronously with the 10-second timeout, and redirects back with a message.

### 7. Inbox titles

`server.saveToInbox`: if the normalised title is empty (before it would default to the URL) and fetching is on, it calls `fetcher.Title(ctx with a 5-second timeout, url)` **before** the database transaction. No lock is held while waiting. Any error or timeout falls back to the URL.

The fetched description isn't stored at this point: the new page gets a `pending` fetch row like any other, and the worker fills in details shortly after.

### 8. Configuration

`config.Serve.Fetch bool`, read from `WAYMARK_FETCH` (`off` or `false` disables it; anything else, or unset, enables it).
- **Playwright's `webServer` sets `WAYMARK_FETCH=off`,** so the test suite never makes outbound requests.
- **Go handler tests** use a fake fetcher interface (`Titler`), or `fetch.NewForTest` against `httptest`.

## Test levels

| Spec / scenario | Level | Why |
|---|---|---|
| new bookmark gets details | Unit (`fetch.Page` against an `httptest` page; worker run once over a temp database) | Fetch and store, offline |
| not an HTML page | Unit | Content-type rule |
| internal address, name resolving to loopback | Unit (`blocked` table; production client refuses `127.0.0.1` and `localhost`) | The core safety property |
| redirect into the private network | Unit (test server redirects to `127.0.0.1` with the production guard; refused) | |
| slow or huge response | Unit (handler that sleeps past the timeout, using a short test timeout; 2 MiB body is truncated) | |
| temporary error and retries | Unit (worker with fake clock: 503 three times leads to `failed`; 404 leads to `refused` immediately) | |
| fetch again | Handler (`POST /pages/{id}/fetch` with a test fetcher) | |
| icon shown, SVG refused | Unit (favicon rules) + Handler (`/icons/{host}`, scoped, content type) | |
| bookmark saved without a real title | Unit (`DisplayTitle`) + Handler (list) | |
| fetching off | Unit (config) + Handler (no worker; Inbox uses URL; no button) | |
| inbox: title fetched for an untitled save; fallback | Handler (fake titler returns "Go Blog" / times out) | |
| pages (modified): fetched details do not keep a page | Unit (`SyncTx`: a page with only fetched data is deleted, its `page_fetch` row cascades) | |
| politeness: per-host serial, rate | Unit (worker with a recording test server: never two in flight for one host) | |

## Risks / Trade-offs

- [SSRF via a dialling path the check misses] → The check is in `Dialer.Control` for every connection, and there's no proxy; tests cover direct addresses, redirects and names that resolve to loopback.
- [Server IP exposure and site load] → A polite rate, one fetch per page, and the off switch. Documented in `deploy.md`.
- [Sites that block bots or need JavaScript] → They get `refused` or an empty title, and the bookmark title stays. "Fetch again" lets you retry.
- [Legacy charsets garble titles] → Accepted for now (see Non-Goals).
- [Inbox saves are slower, up to 5 seconds, when no title is given] → Only for untitled saves. The API and form explain it in the docs.

## Migration Plan

Migration 0008 creates the tables and queues every existing page as `pending`. After deployment, the worker works through them at 2 per second. With `WAYMARK_FETCH=off` nothing is fetched, and the rows just wait. Rolling back to the previous image ignores the new tables.
