package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/markblandford/waymark/internal/tree"
)

var rootLabels = map[string]string{
	"toolbar": "Toolbar",
	"menu":    "Menu",
	"other":   "Other bookmarks",
	"mobile":  "Mobile",
}

type historyData struct {
	Versions       []tree.Version
	Restored       int64 // set after a restore created a version
	RestoredFrom   int64
	AlreadyCurrent bool
}

func (s *server) history(w http.ResponseWriter, r *http.Request) {
	versions, err := s.Tree.List(r.Context(), currentUser(r).ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	q := r.URL.Query()
	d := historyData{Versions: versions, AlreadyCurrent: q.Get("current") == "1"}
	d.Restored, _ = strconv.ParseInt(q.Get("restored"), 10, 64)
	d.RestoredFrom, _ = strconv.ParseInt(q.Get("from"), 10, 64)
	s.render(w, r, http.StatusOK, "history.html", "History", d)
}

type rootView struct {
	Label string
	Nodes []tree.Node
}

type versionData struct {
	Version tree.Version
	Roots   []rootView // non-empty roots only
}

func pathVersion(r *http.Request) (int64, bool) {
	v, err := strconv.ParseInt(r.PathValue("version"), 10, 64)
	return v, err == nil && v > 0
}

func (s *server) historyVersion(w http.ResponseWriter, r *http.Request) {
	n, ok := pathVersion(r)
	if !ok {
		s.pageError(w, r, http.StatusNotFound, "No such version.")
		return
	}
	userID := currentUser(r).ID
	info, err := s.Tree.Info(r.Context(), userID, n)
	if errors.Is(err, tree.ErrNotFound) {
		s.pageError(w, r, http.StatusNotFound, "No such version.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	roots, err := s.Tree.Get(r.Context(), userID, n)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d := versionData{Version: info}
	for _, name := range tree.RootNames() {
		if nodes := roots.Root(name); len(nodes) > 0 {
			d.Roots = append(d.Roots, rootView{Label: rootLabels[name], Nodes: nodes})
		}
	}
	s.render(w, r, http.StatusOK, "history_version.html", "Version "+strconv.FormatInt(n, 10), d)
}

func (s *server) historyRestore(w http.ResponseWriter, r *http.Request) {
	from, ok := pathVersion(r)
	if !ok {
		s.pageError(w, r, http.StatusNotFound, "No such version.")
		return
	}
	v, changed, err := s.Tree.Restore(r.Context(), currentUser(r).ID, from)
	switch {
	case errors.Is(err, tree.ErrNotFound):
		s.pageError(w, r, http.StatusNotFound, "No such version.")
	case err != nil:
		s.serverError(w, r, err)
	case !changed:
		http.Redirect(w, r, "/history?current=1", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/history?restored="+strconv.FormatInt(v, 10)+"&from="+strconv.FormatInt(from, 10), http.StatusSeeOther)
	}
}

// isWebURL reports whether a bookmark URL should be rendered as a link.
// Everything else (javascript:, place:, chrome://, file:) is shown as text.
func isWebURL(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}
