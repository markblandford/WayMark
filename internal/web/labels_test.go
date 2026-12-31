package web

import (
	"net/url"
	"strings"
	"testing"
)

const labelTree = `{"toolbar":[` +
	`{"type":"folder","title":"Work","children":[` +
	`{"type":"folder","title":"Go","children":[{"type":"bookmark","title":"GoDoc","url":"https://go.dev/doc"}]},` +
	`{"type":"bookmark","title":"Plan","url":"https://example.com/plan"},` +
	`{"type":"bookmark","title":"GoBlog","url":"https://go.dev/blog"},` +
	`{"type":"separator"},` +
	`{"type":"bookmark","title":"Bookmarklet","url":"javascript:void(0)"}]},` +
	`{"type":"folder","title":"Personal","children":[{"type":"bookmark","title":"Play","url":"https://go.dev/play"}]}],` +
	`"menu":[],"other":[{"type":"folder","title":"Work","children":[{"type":"bookmark","title":"Other work","url":"https://other.example/"}]}],"mobile":[]}`

func TestPagesList_LabelSidebar(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(labelTree)
	page := e.web("GET", "/pages", "friend@example.com", nil)
	// Work merges toolbar and other bookmarks: GoDoc, Plan, GoBlog, Other work.
	want(t, page, 200, `<aside id="sidebar">`,
		`<a href="/pages?label=Work">Work</a> <small>4</small>`,
		`<a href="/pages?label=Work&amp;label=Go">Go</a> <small>1</small>`,
		`<a href="/pages?label=Personal">Personal</a> <small>1</small>`,
		`<a href="/domains">`, "Domains</a>")
	rows := tableRows(page.body)
	var docRow string
	for _, r := range rows {
		if strings.Contains(r, "GoDoc") {
			docRow = r
		}
	}
	if !strings.Contains(docRow, "Work › Go") {
		t.Errorf("labels column: %s", docRow)
	}
}

func TestPagesList_CombineLabelAndDomain(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(labelTree)
	page := e.web("GET", "/pages?label=Work&domain=go.dev", "friend@example.com", nil)
	rows := tableRows(page.body)
	if len(rows) != 2 || !strings.Contains(strings.Join(rows, ""), "GoDoc") || !strings.Contains(strings.Join(rows, ""), "GoBlog") {
		t.Fatalf("rows: %v", rows)
	}
	want(t, page, 200, `aria-label="Remove filter Label: Work"`, `aria-label="Remove filter Domain: go.dev"`, "Clear all")
	// The sidebar keeps the domain when choosing another label.
	want(t, page, 200, `href="/pages?domain=go.dev&amp;label=Personal"`)
}

func TestPagesList_ChipRemovesOneFilter(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(labelTree)
	page := e.web("GET", "/pages?label=Work&domain=go.dev", "friend@example.com", nil)
	want(t, page, 200, `<a class="chip" href="/pages?label=Work" aria-label="Remove filter Domain: go.dev">`)
	rows := tableRows(e.web("GET", "/pages?label=Work", "friend@example.com", nil).body)
	if len(rows) != 4 {
		t.Errorf("Work only: %d rows", len(rows))
	}
}

func TestPagesList_NoTagsSectionUntilUsed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(labelTree)
	if strings.Contains(e.web("GET", "/pages", "friend@example.com", nil).body, "<h2>Tags</h2>") {
		t.Error("tags section shown before any tag is used")
	}
	e.web("POST", "/pages/"+e.pageID("https://go.dev/doc"), "friend@example.com", e.withEdits(e.pageID("https://go.dev/doc"), url.Values{"tags": {"reading"}}))
	want(t, e.web("GET", "/pages", "friend@example.com", nil), 200, "<h2>Tags</h2>", `href="/pages?tag=reading"`)
}

func TestDomainsPage(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(labelTree)
	page := e.web("GET", "/domains", "friend@example.com", nil)
	rows := tableRows(page.body)
	if len(rows) != 3 || !strings.Contains(rows[0], `<a href="/pages?domain=go.dev">go.dev</a></td><td>3`) {
		t.Fatalf("rows: %v", rows)
	}
	if got := len(tableRows(e.web("GET", "/pages?domain=go.dev", "friend@example.com", nil).body)); got != 3 {
		t.Errorf("filtered: %d", got)
	}
}

func TestBrowse_Roots(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(labelTree)
	page := e.web("GET", "/browse", "friend@example.com", nil)
	want(t, page, 200, `<a href="/browse/toolbar">Toolbar</a> <small>2</small>`, `<a href="/browse/other">Other bookmarks</a>`, `<a href="/browse/mobile">Mobile</a>`)
	if strings.Contains(page.body, "/browse/menu") {
		t.Error("empty menu root shown")
	}
}

func TestBrowse_FolderContents(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(labelTree)
	page := e.web("GET", "/browse/toolbar/0", "friend@example.com", nil)
	want(t, page, 200,
		`<a href="/browse">Bookmarks</a> › <a href="/browse/toolbar">Toolbar</a> › <a href="/browse/toolbar/0">Work</a>`,
		`<a href="/browse/toolbar/0/0">Go</a> <small>1</small>`,
		`<a href="/pages/`+e.pageID("https://example.com/plan")+`">Plan</a>`,
		`class="separator"`,
		"Bookmarklet", "<code>javascript:void(0)</code>")
	if strings.Contains(page.body, `href="javascript`) {
		t.Error("bookmarklet rendered as a link")
	}
	want(t, e.web("GET", "/browse/toolbar/0/0", "friend@example.com", nil), 200, ">GoDoc</a>")
}

func TestBrowse_Stale404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(labelTree)
	for _, p := range []string{"/browse/toolbar/9", "/browse/toolbar/0/1", "/browse/nope", "/browse/toolbar/x"} {
		want(t, e.web("GET", p, "friend@example.com", nil), 404, "Start again from Browse")
	}
}

func TestPageView_ShowsLabels(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(labelTree)
	page := e.web("GET", "/pages/"+e.pageID("https://go.dev/doc"), "friend@example.com", nil)
	want(t, page, 200, `Labels: <a href="/pages?label=Work&amp;label=Go">Work › Go</a>`, "<summary>Tags (optional)</summary>")
	if strings.Index(page.body, "Tags (optional)") < strings.Index(page.body, `name="notes"`) {
		t.Error("tags should come after notes")
	}
}
