package pages

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxNotes   = 100_000 // characters
	MaxTagName = 100     // characters
)

var ErrNotFound = errors.New("page not found")

// ValidationError means the user's input was refused (HTTP 400).
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

// Page is a page with everything the web view shows.
type Page struct {
	ID         int64
	Key        string
	Title      string
	Host       string
	Domain     string
	Bookmarked bool
	Notes      string
	Tags       []string
	Labels     [][]string // folder names of each label, in tree order, without duplicates
	Locations  []string
	UpdatedAt  time.Time

	// What the server fetched (see fetchjobs.go).
	FetchedTitle string
	Description  string
	FetchStatus  string // "pending", "ok", "failed", "refused"
	FetchError   string
	FetchedAt    time.Time
	HasIcon      bool
	Ignored      bool // its site is on the owner's ignore list

	Capture *CaptureInfo // what the extension captured, if anything
	Edits   int64        // how often its note or tags were saved (see Save)

	RemovedAt time.Time // when its last bookmark went (zero while bookmarked)
}

// CaptureInfo describes a page's capture (its images are served separately).
type CaptureInfo struct {
	Kind string // "click" (saved by the user) or "auto"
	At   time.Time
}

// DisplayTitle is the bookmark's title, unless that is empty or just the
// address, in which case the fetched title (if any) is used.
func (p Page) DisplayTitle() string {
	t := strings.TrimSpace(p.Title)
	if t == "" || t == p.Key {
		if p.FetchedTitle != "" {
			return p.FetchedTitle
		}
	} else if k, ok := Key(t); ok && k == p.Key && p.FetchedTitle != "" {
		return p.FetchedTitle
	}
	if t == "" {
		return p.Key
	}
	return p.Title
}

// pageCols selects a page with its fetched details; scanPage reads them.
// A capture's title and excerpt take the place of the fetched ones.
const pageCols = `p.id, p.url_key, p.title, p.host, p.domain, p.bookmarked, p.notes, p.updated_at,
	COALESCE(NULLIF(c.title, ''), f.title, ''), COALESCE(NULLIF(c.excerpt, ''), f.description, ''),
	COALESCE(f.status, ''), COALESCE(f.error, ''),
	COALESCE(f.fetched_at, ''), EXISTS (SELECT 1 FROM favicons i WHERE i.user_id = p.user_id AND i.host = p.host),
	` + ignoredSQL + `, COALESCE(c.kind, ''), COALESCE(c.captured_at, ''), p.edits, COALESCE(p.removed_at, '')`

// pageJoins are the tables pageCols reads besides pages p (never the
// capture BLOBs, which have their own routes).
const pageJoins = ` LEFT JOIN page_fetch f ON f.page_id = p.id LEFT JOIN page_captures c ON c.page_id = p.id`

const pageFrom = ` FROM pages p` + pageJoins

// Store reads and writes pages.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

func NewStore(db *sql.DB) *Store { return &Store{db: db, now: time.Now} }

// Filter narrows List. Active filters combine: a page must match them all.
type Filter struct {
	Label   []string // folder names; matches the label and every label below it
	Tag     string   // matched ignoring case; "" for any
	Domain  string   // registrable domain
	Removed bool     // pages whose bookmarks are gone (the Removed area) instead of bookmarked ones
	Query   string   // search words (see ParseQuery); used by Search, ignored by List
}

// List returns the user's pages sorted by title (then URL), with their tags.
func (s *Store) List(ctx context.Context, userID int64, f Filter) ([]Page, error) {
	cond, args := filterSQL(f)
	order := ` ORDER BY p.title COLLATE NOCASE, p.url_key`
	if f.Removed {
		order = ` ORDER BY p.removed_at DESC, p.title COLLATE NOCASE, p.url_key` // most recently removed first
	}
	q := `SELECT ` + pageCols + pageFrom + ` WHERE p.user_id = ?` + cond + order
	rows, err := s.db.QueryContext(ctx, q, append([]any{userID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Page
	for rows.Next() {
		p, err := scanPage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, s.addTagsAndLabels(ctx, userID, out)
}

// filterSQL returns the conditions (each starting with " AND") and
// arguments for a filter's label, tag, domain and not-bookmarked parts.
// The search query is handled by Search.
func filterSQL(f Filter) (string, []any) {
	var q string
	var args []any
	// Lists and searches show bookmarked pages, or only removed ones.
	if f.Removed {
		q += ` AND p.bookmarked = 0`
	} else {
		q += ` AND p.bookmarked = 1`
	}
	if len(f.Label) > 0 {
		// The label itself, or any label below it: the key followed by the
		// separator. substr avoids LIKE and its wildcard escaping.
		q += ` AND EXISTS (SELECT 1 FROM page_locations l WHERE l.page_id = p.id
		                   AND (l.label_key = ? OR substr(l.label_key, 1, length(?) + 1) = ? || char(31)))`
		k := LabelKey(f.Label)
		args = append(args, k, k, k)
	}
	if f.Domain != "" {
		q += ` AND p.domain = ?`
		args = append(args, f.Domain)
	}
	if f.Tag != "" {
		q += ` AND EXISTS (SELECT 1 FROM page_tags pt JOIN tags t ON t.id = pt.tag_id
		                   WHERE pt.page_id = p.id AND t.name = ? COLLATE NOCASE)`
		args = append(args, f.Tag)
	}
	return q, args
}

// addTagsAndLabels fills in Tags and Labels for listed pages.
func (s *Store) addTagsAndLabels(ctx context.Context, userID int64, ps []Page) error {
	index := make(map[int64]int, len(ps))
	for i, p := range ps {
		index[p.ID] = i
	}
	tags, err := s.tagsByPage(ctx, userID)
	if err != nil {
		return err
	}
	for id, ts := range tags {
		if i, ok := index[id]; ok {
			ps[i].Tags = ts
		}
	}
	labels, err := s.labelsByPage(ctx, userID)
	if err != nil {
		return err
	}
	for id, ls := range labels {
		if i, ok := index[id]; ok {
			ps[i].Labels = ls
		}
	}
	return nil
}

// labelsByPage returns each page's distinct labels in tree order.
func (s *Store) labelsByPage(ctx context.Context, userID int64) (map[int64][][]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.page_id, l.label_key FROM page_locations l JOIN pages p ON p.id = l.page_id
		WHERE p.user_id = ? AND l.label_key <> '' ORDER BY l.page_id, l.position`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][][]string{}
	seen := map[int64]map[string]bool{}
	for rows.Next() {
		var id int64
		var k string
		if err := rows.Scan(&id, &k); err != nil {
			return nil, err
		}
		if seen[id] == nil {
			seen[id] = map[string]bool{}
		}
		if !seen[id][k] {
			seen[id][k] = true
			out[id] = append(out[id], strings.Split(k, LabelSeparator))
		}
	}
	return out, rows.Err()
}

// scanPage reads pageCols, then any extra columns into extra.
func scanPage(sc interface{ Scan(...any) error }, extra ...any) (Page, error) {
	var p Page
	var updated, fetched, captureKind, capturedAt, removedAt string
	dest := append([]any{&p.ID, &p.Key, &p.Title, &p.Host, &p.Domain, &p.Bookmarked, &p.Notes, &updated,
		&p.FetchedTitle, &p.Description, &p.FetchStatus, &p.FetchError, &fetched, &p.HasIcon, &p.Ignored, &captureKind, &capturedAt, &p.Edits, &removedAt}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return Page{}, err
	}
	p.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	p.FetchedAt, _ = time.Parse(time.RFC3339, fetched)
	p.RemovedAt, _ = time.Parse(time.RFC3339, removedAt)
	if captureKind != "" {
		at, _ := time.Parse(time.RFC3339, capturedAt)
		p.Capture = &CaptureInfo{Kind: captureKind, At: at}
	}
	return p, nil
}

func (s *Store) tagsByPage(ctx context.Context, userID int64) (map[int64][]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT pt.page_id, t.name FROM page_tags pt JOIN tags t ON t.id = pt.tag_id
		WHERE t.user_id = ? ORDER BY t.name COLLATE NOCASE`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = append(out[id], name)
	}
	return out, rows.Err()
}

// Get returns one of the user's pages with its tags and locations.
func (s *Store) Get(ctx context.Context, userID, id int64) (Page, error) {
	p, err := scanPage(s.db.QueryRowContext(ctx, `SELECT `+pageCols+pageFrom+` WHERE p.user_id = ? AND p.id = ?`, userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		return Page{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT path FROM page_locations WHERE page_id = ? ORDER BY position`, id)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return Page{}, err
		}
		p.Locations = append(p.Locations, path)
	}
	tags, err := s.tagsByPage(ctx, userID)
	if err != nil {
		return Page{}, err
	}
	p.Tags = tags[id]
	labels, err := s.labelsByPage(ctx, userID)
	if err != nil {
		return Page{}, err
	}
	p.Labels = labels[id]
	return p, rows.Err()
}

// Tags returns the names of the user's tags that are on at least one page.
func (s *Store) Tags(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.name FROM tags t WHERE t.user_id = ?
		AND EXISTS (SELECT 1 FROM page_tags pt JOIN pages p ON p.id = pt.page_id WHERE pt.tag_id = t.id AND p.bookmarked = 1)
		ORDER BY t.name COLLATE NOCASE`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// asciiLower folds only ASCII letters, matching SQLite's NOCASE.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// ParseTags splits a comma-separated list: trims each tag, drops empty ones
// and duplicates (ignoring ASCII case, keeping the first spelling).
func ParseTags(s string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(s, ",") {
		t := strings.Join(strings.Fields(part), " ")
		if t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > MaxTagName {
			return nil, &ValidationError{Msg: fmt.Sprintf("a tag can be at most %d characters", MaxTagName)}
		}
		if k := asciiLower(t); !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// ChangedError refuses a save because the page's note or tags were saved
// elsewhere since the edit started. It carries the current values.
type ChangedError struct {
	Notes string
	Tags  []string
	Edits int64
}

func (e *ChangedError) Error() string {
	return "this page's note or tags were changed elsewhere since you opened it"
}

// Save replaces a page's notes and tags, if its edit count is still base
// (else *ChangedError, nothing changed), and returns the new count. If the
// page is not bookmarked and ends up without a note, it is deleted
// (deleted == true): such pages are only kept for their notes.
func (s *Store) Save(ctx context.Context, userID, id, base int64, notes string, tags []string) (deleted bool, edits int64, err error) {
	if utf8.RuneCountInString(notes) > MaxNotes {
		return false, 0, &ValidationError{Msg: fmt.Sprintf("a note can be at most %d characters", MaxNotes)}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback()

	// The check and the bump are one statement, so two saves can't both pass.
	res, err := tx.ExecContext(ctx, `UPDATE pages SET notes = ?, updated_at = ?, edits = edits + 1
		WHERE user_id = ? AND id = ? AND edits = ?`,
		notes, s.now().UTC().Format(time.RFC3339), userID, id, base)
	if err != nil {
		return false, 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var cur ChangedError
		err := tx.QueryRowContext(ctx, `SELECT notes, edits FROM pages WHERE user_id = ? AND id = ?`, userID, id).Scan(&cur.Notes, &cur.Edits)
		if errors.Is(err, sql.ErrNoRows) {
			return false, 0, ErrNotFound
		}
		if err != nil {
			return false, 0, err
		}
		if cur.Tags, err = pageTags(ctx, tx, id); err != nil {
			return false, 0, err
		}
		return false, 0, &cur
	}
	edits = base + 1
	if _, err := tx.ExecContext(ctx, `DELETE FROM page_tags WHERE page_id = ?`, id); err != nil {
		return false, 0, err
	}
	for _, name := range tags {
		if _, err := tx.ExecContext(ctx, `INSERT INTO tags (user_id, name) VALUES (?, ?) ON CONFLICT DO NOTHING`, userID, name); err != nil {
			return false, 0, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO page_tags (page_id, tag_id)
			SELECT ?, id FROM tags WHERE user_id = ? AND name = ? COLLATE NOCASE`, id, userID, name); err != nil {
			return false, 0, err
		}
	}
	res, err = tx.ExecContext(ctx, `DELETE FROM pages WHERE id = ? AND bookmarked = 0 AND NOT `+hasContent, id)
	if err != nil {
		return false, 0, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if _, err := indexPages(ctx, tx, userID, id); err != nil {
			return false, 0, err
		}
	}
	return n > 0, edits, tx.Commit()
}

// pageTags returns one page's tags in name order.
func pageTags(ctx context.Context, q querier, pageID int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.name FROM page_tags pt JOIN tags t ON t.id = pt.tag_id
		WHERE pt.page_id = ? ORDER BY t.name COLLATE NOCASE`, pageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CountRemoved is how many of the user's pages are in the Removed area.
func (s *Store) CountRemoved(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pages WHERE user_id = ? AND bookmarked = 0`, userID).Scan(&n)
	return n, err
}

// DeleteRemoved deletes one of the user's removed pages with its note, tags
// and everything else about it. A bookmarked page is refused (ErrBookmarked).
func (s *Store) DeleteRemoved(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM pages WHERE user_id = ? AND id = ? AND bookmarked = 0`, userID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	var bookmarked bool
	err = s.db.QueryRowContext(ctx, `SELECT bookmarked FROM pages WHERE user_id = ? AND id = ?`, userID, id).Scan(&bookmarked)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return ErrBookmarked
}

// ErrBookmarked refuses deleting a page that is still bookmarked.
var ErrBookmarked = errors.New("the page is still bookmarked")
