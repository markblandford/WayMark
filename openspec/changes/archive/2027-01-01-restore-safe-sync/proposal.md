# Proposal

## Why

The server identifies a bookmark version only by its number. When a backup is restored, or the server is rebuilt, the numbers go backwards and are then reused, and browsers can't tell:

- **A browser with no unsynced changes silently takes the older bookmarks,** without saving a snapshot. If the server was rebuilt empty, it applies version 0 and **clears all of that browser's bookmarks**.
- **Reused numbers look current:** a browser that last synced the old version 10 gets "nothing new" once the server reaches a new version 10, and its next edit is accepted with base 10, **overwriting** everything other browsers saved since the restore.

Restoring a backup is a documented operation (`docs/deploy.md`), so it must not quietly lose bookmarks.

## What Changes

- **Every version gets a random tag** besides its number. Existing versions get one when the database is upgraded.
- **A version's identity is its number and tag** (written `10.3fa9c2d1e07b`):
  - the pull returns the tag, and the ETag is the identity, so "nothing new" (304) only matches the same number **and** tag;
  - a push gives its base as number and tag; a base whose tag doesn't match the current version's is refused with 409, like any stale base.
- **The server tells a browser whether it still knows the browser's last version:** a pull can name the version the browser last synced, and the response says whether that version, with that tag, is in the user's history.
- **The extension asks when WayMark's bookmarks were restored or reset.** When the browser's last-synced version is unknown to the server, or the number went backwards, and the bookmarks differ, it doesn't apply anything: it asks, as for a first sync, explaining that "WayMark's bookmarks were restored from a backup or reset since this browser last synced":
  - **Use WayMark's** saves a snapshot of the browser's bookmarks first, then applies;
  - **Keep this browser's** pushes them as a new version on top;
  - identical bookmarks are simply recorded, with no question.
- **Upgrading is gradual:** an extension that stored only a number keeps today's behaviour until its next successful sync records the tag, except that a version number going backwards always asks. Older extensions keep working against the new server (number-only bases are still accepted).
- **Unchanged:** restoring a version from History (it makes a new, higher version in the same history), Inbox saves from the web app, Android and iOS.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `tree-sync`: versions carry a tag; the version identity is number and tag for "nothing new" and for a push's base; a pull can report whether the device's last version is still in the history.
- `bookmark-sync`: the extension asks before taking WayMark's bookmarks when they were restored or reset, instead of applying them automatically.

## Impact

- **Database:** migration `0015_version_tags.sql` adds `tree_versions.tag`, filled with random values for existing versions; `user_version` becomes 15.
- **Server:** `tree.Store` creates a tag for every new version (pushes, Inbox saves, History restores) and can look up a version's tag; `GET /api/ext/tree` returns `tag`, uses `"N.tag"` as the ETag, and accepts `?synced=N.tag`, answering `syncedKnown`; `PUT /api/ext/tree` accepts `baseTag` and returns the new `tag`.
- **Extension:** `api.ts` (tags in pull and push), `sync.ts` (the stored `synced.tag`, the new reason `reset`, the check), `status.ts` (the message); the popup and options show the reset reason like a conflict.
- **Docs:** `docs/deploy.md` (what browsers do after a restore) and `docs/sync-api.md` (version identity, `syncedKnown`, `baseTag`).
- **Tests:** Go (migration, tags, ETag, stale-tag push, `syncedKnown`), extension `node:test` (backwards, reused number, unknown version, identical, old state), Playwright (a simulated restore makes the browser ask), and a manual backup-and-restore run.
