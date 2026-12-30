package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/markblandford/waymark/internal/pages"
	"github.com/markblandford/waymark/internal/tree"
)

type crumb struct{ Name, Href string }

type browseItem struct {
	Kind   string // "folder", "bookmark", "separator"
	Title  string
	URL    string
	Href   string // folder: deeper; bookmark: its page, if any
	Count  int    // folder: number of direct children
	WebURL bool
}

type browseData struct {
	Crumbs []crumb
	Items  []browseItem
	Roots  bool // listing the roots
}

// browse shows the current tree folder by folder. The address is a root name
// followed by child indexes (/browse/toolbar/0/3): folder titles repeat and
// can contain anything, while indexes into the current version cannot be
// mistaken. A path the current tree no longer has answers 404.
func (s *server) browse(w http.ResponseWriter, r *http.Request) {
	userID := currentUser(r).ID
	_, roots, err := s.Tree.Current(r.Context(), userID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	rest := strings.Trim(r.PathValue("path"), "/")
	if rest == "" {
		var items []browseItem
		for _, name := range tree.RootNames() {
			nodes := roots.Root(name)
			if name == "menu" && len(nodes) == 0 {
				continue
			}
			items = append(items, browseItem{Kind: "folder", Title: tree.RootLabel(name), Href: "/browse/" + name, Count: len(nodes)})
		}
		s.render(w, r, http.StatusOK, "browse.html", "Browse", browseData{Crumbs: []crumb{{"Bookmarks", "/browse"}}, Items: items, Roots: true})
		return
	}

	parts := strings.Split(rest, "/")
	idx := make([]int, 0, len(parts)-1)
	for _, p := range parts[1:] {
		i, err := strconv.Atoi(p)
		if err != nil {
			s.browseMissing(w, r)
			return
		}
		idx = append(idx, i)
	}
	nodes, path, ok := roots.At(parts[0], idx...)
	if !ok {
		s.browseMissing(w, r)
		return
	}

	crumbs := []crumb{{"Bookmarks", "/browse"}}
	for i, name := range path {
		crumbs = append(crumbs, crumb{name, "/browse/" + strings.Join(parts[:i+1], "/")})
	}
	base := "/browse/" + rest + "/"

	var keys []string
	for _, n := range nodes {
		if n.Type == tree.TypeBookmark {
			if k, ok := pages.Key(n.URL); ok {
				keys = append(keys, k)
			}
		}
	}
	ids, err := s.Pages.PageIDsByKey(r.Context(), userID, keys)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	items := make([]browseItem, 0, len(nodes))
	for i, n := range nodes {
		switch n.Type {
		case tree.TypeFolder:
			items = append(items, browseItem{Kind: "folder", Title: n.Title, Href: base + strconv.Itoa(i), Count: len(n.Children)})
		case tree.TypeBookmark:
			it := browseItem{Kind: "bookmark", Title: n.Title, URL: n.URL, WebURL: isWebURL(n.URL)}
			if k, ok := pages.Key(n.URL); ok {
				if id, ok := ids[k]; ok {
					it.Href = "/pages/" + strconv.FormatInt(id, 10)
				}
			}
			items = append(items, it)
		default:
			items = append(items, browseItem{Kind: "separator"})
		}
	}
	s.render(w, r, http.StatusOK, "browse.html", strings.Join(path, pages.PathSeparator), browseData{Crumbs: crumbs, Items: items})
}

func (s *server) browseMissing(w http.ResponseWriter, r *http.Request) {
	s.pageError(w, r, http.StatusNotFound, "That folder is not in your current bookmarks (they may have changed). Start again from Browse.")
}
