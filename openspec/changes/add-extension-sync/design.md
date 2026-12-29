# Design

## Context

See proposal.md (Why). The extension has:
- **`map.ts`:** native tree to neutral roots.
- **`api.ts`:** `me`, `currentVersion`, `push`, each returning tagged results, with a 15-second timeout.
- **`backup.ts`:** one push attempt and its state.
- **`triggers.ts`:**
  - a 30-second debounce on bookmark changes;
  - only one sync runs at a time;
  - messages from the popup and options page;
  - at startup, only the badge is restored.
- **`browser.ts`:** a read-only adapter, the only file that touches `chrome.bookmarks`.

Server endpoints used: `GET /api/ext/tree` (`ETag` is the version, so `If-None-Match` can get 304), `PUT /api/ext/tree` (with base, 409 if stale) and `POST /api/ext/snapshots` (201, or 200 `saved:false`). The sync rules in `openspec/config.yaml` (Sync model) are constraints here.

## Goals / Non-Goals

**Goals:**
- Never lose anything unique: a replacement always follows a stored, or not needed, snapshot, and automatic apply happens only when the browser has nothing unpushed.
- Small, verified native changes that keep bookmark identity, so the browser's own features (favicons, Firefox tags and keywords) survive.
- All decisions in pure functions, tested with `node:test` against a realistic fake bookmark model.

**Non-Goals:**
- Merging local and remote edits. The model is last writer wins plus a choice.
- Detecting whether the browser's own sync is on. There's no API, so the extension only recommends turning it off.
- Syncing anything other than bookmarks (Firefox tags and keywords stay local and untouched).

## Decisions

### 1. Canonical tree and hash (`canonical.ts`)

- **`canonical(roots)`** rebuilds every node with a fixed key order and keeps only the fields that sync can reproduce: type, title, URL, children. **`added` is left out of comparisons.** Browsers don't let an extension set a bookmark's added date, so a bookmark WayMark creates always gets the current time. Including `added` would make every apply fail its own check, and make every browser look "changed". Pushes still send `added`, so History keeps the dates the browser reports.
- **`treeHash(roots)`** is the SHA-256 of that canonical JSON, computed with `crypto.subtle.digest`, which works in the browser and in Node.
- **The server's tree and the local tree go through the same function**, so "identical" means the same thing on both sides.
- **Consequence:** a bookmark WayMark creates in a browser carries the time it was created *there*. Unchanged and moved bookmarks keep their original dates.

The extension stores `synced: { version, hash }`, the last version it pushed or applied, plus its hash. **Changes waiting to be pushed** means `treeHash(map(local)) !== synced.hash`. No edit events are counted, so edits made while the extension was off are caught.

### 2. One sync attempt (`sync.ts`)

`runSync(deps, state, trigger)` returns the next state. The trigger is `change`, `focus`, `sync-now` or `choice:waymark`/`choice:mine`. It also returns a plan, if any, for the executor.

```
local = map(tree); lh = hash(local)
if trigger is a choice: handle choice (below)
if waiting-for-choice or key-rejected: stop
r = GET /api/ext/tree  (If-None-Match: synced.version, if any)
never synced?
  server v0            -> push without base, record
  hash(server) == lh   -> record server version              (identity)
  otherwise            -> waiting-for-choice(first-sync)
304 (nothing newer):
  dirty and trigger in {change, sync-now} -> push(base=synced.version)
       200 -> record;  409 (race) -> one more pass from the top
  otherwise -> nothing to do
newer version N:
  hash(server) == lh   -> record N                           (identity)
  not dirty            -> apply(server) -> verify -> record N
  dirty                -> waiting-for-choice(conflict)
```

Choices:
- **"Use WayMark's":**
  1. Get the current tree.
  2. `POST /api/ext/snapshots` with the reason from the waiting state and the *local* tree.
  3. Continue only on 201 or 200 `saved:false`; on any other answer, stay waiting and show the error.
  4. Apply, verify, record.
- **"Keep this browser's":** push with the server's current version as base, then record. A 409 here means yet another change arrived, so it goes back to the waiting state with the same choice.

**Focus doesn't push.** A focus check only pulls. Pushes stay tied to edits and "Sync now", which keeps the earlier "no automatic backups" decision. A browser that is dirty only because of edits made while the extension was off gets them pushed with its next edit or "Sync now".

### 3. Planning an apply (`plan.ts`, pure)

**Input:**
- the local native tree, with IDs;
- the target neutral roots, transformed for the browser first;
- the browser kind.

**For Chromium, the target is transformed before planning:**
- `menu`, if not empty, becomes a folder `{title: "Bookmarks Menu"}` appended to `other`;
- separators become bookmarks with the title `────────` and the URL `about:blank#waymark-separator`.

**Recognising the menu folder in Chromium:** the extension stores the native ID of the menu folder it created. When pulling and mapping (`map.ts`), a folder is treated as the menu root if it has that ID, or, as a fallback, if it's the **last** child of Other bookmarks and is titled "Bookmarks Menu". Separator stand-ins are recognised by URL in both browsers.

**Matching**, done per folder, top-down from the four roots:
1. **Within the same parent, in target order,** each target child takes the first unused local child of the same kind:
   - bookmarks by `url` and `title`, then by `url` alone, which becomes a title update;
   - folders by `title`;
   - separators by kind and order.
2. **Across folders,** target bookmarks still unmatched are looked up among *all* unmatched local bookmarks, by `url` and `title`, then by `url`. A hit becomes a **move**, which keeps the bookmark's identity, rather than a delete plus a create.
3. **Matched folders are recursed into.** Unmatched target items become **creates**, and unmatched local items become **removes** (`removeTree` for folders).

**Ordering:** the planner simulates each folder's child list. It first emits removes, then walks the target children in order, emitting `move(id, parent, i)` only when the item isn't already at index `i`, and `create(parent, i)` for new items. Created folders get a temporary reference that later operations resolve to the real ID.

**Output:** an ordered list of operations, `remove`, `update`, `move` and `create`. Root folders are never touched.

### 4. Executing (`apply.ts`)

- **Batches:** operations run in batches of 25, with `await new Promise(r => setTimeout(r, 0))` between batches, so the browser's event loop keeps running.
- **Own events ignored:** while applying, an `applying` flag makes the bookmark-change handler skip scheduling a push.
- **Verify:** after the last batch, map the tree again and compare its hash with the target's. If they match, record the version. If not, which can happen when the user edits during an apply or an operation fails, the status shows "Sync didn't complete", the version isn't recorded, and the next check tries again.
- **Adapter writes:** `browser.ts` gains `createBookmark`, `updateBookmark`, `moveBookmark` and `removeBookmark`/`removeTree`, plus `onFocusChanged`. The structural test changes from "no write calls anywhere" to "writes only in `browser.ts` and only called from `apply.ts`".

### 5. Triggers

- **Focus:** `windows.onFocusChanged` (ignoring `WINDOW_ID_NONE`) runs a `focus` sync if more than 5 minutes have passed since `lastCheckAt` (stored), and returns immediately.
- **Bookmark changes:** they still schedule the 30-second debounce alarm, unless the extension is applying.
- **Messages:**
  - `sync-now` (renamed from `backup-now`);
  - `choose-waymark` and `choose-mine` (replacing `backup-anyway`).
- **Old stored states:** an install upgraded from the backup-only release with `status: 'paused'` is treated as never synced, so it goes through first sync and the choice.

### 6. UI

- **Popup and options status block:** "Use WayMark's bookmarks" (primary) and "Keep this browser's" when waiting, plus **Sync now**.
- **Options:** a tip under Connection: "Turn off your browser's own bookmark sync for this profile: WayMark keeps your bookmarks in sync, and running both causes unnecessary prompts."
- **Badge:** `?` amber while waiting for a choice, `!` red on error, none otherwise.

## Test levels

| Spec / scenario | Level | Why |
|---|---|---|
| sync: coming back to the browser, switching windows quickly | node:test (`triggers.ts` focus throttle with a fake clock) | Timing logic; the event itself is the browser's |
| sync: nothing new | node:test (`runSync` with fake API returning 304) | |
| sync: edit while the extension was not running | node:test (`runSync`: hash differs from `synced.hash`) | |
| sync: another device added, restore reaches the browser | node:test (`runSync` + `plan` + executor on the fake model) + E2E (Sync now after another key pushes; restore in History, then Sync now) | Key journeys |
| sync: browser sync already copied | node:test (identity branch) | |
| sync: both sides changed, use WayMark's, keep this browser's, snapshot cannot be saved | node:test (`runSync` choice paths; snapshot failure leaves bookmarks untouched) + E2E (conflict, then Use WayMark's: snapshot listed in History, bookmarks replaced) | |
| sync: first browser, second browser, already identical | node:test + E2E (second-browser first sync, then Keep this browser's) | |
| sync: one bookmark moved | node:test (`plan`: exactly one `move`, identity kept) | Minimality is a planner property |
| sync: result is verified | node:test (executor with an edit injected between batches, so verify fails and nothing is recorded) | |
| sync: large apply | node:test (2,000 creates run in 80 batches with yields; no push scheduled during apply) | |
| sync: Firefox menu survives a Chromium round trip | node:test (transform, apply on fake Chromium, map back, equal) + E2E (menu and separator pushed via API appear as stand-ins in Chromium, and survive an unrelated edit and push) | |
| sync: tip shown | E2E (options page text) | |
| backup (modified): mapping stand-ins map back | node:test (`map.ts`) | |
| backup (modified): triggers, push base, failures, status | node:test (existing tests updated for "Sync now" and the new states) | |
| planner in general | node:test property test: 200 random tree pairs; after plan and execute on the fake model, `map(result)` equals the target, and unchanged items keep their IDs | Catches ordering and index bugs that examples miss |

The **fake bookmark model** (`test/fake-bookmarks.ts`) implements `getTree`, `create`, `update`, `move`, `remove` and `removeTree` with the browsers' index rules. Its key rule is that moving within the same parent uses the index *before* the item is removed, which Chromium and Firefox both follow. Its own tests compare its behaviour against recorded sequences.

## Risks / Trade-offs

- [The planner's index arithmetic is wrong for some trees] → The property test runs 200 random tree pairs against the fake model, and the result is always verified. A failed verify never records the version, so a bad apply can't spread to other devices.
- [The fake model differs from a real browser] → The E2E journeys run real Chromium, and the Firefox checklist covers Firefox. The fake model's index rule is documented, with its own tests.
- [The user edits bookmarks during an apply] → Verify fails, so nothing is recorded. The next check sees local changes and a newer version, and offers the choice. Nothing is lost.
- [Someone has their own folder named "Bookmarks Menu" in Chrome's Other bookmarks] → Only the stored ID, or the *last* folder with that exact title, counts as the menu. A user folder elsewhere stays an ordinary folder.
- [The browser's own sync is still on] → The identity check avoids false conflicts when the trees are equal. The options tip recommends turning it off.
- [Firefox tags and keywords] → Bookmark identity is kept for unchanged and moved items, so they survive. A bookmark WayMark *creates* has none.

## Migration Plan

Users reload the new extension build. Stored settings are kept. An existing `state.base` becomes `synced.version`, with `synced.hash` unknown. On the first sync after upgrading:
- if the local tree equals the server's current tree, the extension records it;
- otherwise, it offers the choice once.

No server migration is needed.
