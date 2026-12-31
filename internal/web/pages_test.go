package web

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/markblandford/waymark/internal/pages"
)

func TestLinkify(t *testing.T) {
	t.Parallel()
	got := string(linkify("**Read** https://go.dev/doc. <b>x</b> \"q\" javascript:alert(1) http://a.example/?q=<x>"))
	for _, want := range []string{
		"**Read** ",
		`<a href="https://go.dev/doc" rel="noopener noreferrer">https://go.dev/doc</a>.`,
		"&lt;b&gt;x&lt;/b&gt;",
		"&#34;q&#34;",
		"javascript:alert(1)",
		`<a href="http://a.example/?q=" rel="noopener noreferrer">http://a.example/?q=</a>&lt;x&gt;`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "<b>") || strings.Contains(got, `href="javascript`) {
		t.Errorf("unsafe output: %s", got)
	}
}

// pushTree pushes a toolbar of bookmarks for the friend and returns the key.
func (e *env) pushPages(roots string) string {
	e.t.Helper()
	key, _ := e.newKey(e.friend, "k")
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, `{"roots":`+roots+`}`)
	if r.code != 200 {
		e.t.Fatalf("push: %d %s", r.code, r.body)
	}
	return key
}

func (e *env) pageID(key string) string {
	e.t.Helper()
	ps := pages.NewStore(e.db)
	l, _ := ps.List(context.Background(), e.friend.ID, pages.Filter{})
	removed, _ := ps.List(context.Background(), e.friend.ID, pages.Filter{Removed: true})
	for _, p := range append(l, removed...) {
		if p.Key == key {
			return itoa(p.ID)
		}
	}
	e.t.Fatalf("no page %s", key)
	return ""
}

const twoFolders = `{"toolbar":[{"type":"folder","title":"Work","children":[{"type":"bookmark","title":"Go","url":"https://pkg.go.dev/"}]},` +
	`{"type":"bookmark","title":"zebra","url":"https://z.example/"}],"menu":[],` +
	`"other":[{"type":"bookmark","title":"Go docs","url":"https://pkg.go.dev/?utm_source=x"},{"type":"bookmark","title":"Apple","url":"https://a.example/"}],"mobile":[]}`

func TestPagesList_Sorted(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	rows := tableRows(e.web("GET", "/pages", "friend@example.com", nil).body)
	if len(rows) != 3 || !strings.Contains(rows[0], "Apple") || !strings.Contains(rows[1], ">Go<") || !strings.Contains(rows[2], "zebra") {
		t.Fatalf("rows: %v", rows)
	}
	if !strings.Contains(rows[1], "<td>go.dev</td>") {
		t.Errorf("domain: %s", rows[1])
	}
}

func TestPagesList_FilterByTag(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	r := e.web("POST", "/pages/"+e.pageID("https://a.example/"), "friend@example.com", e.withEdits(e.pageID("https://a.example/"), url.Values{"tags": {"Fruit, red"}}))
	if r.code != 303 {
		t.Fatalf("save: %d %s", r.code, r.body)
	}
	page := e.web("GET", "/pages?tag=fruit", "friend@example.com", nil)
	rows := tableRows(page.body)
	if len(rows) != 1 || !strings.Contains(rows[0], "Apple") || !strings.Contains(rows[0], "Fruit, red") {
		t.Fatalf("rows: %v", rows)
	}
	want(t, page, 200, `href="/pages?tag=Fruit"`, `aria-label="Remove filter Tag: fruit"`)
}

func TestPagesList_FilterNotBookmarked(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(twoFolders)
	e.web("POST", "/pages/"+e.pageID("https://z.example/"), "friend@example.com", e.withEdits(e.pageID("https://z.example/"), url.Values{"notes": {"keep me"}}))
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, `{"base":1,"roots":{"toolbar":[],"menu":[],"other":[],"mobile":[]}}`)
	want(t, r, 200)
	// It leaves Pages (the old ?bookmarked=no filter is ignored) for Removed.
	for _, path := range []string{"/pages", "/pages?bookmarked=no"} {
		for _, row := range tableRows(e.web("GET", path, "friend@example.com", nil).body) {
			if strings.Contains(row, "zebra") {
				t.Errorf("%s lists the removed page", path)
			}
		}
	}
	rows := tableRows(e.web("GET", "/removed", "friend@example.com", nil).body)
	if len(rows) != 1 || !strings.Contains(rows[0], "zebra") || !strings.Contains(rows[0], "keep me") {
		t.Fatalf("removed rows: %v", rows)
	}
}

func TestPageView_ShowsLocationsAndDomains(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	want(t, e.web("GET", "/pages/"+e.pageID("https://pkg.go.dev/"), "friend@example.com", nil), 200,
		"<h1>Go</h1>", `<a href="https://pkg.go.dev/"`, `Domain: <a href="/pages?domain=go.dev">go.dev</a> (host pkg.go.dev)`, "Labels: ",
		"Bookmarked in: Toolbar › Work; Other bookmarks")
}

func TestPageView_NoteRendering(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	id := e.pageID("https://a.example/")
	e.web("POST", "/pages/"+id, "friend@example.com", e.withEdits(id, url.Values{"notes": {"**Read** https://go.dev/doc\r\n<script>alert(1)</script>"}}))
	page := e.web("GET", "/pages/"+id, "friend@example.com", nil)
	want(t, page, 200, "**Read** <a href=\"https://go.dev/doc\"", "&lt;script&gt;alert(1)&lt;/script&gt;")
	if strings.Contains(page.body, "<script>alert") {
		t.Error("note rendered as HTML")
	}
}

func TestPageSave_NotesAndTags(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	id := e.pageID("https://a.example/")
	r := e.web("POST", "/pages/"+id, "friend@example.com", e.withEdits(id, url.Values{"notes": {"line 1\r\nline 2"}, "tags": {" Go, learning ,go,, Reading "}}))
	if r.code != 303 || r.loc != "/pages/"+id+"?saved=1" {
		t.Fatalf("%d %s", r.code, r.loc)
	}
	want(t, e.web("GET", r.loc, "friend@example.com", nil), 200, "Saved.", `value="Go, learning, Reading"`)
	p, _ := pages.NewStore(e.db).Get(context.Background(), e.friend.ID, mustInt(id))
	if p.Notes != "line 1\nline 2" {
		t.Errorf("notes %q", p.Notes)
	}
}

func mustInt(s string) int64 {
	var n int64
	for _, c := range s {
		n = n*10 + int64(c-'0')
	}
	return n
}

func TestPageSave_TooLong400(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	id := e.pageID("https://a.example/")
	want(t, e.web("POST", "/pages/"+id, "friend@example.com", e.withEdits(id, url.Values{"notes": {strings.Repeat("x", pages.MaxNotes+1)}})), 400, "a note can be at most")
	want(t, e.web("POST", "/pages/"+id, "friend@example.com", e.withEdits(id, url.Values{"tags": {strings.Repeat("t", 101)}})), 400, "a tag can be at most")
}

func TestPageView_OtherUser404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	id := e.pageID("https://a.example/")
	want(t, e.web("GET", "/pages/"+id, "admin@example.com", nil), 404)
	want(t, e.web("GET", "/pages/abc", "friend@example.com", nil), 404)
}

func TestPageSave_OtherUser404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	id := e.pageID("https://a.example/")
	want(t, e.web("POST", "/pages/"+id, "admin@example.com", e.withEdits(id, url.Values{"notes": {"hijack"}})), 404)
	p, _ := pages.NewStore(e.db).Get(context.Background(), e.friend.ID, mustInt(id))
	if p.Notes != "" {
		t.Error("another user's save changed the page")
	}
}

func TestPageSave_CrossSiteRejected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	id := e.pageID("https://a.example/")
	want(t, e.web("POST", "/pages/"+id, "friend@example.com", e.withEdits(id, url.Values{"notes": {"x"}}), "Sec-Fetch-Site", "cross-site"), 403)
}

func TestPageSave_UnbookmarkedEmptiedIsRemoved(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(twoFolders)
	id := e.pageID("https://a.example/")
	e.web("POST", "/pages/"+id, "friend@example.com", e.withEdits(id, url.Values{"notes": {"x"}}))
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, `{"base":1,"roots":{"toolbar":[],"menu":[],"other":[],"mobile":[]}}`)
	want(t, r, 200)
	r = e.web("POST", "/pages/"+id, "friend@example.com", e.withEdits(id, url.Values{"notes": {""}}))
	if r.code != 303 || r.loc != "/removed?deleted=1" {
		t.Fatalf("%d %s", r.code, r.loc)
	}
	want(t, e.web("GET", r.loc, "friend@example.com", nil), 200, "Deleted. A page without bookmarks is kept only while it has a note.")
}

// withEdits adds a page's current edit count to a page-form post, as a form
// opened just now would carry.
func (e *env) withEdits(id string, v url.Values) url.Values {
	var edits int64
	e.db.QueryRow(`SELECT edits FROM pages WHERE id = ?`, id).Scan(&edits)
	v.Set("edits", strconv.FormatInt(edits, 10))
	return v
}

func TestPageSave_Conflict(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	id := e.pageID("https://pkg.go.dev/")
	// Two tabs opened at count 0.
	r := e.web("POST", "/pages/"+id, "friend@example.com", url.Values{"notes": {"from tab one"}, "tags": {"one"}, "edits": {"0"}})
	if r.code != 303 {
		t.Fatalf("first save: %d %s", r.code, r.body)
	}
	r = e.web("POST", "/pages/"+id, "friend@example.com", url.Values{"notes": {"from tab two"}, "tags": {"two"}, "edits": {"0"}})
	want(t, r, 409, "changed elsewhere since you opened it", "<h2>Current version</h2>", "from tab one", "Tags: one",
		`<textarea id="notes" name="notes" rows="8" cols="70">from tab two</textarea>`, `name="tags" value="two"`,
		`<input type="hidden" name="edits" value="1">`)
	page := e.web("GET", "/pages/"+id, "friend@example.com", nil)
	want(t, page, 200, "from tab one")
	// Saving again from the refused form (now carrying count 1) succeeds.
	r = e.web("POST", "/pages/"+id, "friend@example.com", url.Values{"notes": {"merged"}, "tags": {"one, two"}, "edits": {"1"}})
	if r.code != 303 {
		t.Fatalf("merged save: %d %s", r.code, r.body)
	}
	want(t, e.web("GET", "/pages/"+id, "friend@example.com", nil), 200, "merged", `<input type="hidden" name="edits" value="2">`)
}

func TestPageSave_MissingEditsIsConflict(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	id := e.pageID("https://pkg.go.dev/")
	for _, v := range []url.Values{{"notes": {"old tab"}}, {"notes": {"bad"}, "edits": {"x"}}} {
		want(t, e.web("POST", "/pages/"+id, "friend@example.com", v), 409, "changed elsewhere")
	}
	if strings.Contains(e.web("GET", "/pages/"+id, "friend@example.com", nil).body, "old tab") {
		t.Error("a form without a count overwrote the note")
	}
}

func TestPageView_EditFocus(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(twoFolders)
	id := e.pageID("https://pkg.go.dev/")
	note := e.web("GET", "/pages/"+id+"?edit=note", "friend@example.com", nil)
	want(t, note, 200, `<textarea id="notes" name="notes" rows="8" cols="70" autofocus>`)
	if strings.Contains(note.body, "<details open>") {
		t.Error("tags opened for ?edit=note")
	}
	tags := e.web("GET", "/pages/"+id+"?edit=tags", "friend@example.com", nil)
	want(t, tags, 200, "<details open><summary>Tags (optional)</summary>", `placeholder="reading, to do" autofocus>`)
	for _, q := range []string{"", "?edit=other", "?edit=note%22"} {
		if strings.Contains(e.web("GET", "/pages/"+id+q, "friend@example.com", nil).body, "autofocus") {
			t.Errorf("%q focuses a field", q)
		}
	}
}
