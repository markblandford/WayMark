package web

import (
	"errors"
	"html/template"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/markblandford/waymark/internal/pages"
)

var linkRE = regexp.MustCompile(`https?://[^\s<>"']+`)

// linkify renders plain text safely: every piece is HTML-escaped first, and
// only http(s) addresses become links. Nothing in the text can become markup.
// (Line breaks are kept by CSS white-space: pre-wrap.)
func linkify(s string) template.HTML {
	var b strings.Builder
	last := 0
	for _, m := range linkRE.FindAllStringIndex(s, -1) {
		b.WriteString(template.HTMLEscapeString(s[last:m[0]]))
		u := strings.TrimRight(s[m[0]:m[1]], ".,;:!?)") // trailing punctuation is usually not part of the link
		esc := template.HTMLEscapeString(u)
		b.WriteString(`<a href="` + esc + `" rel="noopener noreferrer">` + esc + `</a>`)
		b.WriteString(template.HTMLEscapeString(s[m[0]+len(u) : m[1]]))
		last = m[1]
	}
	b.WriteString(template.HTMLEscapeString(s[last:]))
	return template.HTML(b.String())
}

type pagesData struct {
	Pages         []pages.Page
	Tags          []string
	Tag           string
	NotBookmarked bool
	Deleted       bool
}

func (s *server) pagesList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := pages.Filter{Tag: strings.TrimSpace(q.Get("tag")), NotBookmarked: q.Get("bookmarked") == "no"}
	userID := currentUser(r).ID
	list, err := s.Pages.List(r.Context(), userID, f)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	tags, err := s.Pages.Tags(r.Context(), userID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "pages.html", "Pages", pagesData{
		Pages: list, Tags: tags, Tag: f.Tag, NotBookmarked: f.NotBookmarked, Deleted: q.Get("deleted") == "1",
	})
}

type pageData struct {
	Page  pages.Page
	Notes string // form value (re-filled after an error)
	Tags  string
	Saved bool
	Error string
}

func (s *server) pageID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		s.pageError(w, r, http.StatusNotFound, "No such page.")
		return 0, false
	}
	return id, true
}

func (s *server) pageView(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pageID(w, r)
	if !ok {
		return
	}
	p, err := s.Pages.Get(r.Context(), currentUser(r).ID, id)
	if errors.Is(err, pages.ErrNotFound) {
		s.pageError(w, r, http.StatusNotFound, "No such page.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "page.html", p.Title, pageData{
		Page: p, Notes: p.Notes, Tags: strings.Join(p.Tags, ", "), Saved: r.URL.Query().Get("saved") == "1",
	})
}

func (s *server) pageSave(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pageID(w, r)
	if !ok {
		return
	}
	userID := currentUser(r).ID
	notes, tagsIn := r.FormValue("notes"), r.FormValue("tags")
	// Browsers send textarea line breaks as CRLF; store plain LF.
	notes = strings.ReplaceAll(notes, "\r\n", "\n")

	tags, err := pages.ParseTags(tagsIn)
	var deleted bool
	if err == nil {
		deleted, err = s.Pages.Save(r.Context(), userID, id, notes, tags)
	}
	var invalid *pages.ValidationError
	switch {
	case errors.Is(err, pages.ErrNotFound):
		s.pageError(w, r, http.StatusNotFound, "No such page.")
	case errors.As(err, &invalid):
		p, gerr := s.Pages.Get(r.Context(), userID, id)
		if gerr != nil {
			s.serverError(w, r, gerr)
			return
		}
		s.render(w, r, http.StatusBadRequest, "page.html", p.Title, pageData{Page: p, Notes: notes, Tags: tagsIn, Error: invalid.Msg})
	case err != nil:
		s.serverError(w, r, err)
	case deleted:
		http.Redirect(w, r, "/pages?deleted=1", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/pages/"+strconv.FormatInt(id, 10)+"?saved=1", http.StatusSeeOther)
	}
}
