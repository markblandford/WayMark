# Design

## Context

See proposal.md (Why). This builds on the tree-sync code:
- `internal/tree` has the snapshot model (`Roots`, strict decoding, validation, canonical form, hash, counts) and the version store. Every write takes the write lock at `BEGIN`.
- `tree_versions` has `CHECK ((api_key_id IS NULL) <> (restored_from IS NULL))`: a version comes from exactly one of a device or a version restore.
- History pages are in `internal/web/history.go`. A version view reuses the recursive `nodes` template.
- `auth.DeviceFrom(ctx)` gives the device key ID on `/api/ext/*`.

## Goals / Non-Goals

**Goals:**
- Snapshots are completely separate from the version sequence: they never become current, never get a version number, and never cause or need a 409.
- Restoring a snapshot reuses the existing restore path and the "identical means no new version" rule.

**Non-Goals:**
- Pruning snapshots (all are kept, like versions).
- Deleting snapshots from the web view.
- Any extension change.

## Decisions

### 1. Separate table, and `tree_versions` rebuilt

```sql
CREATE TABLE tree_snapshots (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id),
    created_at TEXT    NOT NULL,
    api_key_id INTEGER NOT NULL REFERENCES api_keys (id),
    reason     TEXT    NOT NULL CHECK (reason IN ('first-sync', 'conflict')),
    hash       BLOB    NOT NULL,
    bookmarks  INTEGER NOT NULL,
    folders    INTEGER NOT NULL,
    tree_gz    BLOB    NOT NULL
);
CREATE INDEX tree_snapshots_user ON tree_snapshots (user_id, id);
```

A version now has a third possible origin, `restored_from_snapshot` (`REFERENCES tree_snapshots(id)`), and the CHECK becomes "exactly one of the three is set":

```sql
CHECK ((api_key_id IS NOT NULL) + (restored_from IS NOT NULL) + (restored_from_snapshot IS NOT NULL) = 1)
```

In SQL, a comparison is 0 or 1, so the sum counts the non-null origins.

**Why rebuild the table:** SQLite can't change a `CHECK` constraint in place. The documented way is to create the new table, copy the rows, drop the old one and rename. Migration 0004 does that inside its transaction. Nothing references `tree_versions`, so dropping it is safe with foreign keys on.

- **Alternative 1:** leave the CHECK as it is and record a snapshot restore as `restored_from = NULL, api_key_id = <snapshot's key>`. That disguises a restore as a push, so History would show it as coming from the device. Rejected.
- **Alternative 2:** store snapshots as rows in `tree_versions` with a "not current" flag. Every "latest version" query would then need to filter, and the version-check code would get riskier. Rejected.

### 2. Store functions (`internal/tree`)

```go
type Reason string // "first-sync" or "conflict"

func (s *Store) SaveSnapshot(ctx, userID, keyID int64, reason Reason, roots Roots) (id int64, saved bool, err error)
func (s *Store) Snapshots(ctx, userID int64) ([]Snapshot, error)              // newest first
func (s *Store) SnapshotInfo(ctx, userID, id int64) (Snapshot, error)          // ErrNotFound if not the user's
func (s *Store) GetSnapshot(ctx, userID, id int64) (Roots, error)
func (s *Store) RestoreSnapshot(ctx, userID, id int64) (version int64, changed bool, err error)
```

- **`SaveSnapshot`** runs in a transaction, like `Push`. It reads the latest version's hash. If the snapshot's canonical hash equals it, the result is `saved=false` and nothing is written. Otherwise it inserts.
- **`RestoreSnapshot`** shares `insert` with `Restore`, passing the snapshot origin instead of a version origin.
- **`Version`** gains `RestoredFromSnapshot int64` and `SnapshotDevice string`. The list query joins `tree_snapshots` and then `api_keys`, so the device name survives revocation (keys are never deleted).

### 3. API: `POST /api/ext/snapshots`

Request: `{"reason": "first-sync" | "conflict", "roots": {...}}`.

- It uses the same `MaxBytesReader` (10 MiB), JSON-only and strict-decoding rules as the tree push.
- Unknown fields, including `base`, are refused.
- A new `tree.DecodeSnapshot` sits next to `DecodePush` and shares the roots decoding and validation.

| Response | When |
|---|---|
| `201 {"id": 12, "saved": true}` | Stored |
| `200 {"saved": false, "current": 7}` | Identical to the current version, so nothing stored |
| `400 {"error": ...}` | Invalid tree, or a reason other than `first-sync` or `conflict` |
| `413`, `415`, `401` | As for pushes |

**POST, because it creates a new resource each time.** The ID lets the extension refer to the snapshot later, for example in its status ("your previous bookmarks were saved").

### 4. History pages

| Route | Page |
|---|---|
| `GET /history` | Existing versions table, then (only if any) **Saved snapshots**: saved time, device, reason in words, counts, View, Restore |
| `GET /history/snapshots/{id}` | Read-only tree, using the same `nodes` template as versions; heading "Snapshot from <device>" |
| `POST /history/snapshots/{id}/restore` | 303 to `/history?restored=N&snapshot=ID`, or `/history?current=1`; 404 if not the user's |

The notice after a snapshot restore reads "Restored the snapshot from <device> as version N", followed by the same note about browsers pausing as for version restores.

Reasons in words:
- `first-sync`: "before using WayMark's bookmarks on first sync";
- `conflict`: "before resolving a conflict in WayMark's favour".

## Test levels

Unit = Go `testing` with a real temp SQLite file, no HTTP. Handler = `httptest` with real SQLite and the fake Access server. No extension or e2e changes: snapshots aren't used by any client yet, so a Playwright journey would only repeat the handler tests. The extension change will add the end-to-end journey that creates one.

| Spec / scenario | Level | Why |
|---|---|---|
| snapshots: snapshot before replacing | Unit (store) + Handler (201, current unchanged) | Store logic plus the response contract |
| snapshots: does not interfere with the version check | Unit (store: save, then push with old base) + Handler | The key safety property |
| snapshots: invalid snapshot | Unit (`DecodeSnapshot`, table-driven) + Handler (400, 413, no rows) | |
| snapshots: nothing unique, no versions yet | Unit (store) + Handler (`saved:false`) | |
| snapshots: device and reason recorded | Unit (store, revoke, then list) | |
| snapshots: another user's snapshot | Handler (view and restore both 404) | Scoping at the HTTP surface |
| tree-sync: restore from a snapshot records the snapshot | Unit (store List) + Handler (history row) | |
| history: list modified, version restored from a snapshot | Handler | Page content |
| history: snapshots listed, no snapshots | Handler | |
| history: inspect a snapshot, snapshot that does not exist | Handler | |
| history: bring back replaced bookmarks, equal to current | Unit (`RestoreSnapshot`) + Handler | |
| migration: existing versions survive the rebuild | Unit (`db`: migrate to 3, insert versions, migrate to 4, compare rows and the new CHECK) | The only risky step in this change |

## Risks / Trade-offs

- [The table rebuild loses data if the copy is wrong] → A migration test inserts versions of every origin before 0004 and compares them after. Everything runs in one transaction, so a failure leaves version 3 intact.
- [Snapshots add to storage] → Same compressed size as a version. They're only written when the extension is about to replace something unique, which is rare. The operations doc's estimate is updated.
- [An extension saves a snapshot, then crashes before replacing] → Harmless: the snapshot is just an extra history entry.

## Migration Plan

Migration 0004 runs on startup. To roll back to the previous image: it sees `user_version` 4 as already past its migrations and starts. Its code ignores `tree_snapshots` and reads `tree_versions` unchanged, because the extra column is unused by old code.
