package tree

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/markblandford/waymark/internal/pages"
)

// Bookmarks flattens the tree into its bookmarks, in tree order, each with
// its folder path (root label first), for pages.SyncTx.
func (r Roots) Bookmarks() []pages.Bookmark {
	var out []pages.Bookmark
	var walk func(ns []Node, path []string)
	walk = func(ns []Node, path []string) {
		for _, n := range ns {
			switch n.Type {
			case TypeBookmark:
				out = append(out, pages.Bookmark{URL: n.URL, Title: n.Title, Path: append([]string(nil), path...)})
			case TypeFolder:
				walk(n.Children, append(path, n.Title))
			}
		}
	}
	for i, l := range r.lists() {
		walk(*l, []string{rootLabel[rootNames[i]]})
	}
	return out
}

// BackfillPages rebuilds pages for users whose pages were built by an older
// sync format, or not at all (data from before pages or labels existed). It
// is safe to run at every start.
func (s *Store) BackfillPages(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT v.user_id FROM tree_versions v
		LEFT JOIN page_sync ps ON ps.user_id = v.user_id
		WHERE ps.format IS NULL OR ps.format < ?`, pages.SyncFormat)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, userID := range ids {
		err := s.inTx(ctx, func(tx *sql.Tx) error {
			cur, _, err := latest(ctx, tx, userID)
			if err != nil || cur == 0 {
				return err
			}
			r, err := getTx(ctx, tx, userID, cur)
			if err != nil {
				return err
			}
			return pages.SyncTx(ctx, tx, userID, r.Bookmarks(), s.now())
		})
		if err != nil {
			return fmt.Errorf("backfill pages for user %d: %w", userID, err)
		}
	}
	return nil
}
