package pages

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// Bookmark is one bookmark of a tree version, as the tree package flattens it.
type Bookmark struct {
	URL   string
	Title string
	Path  []string // root label then folder titles, e.g. ["Toolbar", "Work"]
}

// PathSeparator joins a bookmark's path for display.
const PathSeparator = " › "

// LabelSeparator joins a label's folder names in storage (label_key). It is
// the ASCII unit separator, which cannot be typed into a bookmark title, so
// folder names are kept exactly whatever they contain.
const LabelSeparator = "\x1f"

// SyncFormat is the version of this sync logic; users whose pages were built
// by an older one are resynced at startup (2: labels).
const SyncFormat = 2

// LabelKey joins folder names for storage.
func LabelKey(segments []string) string { return strings.Join(segments, LabelSeparator) }

// hasContent is the one place that says what makes a page worth keeping
// without a bookmark. Screenshots, highlights and captured text join it later.
const hasContent = `(notes <> '' OR EXISTS (SELECT 1 FROM page_tags WHERE page_tags.page_id = pages.id))`

// SyncTx makes the user's pages match a new tree version, inside the
// version's own transaction. Every http(s) URL gets a page (one per
// normalised URL); a page whose URL is gone is kept as not bookmarked if it
// has content, and deleted otherwise.
func SyncTx(ctx context.Context, tx *sql.Tx, userID int64, bookmarks []Bookmark, now time.Time) error {
	type location struct{ path, label string }
	type entry struct {
		title string
		locs  []location
	}
	byKey := map[string]*entry{}
	var order []string
	for _, b := range bookmarks {
		key, ok := Key(b.URL)
		if !ok {
			continue
		}
		e := byKey[key]
		if e == nil {
			e = &entry{title: b.Title}
			byKey[key] = e
			order = append(order, key)
		}
		var label string
		if len(b.Path) > 1 {
			label = LabelKey(b.Path[1:]) // the root is not part of the label
		}
		e.locs = append(e.locs, location{path: strings.Join(b.Path, PathSeparator), label: label})
	}

	existing := map[string]int64{}
	rows, err := tx.QueryContext(ctx, `SELECT id, url_key FROM pages WHERE user_id = ?`, userID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var k string
		if err := rows.Scan(&id, &k); err != nil {
			rows.Close()
			return err
		}
		existing[k] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	stamp := now.UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM page_locations WHERE page_id IN (SELECT id FROM pages WHERE user_id = ?)`, userID); err != nil {
		return err
	}
	// Prepared statements: a large tree means thousands of executions.
	upsert, err := tx.PrepareContext(ctx, `
		INSERT INTO pages (user_id, url_key, rule_version, title, host, domain, bookmarked, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)
		ON CONFLICT (user_id, url_key) DO UPDATE SET
			title = excluded.title,
			rule_version = excluded.rule_version,
			bookmarked = 1,
			updated_at = CASE WHEN pages.title <> excluded.title OR pages.bookmarked = 0
			                  THEN excluded.updated_at ELSE pages.updated_at END
		RETURNING id`)
	if err != nil {
		return err
	}
	defer upsert.Close()
	queue, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO page_fetch (page_id, status, next_at) VALUES (?, 'pending', '')`)
	if err != nil {
		return err
	}
	defer queue.Close()
	loc, err := tx.PrepareContext(ctx, `INSERT INTO page_locations (page_id, position, path, label_key) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer loc.Close()

	for _, key := range order {
		e := byKey[key]
		host, domain := Domains(key)
		var id int64
		if err := upsert.QueryRowContext(ctx, userID, key, RuleVersion, e.title, host, domain, stamp, stamp).Scan(&id); err != nil {
			return err
		}
		if _, err := queue.ExecContext(ctx, id); err != nil { // new pages are fetched in the background
			return err
		}
		for i, l := range e.locs {
			if _, err := loc.ExecContext(ctx, id, i, l.path, l.label); err != nil {
				return err
			}
		}
		delete(existing, key)
	}

	// What is left in existing is no longer bookmarked.
	for _, id := range existing {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM pages WHERE id = ? AND NOT `+hasContent, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE pages SET bookmarked = 0, updated_at = ? WHERE id = ? AND bookmarked = 1`, stamp, id); err != nil {
			return err
		}
	}
	if _, err := indexPages(ctx, tx, userID); err != nil { // labels and titles may have changed anywhere
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO page_sync (user_id, format) VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET format = excluded.format`, userID, SyncFormat)
	return err
}
