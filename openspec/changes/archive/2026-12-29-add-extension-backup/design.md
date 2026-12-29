# Design

## Context

See proposal.md (Why). The server side exists and is unchanged:
- `GET /api/ext/me` returns the key's owner.
- `GET` and `PUT /api/ext/tree` read and write the tree. A push sends `{base?, roots}` and gets back 200 `{version, changed}`, 409 `{current}`, 400, 413 or 401 (`docs/sync-api.md`).

There is no extension code yet. Node 26 is installed and runs TypeScript files directly (type stripping), so `node:test` can test `.ts` sources with no extra runner. Playwright (in `/e2e`) already builds and starts a dev server on `127.0.0.1:18090`.

## Goals / Non-Goals

**Goals:**
- One TypeScript codebase, plain `tsc`, no bundler, no runtime dependencies.
- All decision logic (mapping, scheduling decisions, what to do with each server answer) in pure functions tested with `node:test`, with the browser behind a thin adapter.
- Read-only by construction: the adapter offers no way to write bookmarks.

**Non-Goals:**
- Writing to the browser's bookmarks, merging, or the first-sync prompt.
- Store listing, Firefox signing, auto-update.
- Timed or start-up backups (decided: backups happen only after bookmark changes or on request). The 30-second debounce is a constant.

## Decisions

### 1. Layout and build

```
extension/
  package.json            scripts: build, test, typecheck, lint:firefox, run:firefox
  tsconfig.json
  build.mjs               tsc output + static files -> dist/chromium, dist/firefox
  manifest.json           shared manifest; build.mjs adds the per-browser parts
  src/
    browser.ts            adapter: the only file that touches chrome.*
    map.ts                native tree -> neutral roots (pure)
    api.ts                WayMark client: me, currentVersion, push (takes fetch; 15 s timeout)
    settings.ts           URL/key validation, origin pattern (pure)
    backup.ts             runBackup(): one attempt, returns the next state (pure + injected deps)
    status.ts             status model, badge text/colour, messages (pure)
    background.ts         wiring: listeners, alarms, messages, single-flight
    options.ts/.html, popup.ts/.html, ui.css
  test/*.test.ts
  icons/                  16/32/48/128 px PNGs
```

- **Sources import with `.ts` extensions.** `tsc` rewrites them to `.js` (`rewriteRelativeImportExtensions`), so Node runs the tests from source and browsers load the compiled output.
- **`erasableSyntaxOnly`** keeps the sources free of `enum`/`namespace`, which Node's type stripping can't run.
- **`build.mjs`** (about 60 lines, no dependencies):
  1. runs `tsc`;
  2. copies HTML, CSS and icons;
  3. writes each `manifest.json` from the shared one plus the browser's own keys.

  `npm run build -- --e2e` also writes `dist/chromium-e2e` (see decision 8).

Per-browser manifest differences:

| | Chromium | Firefox |
|---|---|---|
| Background | `"service_worker": "background.js", "type": "module"` | `"scripts": ["background.js"], "type": "module"` |
| Extra | | `browser_specific_settings.gecko`: `id` `waymark@waymark.invalid` (a placeholder; change it before signing), `strict_min_version` `142.0` (the first version with `data_collection_permissions`) |

Shared: `"manifest_version": 3`, `permissions: ["bookmarks", "storage", "alarms"]`, `optional_host_permissions: ["https://*/*", "http://localhost/*", "http://127.0.0.1/*"]`, an `action` with the popup, and `options_ui`.

Both browsers provide the promise-based `chrome.*` namespace in MV3, so there's no `webextension-polyfill`. `@types/chrome` supplies the types.

### 2. The adapter (read-only by construction)

```ts
export interface Browser {
  bookmarkTree(): Promise<NativeNode[]>;            // chrome.bookmarks.getTree()
  onBookmarksChanged(cb: () => void): void;         // created/changed/moved/removed/reordered, import end
  storage: { get<T>(k: string): Promise<T | undefined>; set(k: string, v: unknown): Promise<void> };
  setBadge(text: string, colour: string): Promise<void>;
  hasOrigin(pattern: string): Promise<boolean>;      // chrome.permissions.contains
  requestOrigin(pattern: string): Promise<boolean>;  // chrome.permissions.request (needs a click)
  fetch: typeof fetch;
}
```

There is no `create`, `update`, `move` or `remove`. Only `browser.ts` references `chrome.bookmarks`, and a test greps the compiled output to prove no other file does, and that no bookmark write method appears anywhere. Together these back the "never change the browser's bookmarks" requirement with something stronger than code review.

- **Storage is `chrome.storage.local`**, which stays on this install. Settings never go to `storage.sync`.
- **Change notifications pause during imports.** While Chrome imports bookmarks (`onImportBegan`), change events are ignored. Import end (`onImportEnded`) counts as one change.

### 3. Mapping

Roots are recognised by their fixed IDs, which both browsers have used for years. Chrome's newer `folderType` field is the fallback.

| Browser | Native root | Neutral |
|---|---|---|
| Chromium | id `1` / `bookmarks-bar` | `toolbar` |
| Chromium | id `2` / `other` | `other` |
| Chromium | id `3` / `mobile` | `mobile` |
| Firefox | `toolbar_____` | `toolbar` |
| Firefox | `menu________` | `menu` |
| Firefox | `unfiled_____` | `other` |
| Firefox | `mobile______` | `mobile` |

- **Any other top-level folder** (for example Chrome's enterprise "managed bookmarks") is skipped, and its title is added to `warnings`.
- **Node type:** Firefox gives `type` (`bookmark`, `folder`, `separator`). For Chromium, a node with a `url` is a bookmark and anything else is a folder.
- **`dateAdded`** (milliseconds) becomes an RFC 3339 `added` value.
- **Server limits:** mapping does no limit checks of its own. A 400 from the server is reported as is, so the extension can never drift from what the server accepts.

### 4. One backup attempt

`runBackup(deps, state, { force })` returns the next `State`. `State` is stored under one key:

```ts
type State = {
  base?: number;                       // last version pushed or confirmed
  status: 'unconfigured' | 'ok' | 'paused' | 'key-rejected' | 'error';
  reason?: 'changed-elsewhere' | 'existing-bookmarks';
  message?: string;                    // server or network message for 'error'
  lastBackupAt?: string; version?: number; bookmarks?: number; folders?: number;
  warnings?: string[];
};
```

1. If there are no settings, the status is `unconfigured` and no request is sent.
2. If the status is `paused` or `key-rejected` and the attempt isn't forced, do nothing.
3. Map the tree. When forced, `base` comes from `GET /api/ext/tree` (that response's `version`). Otherwise it's `state.base`, left out if undefined.
4. `PUT /api/ext/tree`, then act on the answer:

| Answer | Next state |
|---|---|
| 200 | `ok`, `base` and `version` from the response, counts updated, `lastBackupAt` = now |
| 409 | `paused`; the reason is `existing-bookmarks` if `base` was undefined, otherwise `changed-elsewhere` |
| 401 | `key-rejected` |
| 400 / 413 | `error`, showing the server's `error` text |
| network error / 5xx / timeout | `error`; no retry is scheduled. The next bookmark change or "Back up now" tries again |

**Every request** passes `signal: AbortSignal.timeout(15_000)` to `fetch`. `AbortSignal.timeout` is a standard web API, so no timer bookkeeping is needed. An abort surfaces as a `TimeoutError`, which `api.ts` reports as "The server did not respond within 15 seconds". Requests and mapping are asynchronous and run only in the background script, so a slow server never blocks a browser window. The options and popup pages wait on messages, never on the network directly, except for Test connection, which also uses the timeout.

`background.ts` keeps one in-flight promise. A trigger during a run marks "run again once finished" rather than starting a second run. Saving settings resets `paused`, `key-rejected` and `error` to a fresh state, and clears `base` if the server URL changed.

### 5. Triggers

The service worker can be stopped at any time, so `setTimeout` isn't reliable. The only timed step is the debounce, and it uses `chrome.alarms`:
- **Bookmark change:** `alarms.create('backup-soon', { delayInMinutes: 0.5 })`. Re-creating an alarm with the same name replaces it, which is the debounce.
- **Popup and options buttons** send `runtime.sendMessage`: `{ type: 'backup-now' }`, `{ type: 'backup-anyway' }` (forced) or `{ type: 'status' }`.

### 6. Settings and access

- **URL validation** with `new URL()`: `https:`, or `http:` with host `localhost` or `127.0.0.1`. The path is ignored, and the origin is stored.
- **Key validation:** `/^wm_[A-Za-z0-9_-]{43}$/`, the same shape the server issues.
- **Saving** calls `requestOrigin(origin + '/*')` from the click handler. Both browsers only show the permission prompt during a user gesture. A refusal means nothing is saved.
- **"Test connection"** calls `GET /api/ext/me` and shows:
  - 200: "Connected as <email>";
  - 401: "Key not accepted…";
  - fetch failure: "Couldn't reach <origin>".
- **No CORS changes are needed.** With a granted host permission, extension pages and the background script can fetch the server cross-origin.

### 7. Status display

`status.ts` turns `State` into the text and badge:

| State | Badge | Text |
|---|---|---|
| `ok` | none | "Up to date" plus time, version and counts |
| `paused` | `II`, amber | "Bookmarks were changed elsewhere (for example a restore in History)" or "WayMark already has bookmarks for this account", with a "Back up this browser anyway" button |
| `key-rejected` | `!`, red | "Your device key was not accepted. Create a new one on the Devices page and save it here." |
| `error` | `!`, red | The message |
| `unconfigured` | none | "Not set up" plus a link to options |

### 8. Testing approach

- **`node:test`** (`npm test` runs `node --test test/`) covers `map.ts`, `settings.ts`, `backup.ts` with fake deps, `status.ts`, and the read-only grep.
- **Playwright:**
  - `e2e/tests/extension.spec.ts` launches Chromium with `launchPersistentContext` and `--load-extension=extension/dist/chromium-e2e`.
  - **Why a separate e2e build:** an automated browser can't click the permission prompt. The e2e build therefore declares `host_permissions: ["http://127.0.0.1/*"]` at install, so the options page finds access already granted and doesn't prompt.
  - Bookmarks are created in the test by evaluating `chrome.bookmarks.create` in the extension's service worker, so the test does the writing, not the extension.
  - The Playwright config builds the extension before the run.
- **Firefox** gets a manual checklist (`docs/extension-firefox-checklist.md`) run with `npx web-ext run --source-dir dist/firefox`, plus `web-ext lint` in the task list.

## Test levels

| Spec / scenario | Level | Why |
|---|---|---|
| setup: valid settings saved, insecure URL, malformed key | node:test (`settings.ts`) + E2E (valid save) | Validation is pure; E2E proves the page wiring |
| setup: user grants access | E2E (pre-granted in the e2e build) + Firefox checklist (real prompt) | The prompt can't be automated; Firefox shows it for real |
| setup: user declines access | node:test (options save flow with a fake `requestOrigin` returning false) + Firefox checklist | Decline path is logic; the real prompt is manual |
| setup: working key, revoked key, unreachable | node:test (`api.ts` and the message mapping, with fake fetch) + E2E (working key) | Error mapping is pure; E2E proves a real call |
| backup: Chromium tree, Firefox separators, unknown root | node:test (`map.ts` with recorded native trees from each browser) | Fixed native shapes; fast and exhaustive |
| backup: local unchanged after conflict | node:test (adapter has no write API; grep of `dist/`) + E2E (bookmark count unchanged after a pause) | Structural guarantee plus one real check |
| backup: several quick edits | node:test (trigger logic: every change re-creates the same `backup-soon` alarm with a 0.5-minute delay) | Alarm timing is the browser's job; we test that we ask correctly |
| backup: browser starts without changes | node:test (`background.ts` wiring registers no `onStartup`/`onInstalled` backup and no periodic alarm; checked against a fake adapter) | The absence of a trigger is easiest to prove where triggers are registered |
| backup: not configured | node:test (`runBackup` sends no request) | |
| backup: first backup, later backup, nothing changed | node:test (`runBackup` with fake API) + E2E (first backup creates a version) | |
| backup: restored elsewhere, back up anyway, new install meets existing | node:test (`runBackup` 409 handling and forced base) + E2E (restore in History, then pause, then back up anyway) | Key journey crossing web view and extension |
| backup: key revoked, server down | node:test (`runBackup` 401 and network error) | |
| backup: server hangs | node:test (`api.ts` with a fake fetch that never resolves until aborted; the test passes a short timeout through the same option) | Proves the abort path without waiting 15 real seconds |
| backup: healthy status | node:test (`status.ts`) + E2E (popup text after backup) | |

## Risks / Trade-offs

- [Firefox release builds drop unsigned extensions on restart] → Documented. For permanent use, back up from a Chromium browser, or use Firefox Developer Edition or Nightly with signing disabled, until a signing change.
- [The browser's own bookmark sync (Chrome Sync, Firefox Sync) is also active] → Harmless for a one-way backup: WayMark just records whatever the browser has. The full-sync change must address it.
- [The root IDs could change in a future browser version] → Mapping also checks `folderType` in Chromium. Unknown roots are skipped with a visible warning rather than silently lost.
- [The MV3 service worker is stopped while idle] → All timing uses `chrome.alarms` and all state is in `storage.local`, so nothing depends on the worker staying alive.
- [Changes made while the extension isn't running are missed until the next change] → For example, edits made by the browser's own sync before the extension starts, or a backup that failed while offline. They're captured by the next bookmark change or "Back up now", because every backup sends the whole tree. The popup's last-backup time makes a stale backup visible.
- [Two installs both backing up] → The first push wins and the second pauses. That's visible and deliberate (decision made in exploration).

## Open Questions

- The Firefox add-on ID is a placeholder until signing is planned. It doesn't affect this change's behaviour.
- **When the extension pulls** is now decided in `openspec/config.yaml` (Sync model): focus-triggered checks and automatic apply when clean, built in the full-sync change. This change never pulls, except to read the current version number for "Back up this browser anyway". Its thin handlers, single-flight and timeout already follow the config's "never hang the browser" rules.
