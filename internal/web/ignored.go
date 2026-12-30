package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/markblandford/waymark/internal/pages"
)

type ignoredData struct {
	Sites    []pages.IgnoredSite
	Input    string // the add form's value (kept after an error)
	Error    string
	Added    string
	Pages    string
	Replaced []string
	Removed  string
	Max      int
}

func (s *server) ignoredList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d := ignoredData{Added: q.Get("added"), Pages: q.Get("pages"), Removed: q.Get("removed")}
	if v := q.Get("replaced"); v != "" {
		d.Replaced = strings.Split(v, ",")
	}
	s.renderIgnored(w, r, http.StatusOK, d)
}

func (s *server) renderIgnored(w http.ResponseWriter, r *http.Request, status int, d ignoredData) {
	sites, err := s.Pages.IgnoredSites(r.Context(), currentUser(r).ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d.Sites, d.Max = sites, pages.MaxIgnoredSites
	s.render(w, r, status, "ignored.html", "Ignored sites", d)
}

// ignoredAdd adds an entry (from the list page or a confirmed shortcut).
func (s *server) ignoredAdd(w http.ResponseWriter, r *http.Request) {
	input := r.PostFormValue("site")
	res, err := s.Pages.IgnoreSite(r.Context(), currentUser(r).ID, input)
	var invalid *pages.ValidationError
	if errors.As(err, &invalid) {
		s.renderIgnored(w, r, http.StatusBadRequest, ignoredData{Input: input, Error: invalid.Msg})
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v := url.Values{"added": {res.Host}, "pages": {strconv.Itoa(res.Pages)}}
	if len(res.Replaced) > 0 {
		v.Set("replaced", strings.Join(res.Replaced, ","))
	}
	http.Redirect(w, r, "/ignored?"+v.Encode(), http.StatusSeeOther)
}

func (s *server) ignoredRemove(w http.ResponseWriter, r *http.Request) {
	host := r.PostFormValue("site")
	err := s.Pages.UnignoreSite(r.Context(), currentUser(r).ID, host)
	if errors.Is(err, pages.ErrNotFound) {
		s.pageError(w, r, http.StatusNotFound, "That site isn't on your ignore list.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if s.Worker != nil {
		s.Worker.Nudge() // its pages are pending again
	}
	http.Redirect(w, r, "/ignored?"+url.Values{"removed": {host}}.Encode(), http.StatusSeeOther)
}

type confirmData struct {
	Site   pages.IgnoredSite
	Return string
	Error  string
}

// ignoredConfirm shows what an Ignore shortcut would do. It changes nothing.
func (s *server) ignoredConfirm(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d := confirmData{Return: localPath(q.Get("return"), "/ignored")}
	site, err := s.Pages.Preview(r.Context(), currentUser(r).ID, q.Get("site"))
	var invalid *pages.ValidationError
	switch {
	case errors.As(err, &invalid):
		d.Error = invalid.Msg
		s.render(w, r, http.StatusBadRequest, "ignored_confirm.html", "Ignore a site", d)
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	d.Site = site
	s.render(w, r, http.StatusOK, "ignored_confirm.html", "Ignore "+site.Host, d)
}

// localPath returns p if it is a path on this site, else fallback, so a
// "return" link can't send the user elsewhere.
func localPath(p, fallback string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") {
		return fallback
	}
	return p
}

// ignoreLinks are the page view's shortcuts: its host without "www." and,
// when different, its registrable domain.
func ignoreLinks(p pages.Page) []navLink {
	host := strings.TrimPrefix(p.Host, "www.")
	if !strings.Contains(host, ".") {
		host = p.Host
	}
	ret := "/pages/" + strconv.FormatInt(p.ID, 10)
	link := func(site string) navLink {
		return navLink{Name: site, Href: "/ignored/confirm?" + url.Values{"site": {site}, "return": {ret}}.Encode()}
	}
	links := []navLink{link(host)}
	if p.Domain != "" && p.Domain != host {
		links = append(links, link(p.Domain))
	}
	return links
}
