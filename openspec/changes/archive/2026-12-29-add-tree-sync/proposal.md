# Proposal

## Why

Syncing the browser's native bookmark tree is WayMark's core job, and every later feature (labels, the Inbox folder, first-sync handling) builds on how a tree version is stored and how stale writes are refused. The server side comes first, so the snapshot format and the version check are settled and tested before the extension is written against them.

## What Changes

- Store each user's bookmark tree as whole-tree snapshots. Every accepted upload becomes a new numbered version, and all versions are kept.
- Define a browser-neutral snapshot format with four fixed roots (`toolbar`, `menu`, `other`, `mobile`) and three node types (folder, bookmark, separator), with validation and size limits.
- Extension API, authenticated by device key:
  - **Pull:** get the current tree and its version. A request whose version is still current gets "not modified" without a body.
  - **Push:** upload a tree together with the version it was based on.
    - A stale base is refused, and the response names the current version.
    - An upload identical to the current version creates no new version.
    - A user with no versions accepts an upload without a base.
- Record when each version was created and where it came from: the device key that pushed it, or a restore.
- Web view **History** page: list versions, view one version's tree, and restore an old version. Restoring creates a new version, so a restore can itself be undone.
- Out of scope: the browser extension itself, the first-sync prompt and its saved-but-not-current snapshot, the WayMark Inbox folder, labels, and pages.

## Capabilities

### New Capabilities

- `tree-sync`: the snapshot format and the extension API for pulling and pushing versions of a user's bookmark tree, including the version check.
- `tree-history`: viewing a user's tree versions in the web view and restoring an old one.

### Modified Capabilities

None. The sync API uses device keys exactly as `device-api-keys` already specifies.

## Impact

- **New code:**
  - a tree store in `internal/tree` (snapshot model, validation, canonical form, versions);
  - a `0003_tree_versions.sql` migration;
  - handlers for `GET` and `PUT /api/ext/tree`;
  - `/history` pages and their templates.
- **Internal change:** device-key authentication also makes the key's ID available to handlers, so each version can record its device. The behaviour defined in `device-api-keys` doesn't change.
- **Dependencies:** none new. Compression and hashing use `compress/gzip` and `crypto/sha256` from the standard library.
- **Storage:** every version is a full copy, compressed. Identical uploads are not stored. Growth is noted in the operations docs.
- **Docs:**
  - new `docs/sync-api.md` (API reference for the extension and other clients);
  - new `docs/history.md` (viewing and restoring versions);
  - links from `README.md`;
  - a storage note in `docs/operations.md`.
