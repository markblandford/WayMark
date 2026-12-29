# Proposal

## Why

Full sync will let the extension **replace** a browser's bookmarks with WayMark's: on first sync ("Use WayMark's bookmarks"), and when a conflict is resolved in WayMark's favour. Anything that existed only in that browser would be lost. The config requires the browser's tree to be saved first, as a snapshot that never becomes current. This server-side part comes first, so the extension change can rely on a tested contract, as with tree-sync before the extension.

## What Changes

- **Extension API:** devices can save a **snapshot** of a tree with a reason (`first-sync` or `conflict`).
  - It is validated exactly like a push.
  - It never becomes the current version and never affects the version check.
  - A snapshot identical to the current version is not stored, because it holds nothing unique.
- **Each snapshot records** when it was saved, by which device, why, and its bookmark and folder counts.
- **History web view:**
  - a new **Saved snapshots** section listing snapshots, with **View** and **Restore**;
  - restoring a snapshot creates a new current version, recorded as restored from that snapshot.
- **Version origins:** a version can now come from a device push, a restore of a version, or a restore of a snapshot.
- Out of scope: any extension change. The extension starts using snapshots in the next change (full sync).

## Capabilities

### New Capabilities

- `tree-snapshots`: saving, describing and scoping safety snapshots of a user's tree through the extension API.

### Modified Capabilities

- `tree-sync`: "Versions record their origin" adds "restored from a snapshot" as a third origin.
- `tree-history`:
  - "History list" shows the new origin;
  - new requirements list, view and restore snapshots.

## Impact

- **Code:**
  - a `0004_tree_snapshots.sql` migration: a new `tree_snapshots` table, and `tree_versions` rebuilt to allow the new origin;
  - snapshot functions in `internal/tree`;
  - `POST /api/ext/snapshots`;
  - History template and handlers.
- **Dependencies:** none new.
- **Docs:**
  - `docs/sync-api.md`: the snapshot endpoint;
  - `docs/history.md`: the Saved snapshots section;
  - `docs/operations.md`: snapshots in the storage estimate.
- **Compatibility:** existing versions, API calls and the extension behave exactly as before.
