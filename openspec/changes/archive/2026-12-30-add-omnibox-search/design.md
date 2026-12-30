# Design

## Context

- **The extension** (`/extension`) keeps every browser API in `src/browser.ts`, behind the `Browser` interface. Logic modules take a `Browser` and are tested with `test/fake-browser.ts`.
- **`src/api.ts`** returns tagged results (`ok`, `unauthorized`, `rejected`, `unreachable`). It uses `AbortSignal.timeout`, with 15 seconds as the default for sync.
- **Settings** (`{origin, key}`) are in `storage.local` under `settings`. Sync state is under `state`, where `key-rejected` means the key was refused during sync. `triggers.ts` wires the background.
- **`build.mjs`** builds the per-browser manifests from `manifest.json`. Firefox declares `data_collection_permissions.required: ['bookmarksInfo']`.
- **The server** already has `GET /api/ext/search?q=&limit=`, returning `{results:[{id,url,title,domain,description,bookmarked}]}`, with a 400 for a bad limit and a 401 for a bad key.
- **The omnibox API is the same in both browsers:** `omnibox.onInputChanged(text, suggest)`, `omnibox.setDefaultSuggestion({description})`, and `omnibox.onInputEntered(text, disposition)`, where `disposition` is `currentTab`, `newForegroundTab` or `newBackgroundTab`. The one difference is that Chromium parses `description` as XML (`<match>`, `<url>`, `<dim>`), while Firefox shows it as plain text.

## Goals / Non-Goals

**Goals:**
- All the behaviour lives in one browser-free module, so `node:test` covers every scenario except the browser registering the keyword.

**Non-Goals:**
- Caching results between keystrokes.
- Offline search.
- Showing notes or tags in suggestions (the line is too short; WayMark's results page shows them).

## Decisions

### 1. `src/omnibox.ts`: a small state machine behind injected effects

```ts
makeOmnibox(deps: {
  settings(): Promise<Settings | undefined>;
  syncState(): Promise<StoredState | undefined>;          // read only
  search(s: Settings, q: string, signal: AbortSignal): Promise<Result<Hit[]>>;
  markup: boolean;                                        // Chromium: XML descriptions
  setDefault(description: string): void;
  open(url: string, disposition: Disposition): void;
  openOptions(): void;
  setTimeout / clearTimeout                               // injected for tests
}) => { inputChanged(text, suggest), inputEntered(text, disposition), inputStarted() }
```

- **`inputChanged`:**
  1. Sets a "Searching WayMark…" default line right away, so the browser never waits.
  2. Restarts a 150 ms debounce timer.
  3. When the timer fires, aborts any running request, bumps a sequence number and calls `search` with a 2-second `AbortSignal.timeout`, combined with the abort controller through `AbortSignal.any`.
  4. Ignores an answer whose sequence number is no longer current.
- **The last offered set:** the module remembers the URLs it suggested for the current text.
- **`inputEntered(text, disposition)`:**
  - if `text` is one of the offered URLs, the user chose a suggestion: open that URL;
  - otherwise act on the current state's Enter action: open the options, or open `origin + '/pages' + (q ? '?q=' + encodeURIComponent(q) : '')`.

  Comparing against the last offered set means a URL the user typed is still treated as a search, as the spec requires.
- **The Enter action per state:**

  | State | Default line | Enter |
  |---|---|---|
  | Not set up (no settings) | "WayMark isn't set up – press Enter to open its options" | Options |
  | Key rejected (401 now, or sync state `key-rejected`) | "WayMark didn't accept this browser's device key – press Enter to open options" | Options |
  | Unreachable, timeout, 5xx or `rejected` | "WayMark couldn't be reached – press Enter to search in WayMark" | Search page |
  | Results | "Search WayMark for "…"" | Search page |
  | No results | "No WayMark pages match "…" – press Enter to search in WayMark" | Search page |
  | Empty text | "Search your WayMark pages" | `/pages` |

  These lines aren't stored and never touch sync. A sync state of `key-rejected` is only read, to skip a request that's bound to fail.
- **No setting changes needed:** settings are read on every search, so a change in the options takes effect straight away.

**Why a state machine with injected timers rather than wiring it directly in `browser.ts`:** debounce, dropping old answers and Enter routing are where the bugs would be, and they can only be tested deterministically with fake timers and a fake search.

### 2. Suggestion text: escape, then highlight (Chromium only)

- **`content`** is the page's URL, which is what `inputEntered` receives when a suggestion is chosen.
- **`description`:**
  - with `markup`, it's `escapeXml(title)` with each word starting with a query word wrapped in `<match>`, followed by ` <dim>–</dim> <url>escapeXml(url)</url>`. The query words are folded the same way as on the server: lower case, and accents stripped with `normalize('NFD')` and the combining marks removed;
  - without markup (Firefox), it's `title + ' – ' + url`.
- **Escaping:** `escapeXml` escapes `& < > " '`. An unescaped `&` in Chromium makes the whole suggestion list fail to show, so `escapeXml` is applied before any tag is added, and is tested on hostile titles.
- **Duplicates:** Chromium drops a suggestion whose `content` equals the typed text, and needs unique contents. Results are de-duplicated by URL, which the server already guarantees per user.

### 3. API and adapter additions

- **`api.ts`:** `search(q, limit, signal)` returns `Result<Hit[]>`, reusing `call()`. `call` learns to take an extra signal, combined with its own timeout.
- **`browser.ts`:** `omnibox: { onInputStarted, onInputChanged, onInputEntered, setDefaultSuggestion }`, plus `openTab(url, disposition)` and `openOptions()` (`runtime.openOptionsPage`):
  - `currentTab` uses `tabs.update({url})`, which needs no `tabs` permission to set a URL;
  - the other dispositions use `tabs.create({url, active: disposition === 'newForegroundTab'})`.
- **`markup`** is detected in the adapter. `runtime.getBrowserInfo` only exists in Firefox, so its absence means Chromium markup.
- **`fake-browser.ts`** gets matching fakes that record calls, plus helpers to fire the omnibox events.

### 4. Manifest

- **The base `manifest.json`** gets `"omnibox": { "keyword": "wm" }`. It isn't a permission and doesn't prompt.
- **The Firefox manifest:** `data_collection_permissions.required` becomes `['bookmarksInfo', 'searchTerms']`. Typed searches leave the browser for the user's server, just as bookmarks already do. While the add-on is loaded temporarily, this has no effect on users, and a signed release would show it in the install prompt.
- **A test checks the result:** `test/manifest.test.ts` asserts the built manifests have the keyword, unchanged `permissions` and `optional_host_permissions`, and the Firefox data list.

### 5. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Keyword available; no new site or API access | `manifest.test.ts`; Playwright `omnibox is registered and suggests pages` | Unit on the built manifests. The browser registering the keyword can only be seen in a real browser |
| Suggestions while typing; markup stays text | `omnibox.test.ts`: `suggests title and address`, `escapes markup`, `plain text without markup`, `highlights matching words`; Playwright check | Unit with a fake search. Playwright calls the real server through the worker's exported test hook (below) |
| Choosing a suggestion: current or new tab | `omnibox.test.ts`: `chosen suggestion opens the site with its disposition` | Unit: `inputEntered` with each disposition |
| Enter searches in WayMark; a typed address isn't opened | `omnibox.test.ts`: `enter opens WayMark search`, `empty text opens pages`, `typed URL is searched, not opened` | Unit |
| Explaining when WayMark can't answer (4 scenarios) | `omnibox.test.ts`: `not set up`, `key rejected`, `unreachable and timeout`, `no matches` | Unit, with a fake search returning each result |
| Never slows the browser (fast typing, late answer, sync untouched) | `omnibox.test.ts`: `debounces typing`, `drops late answers`, `leaves sync state and badge alone` | Unit with fake timers. The fake browser records storage writes and badges |
| Both browsers, real address bar | Firefox checklist steps, and the same steps run once in Chromium by hand | Manual: no automation drives a real address bar |

**The test hook:** `background.ts` keeps the omnibox handler reachable as `globalThis.waymarkOmnibox`, inside the extension's own context only. Playwright's `sw.evaluate` drives `inputChanged`, so the check covers the real fetch to the real server.

## Risks / Trade-offs

- **[Risk] Chromium's description XML rejects bad input,** and the list silently disappears. → Escaping comes first, has its own tests, and titles with `&`, `<` and quotes appear in a test.
- **[Risk] The MV3 service worker sleeps.** Chromium wakes it for omnibox events; a cold start adds latency to the first suggestion only. → Acceptable. The default line shows straight away.
- **[Trade-off] Keyword conflicts:** if another extension or search engine uses `wm`, the browser picks one. → Document it. The keyword is fixed by the manifest.
- **[Risk] Every query is sent to the server** as you type. → Debounced. It goes only to the user's own server over the already-granted origin, and the server doesn't log search queries.

## Migration Plan

There's no data migration. Reloading the extension or updating it adds the keyword. Rollback means installing the previous build.
