package tree

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// PendingMaxAge is how long an uploaded file waits for the user to confirm
// or cancel its restore.
const PendingMaxAge = time.Hour

// ErrExpired is a pending upload older than PendingMaxAge.
var ErrExpired = errors.New("upload expired")

// Pending is an uploaded WayMark file waiting for confirmation.
type Pending struct {
	ID        int64
	CreatedAt time.Time
	Label     string
	Bookmarks int
	Folders   int
}

// SavePending stores a checked upload for the user, to restore or discard.
func (s *Store) SavePending(ctx context.Context, userID int64, info FileInfo, roots Roots) (int64, error) {
	gz, err := gzipBytes(roots.Canonical())
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.db.QueryRowContext(ctx,
		`INSERT INTO pending_restores (user_id, created_at, label, bookmarks, folders, tree_gz)
		 VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		userID, s.now().UTC().Format(time.RFC3339), info.Label(), info.Bookmarks, info.Folders, gz).Scan(&id)
	return id, err
}

// GetPending describes one of the user's uploads. Another user's, or a
// missing one, is ErrNotFound; one older than PendingMaxAge is ErrExpired.
func (s *Store) GetPending(ctx context.Context, userID, id int64) (Pending, error) {
	var p Pending
	var created string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, created_at, label, bookmarks, folders FROM pending_restores WHERE user_id = ? AND id = ?`,
		userID, id).Scan(&p.ID, &created, &p.Label, &p.Bookmarks, &p.Folders)
	if errors.Is(err, sql.ErrNoRows) {
		return Pending{}, ErrNotFound
	}
	if err != nil {
		return Pending{}, err
	}
	p.CreatedAt, _ = time.Parse(time.RFC3339, created)
	if s.now().Sub(p.CreatedAt) > PendingMaxAge {
		return Pending{}, ErrExpired
	}
	return p, nil
}

// DeletePending discards one of the user's uploads (Cancel).
func (s *Store) DeletePending(ctx context.Context, userID, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM pending_restores WHERE user_id = ? AND id = ?`, userID, id)
	return err
}

// ExpirePending discards every upload older than PendingMaxAge.
func (s *Store) ExpirePending(ctx context.Context, now time.Time) (int, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM pending_restores WHERE created_at < ?`,
		now.Add(-PendingMaxAge).UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// RestoreFile makes one of the user's uploads the new current version,
// recorded as restored from that file, and discards the upload, in one
// transaction. A tree identical to the current one creates nothing.
func (s *Store) RestoreFile(ctx context.Context, userID, pendingID int64) (version int64, changed bool, err error) {
	if _, err := s.GetPending(ctx, userID, pendingID); err != nil {
		return 0, false, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		var label string
		var gz []byte
		err := tx.QueryRowContext(ctx, `SELECT label, tree_gz FROM pending_restores WHERE user_id = ? AND id = ?`,
			userID, pendingID).Scan(&label, &gz)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound // confirmed twice, or cancelled meanwhile
		}
		if err != nil {
			return err
		}
		raw, err := gunzip(gz)
		if err != nil {
			return fmt.Errorf("pending %d: %w", pendingID, err)
		}
		roots, err := Decode(raw)
		if err != nil {
			return err
		}
		cur, curHash, err := latest(ctx, tx, userID)
		if err != nil {
			return err
		}
		if version, changed, err = s.insert(ctx, tx, userID, cur, curHash, roots, origin{fromFile: label}); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM pending_restores WHERE user_id = ? AND id = ?`, userID, pendingID)
		return err
	})
	s.committed(changed, err)
	return version, changed, err
}
