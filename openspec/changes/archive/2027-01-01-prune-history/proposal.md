# Proposal

## Why

WayMark keeps every bookmark version and snapshot forever. For a 5,000-bookmark tree that changes 10 times a day, that's about 440 MB a year, growing without limit. Precise undo matters for recent changes; older history is only needed in coarse steps, and server backups cover anything beyond a year.

## What Changes

- **Versions are thinned out on a fixed schedule,** by age (UTC):
  - every version from the last 5 days;
  - the last version of each day for the 10 days before that;
  - the last version of each month for the year before that;
  - always at least the newest 10 versions, whatever their age;
  - the current version is never pruned.

  That's at most about 72 versions, roughly 9 MB for a 5,000-bookmark tree.
- **Snapshots are kept for a year,** and always at least the newest 10.
- **Pruning drops a version's or snapshot's bookmarks but keeps a small record** (number, tag, date, origin and counts). A browser that last synced a pruned version still finds it known, so it isn't wrongly asked whether WayMark was restored or reset.
- **History lists only versions and snapshots that can still be viewed and restored,** and says how far back they go ("Older versions are pruned: see how long WayMark keeps history"). Opening a pruned one says it was pruned.
- **Pruning runs at startup and then every hour,** one user at a time in short transactions, so syncing carries on. **Freed space goes back to the disk:** the database switches to incremental vacuuming once (at startup, with a full `VACUUM`), and each pruning run then releases the pages it freed.
- **No "keep" option and no settings:** the schedule is fixed.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `tree-history`: versions and snapshots are pruned on a schedule; History lists only restorable ones and says so; pruned versions stay known to syncing.

## Impact

- **Database:** migration `0016_pruned.sql` adds `pruned_at` to `tree_versions` and `tree_snapshots` (a pruned row keeps its metadata, and its `tree_gz` becomes empty); the first start after it converts the database to incremental vacuuming with one full `VACUUM`.
- **Server:**
  - `internal/tree`: a pure schedule function (which versions and snapshots to keep, given their times and now), `Prune(ctx, userID, now)`, and pruned rows left out of History, `Get` and `GetSnapshot` (`ErrPruned`);
  - a pruning loop started by `serve` (startup, then hourly), followed by `PRAGMA incremental_vacuum`;
  - History shows the retention note; viewing or restoring a pruned version or snapshot answers 404 with "This version was pruned".
- **Unchanged:** `Known` (pruned rows keep their tag), pushes, restores of retained versions, the extension.
- **Docs:** `docs/history.md` (the schedule), `docs/operations.md` (storage estimates; no more "no pruning yet"), `docs/deploy.md` (anything older than a year only from a server backup).
- **Tests:** the schedule function (each tier, the minimum of 10, the current version, snapshots) with a fixed clock; `Prune` end to end; a pruned version still known to `?synced`; History wording and 404s; the vacuum releasing space; all existing suites.
