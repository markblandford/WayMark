# Proposal

## Why

A page currently knows only what its bookmark says: a title you or the browser chose, sometimes just the bare address for Inbox saves. Search, next, needs more to go on, and lists are easier to scan with each site's icon. The server can fetch a short public summary of every page, its title and description, plus the site's favicon, without the browser extension needing broad permissions. It covers pages saved from anywhere, including old bookmarks you never revisit.

## What Changes

- **A background fetcher** reads each new page once: its `<title>`, `description` (or `og:title`/`og:description`), and the site's favicon.
  - It's polite: one request at a time per site, an overall rate limit, a short timeout and a size cap.
  - A failed fetch is retried a few times, with growing gaps.
- **SSRF protection** on every request: only `http`/`https`; private, loopback, link-local and similar addresses are refused, checked on the actual connection (after DNS) and on every redirect; redirects, time and size are limited.
- **Favicons** are stored once per site per user, raster formats only (no SVG), size-limited, and served by WayMark itself.
- **Web view:**
  - the page view shows the fetched title and description, plus a **Fetch again** button;
  - the Pages list shows each site's icon and the description;
  - the bookmark's own title stays primary, and the fetched title is used when the bookmark has no real title.
- **Inbox:** a save without a title waits up to a few seconds for the page's real title, falling back to the address.
- **Lifecycle:** fetched details don't keep a page alive. Only what you add does. They're deleted with the page.
- **Off switch:** `WAYMARK_FETCH=off` disables all outbound fetching.
- Out of scope: page text (the capture step), extension changes, search (next).

## Capabilities

### New Capabilities

- `page-fetch`: fetching, storing and showing page titles, descriptions and favicons, safely and politely.

### Modified Capabilities

- `tree-inbox`: "Inbox input rules": a missing title is fetched first, then falls back to the address.
- `pages`: "Pages without bookmarks keep only content": states that only content the user adds counts, and fetched details don't.

## Impact

- **Code:**
  - new `internal/fetch` package (guarded HTTP client, HTML head parser, favicon fetch);
  - migration `0008_page_fetch.sql`;
  - a background worker started by `serve`;
  - the Inbox save path;
  - page view, Pages list, `GET /icons/{host}`, `POST /pages/{id}/fetch`.
- **Dependency:** `golang.org/x/net/html`, from the module already used for the Public Suffix List, for robust HTML parsing. No new module.
- **Configuration:** `WAYMARK_FETCH` (`on` by default, `off` to disable). The Playwright environment sets it to `off`, so tests make no outbound requests.
- **Network:** the server now makes outbound requests to bookmarked sites, as the config allows. Sites see the server's IP address and a `WayMark` user agent.
- **Docs:**
  - new `docs/fetching.md`;
  - `docs/deploy.md` (`WAYMARK_FETCH`, outbound access);
  - `docs/pages.md`;
  - `docs/inbox.md`;
  - a `README.md` link.
