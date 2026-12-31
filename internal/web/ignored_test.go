package web

import (
	"context"

	"github.com/markblandford/waymark/internal/pages"
	"net/url"
	"strings"
	"testing"
)

const bankTree = `{"toolbar":[` +
	`{"type":"bookmark","title":"Bank login","url":"https://secure.mybank.com/login"},` +
	`{"type":"bookmark","title":"Bank home","url":"https://www.mybank.com/"},` +
	`{"type":"bookmark","title":"Bank help","url":"https://www.mybank.com/help"},` +
	`{"type":"bookmark","title":"Go","url":"https://go.dev/"}` +
	`],"menu":[],"other":[],"mobile":[]}`

func TestIgnoredPage_AddRemove(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(bankTree)
	want(t, e.web("GET", "/ignored", "friend@example.com", nil), 200, "No ignored sites.")

	r := e.web("POST", "/ignored", "friend@example.com", url.Values{"site": {"https://www.mybank.com/login"}})
	if r.code != 303 || r.loc != "/ignored?added=mybank.com&pages=3" {
		t.Fatalf("%d %s", r.code, r.loc)
	}
	want(t, e.web("GET", r.loc, "friend@example.com", nil), 200,
		"Ignored mybank.com: 3 of your pages.", "<td>mybank.com</td><td>3</td>", `aria-label="Remove mybank.com"`)

	want(t, e.web("POST", "/ignored", "friend@example.com", url.Values{"site": {"secure.mybank.com"}}), 400,
		"secure.mybank.com is already covered by mybank.com.", `value="secure.mybank.com"`)
	want(t, e.web("POST", "/ignored", "friend@example.com", url.Values{"site": {"not a site"}}), 400, "isn&#39;t a valid site")

	e.web("POST", "/ignored", "friend@example.com", url.Values{"site": {"a.wide.example"}})
	r = e.web("POST", "/ignored", "friend@example.com", url.Values{"site": {"wide.example"}})
	want(t, e.web("GET", r.loc, "friend@example.com", nil), 200, "It replaced a.wide.example, which it covers.")

	r = e.web("POST", "/ignored/remove", "friend@example.com", url.Values{"site": {"mybank.com"}})
	if r.code != 303 {
		t.Fatalf("remove: %d", r.code)
	}
	page := e.web("GET", r.loc, "friend@example.com", nil)
	want(t, page, 200, "mybank.com is no longer ignored.")
	if strings.Contains(page.body, "<td>mybank.com</td>") {
		t.Error("still listed")
	}
	want(t, e.web("GET", "/pages", "friend@example.com", nil), 200, `<a href="/ignored">`, "Ignored sites</a>")
}

func TestIgnoreShortcut_Confirm(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(bankTree)
	id := e.pageID("https://secure.mybank.com/login")
	view := e.web("GET", "/pages/"+id, "friend@example.com", nil)
	want(t, view, 200, "Ignore secure.mybank.com</a>", "Ignore mybank.com</a>")

	// The confirmation changes nothing.
	conf := e.web("GET", "/ignored/confirm?site=mybank.com&return=/pages/"+id, "friend@example.com", nil)
	want(t, conf, 200, "<h1>Ignore mybank.com?</h1>", "It covers 3 of your pages.", `<a href="/pages/`+id+`">Cancel</a>`)
	want(t, e.web("GET", "/ignored", "friend@example.com", nil), 200, "No ignored sites.")
	// A non-local return is replaced.
	want(t, e.web("GET", "/ignored/confirm?site=mybank.com&return=https://evil.example/", "friend@example.com", nil), 200, `<a href="/ignored">Cancel</a>`)
	want(t, e.web("GET", "/ignored/confirm?site=mybank.com&return=//evil.example/", "friend@example.com", nil), 200, `<a href="/ignored">Cancel</a>`)
	want(t, e.web("GET", "/ignored/confirm?site=not+a+site", "friend@example.com", nil), 400, "isn&#39;t a valid site")

	// Confirming adds it.
	r := e.web("POST", "/ignored", "friend@example.com", url.Values{"site": {"mybank.com"}})
	if r.code != 303 {
		t.Fatalf("%d", r.code)
	}
	want(t, e.web("GET", "/ignored", "friend@example.com", nil), 200, "<td>mybank.com</td><td>3</td>")
}

func TestIgnoreShortcut_FromDomains(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(bankTree)
	want(t, e.web("GET", "/domains", "friend@example.com", nil), 200,
		`<a href="/ignored/confirm?return=%2Fdomains&amp;site=mybank.com" aria-label="Ignore mybank.com">Ignore</a>`, `<a href="/ignored">`, "Ignored sites</a>")
}

func TestPageView_Ignored(t *testing.T) {
	t.Parallel()
	e, _, _ := newFetchEnv(t)
	e.pushPages(bankTree)
	id := e.pageID("https://www.mybank.com/")
	e.web("POST", "/ignored", "friend@example.com", url.Values{"site": {"mybank.com"}})
	page := e.web("GET", "/pages/"+id, "friend@example.com", nil)
	want(t, page, 200, `Not fetched: on your ignore list (<a href="/ignored">Ignored sites</a>).`)
	for _, s := range []string{"Fetch again", "Not fetched yet", "Ignore mybank.com</a>"} {
		if strings.Contains(page.body, s) {
			t.Errorf("ignored page shows %q", s)
		}
	}
	// Not ignored: Fetch again and the shortcuts are there.
	want(t, e.web("GET", "/pages/"+e.pageID("https://go.dev/"), "friend@example.com", nil), 200, "Fetch again", "Ignore go.dev</a>")
}

func TestFetchAgain_IgnoredRefused(t *testing.T) {
	t.Parallel()
	e, site, _ := newFetchEnv(t)
	site.set("https://www.mybank.com/", "Sign in", "")
	e.pushPages(bankTree)
	id := e.pageID("https://www.mybank.com/")
	e.web("POST", "/ignored", "friend@example.com", url.Values{"site": {"mybank.com"}})
	r := e.web("POST", "/pages/"+id+"/fetch", "friend@example.com", url.Values{})
	if r.code != 303 || r.loc != "/pages/"+id || site.calls != 0 {
		t.Errorf("%d %s, %d calls", r.code, r.loc, site.calls)
	}
}

func TestIgnoredSites_ScopedWeb(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(bankTree)
	e.web("POST", "/ignored", "admin@example.com", url.Values{"site": {"mybank.com"}})
	want(t, e.web("GET", "/ignored", "friend@example.com", nil), 200, "No ignored sites.")
	want(t, e.web("POST", "/ignored/remove", "friend@example.com", url.Values{"site": {"mybank.com"}}), 404)
	if ig, _ := e.pagesStore().IsIgnored(context.Background(), e.admin.ID, "mybank.com"); !ig {
		t.Error("admin's entry removed by another user")
	}
}

func (e *env) pagesStore() *pages.Store { return pages.NewStore(e.db) }
