# Tasks

Test names below are Go test functions or Playwright titles. Write each test before or with the code it covers.

Docs updated by this change (each written in the group that introduces what it describes; every command added to a doc is run as written):
- `docs/fetching.md` (new): what is fetched, when, the safety rules, favicons, Fetch again, turning it off
- `docs/deploy.md`: `WAYMARK_FETCH` and the outbound access the server now needs
- `docs/pages.md`: fetched title, description and icon on pages; they don't keep a page alive
- `docs/inbox.md`: untitled saves fetch the title first
- `README.md`: link to `docs/fetching.md`

No extension changes and no Firefox checklist.

## 1. Guarded fetching

- [x] 1.1 Add `internal/fetch` with the guarded client (dialer `Control` check, no proxy, redirect and time limits, user agent) and `blocked`, with table-driven `TestBlocked` (all ranges, IPv4-mapped IPv6, public addresses allowed), `TestClient_RefusesLoopbackAndPrivate` (`127.0.0.1`, `localhost`, `192.168.x`), `TestClient_RedirectIntoPrivateRefused`, `TestClient_TooManyRedirects`, and `TestClient_Timeout`
- [x] 1.2 Add the head parser (`golang.org/x/net/html` tokenizer, stop at body, `og:` fallbacks, whitespace, length limits, relative icon links) with `TestParseHead` (cases: title and description, `og:` only, missing both, entities, huge head truncated at 1 MiB, non-HTML refused) and `fetch.Page` with `TestPage_NotHTML`
- [x] 1.3 Add favicon fetching (link candidates, `/favicon.ico` fallback, content sniffing, 100 KB limit, SVG refused) with `TestFavicon_PNGFromLink`, `TestFavicon_FallbackICO`, `TestFavicon_SVGRefused`, and `TestFavicon_TooLarge`

## 2. Storage and worker

- [x] 2.1 Add migration `0008_page_fetch.sql` (tables, index, existing pages queued); update the migration tests (user_version 8); queue new pages in `SyncTx` with `TestSync_QueuesNewPagesForFetch` and `TestSync_FetchedDetailsDoNotKeepPage` (cascade)
- [x] 2.2 Implement `fetch.Worker` (due query, 4 workers with per-host locks, 2 per second, outcomes, backoff, nudge) with `TestWorker_StoresDetailsAndIcon`, `TestWorker_RetriesThenFails` (fake clock: 503 ×3), `TestWorker_RefusedNotRetried` (404 and blocked address), `TestWorker_OneRequestPerHost`, and `TestWorker_IconFetchedOncePerHost`
- [x] 2.3 Add `FetchedTitle`, `Description`, `FetchStatus`, `HasIcon` and `DisplayTitle()` to pages (list and get) with `TestDisplayTitle` and `TestList_IncludesFetchedDetails`

## 3. Server wiring and web view

- [x] 3.1 Add `WAYMARK_FETCH` to config with `TestLoad_FetchSwitch`; start the worker in `serve` (nudged after version writes) unless off
- [x] 3.2 Add `GET /icons/{host}` and icons plus descriptions on the Pages list, with `TestIcons_ServedScopedAndTyped` and `TestPagesList_ShowsIconAndDescription`
- [x] 3.3 Add the page view's Fetched section and `POST /pages/{id}/fetch`, with `TestPageView_FetchedSection`, `TestFetchAgain_UpdatesDetails`, `TestFetchAgain_OtherUser404`, and `TestFetchAgain_HiddenWhenOff`
- [x] 3.4 Fetch Inbox titles (5 s, before the transaction) with `TestInbox_TitleFetchedWhenMissing`, `TestInbox_TitleFallbackOnTimeout`, and `TestInbox_NoFetchWhenOff`; set `WAYMARK_FETCH=off` in the Playwright `webServer` env, and verify the full Playwright suite still passes in the sandbox (web project)

## 4. Docs and integration

- [x] 4.1 Write `docs/fetching.md`, update `docs/deploy.md`, `docs/pages.md` and `docs/inbox.md`, and link from `README.md`. Verify by running a dev build with fetching on and bookmarking a public page (`https://example.com/`): the page gets its fetched title; Fetch again works; a bookmark of `http://127.0.0.1:…` is refused; with `WAYMARK_FETCH=off` nothing is fetched. (A local test site can't be used: the fetcher refuses loopback addresses by design.) Also check every link resolves
- [x] 4.2 Integration check:
  - run `gofmt` and `go vet` (both builds), all Go tests (both builds, and with `-race`), the extension tests, and the full Playwright suite (via the user script);
  - re-run the commands in `docs/fetching.md`.

  Verify everything passes.

## Workflow follow-up

- Archive the change, which creates `openspec/specs/page-fetch` and updates `tree-inbox` and `pages`.
- Then update `openspec/config.yaml`:
  - "Content and screenshots": the server fetches title, description and favicon (built, `specs/page-fetch`); page text with capture;
  - "Pages, labels, search": content that keeps a page is only what the user adds; fetched details never do.
