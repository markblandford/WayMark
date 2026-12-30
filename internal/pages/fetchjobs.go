package pages

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// MaxFetchAttempts is how often a failing fetch is tried before giving up.
const MaxFetchAttempts = 3

// Job is a page due to be fetched.
type Job struct {
	PageID   int64
	UserID   int64
	URL      string // the normalised URL
	Host     string
	Attempts int
}

// Due returns up to limit pages whose fetch is due: pending ones, and failed
// ones with attempts left whose retry time has come.
func (s *Store) Due(ctx context.Context, now time.Time, limit int) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT f.page_id, p.user_id, p.url_key, p.host, f.attempts
		FROM page_fetch f JOIN pages p ON p.id = f.page_id
		WHERE (f.status = 'pending' OR (f.status = 'failed' AND f.attempts < ?)) AND f.next_at <= ?
		AND NOT `+ignoredSQL+`
		ORDER BY f.next_at, f.page_id LIMIT ?`, MaxFetchAttempts, now.UTC().Format(time.RFC3339), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Job
	for rows.Next() {
		var j Job
		if err := rows.Scan(&j.PageID, &j.UserID, &j.URL, &j.Host, &j.Attempts); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// JobFor returns the fetch job for one of the user's pages ("Fetch again").
func (s *Store) JobFor(ctx context.Context, userID, pageID int64) (Job, error) {
	j := Job{PageID: pageID, UserID: userID}
	var ignored bool
	err := s.db.QueryRowContext(ctx, `SELECT p.url_key, p.host, `+ignoredSQL+` FROM pages p WHERE p.user_id = ? AND p.id = ?`,
		userID, pageID).Scan(&j.URL, &j.Host, &ignored)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err == nil && ignored {
		return Job{}, ErrIgnored
	}
	return j, err
}

// Outcome is the result of one fetch.
type Outcome struct {
	Status      string // "ok", "failed", "refused"
	Title       string
	Description string
	Error       string
	Attempts    int
	NextAt      time.Time // for "failed": when to try again
}

// RecordFetch stores a fetch outcome. A page deleted meanwhile is ignored.
func (s *Store) RecordFetch(ctx context.Context, pageID int64, o Outcome, now time.Time) error {
	next := ""
	if !o.NextAt.IsZero() {
		next = o.NextAt.UTC().Format(time.RFC3339)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO page_fetch (page_id, status, attempts, next_at, fetched_at, title, description, error)
		SELECT p.id, ?, ?, ?, ?, ?, ?, ? FROM pages p WHERE p.id = ? AND NOT `+ignoredSQL+`
		ON CONFLICT (page_id) DO UPDATE SET status = excluded.status, attempts = excluded.attempts,
			next_at = excluded.next_at, fetched_at = excluded.fetched_at, title = excluded.title,
			description = excluded.description, error = excluded.error`,
		o.Status, o.Attempts, next, now.UTC().Format(time.RFC3339), o.Title, o.Description, o.Error, pageID)
	if err != nil {
		return err
	}
	var userID int64
	switch err := tx.QueryRowContext(ctx, `SELECT user_id FROM pages WHERE id = ?`, pageID).Scan(&userID); {
	case errors.Is(err, sql.ErrNoRows):
		return nil // deleted meanwhile
	case err != nil:
		return err
	}
	if _, err := indexPages(ctx, tx, userID, pageID); err != nil {
		return err
	}
	return tx.Commit()
}

// HasIcon reports whether the user already has an icon for host.
func (s *Store) HasIcon(ctx context.Context, userID int64, host string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM favicons WHERE user_id = ? AND host = ?`, userID, host).Scan(&n)
	return n > 0, err
}

// SaveIcon stores (or replaces) the user's icon for host.
func (s *Store) SaveIcon(ctx context.Context, userID int64, host, contentType string, data []byte, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO favicons (user_id, host, content_type, data, fetched_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (user_id, host) DO UPDATE SET content_type = excluded.content_type, data = excluded.data,
			fetched_at = excluded.fetched_at`, userID, host, contentType, data, now.UTC().Format(time.RFC3339))
	return err
}

// Icon returns the user's icon for host.
func (s *Store) Icon(ctx context.Context, userID int64, host string) (string, []byte, error) {
	var ct string
	var data []byte
	err := s.db.QueryRowContext(ctx, `SELECT content_type, data FROM favicons WHERE user_id = ? AND host = ?`, userID, host).Scan(&ct, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return ct, data, err
}
