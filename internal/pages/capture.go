package pages

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Capture limits (the extension makes the images; the server checks them).
const (
	MaxCaptureImage   = 200_000
	MaxCaptureThumb   = 50_000
	MaxCaptureText    = 200_000
	MaxCaptureTitle   = 1_000
	MaxCaptureExcerpt = 2_000
)

// ErrCaptureNotNeeded refuses an automatic capture for a page that already
// has one or whose site is ignored.
var ErrCaptureNotNeeded = errors.New("this page doesn't need an automatic capture")

// CaptureInput is one capture from the extension. Images are already checked
// (type detected from their bytes, sizes) by the caller.
type CaptureInput struct {
	Kind      string // "click" or "auto"
	Title     string
	Excerpt   string
	Text      string
	ImageType string
	Image     []byte
	Thumb     []byte
}

// pageForURL finds the user's page for an address (normalised as for pages).
func pageForURL(ctx context.Context, q querier, userID int64, rawURL string) (id int64, host string, err error) {
	key, ok := Key(rawURL)
	if !ok {
		return 0, "", ErrNotFound
	}
	rows, err := q.QueryContext(ctx, `SELECT id, host FROM pages WHERE user_id = ? AND url_key = ?`, userID, key)
	if err != nil {
		return 0, "", err
	}
	defer rows.Close()
	if !rows.Next() {
		return 0, "", ErrNotFound
	}
	err = rows.Scan(&id, &host)
	return id, host, err
}

// SaveCapture stores a capture for the user's page at rawURL, replacing any
// previous one, and updates search, in one transaction. An automatic capture
// never replaces an existing capture and is refused for ignored sites (the
// check and the write share the transaction, so it can't race a click).
func (s *Store) SaveCapture(ctx context.Context, userID int64, rawURL string, in CaptureInput) (pageID int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id, host, err := pageForURL(ctx, tx, userID, rawURL)
	if err != nil {
		return 0, err
	}
	if in.Kind == "auto" {
		var blocked bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM page_captures WHERE page_id = ?)
			OR EXISTS (SELECT 1 FROM ignored_sites WHERE user_id = ? AND (? = host OR substr(?, -length(host) - 1) = '.' || host))`,
			id, userID, host, host).Scan(&blocked)
		if err != nil {
			return 0, err
		}
		if blocked {
			return 0, ErrCaptureNotNeeded
		}
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO page_captures (page_id, kind, captured_at, title, excerpt, text, image_type, image, thumb)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (page_id) DO UPDATE SET kind = excluded.kind, captured_at = excluded.captured_at,
			title = excluded.title, excerpt = excluded.excerpt, text = excluded.text,
			image_type = excluded.image_type, image = excluded.image, thumb = excluded.thumb`,
		id, in.Kind, s.now().UTC().Format(time.RFC3339), clean(in.Title), clean(in.Excerpt), in.Text, in.ImageType, in.Image, in.Thumb)
	if err != nil {
		return 0, err
	}
	if _, err := indexPages(ctx, tx, userID, id); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// Why a page doesn't need an automatic capture.
const (
	NotNeededNoPage   = "no-page"  // not (yet) a page: the bookmark may not have synced
	NotNeededCaptured = "captured" // it already has a capture
	NotNeededIgnored  = "ignored"  // its site is on the ignore list
)

// CaptureNeeded reports whether the user's page at rawURL should get an
// automatic capture: it exists, has none, and its site isn't ignored. When
// not, reason says why.
func (s *Store) CaptureNeeded(ctx context.Context, userID int64, rawURL string) (needed bool, reason string, err error) {
	key, ok := Key(rawURL)
	if !ok {
		return false, NotNeededNoPage, nil
	}
	var captured, ignored bool
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM page_captures c WHERE c.page_id = p.id), `+ignoredSQL+`
		FROM pages p WHERE p.user_id = ? AND p.url_key = ?`, userID, key).Scan(&captured, &ignored)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, NotNeededNoPage, nil
	case err != nil:
		return false, "", err
	case ignored:
		return false, NotNeededIgnored, nil
	case captured:
		return false, NotNeededCaptured, nil
	}
	return true, "", nil
}

// CaptureImage returns a page's capture image ("image") or thumbnail ("thumb").
func (s *Store) CaptureImage(ctx context.Context, userID, pageID int64, size string) (contentType string, data []byte, err error) {
	col := "image"
	if size == "thumb" {
		col = "thumb"
	}
	err = s.db.QueryRowContext(ctx, `SELECT c.image_type, c.`+col+` FROM page_captures c JOIN pages p ON p.id = c.page_id
		WHERE p.user_id = ? AND p.id = ?`, userID, pageID).Scan(&contentType, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return contentType, data, err
}

// clean collapses a title's or excerpt's whitespace into single spaces.
func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// PageIDForURL returns the id of the user's page for an address (normalised
// as for pages), or ErrNotFound.
func (s *Store) PageIDForURL(ctx context.Context, userID int64, rawURL string) (int64, error) {
	id, _, err := pageForURL(ctx, s.db, userID, rawURL)
	return id, err
}
