# Design

## Context

- **The options page** (`options.html`, `options.ts`) has a Connection form (server, key, Save, Test connection), a tip about browser sync, Capture, and Sync (`renderStatus`, plus Sync now and the choice buttons).
- **`options-logic.ts`:**
  - `beginSave` validates, asks for the origin during the click, then saves;
  - `connectionMessage` turns `me()` into text.
- **Saving** sends `save-settings` to the background. `afterSettingsSaved` resets the sync state for a new origin.
- **Sync state:**
  - `synced` (version and hash) exists only after a successful sync;
  - `status: 'choice'` with `reason: 'first-sync'` is how a first sync asks today;
  - `choose-waymark` and `choose-mine` resolve it.
- **Helpers:** `mapTree(native)` gives `{ roots, bookmarks, folders, … }`, and `canonical(roots)` compares two trees.
- **The server's version metadata** (`tree.Version`) already has `Bookmarks`, `Folders`, `CreatedAt`, `DeviceName`, `InboxVia`, `RestoredFrom` and `RestoredFromSnapshot`. History uses these.

## Goals / Non-Goals

**Goals:**
- **Testable decisions:** every decision about what a step shows lives in a browser-free `setup.ts`, tested with `node:test`.
- **No new sync paths:** the first sync still goes through `runSync`, and its choice through the existing `choose-*` messages.

**Non-Goals:**
- A multi-screen wizard.
- Changing how sync itself works.
- Styling (the last change).

## Decisions

### 1. Step states: `setup.ts`

```ts
type SetupInput = {
  serverInput: string;            // the field's current value
  settings?: Settings;            // saved
  connected?: { email: string };  // last successful test for the saved settings
  browserSyncDone: boolean;       // the step-4 checkbox
  state: State;                   // sync state
};
type Step = 'server' | 'key' | 'save' | 'browser-sync' | 'first-sync';
type StepState = 'done' | 'current' | 'locked';
setupSteps(i): Record<Step, StepState> & { complete: boolean };
```

Rules:
- **`server`** is done when the field holds a valid address (`parseServerUrl`).
- **`key`** is done when settings are saved, or when the user has followed the step's link. The link and the key field are both available once `server` is done, because the key step is really "go and get one".
- **`save`** is done when `connected` matches the saved origin.
- **`browser-sync`** is done when ticked. It never locks `first-sync`.
- **`first-sync`** is done when `state.synced` exists for the saved origin. It becomes current once `save` is done.
- **`complete`** is true when `first-sync` is done. The page then shows the "Set up" summary, and the steps are collapsed into a `<details>` titled "Setup steps", so they can still be reviewed.

**`connected`** is stored in `storage.local` as `{ origin, email }`. `options.ts` sets it after a successful test, and clears it when the saved origin changes. That's how "changing the server restarts at step 3" happens: a new origin means `save` is no longer done, and `afterSettingsSaved` already clears `synced` for a new origin, so `first-sync` is undone too.

### 2. Automatic test after saving

In `options.ts`, after `beginSave` resolves with `ok`, the page sends `test-connection` straight away and shows `connectionMessage`. On success it stores `connected`. The separate **Test connection** button stays.

### 3. The first-sync preview

**`GET /api/ext/tree`** gains `"current"`:
- `null` when the user has no versions;
- otherwise `{"bookmarks": N, "folders": N, "createdAt": "…", "from": "…"}`.

`from` is the same wording History uses:
- the device's name for a push;
- `"WayMark (Inbox)"` for a web Inbox save;
- the device's name with `" (Inbox)"` for an API Inbox save;
- `"a restore"` for restores.

It comes from the version metadata, read in the same transaction as the tree. The field is additive: the existing pull code ignores unknown fields.

**`setup.ts` `firstSyncPreview(server, browser)`:**
- `server` is `{ current, roots }` from the pull, or `unreachable`;
- `browser` is `mapTree(await bookmarkTree())`.

It returns one of:
- `{ kind: 'empty', browserCount }`, where starting uploads;
- `{ kind: 'same', count }`, where starting records the version;
- `{ kind: 'choose', server: {count, from, at}, browserCount, suggest: 'waymark' | null }`;
- `{ kind: 'unreachable', message }`.

`suggest` is `'waymark'` when `browserCount * 2 < serverCount`. "Same" uses `canonical(mapped.roots) === canonical(server.roots)`, the same test sync uses, so the preview never says "same" when sync would ask.

**The step's form:** two radio buttons for **Use WayMark's bookmarks** and **Keep this browser's**, with the suggestion marked "(suggested)" and preselected, then a one-line explanation under each and **Start first sync**.

**Starting:**
1. Send `sync-now` and wait for the state.
2. If the state is `choice` with reason `first-sync`, send the chosen `choose-waymark` or `choose-mine`.
3. For `empty` and `same`, `sync-now` finishes the job by itself.

So the user decides once, before anything changes, and sync's own rules still apply. For example, "Use WayMark's" still saves a `first-sync` snapshot first.

### 4. Opening on install

`background.ts`: `chrome.runtime.onInstalled.addListener(({ reason }) => reason === 'install' && b.openOptions())`. This goes through a new `Browser.onInstalled(cb)` adapter, so `wire` stays testable: a fake fires `install` or `update`.

### 5. Page structure

`options.html`:
- `<section id="setup">` with an ordered list of five steps (`<li data-step="…" data-state="…">`), each with its own controls:
  1. **Server:** the server field.
  2. **Key:** an **Open the Devices page** link (`⟨origin⟩/devices?name=⟨browser name⟩`, opened in a new tab) and the key field.
  3. **Save:** **Save** and **Test connection**, with the message.
  4. **Browser sync:** the tip and the checkbox.
  5. **First sync:** the preview and the choice.
- `<section id="setup-done" hidden>`: "Set up ✓ Connected to … as …".
- Then **Capture** and **Sync**, unchanged.

States are shown with `data-state` and CSS: a done step shows ✓ and stays usable, and a locked step is dimmed with its controls disabled.

**The Devices page** accepts `?name=` to fill its name field. This is a small server template change. The browser's name comes from `navigator.userAgent` (Firefox or Chromium), plus a generic word, for example "Firefox on this computer".

### 6. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Guided steps (fresh install, browser sync doesn't block); folds away; different server | `setup.test.ts`: `setupSteps` across states | Unit: the rules are pure |
| Link to create a key | `setup.test.ts` (`devicesLink`), plus `TestDevices_NameFromQuery` (web) | Unit and web |
| Options open on install, not on update | `triggers.test.ts` or `background` wiring test with a fake `onInstalled` | Unit |
| Test the connection (tested after saving) | `options.test.ts` (`afterSave` runs the test and stores `connected`) | Unit |
| First sync shows both sides; WayMark empty; unreachable | `setup.test.ts`: `firstSyncPreview` cases | Unit |
| Suggests a choice; similar sizes | `setup.test.ts` | Unit |
| Recommend turning off browser sync (tip shown, marked done) | `setup.test.ts` (step state); Playwright | Unit and browser |
| `current` on the tree API | `TestAPITreeGet_Current` (none, push, web Inbox, restore) | Web |
| Journey: fresh options page to a first sync with the preview, choosing WayMark's | Playwright `extension.spec.ts` "guided setup to a first sync", with a fresh extension context so setup really starts empty | Chromium |
| Both browsers by hand | Firefox checklist setup steps rewritten | Manual |

**The Playwright journey needs a fresh context.** The existing extension tests share one profile that's already set up, so this journey launches its own persistent context. It runs first in the file and doesn't change the shared one.

## Risks / Trade-offs

- **[Risk] Storage says "connected" but the key was revoked since:** the "Set up" summary reflects the last test. Sync's own status (key not accepted) still shows below, and the popup opens Sync by itself.
- **[Trade-off] The checkbox can be ticked without doing anything:** that's intended. WayMark can't see the browser's sync settings, and the step is advice.
- **[Risk] The preview is out of date by the time the user starts:** for example, another device pushes in between. Sync decides with live data and still asks if needed. The preview is only a guide, and choosing in advance just answers that question.

## Migration Plan

Existing installs already have `synced`, so their options page opens straight into the "Set up" summary. `connected` is filled by the next test or save; until then, the summary says "Connected to ⟨server⟩" without the email. There's no server migration.
