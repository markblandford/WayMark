# Proposal

## Why

The extension only backs up today. A restore in History, or a change made in another browser, never reaches this browser. Full sync completes WayMark's core promise ("keeps your bookmarks in sync across browsers"), using the server pieces now in place: versions with a stale-base check, `ETag` pulls, and safety snapshots before anything local is replaced.

## What Changes

- **Pull and apply.** The extension checks for a newer version when a browser window gains focus (at most every 5 minutes), before each push, and on **Sync now**. It applies the newer version to the browser's bookmarks automatically when nothing local would be lost.
- **Changes waiting to be pushed** are detected by comparing the browser's tree with the last synced one. Edits made while the extension wasn't running are included.
- **Identical trees are never a conflict.** If the browser already matches the server's newer version, for example because the browser's own sync copied it, the extension just records it.
- **Conflicts and first sync** ask "Use WayMark's bookmarks" (the default) or "Keep this browser's". Choosing WayMark's saves a safety snapshot first, and replaces the bookmarks only once the server has stored the snapshot or said it wasn't needed.
- **Minimal, verified apply:**
  - matching existing bookmarks keep their identity;
  - moves are moves, renames are updates, and only missing items are removed;
  - changes are made in small batches, and the extension's own bookmark events are ignored;
  - the result is checked against the version afterwards.
- **Chromium stand-ins** for what Chromium lacks:
  - a "Bookmarks Menu" folder at the end of Other bookmarks for the `menu` root;
  - "────────" bookmarks pointing to `about:blank#waymark-separator` for separators.

  Both map back on push, so nothing is lost on a round trip.
- **The options page recommends** turning off the browser's own bookmark sync.
- **BREAKING (behaviour):** the extension now **changes** the browser's bookmarks. "Back up now" becomes **Sync now**. The backup-only pause and "Back up this browser anyway" are replaced by the conflict choice.

## Capabilities

### New Capabilities

- `bookmark-sync`: checking for newer versions, deciding between automatic apply, identity and conflict, first sync, minimal and responsive apply, Chromium stand-ins, and the browser-sync recommendation.

### Modified Capabilities

- `bookmark-backup`:
  - **Modified:** mapping (stand-ins map back), push triggers ("Sync now", not while a choice is waiting), first push (follows first sync), failure reporting (retries at the next check) and status (a "waiting for your choice" state).
  - **Removed:** "Never change the browser's bookmarks" and "Pause on conflict".

## Impact

- **Extension:**
  - new `sync.ts` (decision logic), `plan.ts` (apply planner), `apply.ts` (batched executor) and `canonical.ts` (tree hash);
  - the adapter gains bookmark write methods and window focus events;
  - `triggers.ts` gains the focus throttle and the choice messages;
  - the popup and options page gain the choice buttons and the tip.
- **No server changes.** It uses the existing `GET` and `PUT /api/ext/tree` and `POST /api/ext/snapshots`.
- **Tests:**
  - `node:test` for the planner, using a fake in-memory bookmark model that behaves like the browsers, the sync decisions and the triggers;
  - Playwright journeys rewritten for sync;
  - the Firefox checklist rewritten.
- **Docs:**
  - `docs/extension.md` rewritten for sync;
  - `docs/history.md`: a restore now reaches browsers;
  - `docs/extension-firefox-checklist.md`;
  - the `README.md` link text.
- **No new dependencies.** Hashing uses the browser's built-in `crypto.subtle`.
