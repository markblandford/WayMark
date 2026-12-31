package pages

import (
	"context"
	"html/template"
)

// Result is a page found by Search, with what to show about the match.
type Result struct {
	Page
	Match Match
}

// Match holds highlighted HTML for a result. Page text is always escaped;
// only <mark> is added.
type Match struct {
	Title       template.HTML // DisplayTitle, highlighted
	Description template.HTML
	Snippet     *Snippet // another field that matched, if any
}

// Snippet is a short highlighted extract from a field other than the title
// and description.
type Snippet struct {
	Field string // "Tag", "Label", "Note", "Address"
	HTML  template.HTML
}

// Relevance weights, in page_search column order: title, tags, labels,
// site, description, notes, url, content (captured page text).
const rankSQL = `bm25(page_search, 10.0, 10.0, 5.0, 5.0, 3.0, 1.0, 1.0, 1.0)`

// snippetSQL extracts around matches in one column, with marker characters
// around the matched words (turned into <mark> by renderSnippet).
func snippetSQL(col int) string {
	return `snippet(page_search, ` + string(rune('0'+col)) + `, char(57344), char(57345), '…', 12)`
}

var snippetFields = []struct {
	name string
	col  int
}{{"Tag", 1}, {"Label", 2}, {"Note", 5}, {"Page text", 7}, {"Address", 6}}

// Search lists the user's pages matching f.Query and the other filters,
// most relevant first, at most limit (0 = all). An empty query lists pages
// like List. This is the one place search results come from; a second
// source (for example semantic search) would be merged in here.
func (s *Store) Search(ctx context.Context, userID int64, f Filter, limit int) ([]Result, error) {
	q := ParseQuery(f.Query)
	cond, condArgs := filterSQL(f)
	var sqlq string
	var args []any
	switch {
	case q.Empty():
		order := ` ORDER BY p.title COLLATE NOCASE, p.url_key`
		if f.Removed {
			order = ` ORDER BY p.removed_at DESC, p.title COLLATE NOCASE, p.url_key` // most recently removed first
		}
		sqlq = `SELECT ` + pageCols + `, '', '', '', '', '' ` + pageFrom + ` WHERE p.user_id = ?` + cond + order
		args = append([]any{userID}, condArgs...)
	case q.OnlyExclusions():
		sqlq = `SELECT ` + pageCols + `, '', '', '', '', '' ` + pageFrom + ` WHERE p.user_id = ?` + cond +
			` AND p.id NOT IN (SELECT rowid FROM page_search WHERE page_search MATCH ?)` +
			` ORDER BY p.title COLLATE NOCASE, p.url_key`
		args = append(append([]any{userID}, condArgs...), q.exclude)
	default:
		sqlq = `SELECT ` + pageCols
		for _, sf := range snippetFields {
			sqlq += `, ` + snippetSQL(sf.col)
		}
		sqlq += ` FROM page_search JOIN pages p ON p.id = page_search.rowid` + pageJoins + `
			WHERE page_search MATCH ? AND p.user_id = ?` + cond +
			` ORDER BY ` + rankSQL + `, p.title COLLATE NOCASE, p.url_key`
		args = append([]any{q.match, userID}, condArgs...)
	}
	if limit > 0 {
		sqlq += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, sqlq, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Result
	var pagesOut []Page
	for rows.Next() {
		var snips [5]string
		p, err := scanPage(rows, &snips[0], &snips[1], &snips[2], &snips[3], &snips[4])
		if err != nil {
			return nil, err
		}
		r := Result{Page: p}
		r.Match.Title = q.Highlight(p.DisplayTitle())
		r.Match.Description = q.Highlight(p.Description)
		for i, sf := range snippetFields {
			if containsMark(snips[i]) {
				r.Match.Snippet = &Snippet{Field: sf.name, HTML: renderSnippet(snips[i])}
				break
			}
		}
		out = append(out, r)
		pagesOut = append(pagesOut, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.addTagsAndLabels(ctx, userID, pagesOut); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Tags, out[i].Labels = pagesOut[i].Tags, pagesOut[i].Labels
	}
	return out, nil
}

func containsMark(s string) bool {
	for _, r := range s {
		if r == '' {
			return true
		}
	}
	return false
}

// CountSearch is how many pages a search with f would find (for "Also N
// matches in Removed"); 0 for an empty query.
func (s *Store) CountSearch(ctx context.Context, userID int64, f Filter) (int, error) {
	q := ParseQuery(f.Query)
	if q.Empty() {
		return 0, nil
	}
	cond, condArgs := filterSQL(f)
	var sqlq string
	var args []any
	if q.OnlyExclusions() {
		sqlq = `SELECT COUNT(*) FROM pages p WHERE p.user_id = ?` + cond +
			` AND p.id NOT IN (SELECT rowid FROM page_search WHERE page_search MATCH ?)`
		args = append(append([]any{userID}, condArgs...), q.exclude)
	} else {
		sqlq = `SELECT COUNT(*) FROM page_search JOIN pages p ON p.id = page_search.rowid
			WHERE page_search MATCH ? AND p.user_id = ?` + cond
		args = append([]any{q.match, userID}, condArgs...)
	}
	var n int
	err := s.db.QueryRowContext(ctx, sqlq, args...).Scan(&n)
	return n, err
}
