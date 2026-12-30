# Proposal

## Why

Search now lives in WayMark's web view, but you usually look for a bookmark where you go to sites: the browser's address bar. A `wm` keyword makes your notes, tags, labels and fetched descriptions part of how you find a site, without opening WayMark first. The server API it needs, `GET /api/ext/search`, shipped with search.

## What Changes

- **The extension registers the address-bar keyword `wm`** in Chromium and Firefox. It needs no new site or API permission.
- **Suggestions as you type:** after `wm` and a space, the matching WayMark pages appear as suggestions, each with its title and address.
  - Choosing one opens the **bookmarked site**, in the current tab, a new tab or a background tab, as the browser's usual keys decide.
  - Pressing **Enter on what you typed** opens WayMark's search results for it.
- **When WayMark can't answer,** the first line says why, and Enter does what it says:
  - not set up: Enter opens the extension's options;
  - server unreachable or slow: Enter opens WayMark's search page anyway;
  - device key not accepted: Enter opens the options.
- **It never slows the browser:**
  - requests wait for a short pause in typing;
  - each request has a short timeout;
  - older answers are dropped;
  - none of this affects sync, its status or the badge.
- **Matching words are highlighted** in Chromium, using its suggestion markup. Firefox shows plain text, because it doesn't support that markup.
- **Firefox's data-collection declaration** gains search terms, because typed searches are sent to your WayMark server.

Out of scope:
- server changes;
- a search box in the popup;
- changing the keyword (the browsers don't let extensions offer that).

## Capabilities

### New Capabilities

- `address-bar-search`: searching WayMark pages from the browser's address bar through the extension:
  - the keyword;
  - suggestions;
  - what Enter and choosing a suggestion open;
  - messages when WayMark can't answer;
  - responsiveness limits.

### Modified Capabilities

(none)

## Impact

- **Extension:**
  - `manifest.json` gets the `omnibox` key;
  - `build.mjs` adds `searchTerms` to Firefox's data-collection list;
  - new `src/omnibox.ts` holds the logic, tested with a fake browser;
  - `browser.ts` gets omnibox, tab-opening and options-page adapters;
  - `api.ts` gets a `search` call;
  - `triggers.ts` or `background.ts` wires it up.
- **Tests:**
  - `node:test` for the logic;
  - one Chromium Playwright check;
  - new steps in the Firefox checklist.
- **Docs:**
  - `docs/extension.md`;
  - `docs/search.md`;
  - `docs/extension-firefox-checklist.md`.
- **No server, database or API changes.**
