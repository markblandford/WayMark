package pages

import (
	"context"
	"sort"
	"strings"
)

// LabelNode is one label in the label tree: a folder name, the full path of
// folder names to it, and the number of distinct pages with it or any label
// below it.
type LabelNode struct {
	Name     string
	Segments []string
	Count    int
	Children []*LabelNode
}

// LabelTree returns the user's labels as a tree, sorted by name (ignoring
// ASCII case). Labels under different roots with the same path are one node.
func (s *Store) LabelTree(ctx context.Context, userID int64) ([]*LabelNode, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT l.page_id, l.label_key FROM page_locations l JOIN pages p ON p.id = l.page_id
		WHERE p.user_id = ? AND l.label_key <> ''`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type node struct {
		LabelNode
		pages map[int64]bool
		kids  map[string]*node
	}
	root := &node{kids: map[string]*node{}}
	for rows.Next() {
		var id int64
		var k string
		if err := rows.Scan(&id, &k); err != nil {
			return nil, err
		}
		cur := root
		segs := strings.Split(k, LabelSeparator)
		for i, seg := range segs {
			n := cur.kids[seg]
			if n == nil {
				n = &node{LabelNode: LabelNode{Name: seg, Segments: segs[: i+1 : i+1]}, pages: map[int64]bool{}, kids: map[string]*node{}}
				cur.kids[seg] = n
			}
			n.pages[id] = true // each page counts once per node, however many labels below
			cur = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var build func(n *node) []*LabelNode
	build = func(n *node) []*LabelNode {
		out := make([]*LabelNode, 0, len(n.kids))
		for _, k := range n.kids {
			ln := k.LabelNode
			ln.Count = len(k.pages)
			ln.Children = build(k)
			out = append(out, &ln)
		}
		sort.Slice(out, func(i, j int) bool {
			a, b := asciiLower(out[i].Name), asciiLower(out[j].Name)
			if a != b {
				return a < b
			}
			return out[i].Name < out[j].Name
		})
		return out
	}
	return build(root), nil
}

// DomainCount is a registrable domain and how many of the user's pages are on it.
type DomainCount struct {
	Domain string
	Count  int
}

// Domains lists the registrable domains of the user's pages, most pages first.
func (s *Store) Domains(ctx context.Context, userID int64) ([]DomainCount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT domain, COUNT(*) FROM pages WHERE user_id = ? AND bookmarked = 1
		GROUP BY domain ORDER BY COUNT(*) DESC, domain`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DomainCount
	for rows.Next() {
		var d DomainCount
		if err := rows.Scan(&d.Domain, &d.Count); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// PageIDsByKey returns the IDs of the user's pages for the given normalised
// URLs (for linking bookmarks to their pages when browsing).
func (s *Store) PageIDsByKey(ctx context.Context, userID int64, keys []string) (map[string]int64, error) {
	out := map[string]int64{}
	if len(keys) == 0 {
		return out, nil
	}
	q := `SELECT url_key, id FROM pages WHERE user_id = ? AND url_key IN (?` + strings.Repeat(",?", len(keys)-1) + `)`
	args := []any{userID}
	for _, k := range keys {
		args = append(args, k)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var id int64
		if err := rows.Scan(&k, &id); err != nil {
			return nil, err
		}
		out[k] = id
	}
	return out, rows.Err()
}
