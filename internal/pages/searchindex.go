package pages

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// Highlight markers: private-use characters that FTS5 snippet() puts around
// matches. They are removed from everything indexed and from queries, so
// page text can never fake a highlight.
const (
	markStart = ""
	markEnd   = ""
)

var stripMarks = strings.NewReplacer(markStart, "", markEnd, "")

// searchRow is one page's searchable text, in page_search column order.
type searchRow [8]string

// freshRows selects the searchable text of a user's pages (all of them when
// ids is empty). This is the one definition of what search covers.
const freshRowsSQL = `
	SELECT p.id,
		p.title || char(10) || COALESCE(f.title, '') || char(10) || COALESCE(c.title, ''),
		COALESCE((SELECT group_concat(name, ', ') FROM (
			SELECT t.name FROM page_tags pt JOIN tags t ON t.id = pt.tag_id
			WHERE pt.page_id = p.id ORDER BY t.name COLLATE NOCASE)), ''),
		COALESCE((SELECT group_concat(l, char(10)) FROM (
			SELECT DISTINCT replace(label_key, char(31), ' › ') AS l FROM page_locations
			WHERE page_id = p.id AND label_key <> '' ORDER BY l)), ''),
		p.host || ' ' || p.domain,
		COALESCE(f.description, '') || char(10) || COALESCE(c.excerpt, ''),
		p.notes,
		p.url_key,
		COALESCE(c.text, '')
	FROM pages p LEFT JOIN page_fetch f ON f.page_id = p.id LEFT JOIN page_captures c ON c.page_id = p.id
	WHERE p.user_id = ?`

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
}

func idList(ids []int64) (string, []any) {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return ph, args
}

func readRows(ctx context.Context, q querier, query string, args ...any) (map[int64]searchRow, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]searchRow{}
	for rows.Next() {
		var id int64
		var r searchRow
		if err := rows.Scan(&id, &r[0], &r[1], &r[2], &r[3], &r[4], &r[5], &r[6], &r[7]); err != nil {
			return nil, err
		}
		out[id] = r
	}
	return out, rows.Err()
}

// indexPages brings the search index up to date for a user's pages (all of
// them when ids is empty), writing only rows whose text changed. It runs in
// the caller's transaction, so search always matches committed data.
// Rows of deleted pages are removed by the page_search_delete trigger.
func indexPages(ctx context.Context, q querier, userID int64, ids ...int64) (written int, err error) {
	freshQ, storedQ := freshRowsSQL, `
		SELECT s.rowid, s.title, s.tags, s.labels, s.site, s.description, s.notes, s.url, s.content
		FROM page_search s WHERE s.rowid IN (SELECT id FROM pages WHERE user_id = ?`
	args := []any{userID}
	if len(ids) > 0 {
		ph, idArgs := idList(ids)
		freshQ += ` AND p.id IN (` + ph + `)`
		storedQ += ` AND id IN (` + ph + `)`
		args = append(args, idArgs...)
	}
	storedQ += `)`
	fresh, err := readRows(ctx, q, freshQ, args...)
	if err != nil {
		return 0, err
	}
	stored, err := readRows(ctx, q, storedQ, args...)
	if err != nil {
		return 0, err
	}
	var del, ins *sql.Stmt // prepared once, only if something changed
	defer func() {
		if del != nil {
			del.Close()
			ins.Close()
		}
	}()
	for id, r := range fresh {
		for i := range r {
			r[i] = stripMarks.Replace(r[i])
		}
		old, ok := stored[id]
		if ok && old == r { // arrays compare by value
			continue
		}
		if del == nil {
			if del, err = q.PrepareContext(ctx, `DELETE FROM page_search WHERE rowid = ?`); err != nil {
				return written, err
			}
			if ins, err = q.PrepareContext(ctx, `INSERT INTO page_search (rowid, title, tags, labels, site, description, notes, url, content)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`); err != nil {
				del.Close()
				del = nil
				return written, err
			}
		}
		if ok {
			if _, err := del.ExecContext(ctx, id); err != nil {
				return written, err
			}
		}
		if _, err := ins.ExecContext(ctx, id, r[0], r[1], r[2], r[3], r[4], r[5], r[6], r[7]); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

// ReconcileSearch makes the search index match the data for every user: it
// fills a new index after the upgrade and repairs one left stale (for
// example by an older binary after a rollback). A correct index gets no writes.
func ReconcileSearch(ctx context.Context, db *sql.DB, logger *slog.Logger) error {
	start := time.Now()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	orphans, err := tx.ExecContext(ctx, `DELETE FROM page_search WHERE rowid NOT IN (SELECT id FROM pages)`)
	if err != nil {
		return fmt.Errorf("search index: %w", err)
	}
	removed, _ := orphans.RowsAffected()
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT user_id FROM pages`)
	if err != nil {
		return err
	}
	var users []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		users = append(users, id)
	}
	rows.Close()
	written := 0
	for _, u := range users {
		n, err := indexPages(ctx, tx, u)
		if err != nil {
			return fmt.Errorf("search index: %w", err)
		}
		written += n
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if logger != nil {
		logger.Info("search index checked", "updated", written, "removed", removed, "took", time.Since(start).Round(time.Millisecond))
	}
	return nil
}
