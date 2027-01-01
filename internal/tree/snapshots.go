package tree

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Snapshot describes one saved snapshot, without its tree.
type Snapshot struct {
	ID         int64
	CreatedAt  time.Time
	DeviceName string // kept after the key is revoked: keys are never deleted
	Reason     Reason
	Bookmarks  int
	Folders    int
}

// Describe returns the reason in plain words, for pages.
func (r Reason) Describe() string {
	switch r {
	case ReasonFirstSync:
		return "before using WayMark's bookmarks on first sync"
	case ReasonConflict:
		return "before resolving a conflict in WayMark's favour"
	}
	return string(r)
}

// SaveSnapshot stores roots as a snapshot of the user's bookmarks. It never
// touches versions. A tree identical to the current version is not stored
// (saved == false), because it holds nothing that isn't already in History.
// roots must already be validated.
func (s *Store) SaveSnapshot(ctx context.Context, userID, keyID int64, reason Reason, roots Roots) (id int64, saved bool, err error) {
	canon := roots.Canonical()
	h := Hash(canon)
	gz, err := gzipBytes(canon)
	if err != nil {
		return 0, false, err
	}
	bm, folders := roots.Counts()
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		cur, curHash, err := latest(ctx, tx, userID)
		if err != nil {
			return err
		}
		if cur > 0 && bytes.Equal(h, curHash) {
			return nil
		}
		err = tx.QueryRowContext(ctx,
			`INSERT INTO tree_snapshots (user_id, created_at, api_key_id, reason, hash, bookmarks, folders, tree_gz)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			userID, s.now().UTC().Format(time.RFC3339), keyID, string(reason), h, bm, folders, gz).Scan(&id)
		saved = err == nil
		return err
	})
	return id, saved, err
}

const snapshotCols = `SELECT s.id, s.created_at, k.name, s.reason, s.bookmarks, s.folders
	FROM tree_snapshots s JOIN api_keys k ON k.id = s.api_key_id`

func scanSnapshot(sc interface{ Scan(...any) error }) (Snapshot, error) {
	var sn Snapshot
	var created, reason string
	if err := sc.Scan(&sn.ID, &created, &sn.DeviceName, &reason, &sn.Bookmarks, &sn.Folders); err != nil {
		return Snapshot{}, err
	}
	sn.CreatedAt, _ = time.Parse(time.RFC3339, created)
	sn.Reason = Reason(reason)
	return sn, nil
}

// Snapshots returns the user's snapshots, newest first.
func (s *Store) Snapshots(ctx context.Context, userID int64) ([]Snapshot, error) {
	rows, err := s.db.QueryContext(ctx, snapshotCols+` WHERE s.user_id = ? AND s.pruned_at IS NULL ORDER BY s.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Snapshot
	for rows.Next() {
		sn, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sn)
	}
	return out, rows.Err()
}

// SnapshotInfo describes one of the user's snapshots. Another user's
// snapshot is ErrNotFound, exactly like a missing one.
func (s *Store) SnapshotInfo(ctx context.Context, userID, id int64) (Snapshot, error) {
	sn, err := scanSnapshot(s.db.QueryRowContext(ctx, snapshotCols+` WHERE s.user_id = ? AND s.id = ?`, userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	return sn, err
}

// GetSnapshot returns the tree of one of the user's snapshots.
func (s *Store) GetSnapshot(ctx context.Context, userID, id int64) (Roots, error) {
	var gz []byte
	var pruned bool
	err := s.db.QueryRowContext(ctx,
		`SELECT tree_gz, pruned_at IS NOT NULL FROM tree_snapshots WHERE user_id = ? AND id = ?`, userID, id).Scan(&gz, &pruned)
	if errors.Is(err, sql.ErrNoRows) {
		return Roots{}, ErrNotFound
	}
	if err != nil {
		return Roots{}, err
	}
	if pruned {
		return Roots{}, ErrPruned
	}
	raw, err := gunzip(gz)
	if err != nil {
		return Roots{}, fmt.Errorf("snapshot %d: %w", id, err)
	}
	return Decode(raw)
}

// RestoreSnapshot makes a copy of one of the user's snapshots the new current
// version. Restoring a tree identical to the current one changes nothing.
func (s *Store) RestoreSnapshot(ctx context.Context, userID, id int64) (version int64, changed bool, err error) {
	roots, err := s.GetSnapshot(ctx, userID, id)
	if err != nil {
		return 0, false, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		cur, curHash, err := latest(ctx, tx, userID)
		if err != nil {
			return err
		}
		version, changed, err = s.insert(ctx, tx, userID, cur, curHash, roots, origin{fromSnapshot: id})
		return err
	})
	s.committed(changed, err)
	return version, changed, err
}
