package tree

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// InboxTitle is the folder the server adds saved bookmarks to.
const InboxTitle = "WayMark Inbox"

// InboxVia says where an Inbox save came from.
type InboxVia string

const (
	InboxAPI InboxVia = "api" // a device key, through /api/ext/inbox
	InboxWeb InboxVia = "web" // the web view's Add bookmark page
)

var hasScheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// NormalizeInboxInput trims the inputs, requires a URL, adds https:// when the
// URL has no scheme, and uses the URL as the title when the title is blank.
func NormalizeInboxInput(url, title string) (string, string, error) {
	url, title = strings.TrimSpace(url), strings.TrimSpace(title)
	if url == "" {
		return "", "", &ValidationError{Msg: "a URL is required"}
	}
	if !hasScheme.MatchString(url) {
		url = "https://" + url
	}
	if title == "" {
		title = url
	}
	if utf8.RuneCountInString(url) > MaxURL {
		return "", "", &ValidationError{Msg: fmt.Sprintf("url longer than %d characters", MaxURL)}
	}
	if utf8.RuneCountInString(title) > MaxTitle {
		return "", "", &ValidationError{Msg: fmt.Sprintf("title longer than %d characters", MaxTitle)}
	}
	return url, title, nil
}

var rootLabel = map[string]string{"toolbar": "Toolbar", "menu": "Menu", "other": "Other bookmarks", "mobile": "Mobile"}

// AddToInbox returns a copy of r with the bookmark at the top of the Inbox:
// the first folder titled InboxTitle directly in a root (checked in the order
// toolbar, menu, other, mobile), or a new one at the start of the toolbar.
// If the URL is already anywhere in the Inbox, it returns r unchanged and
// added == false. alsoIn lists the folder paths of the URL elsewhere.
func AddToInbox(r Roots, url, title string) (out Roots, added bool, alsoIn []string) {
	out = cloneRoots(r)
	var inbox *Node
	for _, name := range rootNames {
		list := out.list(name)
		for i := range *list {
			if n := &(*list)[i]; n.Type == TypeFolder && n.Title == InboxTitle {
				inbox = n
				break
			}
		}
		if inbox != nil {
			break
		}
	}

	if inbox != nil && containsURL(inbox.Children, url) {
		return r, false, nil
	}

	// Where else is it? Paths exclude the Inbox itself.
	for _, name := range rootNames {
		findPaths(*out.list(name), url, rootLabel[name], inbox, &alsoIn)
	}

	bm := Node{Type: TypeBookmark, Title: title, URL: url}
	if inbox == nil {
		out.Toolbar = append([]Node{{Type: TypeFolder, Title: InboxTitle, Children: []Node{bm}}}, out.Toolbar...)
	} else {
		inbox.Children = append([]Node{bm}, inbox.Children...)
	}
	return out, true, alsoIn
}

func (r *Roots) list(name string) *[]Node {
	for i, l := range r.lists() {
		if rootNames[i] == name {
			return l
		}
	}
	return nil
}

func cloneRoots(r Roots) Roots {
	var c Roots
	src, dst := r.lists(), c.lists()
	for i := range src {
		*dst[i] = cloneNodes(*src[i])
	}
	return c
}

func cloneNodes(ns []Node) []Node {
	if ns == nil {
		return nil
	}
	out := make([]Node, len(ns))
	for i, n := range ns {
		n.Children = cloneNodes(n.Children)
		out[i] = n
	}
	return out
}

func containsURL(ns []Node, url string) bool {
	for _, n := range ns {
		if (n.Type == TypeBookmark && n.URL == url) || (n.Type == TypeFolder && containsURL(n.Children, url)) {
			return true
		}
	}
	return false
}

func findPaths(ns []Node, url, path string, skip *Node, out *[]string) {
	found := false
	for i := range ns {
		n := &ns[i]
		switch {
		case n == skip:
		case n.Type == TypeBookmark && n.URL == url && !found:
			*out = append(*out, path)
			found = true // one entry per folder
		case n.Type == TypeFolder:
			findPaths(n.Children, url, path+" › "+n.Title, skip, out)
		}
	}
}

// InboxResult is the outcome of a save to the Inbox.
type InboxResult struct {
	Added   bool
	Version int64    // the new version, or the current one when nothing was added
	AlsoIn  []string // folder paths where the URL already was
}

// SaveToInbox adds a bookmark to the user's Inbox as a new version, reading
// the current version and writing the next in one transaction, like a push.
// keyID is the device for InboxAPI and 0 for InboxWeb. url and title must
// already be normalised (NormalizeInboxInput).
func (s *Store) SaveToInbox(ctx context.Context, userID int64, via InboxVia, keyID int64, url, title string) (InboxResult, error) {
	var res InboxResult
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		cur, curHash, err := latest(ctx, tx, userID)
		if err != nil {
			return err
		}
		roots := Roots{}
		if cur > 0 {
			if roots, err = getTx(ctx, tx, userID, cur); err != nil {
				return err
			}
		}
		next, added, alsoIn := AddToInbox(roots, url, title)
		res = InboxResult{Added: added, Version: cur, AlsoIn: alsoIn}
		if !added {
			return nil
		}
		if err := next.Validate(); err != nil {
			return err
		}
		o := origin{inbox: via}
		if via == InboxAPI {
			o.keyID = keyID
		}
		v, changed, err := s.insert(ctx, tx, userID, cur, curHash, next, o)
		if err != nil {
			return err
		}
		if !changed {
			// Adding a bookmark always changes the tree; this would be a bug.
			return fmt.Errorf("inbox save produced no change")
		}
		res.Version = v
		return nil
	})
	s.committed(res.Added, err)
	return res, err
}

// getTx reads a version inside a transaction.
func getTx(ctx context.Context, tx *sql.Tx, userID, version int64) (Roots, error) {
	var gz []byte
	if err := tx.QueryRowContext(ctx,
		`SELECT tree_gz FROM tree_versions WHERE user_id = ? AND version = ?`, userID, version).Scan(&gz); err != nil {
		return Roots{}, err
	}
	raw, err := gunzip(gz)
	if err != nil {
		return Roots{}, err
	}
	return Decode(raw)
}
