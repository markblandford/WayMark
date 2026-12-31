package web

import (
	"net/url"
	"strings"
	"testing"
)

// removedTree has three pages; removing helper pushes a tree with only "Live".
const removedTree = `{"toolbar":[` +
	`{"type":"bookmark","title":"Salary review","url":"https://hr.example/salary"},` +
	`{"type":"bookmark","title":"Holiday plans","url":"https://travel.example/"},` +
	`{"type":"bookmark","title":"Live page","url":"https://live.example/"}` +
	`],"menu":[],"other":[],"mobile":[]}`

// setupRemoved adds notes to the first two pages, then removes their bookmarks.
func setupRemoved(t *testing.T) (*env, string) {
	t.Helper()
	e := newEnv(t)
	key := e.pushPages(removedTree)
	for k, note := range map[string]string{"https://hr.example/salary": "salary review notes", "https://travel.example/": "holiday plans"} {
		id := e.pageID(k)
		e.web("POST", "/pages/"+id, "friend@example.com", e.withEdits(id, url.Values{"notes": {note}}))
	}
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, `{"base":1,"roots":{"toolbar":[{"type":"bookmark","title":"Live page","url":"https://live.example/"}],"menu":[],"other":[],"mobile":[]}}`)
	want(t, r, 200)
	return e, key
}

func TestRemovedPage_ListAndCount(t *testing.T) {
	t.Parallel()
	e, _ := setupRemoved(t)
	want(t, e.web("GET", "/pages", "friend@example.com", nil), 200, `<a href="/removed">Removed (2)</a>`)
	r := e.web("GET", "/removed", "friend@example.com", nil)
	want(t, r, 200, "salary review notes", "holiday plans", "Bookmark again", `href="/pages/`, `/delete">Delete</a>`)
	if strings.Contains(r.body, "Live page") {
		t.Error("a bookmarked page in Removed")
	}
	empty := newEnv(t)
	want(t, empty.web("GET", "/pages", "friend@example.com", nil), 200, "Removed (0)")
	want(t, empty.web("GET", "/removed", "friend@example.com", nil), 200, "Nothing has been removed.")
}

func TestRemovedPage_Search(t *testing.T) {
	t.Parallel()
	e, _ := setupRemoved(t)
	r := e.web("GET", "/removed?q=salary", "friend@example.com", nil)
	want(t, r, 200, `value="salary"`, "<mark>Salary</mark> review")
	if strings.Contains(r.body, "holiday plans") {
		t.Error("search in Removed listed a non-match")
	}
	want(t, e.web("GET", "/removed?q=live", "friend@example.com", nil), 200, "No removed pages match this search.")
}

func TestPagesList_ExcludesRemoved(t *testing.T) {
	t.Parallel()
	e, _ := setupRemoved(t)
	r := e.web("GET", "/pages", "friend@example.com", nil)
	want(t, r, 200, "Live page")
	for _, s := range []string{"Salary review", "Holiday plans", "not bookmarked", "bookmarked=no"} {
		if strings.Contains(r.body, s) {
			t.Errorf("Pages shows %q", s)
		}
	}
	want(t, e.web("GET", "/domains", "friend@example.com", nil), 200, "live.example")
	if strings.Contains(e.web("GET", "/domains", "friend@example.com", nil).body, "hr.example") {
		t.Error("Domains counts a removed page")
	}
}

func TestPagesList_SearchRemovedHint(t *testing.T) {
	t.Parallel()
	e, _ := setupRemoved(t)
	r := e.web("GET", "/pages?q=salary", "friend@example.com", nil)
	want(t, r, 200, "No bookmarked pages match this search.", `<a href="/removed?q=salary">Also 1 match in Removed</a>`)
	r = e.web("GET", "/pages?q=plans+OR+salary", "friend@example.com", nil)
	want(t, r, 200, "Also 2 matches in Removed")
	if strings.Contains(e.web("GET", "/pages?q=live", "friend@example.com", nil).body, "in Removed") {
		t.Error("hint without removed matches")
	}
}

func TestAPISearch_ExcludesRemoved(t *testing.T) {
	t.Parallel()
	e, key := setupRemoved(t)
	r, _ := e.apiReq("GET", "/api/ext/search?q=salary", key, "")
	want(t, r, 200, `{"results":[]}`)
}

func TestRebookmark(t *testing.T) {
	t.Parallel()
	e, key := setupRemoved(t)
	id := e.pageID("https://hr.example/salary")
	want(t, e.web("POST", "/pages/"+id+"/rebookmark", "admin@example.com", url.Values{}), 404)
	r := e.web("POST", "/pages/"+id+"/rebookmark", "friend@example.com", url.Values{})
	if r.code != 303 || r.loc != "/pages/"+id+"?rebookmarked=1" {
		t.Fatalf("%d %s", r.code, r.loc)
	}
	want(t, e.web("GET", r.loc, "friend@example.com", nil), 200, "Bookmarked again", "salary review notes")
	tree, _ := e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, tree, 200, `"title":"WayMark Inbox"`, `"url":"https://hr.example/salary"`)
	want(t, e.web("GET", "/pages", "friend@example.com", nil), 200, "Salary review", "Removed (1)")
	// Already bookmarked: nothing more happens.
	before, _ := e.apiReq("GET", "/api/ext/tree", key, "")
	e.web("POST", "/pages/"+id+"/rebookmark", "friend@example.com", url.Values{})
	after, _ := e.apiReq("GET", "/api/ext/tree", key, "")
	if before.body != after.body {
		t.Error("bookmarking a bookmarked page changed the tree")
	}
}

func TestDeleteConfirm(t *testing.T) {
	t.Parallel()
	e, _ := setupRemoved(t)
	id := e.pageID("https://travel.example/")
	conf := e.web("GET", "/pages/"+id+"/delete", "friend@example.com", nil)
	want(t, conf, 200, "Delete “Holiday plans”?", "can't be undone", `<a href="/removed">Cancel</a>`)
	want(t, e.web("GET", "/removed", "friend@example.com", nil), 200, "holiday plans") // the GET changed nothing
	want(t, e.web("POST", "/pages/"+id+"/delete", "admin@example.com", url.Values{}), 404)
	r := e.web("POST", "/pages/"+id+"/delete", "friend@example.com", url.Values{})
	if r.code != 303 || r.loc != "/removed?deleted=1" {
		t.Fatalf("%d %s", r.code, r.loc)
	}
	if strings.Contains(e.web("GET", "/removed", "friend@example.com", nil).body, "holiday plans") {
		t.Error("still listed after delete")
	}
	live := e.pageID("https://live.example/")
	want(t, e.web("GET", "/pages/"+live+"/delete", "friend@example.com", nil), 409, "Only removed pages")
	want(t, e.web("POST", "/pages/"+live+"/delete", "friend@example.com", url.Values{}), 409)
	want(t, e.web("GET", "/pages/"+live, "friend@example.com", nil), 200, "Live page")
}

func TestPageView_Removed(t *testing.T) {
	t.Parallel()
	e, _ := setupRemoved(t)
	id := e.pageID("https://hr.example/salary")
	want(t, e.web("GET", "/pages/"+id, "friend@example.com", nil), 200,
		"This page's bookmark was removed on ", `action="/pages/`+id+`/rebookmark"`, `href="/pages/`+id+`/delete">Delete</a>`,
		`<textarea id="notes"`) // the note is still editable
	live := e.pageID("https://live.example/")
	if strings.Contains(e.web("GET", "/pages/"+live, "friend@example.com", nil).body, "bookmark was removed") {
		t.Error("removed notice on a bookmarked page")
	}
}
