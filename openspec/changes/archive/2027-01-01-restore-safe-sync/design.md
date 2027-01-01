# Design

## Context

- **Versions** (`tree_versions`, primary key `(user_id, version)`) are created in one place, `tree.Store`'s insert in `store.go`, used by pushes, Inbox saves and History restores. The number is `current + 1`.
- **The API:**
  - `GET /api/ext/tree` sends `ETag: "N"` and answers 304 when `If-None-Match` names the current number;
  - `PUT /api/ext/tree` takes `{base, roots}` and accepts it when `base == current` (`Store.Push`), else 409 `{current}`.
- **The extension** (`sync.ts`) stores `synced: {version, hash}`. A check pulls with `If-None-Match: "<synced.version>"`, then:
  - identical trees: record;
  - not dirty: **apply** the server's tree (even version 0's empty tree);
  - dirty: ask `conflict`.

  Choices: `choose-waymark` (snapshot with reason, then apply) and `choose-mine` (push on top of the current version). Reasons are `first-sync` and `conflict`; `status.ts` explains each.
- **Snapshots:** `tree_snapshots.reason` has a CHECK of `first-sync` or `conflict`.
- **A restore from backup** puts back an older database: the history is cut at some version N, and later numbers are created again with different contents.

## Goals / Non-Goals

**Goals:**
- No browser loses bookmarks, or overwrites other browsers', because WayMark's history was restored or rebuilt.
- Old extensions keep working against the new server, and the new extension against old stored state.

**Non-Goals:**
- Detecting a restore on the server or showing it in the web app.
- Changing History restores, which are new versions in the same history.

## Decisions

### 1. A random tag per version

Migration `0015_version_tags.sql`:

```sql
ALTER TABLE tree_versions ADD COLUMN tag TEXT NOT NULL DEFAULT '';
UPDATE tree_versions SET tag = lower(hex(randomblob(6)));
```

- The insert in `store.go` sets `tag` to 12 lowercase hex characters from `crypto/rand` (6 bytes). `Store` gains `CurrentID(ctx, userID) (Version ID: number and tag)`, `Known(ctx, userID, number, tag) bool`, and `Push` takes the base as a number plus an optional tag.
- **Why random rather than a hash of the tree:** the tag only has to tell apart two versions with the same number. A content hash would make two histories that happen to reach the same tree look identical (harmless, but not needed), and would tie the tag to the tree's canonical form. Random is simpler and can't collide in practice (48 bits per user per number).
- **Why a tag rather than a server "epoch":** an epoch stored in the database would be restored along with the backup, so it wouldn't change. Tags on new versions always differ from the ones browsers saw before the restore.

### 2. The API

- **Identity** is written `N.tag`; version 0 (no versions) is `0` with an empty tag.
- **`GET /api/ext/tree`:**
  - response JSON gains `"tag"`; `ETag: "N.tag"`;
  - 304 only when `If-None-Match` lists exactly `"N.tag"` of the current version. An old extension sending `"N"` gets the full tree (one extra download, then it behaves as before);
  - new optional query `?synced=N.tag`: the response gains `"syncedKnown": true|false`, true when the user's history has version N **with that tag**. With `?synced` and a 304, the browser's version is the current one, so it's known by definition.
- **`PUT /api/ext/tree`:** the body may add `"baseTag"`. With `baseTag`, the push is accepted only when both match the current version; without it, as before (number only). The response gains `"tag"`; the 409 body gains `"currentTag"`.
- **Why a separate field, not a string base:** `base` stays a number, so the existing validation and older extensions are untouched.

### 3. The extension

- `synced` becomes `{version, tag?, hash}`; `record` stores the tag from the pull or push response.
- `pull(have?)` sends `If-None-Match: "N.tag"` when a tag is known (`"N"` otherwise) and `?synced=N.tag`; it returns `tag` and `syncedKnown`.
- `push(base, roots)` sends `baseTag` when the base has a tag.
- **The check,** after "identical: record" and before "not dirty: apply":

  ```ts
  const reset = server.version < synced.version || (synced.tag !== undefined && server.syncedKnown === false);
  if (reset) return ask('reset');
  ```

  A lower number always asks, so even an install that stored only a number (and the "rebuilt empty" case, version 0) can't apply backwards. Identical trees were already recorded just before, so they never ask.
- **The `reset` reason:**
  - `status.ts`: "WayMark's bookmarks were restored from a backup or reset since this browser last synced.", with the same two choices and their explanations;
  - `choose-waymark` sends the snapshot with reason `conflict` (the server's snapshot reasons are unchanged, so no table rebuild); History shows it as saved before replacing this browser's bookmarks, which is what happened;
  - `choose-mine` is unchanged: it pushes on top of the current version (now with its tag).
- **Why not reuse `first-sync`:** the first-sync preview lives in the options page's setup steps, which are already done for this install; the popup and options' status already offer the choice for `conflict`, and `reset` uses the same path with its own explanation.

### 4. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| Versions have a tag | `TestMigrate_0015VersionTags` (existing rows get distinct 12-character tags; `user_version` 15); `tree` store tests (each new version, including Inbox saves and History restores, gets a new tag) | DB and unit |
| Not modified only for the same number and tag | `TestTreeGet_ETagHasTag` (304 for `"7.tag"`; full tree for `"7"` and for `"7.other"`) | Web |
| A push's base includes the tag | `TestTreePut_BaseTag` (matching: 200 with new tag; wrong tag: 409 with `currentTag`; number only: accepted as before) | Web |
| Say whether a device's last version is still known | `TestTreeGet_SyncedKnown` (known; unknown after deleting later versions and re-pushing to the same number; version 0 after deleting all) | Web: deleting rows in the test database reproduces a restore exactly |
| A backup was restored; rebuilt empty; saved since | `sync.test.ts` with `FakeServer` gaining tags and a `restore(n)` that cuts its history (asks `reset`, browser unchanged; version 0 asks; a later number with an unknown tag asks) | Unit, with the fake browser and server |
| Restoring in History is not a reset | `sync.test.ts`: a History-style restore (new higher version, known history) applies as before | Unit |
| Choosing after a restore; identical | `sync.test.ts` (`choose-waymark` snapshots then applies; `choose-mine` pushes on top; identical records) | Unit |
| Installs that stored only a number | `sync.test.ts` (state without a tag: a newer version applies and records the tag; a lower number asks) | Unit |
| The message | `status.test.ts` (`reset` headline and explanation) | Unit |
| End to end | Playwright `extension.spec.ts`: sync, then cut the server's history with `node:sqlite` on the e2e database (delete the user's versions above N), "Sync now": the popup asks, and the browser's bookmarks are unchanged | Browser: the real server, extension and badge |
| A real restore | Manual: back up, add bookmarks, restore with the `deploy.md` commands, and check each browser asks | Manual: Docker volumes can't run here |

## Risks / Trade-offs

- **[Risk] Old extensions after a restore.** They still have the old behaviour until updated: the docs say to update the extension before restoring. Their pushes by number alone are still accepted, as now.
- **[Trade-off] One extra full download** per old-extension check, because its `If-None-Match: "N"` no longer matches. It goes away when the extension is updated.
- **[Risk] A browser asks after a History restore.** It can't: a History restore is a new, higher version in the same history, so the browser's version stays known. Covered by a test.
- **[Trade-off] Snapshots after a reset are labelled as conflicts.** Avoids rebuilding `tree_snapshots` for a label; the snapshot itself is identical.

## Migration Plan

Migration 15 adds and fills the tag column at startup. Deploy the server first: old extensions keep working. Then update the extensions; each records its tag at its next sync. Rolling back the server: the previous build ignores the column, and new extensions then see no `tag` or `syncedKnown` in responses, so they fall back to number-only behaviour (a lower number still asks).
