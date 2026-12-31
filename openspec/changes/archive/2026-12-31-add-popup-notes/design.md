# Design

## Context

- **`pages.Store.Save(ctx, userID, id, notes, tags)`** replaces a page's note and tags in one transaction, re-indexes search, and deletes the page if it isn't bookmarked and has no note left. `pages.ParseTags` and `MaxNotes` hold the rules.
- **The web form** (`page.html`) posts `notes` and `tags` to `POST /pages/{id}`. A validation error re-renders with the user's text.
- **The popup** (`popup.ts`) runs its capture section once on open, using `activeTab` for the tab's URL and `isBookmarked`. Its actions go through background messages.
- **The background** handles the capture message in `capture-actions.ts`, which already syncs and retries when the server has no page yet.
- **`api.ts`** returns tagged results; 404 is `rejected` and 409 is `stale`.
- **Popups close on any outside click.** `storage.local` is per extension and per browser profile.

## Goals / Non-Goals

**Goals:**
- One conflict rule for every place that saves a note or tags, enforced by the server.
- Popup logic that's browser-free and testable with `node:test`, like capture and the omnibox.

**Non-Goals:**
- Real-time collaboration.
- Automatic merging.
- Syncing drafts between browsers.

## Decisions

### 1. The edit count: `pages.edits`

- **Migration `0012`:** `ALTER TABLE pages ADD COLUMN edits INTEGER NOT NULL DEFAULT 0`.
- **`Save(ctx, userID, id, base int64, notes, tags)`:** the first statement is `UPDATE pages SET notes = ?, updated_at = ?, edits = edits + 1 WHERE user_id = ? AND id = ? AND edits = ?`. If no row is affected, it tells "no such page" (`ErrNotFound`) from "moved on" (`*ChangedError{Notes, Tags, Edits}`) with one read, in the same transaction. The rest stays as it is.
- **Only note and tag saves bump the count.** SyncTx, fetches and captures don't touch it, so a sync or a fetch never causes a false conflict.
- **Why a counter and not `updated_at`:** `updated_at` also changes on syncs, and timestamps can collide within a second.

### 2. The web form

- **The form** gets `<input type="hidden" name="edits" value="…">`. A missing or unparsable value counts as a conflict rather than skipping the check. A tab opened before the upgrade then shows the conflict screen instead of overwriting.
- **On `ChangedError`:**
  - status 409, re-rendering `page.html` with an error: "This page's note or tags were changed elsewhere since you opened it. The current version is shown below; your text is in the form. Merge them and save again.";
  - the **current** note and tags in a read-only block;
  - the form keeps the user's text, and its hidden `edits` is set to the **current** count, so the next save succeeds.

### 3. API (device keys, under `/api/ext/`)

| Route | Request | Responses |
|---|---|---|
| `GET /api/ext/pages?url=` | | `200 {"id","url","title","notes","tags":[...],"edits","bookmarked"}`; `404` if the owner has no page for the normalised URL |
| `PUT /api/ext/pages/{id}` | JSON `{"notes": "...", "tags": "a, b", "edits": N}`, at most 512 KiB (100,000 characters can be up to 400 KB of UTF-8) | `200 {"edits": N+1, "deleted": false}`; `400 {"error"}` (validation, same messages as the web view); `404`; `409 {"error":"changed","notes","tags","edits"}` |
| `GET /api/ext/tags` | | `200 {"tags":[...]}`, in name order |

Tags are sent as the typed string, so the server applies exactly the web's `ParseTags`. `deleted` stays in the response for completeness, but is always false for a bookmarked page, the only kind the popup edits.

### 4. The popup: `src/notes.ts` (browser-free) and `popup.ts`

**`loadNotes(deps, tab)`:**
1. `isBookmarked(url)`. If not bookmarked: `{state: 'not-bookmarked'}`.
2. `api.page(url)`.
3. On 404, `syncNow()` (the same awaited sync as **Update page**), then `api.page(url)` once more. If it's still 404: `{state: 'unavailable', note: 'WayMark doesn’t know this page yet. Try Sync now.'}`.
4. Otherwise merge with a draft (Decision 5) and return `{state: 'ready', page, draft?}`.

**`saveNotes(deps, pageId, url, base, notes, tags)`:**
- `ok`: delete the draft, then return `{kind: 'saved', edits}`.
- `409`: return `{kind: 'changed', current}`. The popup then shows the current note and tags above the fields, keeps the user's text and the draft, and sets `base` to the current count, so the next save succeeds after merging.
- `400`: return the message, keeping the text.
- unreachable: return the message, keeping the draft.

**`suggestTags(input, all)`:** returns up to 5 existing tags that start with (ignoring case) the text after the last comma, excluding tags already entered. They're shown as small buttons under the field; clicking one completes it. A `<datalist>` can't complete one item of a comma-separated list.

**Layout:** the note and tags section sits below "This page" in the popup HTML from the start, hidden only by state classes, never by being added later, so the popup has its size when it opens. The lesson came from the capture change. The textarea is 6 rows high and scrolls.

**When it runs:** `loadNotes` runs once when the popup opens, and again after **Save page** succeeds, so the fields appear for the page just saved.

### 5. Drafts

- **Storage:** `storage.local` key `drafts`, holding `{ [url]: {notes, tags, base, pageId, changedAt} }`.
- **Writing:** on every `input` event, debounced by 300 ms, the field values and the starting `base` are stored. Nothing is written if both equal WayMark's current values (an unchanged form isn't a draft).
- **On load:** drafts older than 30 days are removed first. A draft for the URL fills the fields and shows "Unsaved draft", with **Discard**, which restores WayMark's values and deletes the draft.
- **The draft's `base`:** it's the count from when the draft was started, not the current one. So saving an old draft over a newer edit is refused (spec scenario "Draft of a page changed since").
- **Keyed by the tab's URL as the browser reports it.** The server normalises it, so two equivalent URLs could keep two drafts. That's harmless.

### 6. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Two edits; save again after merging; a sync doesn't count | `TestSave_EditCountConflict`, `TestSave_SyncDoesNotBump` (store); `TestPageSave_Conflict` (web: 409, current shown, user text kept, new count in the form); `TestPageSave_MissingEditsIsConflict` | Store for the rule; web for the form |
| API: save, conflict, another user's page, not found, validation, tags | `TestAPIPageGet`, `TestAPIPagePut`, `TestAPIPagePut_Conflict`, `TestAPIPage_OtherUser404`, `TestAPIPagePut_TooLong`, `TestAPITags` | Web (`httptest`) with device keys |
| Note and tags in the popup; not bookmarked yet; too long | `notes.test.ts`: `loads a bookmarked page`, `not bookmarked: no fields`, `save sends the count`, `too long keeps the text` | `node:test` with a fake API |
| Tag suggestions | `notes.test.ts`: `suggests tags after the last comma` | Unit |
| Saving does not capture | `notes.test.ts` (no capture call recorded); `TestAPIPagePut` (capture unchanged) | Unit and web |
| Drafts: closed while typing, discard, old draft, draft of a page changed since | `notes.test.ts`: `keeps and restores a draft`, `discard restores WayMark's values`, `drops drafts after 30 days`, `old draft saved over a newer edit is refused` | Unit with fake storage and clock |
| Bookmark not synced yet | `notes.test.ts`: `syncs once when the page is unknown` | Unit |
| Journey: edit in the popup, see it on the web; edit on the web, then a conflicting popup save | Playwright `extension.spec.ts`: "popup edits a note, and conflicts are refused" | Chromium. The popup is opened as a page with `?tab=<id>` (a test-only override of the active tab, like the capture hook) |
| Both browsers by hand | Firefox checklist: edit, close and reopen (draft), discard, conflict with a web edit | Manual |

**The `?tab=` override:** `popup.ts` reads a `tab` query parameter only when `chrome.runtime.getManifest().host_permissions` includes `<all_urls>`, which is true only of the e2e build. In a real popup, the active tab is always the one used.

### 7. Sending bookmark changes after about 3 seconds

This was found during the Firefox check: waiting about 30 seconds, or pressing **Sync now**, before a new bookmark's note could be edited felt clumsy.

- **The 30 seconds came from `alarms`,** whose minimum delay is 30 seconds in Chromium.
- **A change now starts a plain 3-second timer** (`setTimeout`, restarted by each further change) and also sets the 30-second alarm. When the timer fires, it clears the alarm and syncs.
- **The timer is reliable:** browsers keep the background script alive for about 30 seconds after an event, so it fires before the script is suspended. If the script is suspended anyway, the alarm wakes it, so nothing is lost; that just takes the old 30 seconds.
- **Three seconds still batches a burst of edits** (renaming, moving, sorting) into one version.
- **Tests:** `triggers.test.ts` "a change is sent about 3 seconds later; the alarm is only a backup", with a manual timer.

The popup's fallback stays. It also reports progress ("Sending this bookmark to WayMark…") through `NotesDeps.progress`. On pages without a note to edit, the fields are hidden with `visibility: hidden`, not removed, so the popup keeps its size. The Playwright check that the popup sets up on open also asserts that.

## Risks / Trade-offs

- **[Risk] An old open web tab sends no count:** treated as a conflict, never an overwrite. The user sees the current note and their own text.
- **[Trade-off] Drafts are per browser:** a draft started in Firefox isn't seen in Chromium. That's intended, because drafts never leave the browser.
- **[Risk] Draft writes on every keystroke:** they're debounced to 300 ms, and `storage.local` handles small writes well.
- **[Risk] A popup can't show its own errors after it closes:** every save happens while the popup is open (no background work), so the result is always visible. If the popup is closed mid-save, the draft still holds the text.

## Migration Plan

Migration `0012` adds the column with 0 for every page. Web forms opened before the upgrade get a conflict on their first save (see Risks).

**Rollback:** an older binary ignores the column. Its saves don't bump the count, so a newer binary seeing the same count would allow a save that should have conflicted. That's acceptable for a rollback window.
