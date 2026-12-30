# Proposal

## Why

A page in WayMark has a title, a fetched description and your notes, but nothing that shows what the page looked like or what it said. The server can't capture that itself: it sees a logged-out visitor's view and fetches no page text. The browser extension can. It sees the page as you do, can take a screenshot of it, and can extract its main text, which also makes pages searchable by their content.

## What Changes

- **Click capture from the popup.**
  - On a page that isn't bookmarked, **Save page** saves it to the WayMark Inbox and captures it. A sync starts straight away, so the bookmark arrives in the browser.
  - On a bookmarked page, **Update page** recaptures it, replacing the previous capture.
  - The popup also links to the page in WayMark.
  - A click works on any `http(s)` page, including ignored sites, because it's a deliberate action.
- **Automatic capture, off by default.** An options switch, **Capture bookmarked pages automatically**, asks for access to all sites when turned on and gives it back when turned off. While it's on, a bookmarked page without a capture is captured once when you visit it. It's never done:
  - in private windows;
  - on ignored sites;
  - on pages that aren't `http(s)`.

  The extension checks its own bookmarks before asking the server, so addresses that aren't bookmarked are never sent.
- **What a capture holds:**
  - the visible part of the page, as a 500 px wide image and a 160 px wide thumbnail, both made in the browser;
  - the page's main text, extracted with Mozilla's Readability, as plain text up to 200 KB;
  - the tab's title and Readability's excerpt;
  - whether it was taken by a click or automatically, and when.
- **The capture comes first:** a captured title and excerpt take the place of the server-fetched title and description, both where they're shown and in search. The favicon stays the server's.
- **Keeping pages: only notes keep a page whose bookmarks are gone.** Captures don't, whether saved by a click or taken automatically, and **tags no longer do either** (a change to the earlier rule). On upgrade, pages that were kept only for their tags are removed.
- **Search** covers captured text, weighted like notes, and shows a "Page text" snippet when it matches.
- **Web view:**
  - an 80 × 50 thumbnail beside each page in the Pages list and search results;
  - the 500 px image on the page view, with its date and "Saved by you" or "Captured automatically".
- **The ignore list** also removes automatic captures of a site when it's added. Click captures stay.
- **Permissions:**
  - the extension gains `scripting` and `activeTab`, neither of which shows an install warning;
  - its optional host access gains `http://*/*`, so the automatic switch covers `http` sites too.

  No new warning appears at install or update.

Out of scope:
- editing notes and tags in the popup (the next change);
- full-page screenshots;
- capturing PDFs and other non-HTML pages;
- keeping more than one capture per page.

## Capabilities

### New Capabilities

- `page-capture`:
  - what a capture holds;
  - click and automatic capture, and their permissions;
  - the capture API and its limits;
  - how captures are shown and replace fetched details.

### Modified Capabilities

- `pages`: "Pages without bookmarks keep only content". Only notes keep a page; tags and captures don't.
- `page-search`:
  - "What search covers" and "Results ordered by relevance": captured title, excerpt and text;
  - "Results show why they matched": a page-text snippet.
- `ignored-sites`: "Adding a site removes what was fetched from it". Automatic captures are removed too.

## Impact

- **Server:**
  - migration `0011` adds `page_captures` and recreates `page_search` with a `content` column (refilled at startup);
  - `internal/pages`: capture storage, `hasContent`, `indexPages`, display fields, the ignore-list clean-up;
  - `internal/web`: `POST /api/ext/captures`, `GET /api/ext/captures/needed`, the image routes, list and page-view templates.
- **Extension:**
  - `manifest.json` permissions;
  - `@mozilla/readability`, its first runtime dependency, vendored into the build;
  - new capture modules (image resizing, text extraction, automatic trigger);
  - popup and options UI;
  - `api.ts` and `browser.ts` additions, with fakes.
- **Tests:**
  - Go and `node:test`;
  - one Chromium Playwright journey;
  - new Firefox checklist steps.
- **Docs:**
  - new `docs/capture.md`;
  - `docs/extension.md`, `docs/pages.md`, `docs/search.md`, `docs/ignored-sites.md`, `docs/sync-api.md`;
  - the Firefox checklist;
  - a `README.md` link;
  - `docs/operations.md` for database size.
