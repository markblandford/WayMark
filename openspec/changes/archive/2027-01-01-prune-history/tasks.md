# Tasks

## 1. Schedule

- [x] 1.1 Write `TestKeepVersions` and `TestKeepSnapshots` first (design, Decision 5), then `keepVersions` and `keepSnapshots` in `internal/tree/prune.go`. Verify with `go test ./internal/tree/ -run Keep`.

## 2. Pruning and space

- [x] 2.1 Write `TestMigrate_0016Pruned` first, then `internal/db/migrations/0016_pruned.sql`; update `TestMigrate_Idempotent`. Verify with `go test ./internal/db/`.
- [x] 2.2 Write `TestPrune` first, then `Store.Prune` (batches of 50), `ErrPruned` from `Get`, `Info`, `GetSnapshot` and `SnapshotInfo`, and pruned rows left out of `List` and `Snapshots`; `Known` unchanged. Verify with `go test ./internal/tree/`.
- [x] 2.3 Write `TestOpen_IncrementalVacuum` and `TestPrune_ReleasesSpace` first, then the one-time conversion in `db.Open`, and `tree.Pruner` (every user, then `PRAGMA incremental_vacuum`) started by `serve` at startup and hourly. Verify with `go test ./internal/db/ ./internal/tree/ ./cmd/waymark/`.

## 3. History and syncing

- [x] 3.1 Write `TestHistory_Pruned` and `TestTreeGet_SyncedKnownAfterPrune` first, then History's note and the 404 "This version was pruned." / "This snapshot was pruned." for viewing and restoring. Verify with those and all existing web tests.

## 4. Docs

- [x] 4.1 Update `docs/history.md` (the schedule, what pruning keeps, the note), `docs/operations.md` (replace "no pruning yet" and the storage estimates; the one-time vacuum at the first start), and `docs/deploy.md` (anything pruned only comes back from a server backup; back up before upgrading; rollback note).

## 5. Integration

- [x] 5.1 Run `gofmt`, `go vet` (with and without `-tags dev`), all Go tests (with and without `-tags dev`, and with `-race`), the extension tests, typecheck and the Firefox lint (unchanged, as a regression check), and the full Playwright suite (the user).
- [ ] 5.2 Manual check (the user): on a copy of a real database, start WayMark, see the one-time vacuum log line and the pruning line, check History shows the note and only recent versions, and that the database file shrank; then sync a browser and check nothing asks about a restore. (Not yet done when archived: to run on a copy of the real database before deploying.)
