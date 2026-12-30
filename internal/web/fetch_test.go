package web

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/markblandford/waymark/internal/fetch"
	"github.com/markblandford/waymark/internal/pages"
)

// fakeSite stands in for the web: titles and descriptions by URL.
type fakeSite struct {
	mu      sync.Mutex
	details map[string]fetch.Details
	delay   time.Duration
	calls   int
}

func (f *fakeSite) Page(ctx context.Context, raw string) (fetch.Details, error) {
	f.mu.Lock()
	f.calls++
	d, ok := f.details[raw]
	delay := f.delay
	f.mu.Unlock()
	select {
	case <-time.After(delay):
	case <-ctx.Done():
		return fetch.Details{}, &fetch.Error{Retry: true, Msg: "timed out"}
	}
	if !ok {
		return fetch.Details{}, &fetch.Error{Retry: false, Msg: "the site answered 404"}
	}
	u, _ := url.Parse(raw)
	d.FinalURL = u
	return d, nil
}

func (f *fakeSite) Title(ctx context.Context, raw string) (string, error) {
	d, err := f.Page(ctx, raw)
	return d.Title, err
}

func (f *fakeSite) Favicon(ctx context.Context, page *url.URL, icons []fetch.Icon) (string, []byte, error) {
	return "image/png", []byte("\x89PNG\r\n\x1a\nicon"), nil
}

func (f *fakeSite) set(raw, title, desc string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.details[raw] = fetch.Details{Title: title, Description: desc}
}

// withFetching turns fetching on with a fake site; the worker is not
// started, so tests run it explicitly.
func withFetching(site *fakeSite) func(*Deps) {
	return func(d *Deps) {
		w := pages.NewWorker(d.Pages, site, nil)
		w.Interval = 0
		d.Worker = w
		d.Titler = site
	}
}

func newFetchEnv(t *testing.T) (*env, *fakeSite, *pages.Worker) {
	site := &fakeSite{details: map[string]fetch.Details{}}
	var w *pages.Worker
	e := newEnv(t, withFetching(site), func(d *Deps) { w = d.Worker })
	return e, site, w
}

func TestIcons_ServedScopedAndTyped(t *testing.T) {
	t.Parallel()
	e, site, w := newFetchEnv(t)
	site.set("https://go.dev/blog", "The Go Blog", "Posts")
	e.pushPages(`{"toolbar":[{"type":"bookmark","title":"Blog","url":"https://go.dev/blog"}],"menu":[],"other":[],"mobile":[]}`)
	w.RunOnce(context.Background())

	r := httptest.NewRequest("GET", "/icons/go.dev", nil)
	r.Header.Set("Cf-Access-Jwt-Assertion", e.access.Token("friend@example.com"))
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.HasPrefix(rec.Header().Get("Cache-Control"), "private") {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	want(t, e.web("GET", "/icons/go.dev", "admin@example.com", nil), 404) // another user
	want(t, e.web("GET", "/icons/unknown.example", "friend@example.com", nil), 404)
}

func TestPagesList_ShowsIconAndDescription(t *testing.T) {
	t.Parallel()
	e, site, w := newFetchEnv(t)
	site.set("https://go.dev/blog", "The Go Blog", "Posts about the Go language.")
	e.pushPages(`{"toolbar":[{"type":"bookmark","title":"https://go.dev/blog","url":"https://go.dev/blog"}],"menu":[],"other":[],"mobile":[]}`)
	w.RunOnce(context.Background())
	want(t, e.web("GET", "/pages", "friend@example.com", nil), 200,
		`<img class="icon" src="/icons/go.dev"`, `>The Go Blog</a>`, `<small class="desc">Posts about the Go language.</small>`)
}

func TestPageView_FetchedSection(t *testing.T) {
	t.Parallel()
	e, site, w := newFetchEnv(t)
	site.set("https://go.dev/blog", "The Go Blog", "Posts.")
	e.pushPages(`{"toolbar":[{"type":"bookmark","title":"Blog","url":"https://go.dev/blog"},{"type":"bookmark","title":"Gone","url":"https://gone.example/"}],"menu":[],"other":[],"mobile":[]}`)
	want(t, e.web("GET", "/pages/"+e.pageID("https://go.dev/blog"), "friend@example.com", nil), 200, "Not fetched yet.", "Fetch again")
	w.RunOnce(context.Background())
	want(t, e.web("GET", "/pages/"+e.pageID("https://go.dev/blog"), "friend@example.com", nil), 200,
		"<h1><img", "> Blog</h1>", "<strong>The Go Blog</strong>", "<p>Posts.</p>", "Fetched ")
	want(t, e.web("GET", "/pages/"+e.pageID("https://gone.example/"), "friend@example.com", nil), 200, "Not fetched: the site answered 404.")
}

func TestFetchAgain_UpdatesDetails(t *testing.T) {
	t.Parallel()
	e, site, w := newFetchEnv(t)
	site.set("https://go.dev/blog", "Old", "Old description")
	e.pushPages(`{"toolbar":[{"type":"bookmark","title":"Blog","url":"https://go.dev/blog"}],"menu":[],"other":[],"mobile":[]}`)
	w.RunOnce(context.Background())
	site.set("https://go.dev/blog", "New", "New description")
	id := e.pageID("https://go.dev/blog")
	r := e.web("POST", "/pages/"+id+"/fetch", "friend@example.com", url.Values{})
	if r.code != 303 || r.loc != "/pages/"+id+"?fetched=ok" {
		t.Fatalf("%d %s", r.code, r.loc)
	}
	want(t, e.web("GET", r.loc, "friend@example.com", nil), 200, "New description", "Fetched the page's details again.")
}

func TestFetchAgain_OtherUser404(t *testing.T) {
	t.Parallel()
	e, site, _ := newFetchEnv(t)
	site.set("https://go.dev/blog", "T", "D")
	e.pushPages(`{"toolbar":[{"type":"bookmark","title":"Blog","url":"https://go.dev/blog"}],"menu":[],"other":[],"mobile":[]}`)
	want(t, e.web("POST", "/pages/"+e.pageID("https://go.dev/blog")+"/fetch", "admin@example.com", url.Values{}), 404)
	if site.calls != 0 {
		t.Errorf("fetched for another user: %d calls", site.calls)
	}
}

func TestFetchAgain_HiddenWhenOff(t *testing.T) {
	t.Parallel()
	e := newEnv(t) // no fetching
	e.pushPages(`{"toolbar":[{"type":"bookmark","title":"Blog","url":"https://go.dev/blog"}],"menu":[],"other":[],"mobile":[]}`)
	id := e.pageID("https://go.dev/blog")
	page := e.web("GET", "/pages/"+id, "friend@example.com", nil)
	if strings.Contains(page.body, "Fetch again") {
		t.Error("Fetch again shown with fetching off")
	}
	want(t, e.web("POST", "/pages/"+id+"/fetch", "friend@example.com", url.Values{}), 404, "turned off")
}

func TestInbox_TitleFetchedWhenMissing(t *testing.T) {
	t.Parallel()
	e, site, _ := newFetchEnv(t)
	site.set("https://go.dev/blog", "The Go Blog", "")
	key, _ := e.newKey(e.friend, "Phone")
	want(t, mustReq(e, key, `{"url":"go.dev/blog"}`), 201)
	tree, _ := e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, tree, 200, `"title":"The Go Blog","url":"https://go.dev/blog"`)
	// A given title is never replaced.
	want(t, mustReq(e, key, `{"url":"https://go.dev/doc","title":"Mine"}`), 201)
	tree, _ = e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, tree, 200, `"title":"Mine"`)
}

func TestInbox_TitleFallbackOnTimeout(t *testing.T) {
	t.Parallel()
	e, site, _ := newFetchEnv(t)
	site.set("https://slow.example/", "Too late", "")
	site.delay = InboxTitleWait + 2*time.Second
	key, _ := e.newKey(e.friend, "Phone")
	start := time.Now()
	r := e.web("POST", "/add", "friend@example.com", url.Values{"url": {"https://slow.example/"}})
	if r.code != 303 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if d := time.Since(start); d > InboxTitleWait+time.Second {
		t.Errorf("waited %v", d)
	}
	tree, _ := e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, tree, 200, `"title":"https://slow.example/"`)
}

func TestInbox_NoFetchWhenOff(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "Phone")
	want(t, mustReq(e, key, `{"url":"https://go.dev/blog"}`), 201)
	tree, _ := e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, tree, 200, `"title":"https://go.dev/blog"`)
}

func TestInbox_IgnoredSiteNotFetched(t *testing.T) {
	t.Parallel()
	e, site, _ := newFetchEnv(t)
	site.set("https://mybank.com/statements", "Sign in", "")
	if _, err := pages.NewStore(e.db).IgnoreSite(t.Context(), e.friend.ID, "mybank.com"); err != nil {
		t.Fatal(err)
	}
	key, _ := e.newKey(e.friend, "Phone")
	start := time.Now()
	want(t, mustReq(e, key, `{"url":"https://mybank.com/statements"}`), 201)
	if site.calls != 0 {
		t.Errorf("ignored site contacted %d times", site.calls)
	}
	if time.Since(start) > time.Second {
		t.Error("waited for an ignored site")
	}
	tree, _ := e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, tree, 200, `"title":"https://mybank.com/statements"`)
}
