package web

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

const searchTree = `{"toolbar":[` +
	`{"type":"folder","title":"Work","children":[{"type":"bookmark","title":"Kubernetes networking","url":"https://k8s.example/net"}]},` +
	`{"type":"folder","title":"Personal","children":[{"type":"bookmark","title":"Kubernetes at home","url":"https://home.example/"}]},` +
	`{"type":"bookmark","title":"Ops log","url":"https://ops.example/"}` +
	`],"menu":[],"other":[],"mobile":[]}`

func TestNav_SearchBox(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("GET", "/history", "friend@example.com", nil), 200,
		`<form class="search" action="/pages" method="get" role="search">`, `id="search" name="q" value=""`, `<script src="/static/search.js" defer></script>`)
	// On the Pages list the box keeps the query and carries the other filters.
	r := e.web("GET", "/pages?q=kube&label=Work&domain=k8s.example", "friend@example.com", nil)
	want(t, r, 200, `name="q" value="kube"`, `<input type="hidden" name="label" value="Work">`, `<input type="hidden" name="domain" value="k8s.example">`)
	if strings.Contains(r.body, `type="hidden" name="q"`) {
		t.Error("query duplicated as a hidden field")
	}
	js := e.web("GET", "/static/search.js", "friend@example.com", nil)
	want(t, js, 200, `getElementById("search")`)
}

func TestPagesList_SearchWithLabel(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(searchTree)
	r := e.web("GET", "/pages?q=kube&label=Work", "friend@example.com", nil)
	want(t, r, 200, "<mark>Kubernetes</mark> networking", `aria-label="Remove filter Search: “kube”"`, `aria-label="Remove filter Label: Work"`)
	if strings.Contains(r.body, "at home") {
		t.Error("Personal page listed")
	}
	// Both: search alone lists both Kubernetes pages, most relevant first.
	want(t, e.web("GET", "/pages?q=kube", "friend@example.com", nil), 200, "<mark>Kubernetes</mark> at home", "<mark>Kubernetes</mark> networking")
}

func TestPagesList_RemoveSearchChip(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(searchTree)
	r := e.web("GET", "/pages?q=kube&label=Work", "friend@example.com", nil)
	want(t, r, 200, `href="/pages?label=Work" aria-label="Remove filter Search: “kube”"`)
	want(t, e.web("GET", "/pages?q=+..+&label=Work", "friend@example.com", nil), 200, `aria-label="Remove filter Label: Work"`)
	if r := e.web("GET", "/pages?q=+..+", "friend@example.com", nil); strings.Contains(r.body, "Search:") || !strings.Contains(r.body, "Ops log") {
		t.Error("an empty search shows a chip or hides pages")
	}
}

func TestPagesList_SearchEscapesSnippet(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(searchTree)
	id := e.pageID("https://ops.example/")
	e.web("POST", "/pages/"+id, "friend@example.com", e.withEdits(id, url.Values{"notes": {"<script>alert(1)</script> the migration failed"}}))
	r := e.web("GET", "/pages?q=migration", "friend@example.com", nil)
	want(t, r, 200, `<small class="snippet">Note: &lt;script&gt;alert(1)&lt;/script&gt; the <mark>migration</mark> failed</small>`)
	if strings.Contains(r.body, "<script>alert") {
		t.Error("unescaped script in results")
	}
	want(t, e.web("GET", "/pages?q=nothingmatches", "friend@example.com", nil), 200, "No bookmarked pages match this search.")
}

func TestAPISearch(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(searchTree)
	r, _ := e.apiReq("GET", "/api/ext/search?q=kube+net", key, "")
	want(t, r, 200)
	var body struct {
		Results []apiSearchResult `json:"results"`
	}
	if err := json.Unmarshal([]byte(r.body), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Results) != 1 || body.Results[0].URL != "https://k8s.example/net" || body.Results[0].Title != "Kubernetes networking" ||
		body.Results[0].Domain != "k8s.example" || !body.Results[0].Bookmarked || itoa(body.Results[0].ID) != e.pageID("https://k8s.example/net") {
		t.Errorf("%+v", body.Results)
	}
	r, _ = e.apiReq("GET", "/api/ext/search?q=kube&limit=1", key, "")
	want(t, r, 200, `"results":[{`)
	if strings.Count(r.body, `"id"`) != 1 {
		t.Errorf("limit 1: %s", r.body)
	}
	r, _ = e.apiReq("GET", "/api/ext/search?q=", key, "")
	want(t, r, 200, `{"results":[]}`)
	// Another user's key sees none of these pages.
	other, _ := e.newKey(e.admin, "admin")
	r, _ = e.apiReq("GET", "/api/ext/search?q=kube", other, "")
	want(t, r, 200, `{"results":[]}`)
}

func TestAPISearch_Unauthorized(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(searchTree)
	r, _ := e.apiReq("GET", "/api/ext/search?q=kube", "", "")
	want(t, r, 401)
	plain, k := e.newKey(e.friend, "revoked")
	if err := e.keys.Revoke(t.Context(), e.friend.ID, k.ID); err != nil {
		t.Fatal(err)
	}
	r, _ = e.apiReq("GET", "/api/ext/search?q=kube", plain, "")
	want(t, r, 401)
	if strings.Contains(r.body, "Kubernetes") {
		t.Error("pages returned")
	}
}

func TestAPISearch_BadLimit(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(searchTree)
	for _, l := range []string{"1000", "0", "-1", "abc", "1.5"} {
		r, _ := e.apiReq("GET", "/api/ext/search?q=go&limit="+l, key, "")
		want(t, r, 400, `"error":"limit must be a whole number from 1 to 100"`)
	}
}
