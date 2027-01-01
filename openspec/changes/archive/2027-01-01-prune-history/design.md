# Design

## Context

- **Versions** (`tree_versions`): one row per version, key `(user_id, version)`, with `created_at` (RFC 3339 UTC), `tag`, origin columns, `hash`, counts, and `tree_gz` (gzipped canonical tree, `NOT NULL`). `restored_from` refers to another version by number (no foreign key).
- **Snapshots** (`tree_snapshots`): one row each, with `tree_gz NOT NULL`. `tree_versions.restored_from_snapshot` **references `tree_snapshots(id)`** with a foreign key, and foreign keys are enforced, so a snapshot row that a version was restored from can't be deleted.
- **Syncing** asks `Store.Known(userID, number, tag)`, which needs the version's row to exist (restore-safe-sync).
- **History** (`/history`, `/history/{version}`, `/history/snapshots/{id}`, and their restores) reads `List`, `Info`, `Get`, `Snapshots` and `GetSnapshot`.
- **The database** opens with WAL, `busy_timeout(5000)` and `_txlock=immediate`; `auto_vacuum` is the default (none), so deleted data leaves free pages that are reused but never returned to the disk.
- **Background work in `serve`:** the page fetch worker and the Access key cache each run their own goroutine with the server's context.

## Goals / Non-Goals

**Goals:**
- Bounded history size, with the schedule in the proposal.
- Nothing a browser relies on disappears: pruned versions stay known.
- The database file shrinks after pruning.

**Non-Goals:**
- Per-user or configurable schedules, or a "keep" mark.
- Compressing or deduplicating the versions that are kept.

## Decisions

### 1. Prune the tree, keep the row

Migration `0016_pruned.sql`:

```sql
ALTER TABLE tree_versions  ADD COLUMN pruned_at TEXT;
ALTER TABLE tree_snapshots ADD COLUMN pruned_at TEXT;
```

Pruning sets `pruned_at = now` and `tree_gz = x''` (an empty blob, which satisfies `NOT NULL`). Every other column is kept.

- **Why keep rows rather than delete them:** `Known` keeps working unchanged (the number and tag are still there), the snapshot foreign key is never violated, and "restored from version 40" still makes sense. A kept row is under 200 bytes; a pruned 5,000-bookmark tree is about 120 KB.
- **Reads:** `List` and `Snapshots` leave out pruned rows; `Get`, `Info` and `GetSnapshot`/`SnapshotInfo` return a new `ErrPruned` for a pruned row. `Known` ignores `pruned_at`.
- **History's note:** when the user has any pruned version or snapshot, History shows "Older versions are pruned. WayMark keeps every change from the last 5 days, one a day for 10 days before that, and one a month for a year.". Viewing or restoring a pruned one answers 404 with "This version was pruned." (or "This snapshot was pruned.").

### 2. The schedule is a pure function

```go
// keepVersions returns the versions to keep, given each version's number
// and creation time, newest first, and now.
func keepVersions(vs []stamp, now time.Time) map[int64]bool
func keepSnapshots(ss []stamp, now time.Time) map[int64]bool
```

For versions, all times in UTC:
1. **The newest 10** and **the current (newest) version** are kept.
2. **Within 5 days** (`created_at >= now - 5×24h`): kept.
3. **Days 6 to 15** (`now - 15×24h <= created_at < now - 5×24h`): for each UTC calendar day, the newest version of that day is kept.
4. **Up to a year** (`now - 365 days <= created_at < now - 15×24h`): for each UTC calendar month, the newest version of that month is kept.
5. **Anything older** is pruned, unless rule 1 keeps it.

A day or month that straddles a tier boundary is judged by each version's own tier, so a calendar day split by the 15-day line can keep one version on each side. That's at most one extra version, and it keeps the rule simple to state and test.

For snapshots: keep those created within 365 days, plus the newest 10.

- **Why "newest of the day or month":** it's the state that day ended with, the one most worth going back to.
- **Why a pure function:** every tier, boundary and minimum can be tested with a fixed clock and no database.

### 3. Running it

- `tree.Store.Prune(ctx, userID, now) (versions, snapshots int, err error)` reads the user's unpruned versions (number, time) and snapshots (id, time), asks the schedule, and prunes the rest in **batches of 50 rows per transaction**, so syncing never waits long for the write lock.
- `tree.Pruner` runs `Prune` for every user, then `PRAGMA incremental_vacuum`. `serve` starts it in a goroutine: once at startup, then every hour, stopping with the server. Errors are logged, never fatal; a user's failure doesn't stop the others.
- **Logging:** one info line per run that pruned anything ("pruned 312 versions and 2 snapshots"), nothing otherwise.

### 4. Giving space back

SQLite only returns freed pages to the disk with `auto_vacuum`. Switching an existing database to `INCREMENTAL` needs one full `VACUUM`, which can't run inside a migration's transaction.

- `db.Open`, after migrating: if `PRAGMA auto_vacuum` is not 2 (incremental), run `PRAGMA auto_vacuum = INCREMENTAL` then `VACUUM`, logging "converting the database to incremental vacuuming (once)". It takes a few seconds for a large file, at startup only, before the server listens.
- After each pruning run, `PRAGMA incremental_vacuum` returns the freed pages, so the file shrinks.
- **Why not `VACUUM` on every run:** it rewrites the whole file and blocks writers; the incremental form only frees what's free.

### 5. Tests, and why each level

| Scenario(s) | Test | Level, and why |
|---|---|---|
| A busy fortnight; older history thins to months; a quiet account keeps its last 10 | `TestKeepVersions` (table): 10 a day for 20 days; daily for two years; 12 versions all over a year old; the current version always kept; boundary days; an empty list | Unit: the schedule is pure, tested with a fixed clock |
| Snapshots over a year old; few snapshots | `TestKeepSnapshots` (table) | Unit |
| Pruning end to end | `TestPrune` (store): makes versions and snapshots with a fake clock, prunes, checks `tree_gz` is empty and `pruned_at` set on exactly the right rows, `Get` returns `ErrPruned`, a snapshot a version was restored from can be pruned without a foreign-key error | DB: real SQLite |
| Pruned versions stay known to syncing | `TestTreeGet_SyncedKnownAfterPrune` (web): a pruned version named in `?synced` is still `syncedKnown: true` | Web |
| History shows what can still be restored | `TestHistory_Pruned`: only kept versions listed, the note shown; `/history/40` and its restore answer 404 "This version was pruned."; the same for a snapshot | Web |
| Space is given back | `TestOpen_IncrementalVacuum` (db): a new and an existing database end up with `auto_vacuum = 2`; `TestPrune_ReleasesSpace`: after pruning and `incremental_vacuum`, `PRAGMA freelist_count` is 0 and the page count dropped | DB |
| No regressions | All Go, extension and Playwright tests | Integration |

## Risks / Trade-offs

- **[Risk] The first start after upgrading runs a full `VACUUM`.** On a large database it takes seconds and needs free disk space about the size of the file. Documented in the upgrade notes; it happens once.
- **[Trade-off] Pruning is irreversible.** Anything older than a year (or between the kept daily and monthly versions) can only come back from a server backup. The docs say so in History's help and in `deploy.md`.
- **[Risk] A pruned snapshot that a version was restored from.** History still shows "restored from a snapshot from Laptop Chrome" (the row and device remain); only viewing the snapshot is refused.
- **[Trade-off] UTC days.** For a user far from UTC, "the last version of the day" is the last before UTC midnight. It's consistent with every timestamp WayMark stores.

## Migration Plan

Migration 16 adds the columns. The first start then converts the database to incremental vacuuming, and the first pruning run thins existing history straight away, which can free most of the file at once. Back up before upgrading (as `deploy.md` says for every upgrade). Rolling back: older builds ignore `pruned_at` and would show pruned versions in History with empty trees; viewing one would fail to decode. Acceptable for a rollback, and noted in the docs.
