package tree

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"
)

// ErrPruned is a version or snapshot whose bookmarks were pruned by the
// history schedule. Its record (number, tag, time, origin) remains.
var ErrPruned = errors.New("pruned")

// The history schedule (specs/tree-history): every version from the last 5
// days, the newest of each UTC day for 10 days before that, the newest of
// each UTC month for the year before that, and always the newest 10.
// Snapshots: a year, and always the newest 10.
const (
	keepAll     = 5 * 24 * time.Hour
	keepDaily   = 15 * 24 * time.Hour
	keepMonthly = 365 * 24 * time.Hour
	keepNewest  = 10
)

// stamp is a version number or snapshot id and when it was made.
type stamp struct {
	ID int64
	At time.Time
}

// newestFirst returns a copy of s sorted newest first (ties: higher ID first).
func newestFirst(s []stamp) []stamp {
	out := append([]stamp(nil), s...)
	sort.Slice(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// keepVersions returns the versions to keep. The current version (the
// highest number) is always kept.
func keepVersions(vs []stamp, now time.Time) map[int64]bool {
	keep := map[int64]bool{}
	var current int64
	for _, v := range vs {
		current = max(current, v.ID)
	}
	if len(vs) > 0 {
		keep[current] = true
	}
	days, months := map[string]bool{}, map[string]bool{}
	for i, v := range newestFirst(vs) {
		at := v.At.UTC()
		age := now.Sub(at)
		switch {
		case i < keepNewest || age <= keepAll:
			keep[v.ID] = true
		case age <= keepDaily:
			if d := at.Format("2006-01-02"); !days[d] {
				days[d], keep[v.ID] = true, true
			}
		case age <= keepMonthly:
			if m := at.Format("2006-01"); !months[m] {
				months[m], keep[v.ID] = true, true
			}
		}
	}
	return keep
}

// keepSnapshots returns the snapshots to keep: a year's, and the newest 10.
func keepSnapshots(ss []stamp, now time.Time) map[int64]bool {
	keep := map[int64]bool{}
	for i, s := range newestFirst(ss) {
		if i < keepNewest || now.Sub(s.At) <= keepMonthly {
			keep[s.ID] = true
		}
	}
	return keep
}

// pruneBatch is how many rows one transaction prunes, so syncing never waits
// long for the write lock.
const pruneBatch = 50

// HasPruned reports whether any of the user's versions or snapshots were pruned.
func (s *Store) HasPruned(ctx context.Context, userID int64) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT (SELECT COUNT(*) FROM tree_versions WHERE user_id = ? AND pruned_at IS NOT NULL)
		      + (SELECT COUNT(*) FROM tree_snapshots WHERE user_id = ? AND pruned_at IS NOT NULL)`,
		userID, userID).Scan(&n)
	return n > 0, err
}

// stamps reads the user's unpruned rows' ids and times from one table.
func (s *Store) stamps(ctx context.Context, query string, userID int64) ([]stamp, error) {
	rows, err := s.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []stamp
	for rows.Next() {
		var st stamp
		var at string
		if err := rows.Scan(&st.ID, &at); err != nil {
			return nil, err
		}
		if st.At, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, fmt.Errorf("row %d: %w", st.ID, err)
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// Prune applies the history schedule to one user: versions and snapshots the
// schedule doesn't keep lose their bookmarks (tree_gz becomes empty) and get
// pruned_at; their records stay. It returns how many of each it pruned.
func (s *Store) Prune(ctx context.Context, userID int64, now time.Time) (versions, snapshots int, err error) {
	vs, err := s.stamps(ctx, `SELECT version, created_at FROM tree_versions WHERE user_id = ? AND pruned_at IS NULL`, userID)
	if err != nil {
		return 0, 0, err
	}
	ss, err := s.stamps(ctx, `SELECT id, created_at FROM tree_snapshots WHERE user_id = ? AND pruned_at IS NULL`, userID)
	if err != nil {
		return 0, 0, err
	}
	at := now.UTC().Format(time.RFC3339)
	versions, err = s.pruneRows(ctx, drop(vs, keepVersions(vs, now)),
		`UPDATE tree_versions SET tree_gz = x'', pruned_at = ? WHERE user_id = ? AND version = ? AND pruned_at IS NULL`, at, userID)
	if err != nil {
		return versions, 0, err
	}
	snapshots, err = s.pruneRows(ctx, drop(ss, keepSnapshots(ss, now)),
		`UPDATE tree_snapshots SET tree_gz = x'', pruned_at = ? WHERE user_id = ? AND id = ? AND pruned_at IS NULL`, at, userID)
	return versions, snapshots, err
}

// drop lists the ids in s that keep doesn't.
func drop(s []stamp, keep map[int64]bool) []int64 {
	var out []int64
	for _, st := range s {
		if !keep[st.ID] {
			out = append(out, st.ID)
		}
	}
	return out
}

// pruneRows runs update for each id, in transactions of pruneBatch rows.
func (s *Store) pruneRows(ctx context.Context, ids []int64, update, at string, userID int64) (int, error) {
	done := 0
	for len(ids) > 0 {
		batch := ids[:min(pruneBatch, len(ids))]
		ids = ids[len(batch):]
		err := s.inTx(ctx, func(tx *sql.Tx) error {
			for _, id := range batch {
				res, err := tx.ExecContext(ctx, update, at, userID, id)
				if err != nil {
					return err
				}
				n, _ := res.RowsAffected()
				done += int(n)
			}
			return nil
		})
		if err != nil {
			return done, err
		}
	}
	return done, nil
}

// Pruner applies the history schedule to every user, then returns the freed
// space to the disk (the database uses incremental vacuuming; see db.Open).
type Pruner struct {
	Store  *Store
	DB     *sql.DB
	Logger *slog.Logger
	Now    func() time.Time
}

// RunOnce prunes every user's history and releases the freed pages.
func (p *Pruner) RunOnce(ctx context.Context) {
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	rows, err := p.DB.QueryContext(ctx, `SELECT DISTINCT user_id FROM tree_versions UNION SELECT DISTINCT user_id FROM tree_snapshots`)
	if err != nil {
		p.Logger.Error("history pruning: list users", "err", err)
		return
	}
	var users []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			users = append(users, id)
		}
	}
	rows.Close()
	var versions, snapshots int
	for _, u := range users {
		v, sn, err := p.Store.Prune(ctx, u, now())
		versions, snapshots = versions+v, snapshots+sn
		if err != nil {
			p.Logger.Error("history pruning failed", "user", u, "err", err)
		}
	}
	if n, err := p.Store.ExpirePending(ctx, now()); err != nil {
		p.Logger.Error("history pruning: expire uploads", "err", err)
	} else if n > 0 {
		p.Logger.Info("discarded unconfirmed file uploads", "count", n)
	}
	if versions+snapshots > 0 {
		p.Logger.Info("pruned history", "versions", versions, "snapshots", snapshots)
		if _, err := p.DB.ExecContext(ctx, "PRAGMA incremental_vacuum"); err != nil {
			p.Logger.Error("history pruning: incremental vacuum", "err", err)
		}
	}
}

// Run prunes now and then every interval until ctx ends.
func (p *Pruner) Run(ctx context.Context, interval time.Duration) {
	p.RunOnce(ctx)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.RunOnce(ctx)
		}
	}
}
