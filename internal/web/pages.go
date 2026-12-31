package web

import (
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/markblandford/waymark/internal/pages"
	"github.com/markblandford/waymark/internal/tree"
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

type chip struct{ Text, Href string }

// navLink is a sidebar entry whose link keeps the other active filters.
type navLink struct {
	Name     string
	Count    int
	Href     string
	Active   bool
	Children []navLink
}

type pagesData struct {
	Pages  []pages.Result
	Labels []navLink
	Tags   []navLink
	Filter pages.Filter
	Chips  []chip

	RemovedCount int // pages in the Removed area (sidebar)
	AlsoRemoved  int // removed pages that also match the search
}

// filterFromQuery reads the combined filter: label (repeated, one folder name
// each), tag, domain and bookmarked=no.
func filterFromQuery(q url.Values) pages.Filter {
	var label []string
	for _, seg := range q["label"] {
		if seg != "" {
			label = append(label, seg)
		}
	}
	return pages.Filter{
		Label:  label,
		Tag:    strings.TrimSpace(q.Get("tag")),
		Domain: strings.TrimSpace(q.Get("domain")),
		Query:  strings.TrimSpace(q.Get("q")),
	}
}

// pagesHref is the Pages list URL for the current query with key replaced
// by values (none: removed). Other filters are kept, so they combine.
func pagesHref(cur url.Values, key string, values ...string) string {
	q := url.Values{}
	for k, v := range cur {
		if k != key && k != "deleted" {
			q[k] = v
		}
	}
	for _, v := range values {
		q.Add(key, v)
	}
	if len(q) == 0 {
		return "/pages"
	}
	return "/pages?" + q.Encode()
}

func labelLinks(ns []*pages.LabelNode, cur url.Values, active []string) []navLink {
	out := make([]navLink, 0, len(ns))
	for _, n := range ns {
		out = append(out, navLink{
			Name:     n.Name,
			Count:    n.Count,
			Href:     pagesHref(cur, "label", n.Segments...),
			Active:   strings.Join(n.Segments, "\x1f") == strings.Join(active, "\x1f"),
			Children: labelLinks(n.Children, cur, active),
		})
	}
	return out
}

// labelHref links to the Pages list filtered by a label.
func labelHref(segments []string) string {
	return "/pages?" + url.Values{"label": segments}.Encode()
}

func (s *server) pagesList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := filterFromQuery(q)
	userID := currentUser(r).ID
	ctx := r.Context()
	if pages.ParseQuery(f.Query).Empty() {
		f.Query = "" // nothing searchable: no search, no chip
	}
	list, err := s.Pages.Search(ctx, userID, f, 0)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	labels, err := s.Pages.LabelTree(ctx, userID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	tags, err := s.Pages.Tags(ctx, userID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var chips []chip
	if f.Query != "" {
		chips = append(chips, chip{"Search: \u201c" + f.Query + "\u201d", pagesHref(q, "q")})
	}
	if len(f.Label) > 0 {
		chips = append(chips, chip{"Label: " + strings.Join(f.Label, pages.PathSeparator), pagesHref(q, "label")})
	}
	if f.Tag != "" {
		chips = append(chips, chip{"Tag: " + f.Tag, pagesHref(q, "tag")})
	}
	if f.Domain != "" {
		chips = append(chips, chip{"Domain: " + f.Domain, pagesHref(q, "domain")})
	}
	var tagLinks []navLink
	for _, t := range tags {
		tagLinks = append(tagLinks, navLink{Name: t, Href: pagesHref(q, "tag", t), Active: strings.EqualFold(t, f.Tag)})
	}
	removed, err := s.Pages.CountRemoved(ctx, userID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// "Also N matches in Removed": removed pages are left out of results,
	// but a search never silently misses a note.
	var alsoRemoved int
	if f.Query != "" {
		if alsoRemoved, err = s.Pages.CountSearch(ctx, userID, pages.Filter{Query: f.Query, Removed: true}); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	s.render(w, r, http.StatusOK, "pages.html", "Pages", pagesData{
		Pages: list, Labels: labelLinks(labels, q, f.Label), Tags: tagLinks, Filter: f, Chips: chips,
		RemovedCount: removed, AlsoRemoved: alsoRemoved,
	})
}

type pageData struct {
	Page         pages.Page
	Edits        int64               // the edit count the form starts from
	Focus        string              // "note" or "tags": the field to put the cursor in (?edit=)
	Rebookmarked bool                // just bookmarked again from Removed
	Conflict     *pages.ChangedError // the current note and tags, after a refused save
	IgnoreLinks  []navLink
	Fetching     bool   // fetching is on (shows "Fetch again")
	Fetched      string // outcome of "Fetch again", if just done
	Notes        string // form value (re-filled after an error)
	Tags         string
	Saved        bool
	Error        string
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
	s.render(w, r, http.StatusOK, "page.html", p.DisplayTitle(), pageData{
		Page: p, Notes: p.Notes, Tags: strings.Join(p.Tags, ", "), Saved: r.URL.Query().Get("saved") == "1",
		Fetching: s.Worker != nil, Fetched: r.URL.Query().Get("fetched"), IgnoreLinks: ignoreLinks(p), Edits: p.Edits,
		Focus: editFocus(r.URL.Query().Get("edit")), Rebookmarked: r.URL.Query().Get("rebookmarked") == "1",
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

	// A form without a valid edit count (for example one opened before the
	// count existed) is treated as a conflict: it can't prove it isn't
	// overwriting a newer edit.
	base, cerr := strconv.ParseInt(r.FormValue("edits"), 10, 64)
	if cerr != nil {
		base = -1
	}
	tags, err := pages.ParseTags(tagsIn)
	var deleted bool
	if err == nil {
		deleted, _, err = s.Pages.Save(r.Context(), userID, id, base, notes, tags)
	}
	var invalid *pages.ValidationError
	var changed *pages.ChangedError
	rerender := func(status int, d pageData) {
		p, gerr := s.Pages.Get(r.Context(), userID, id)
		if gerr != nil {
			s.serverError(w, r, gerr)
			return
		}
		d.Page, d.Notes, d.Tags, d.Fetching, d.IgnoreLinks = p, notes, tagsIn, s.Worker != nil, ignoreLinks(p)
		s.render(w, r, status, "page.html", p.DisplayTitle(), d)
	}
	switch {
	case errors.Is(err, pages.ErrNotFound):
		s.pageError(w, r, http.StatusNotFound, "No such page.")
	case errors.As(err, &invalid):
		rerender(http.StatusBadRequest, pageData{Error: invalid.Msg, Edits: base})
	case errors.As(err, &changed):
		// The user's text stays in the form; saving again (after merging)
		// starts from the current count.
		rerender(http.StatusConflict, pageData{Conflict: changed, Edits: changed.Edits,
			Error: "This page's note or tags were changed elsewhere since you opened it. The current version is shown below; your text is still in the form. Merge them and save again."})
	case err != nil:
		s.serverError(w, r, err)
	case deleted:
		http.Redirect(w, r, "/removed?deleted=1", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/pages/"+strconv.FormatInt(id, 10)+"?saved=1", http.StatusSeeOther)
	}
}

// icon serves the signed-in user's stored favicon for a host. Icons are only
// ever served by WayMark, never linked from the site.
func (s *server) icon(w http.ResponseWriter, r *http.Request) {
	ct, data, err := s.Pages.Icon(r.Context(), currentUser(r).ID, r.PathValue("host"))
	if errors.Is(err, pages.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}

// pageFetch fetches a page's details again, now ("Fetch again").
func (s *server) pageFetch(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pageID(w, r)
	if !ok {
		return
	}
	if s.Worker == nil {
		s.pageError(w, r, http.StatusNotFound, "Fetching is turned off on this server.")
		return
	}
	o, err := s.Worker.FetchNow(r.Context(), currentUser(r).ID, id)
	if errors.Is(err, pages.ErrIgnored) {
		http.Redirect(w, r, "/pages/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
		return
	}
	if errors.Is(err, pages.ErrNotFound) {
		s.pageError(w, r, http.StatusNotFound, "No such page.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/pages/"+strconv.FormatInt(id, 10)+"?fetched="+url.QueryEscape(o.Status), http.StatusSeeOther)
}

// editFocus is the field an "Edit note" or "Edit tags" link asks for.
func editFocus(v string) string {
	if v == "note" || v == "tags" {
		return v
	}
	return ""
}

// notePreview is the start of a note for lists: up to 200 characters, cut
// at a word, on one line.
func notePreview(note string) string {
	s := strings.Join(strings.Fields(note), " ")
	if r := []rune(s); len(r) > 200 {
		cut := string(r[:200])
		if i := strings.LastIndex(cut, " "); i > 100 {
			cut = cut[:i]
		}
		return cut + "…"
	}
	return s
}

type removedData struct {
	Pages   []pages.Result
	Query   string
	Count   int
	Deleted bool
}

// removedList is the Removed area: pages whose bookmarks are gone but which
// are kept for their note, most recently removed first, or matching ?q=.
func (s *server) removedList(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if pages.ParseQuery(q).Empty() {
		q = ""
	}
	userID := currentUser(r).ID
	list, err := s.Pages.Search(r.Context(), userID, pages.Filter{Removed: true, Query: q}, 0)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	n, err := s.Pages.CountRemoved(r.Context(), userID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "removed.html", "Removed", removedData{Pages: list, Query: q, Count: n, Deleted: r.URL.Query().Get("deleted") == "1"})
}

// rebookmark saves a removed page's address to the WayMark Inbox; the new
// version bookmarks the page again in the same transaction.
func (s *server) rebookmark(w http.ResponseWriter, r *http.Request) {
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
	if !p.Bookmarked {
		if _, err := s.saveToInbox(r, tree.InboxWeb, 0, p.Key, p.Title); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	http.Redirect(w, r, "/pages/"+strconv.FormatInt(id, 10)+"?rebookmarked=1", http.StatusSeeOther)
}

// deleteConfirm asks before deleting a removed page. It changes nothing.
func (s *server) deleteConfirm(w http.ResponseWriter, r *http.Request) {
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
	if p.Bookmarked {
		s.pageError(w, r, http.StatusConflict, "Only removed pages can be deleted here. Remove the bookmark in your browser first.")
		return
	}
	s.render(w, r, http.StatusOK, "delete_confirm.html", "Delete "+p.DisplayTitle(), p)
}

func (s *server) deletePage(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pageID(w, r)
	if !ok {
		return
	}
	err := s.Pages.DeleteRemoved(r.Context(), currentUser(r).ID, id)
	switch {
	case errors.Is(err, pages.ErrNotFound):
		s.pageError(w, r, http.StatusNotFound, "No such page.")
	case errors.Is(err, pages.ErrBookmarked):
		s.pageError(w, r, http.StatusConflict, "Only removed pages can be deleted here. Remove the bookmark in your browser first.")
	case err != nil:
		s.serverError(w, r, err)
	default:
		http.Redirect(w, r, "/removed?deleted=1", http.StatusSeeOther)
	}
}

// iconNames are the icons in static/icons.svg (tools/vendor-ui.mjs).
var iconNames = map[string]bool{
	"search": true, "settings": true, "bookmark": true, "inbox": true, "notebook-pen": true, "tag": true,
	"folder": true, "globe": true, "history": true, "monitor-smartphone": true, "camera": true, "archive": true,
	"trash-2": true, "refresh-cw": true, "check": true, "x": true, "external-link": true, "eye-off": true,
	"chevron-right": true, "log-out": true,
}

// icon draws a sprite icon in the text colour. It's always hidden from
// assistive technology: the text next to it, or the control's aria-label,
// says what it means.
func icon(name string) template.HTML {
	if !iconNames[name] {
		panic("unknown icon " + name) // a template mistake, caught by tests
	}
	return template.HTML(`<svg class="icon" aria-hidden="true" focusable="false"><use href="/static/icons.svg#` + name + `"></use></svg>`)
}
