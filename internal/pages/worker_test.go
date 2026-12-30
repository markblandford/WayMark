package pages

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/markblandford/waymark/internal/fetch"
)

// fakeFetcher answers from a table and records concurrency per host.
type fakeFetcher struct {
	mu         sync.Mutex
	pages      map[string]func() (fetch.Details, error)
	iconCalls  map[string]int
	inFlight   map[string]int
	maxPerHost int32
	delay      time.Duration
}

func newFake() *fakeFetcher {
	return &fakeFetcher{pages: map[string]func() (fetch.Details, error){}, iconCalls: map[string]int{}, inFlight: map[string]int{}}
}

func (f *fakeFetcher) Page(ctx context.Context, raw string) (fetch.Details, error) {
	u, _ := url.Parse(raw)
	f.mu.Lock()
	f.inFlight[u.Host]++
	if n := int32(f.inFlight[u.Host]); n > atomic.LoadInt32(&f.maxPerHost) {
		atomic.StoreInt32(&f.maxPerHost, n)
	}
	fn := f.pages[raw]
	f.mu.Unlock()
	time.Sleep(f.delay)
	f.mu.Lock()
	f.inFlight[u.Host]--
	f.mu.Unlock()
	if fn == nil {
		return fetch.Details{Title: "T " + raw, FinalURL: u}, nil
	}
	return fn()
}

func (f *fakeFetcher) Favicon(ctx context.Context, page *url.URL, icons []fetch.Icon) (string, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.iconCalls[page.Host]++
	return "image/png", []byte("\x89PNG"), nil
}

func newWorker(f *fx, ff *fakeFetcher, now *time.Time) *Worker {
	w := NewWorker(f.store, ff, nil)
	w.Interval = 0
	w.Now = func() time.Time { return *now }
	return w
}

func (f *fx) fetchState(key string) (status string, attempts int, title, desc string) {
	f.t.Helper()
	f.db.QueryRow(`SELECT f.status, f.attempts, f.title, f.description FROM page_fetch f JOIN pages p ON p.id = f.page_id WHERE p.url_key = ?`, key).
		Scan(&status, &attempts, &title, &desc)
	return
}

func TestSync_QueuesNewPagesForFetch(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"))
	if st, _, _, _ := f.fetchState("https://a.example/"); st != "pending" {
		t.Fatalf("status %q", st)
	}
	// A later sync does not reset a page that was already fetched.
	f.db.Exec(`UPDATE page_fetch SET status = 'ok', title = 'Fetched'`)
	f.sync(f.userID, bm("https://a.example/", "A renamed"))
	if st, _, title, _ := f.fetchState("https://a.example/"); st != "ok" || title != "Fetched" {
		t.Errorf("reset: %q %q", st, title)
	}
}

func TestSync_FetchedDetailsDoNotKeepPage(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"))
	f.db.Exec(`UPDATE page_fetch SET status = 'ok', title = 'Fetched', description = 'D'`)
	f.sync(f.userID) // bookmark removed; no notes or tags
	var pagesLeft, fetchLeft int
	f.db.QueryRow(`SELECT COUNT(*) FROM pages`).Scan(&pagesLeft)
	f.db.QueryRow(`SELECT COUNT(*) FROM page_fetch`).Scan(&fetchLeft)
	if pagesLeft != 0 || fetchLeft != 0 {
		t.Errorf("pages %d, fetch rows %d", pagesLeft, fetchLeft)
	}
}

func TestWorker_StoresDetailsAndIcon(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	ff := newFake()
	ff.pages["https://go.dev/blog"] = func() (fetch.Details, error) {
		u, _ := url.Parse("https://go.dev/blog")
		return fetch.Details{Title: "The Go Blog", Description: "Posts about Go.", FinalURL: u}, nil
	}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	f.sync(f.userID, bm("https://go.dev/blog", "https://go.dev/blog"))
	if n := newWorker(f, ff, &now).RunOnce(ctx); n != 1 {
		t.Fatalf("handled %d", n)
	}
	p, _ := f.byKey("https://go.dev/blog")
	if p.FetchStatus != "ok" || p.FetchedTitle != "The Go Blog" || p.Description != "Posts about Go." || !p.HasIcon {
		t.Fatalf("page %+v", p)
	}
	if p.DisplayTitle() != "The Go Blog" {
		t.Errorf("display title %q", p.DisplayTitle())
	}
	if n := newWorker(f, ff, &now).RunOnce(ctx); n != 0 {
		t.Errorf("refetched: %d", n)
	}
}

func TestWorker_RetriesThenFails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	ff := newFake()
	calls := 0
	ff.pages["https://down.example/"] = func() (fetch.Details, error) {
		calls++
		return fetch.Details{}, &fetch.Error{Retry: true, Msg: "the site answered 503"}
	}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	f.sync(f.userID, bm("https://down.example/", "Down"))
	w := newWorker(f, ff, &now)

	w.RunOnce(ctx)
	st, att, _, _ := f.fetchState("https://down.example/")
	if st != "failed" || att != 1 {
		t.Fatalf("after 1: %s %d", st, att)
	}
	if w.RunOnce(ctx) != 0 {
		t.Error("retried before its time")
	}
	now = now.Add(11 * time.Minute)
	w.RunOnce(ctx)
	now = now.Add(101 * time.Minute)
	w.RunOnce(ctx)
	st, att, _, _ = f.fetchState("https://down.example/")
	if st != "failed" || att != 3 || calls != 3 {
		t.Fatalf("after 3: %s %d calls %d", st, att, calls)
	}
	now = now.Add(1000 * time.Hour)
	if w.RunOnce(ctx) != 0 || calls != 3 {
		t.Error("retried after giving up")
	}
}

func TestWorker_RefusedNotRetried(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	ff := newFake()
	ff.pages["https://gone.example/"] = func() (fetch.Details, error) {
		return fetch.Details{}, &fetch.Error{Retry: false, Msg: "the site answered 404"}
	}
	ff.pages["http://10.0.0.1/"] = func() (fetch.Details, error) {
		return fetch.Details{}, &fetch.Error{Retry: false, Msg: "refused: the address is in a private or local network"}
	}
	now := time.Now()
	f.sync(f.userID, bm("https://gone.example/", "Gone"), bm("http://10.0.0.1/", "Router"))
	w := newWorker(f, ff, &now)
	w.RunOnce(ctx)
	now = now.Add(1000 * time.Hour)
	if w.RunOnce(ctx) != 0 {
		t.Error("refused pages retried")
	}
	p, _ := f.byKey("http://10.0.0.1/")
	if p.FetchStatus != "refused" || p.FetchError == "" || p.HasIcon {
		t.Errorf("router page %+v", p)
	}
}

func TestWorker_OneRequestPerHost(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	ff := newFake()
	ff.delay = 20 * time.Millisecond
	var bms []Bookmark
	for i := range 8 {
		bms = append(bms, bm("https://same.example/p"+string(rune('a'+i)), "P"))
	}
	f.sync(f.userID, bms...)
	now := time.Now()
	newWorker(f, ff, &now).RunOnce(context.Background())
	if got := atomic.LoadInt32(&ff.maxPerHost); got != 1 {
		t.Errorf("max concurrent requests to one host: %d", got)
	}
}

func TestWorker_IconFetchedOncePerHost(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	ff := newFake()
	f.sync(f.userID, bm("https://same.example/a", "A"), bm("https://same.example/b", "B"), bm("https://other.example/", "O"))
	now := time.Now()
	w := newWorker(f, ff, &now)
	w.Workers = 1 // sequential, so the second page sees the first's icon
	w.RunOnce(context.Background())
	if ff.iconCalls["same.example"] != 1 || ff.iconCalls["other.example"] != 1 {
		t.Errorf("icon calls %v", ff.iconCalls)
	}
}

func TestDisplayTitle(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ title, key, fetched, want string }{
		{"My title", "https://a/", "Fetched", "My title"},
		{"", "https://a/", "Fetched", "Fetched"},
		{"https://a/", "https://a/", "Fetched", "Fetched"},
		{"HTTPS://A?utm_source=x", "https://a/", "Fetched", "Fetched"},
		{"", "https://a/", "", "https://a/"},
		{"https://a/", "https://a/", "", "https://a/"},
	} {
		if got := (Page{Title: tt.title, Key: tt.key, FetchedTitle: tt.fetched}).DisplayTitle(); got != tt.want {
			t.Errorf("%+v: %q", tt, got)
		}
	}
}

func TestList_IncludesFetchedDetails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"))
	now := time.Now()
	newWorker(f, newFake(), &now).RunOnce(ctx)
	l := f.list(Filter{})
	if len(l) != 1 || l[0].FetchedTitle != "T https://a.example/" || l[0].FetchStatus != "ok" || !l[0].HasIcon || l[0].FetchedAt.IsZero() {
		t.Fatalf("%+v", l)
	}
	ct, data, err := f.store.Icon(ctx, f.userID, "a.example")
	if err != nil || ct != "image/png" || len(data) == 0 {
		t.Errorf("icon %q %d %v", ct, len(data), err)
	}
	if _, _, err := f.store.Icon(ctx, f.other, "a.example"); err != ErrNotFound {
		t.Errorf("other user's icon: %v", err)
	}
}

func TestWorker_SkipsIgnored(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	ff := newFake()
	var calls atomic.Int32
	ff.pages["https://www.mybank.com/"] = func() (fetch.Details, error) {
		calls.Add(1)
		return fetch.Details{Title: "Bank"}, nil
	}
	f.ignore("mybank.com")
	f.sync(f.userID, bm("https://www.mybank.com/", "Bank"), bm("https://ok.example/", "OK"))
	now := time.Now()
	w := newWorker(f, ff, &now)
	if n := w.RunOnce(ctx); n != 1 {
		t.Errorf("handled %d jobs, want 1 (the ignored page is not due)", n)
	}
	if calls.Load() != 0 || ff.iconCalls["www.mybank.com"] != 0 {
		t.Error("ignored site contacted")
	}
	p, _ := f.byKey("https://www.mybank.com/")
	if !p.Ignored || p.FetchStatus != "pending" {
		t.Errorf("%+v", p)
	}
	if _, err := w.FetchNow(ctx, f.userID, p.ID); !errors.Is(err, ErrIgnored) || calls.Load() != 0 {
		t.Errorf("FetchNow: %v, %d calls", err, calls.Load())
	}
}

func TestWorker_IgnoredMidBatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	ff := newFake()
	var calls atomic.Int32
	ff.pages["https://www.mybank.com/"] = func() (fetch.Details, error) {
		calls.Add(1)
		return fetch.Details{Title: "Bank"}, nil
	}
	f.sync(f.userID, bm("https://www.mybank.com/", "Bank"))
	jobs, _ := f.store.Due(ctx, time.Now(), 10) // selected before the ignore
	f.ignore("mybank.com")
	now := time.Now()
	w := newWorker(f, ff, &now)
	w.init()
	o := w.process(ctx, jobs[0], true)
	if calls.Load() != 0 || o.Status != "pending" {
		t.Errorf("fetched a site ignored mid-batch: %d calls, %+v", calls.Load(), o)
	}
}

func TestRecordFetch_IgnoredSkipped(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://www.mybank.com/", "Bank"))
	p, _ := f.byKey("https://www.mybank.com/")
	f.ignore("mybank.com")
	// A result arriving after the ignore (the request was already sent).
	if err := f.store.RecordFetch(ctx, p.ID, Outcome{Status: "ok", Title: "Sign in"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, _ := f.byKey("https://www.mybank.com/")
	if got.FetchedTitle != "" || got.FetchStatus != "pending" {
		t.Errorf("late result stored: %+v", got)
	}
	sameKeys(t, "search", f.indexed(f.userID, "sign"))
}

func TestUnignore_FetchesAgain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	ff := newFake()
	f.sync(f.userID, bm("https://www.mybank.com/", "Bank"))
	now := time.Now()
	w := newWorker(f, ff, &now)
	w.RunOnce(ctx) // fetched once
	f.ignore("mybank.com")
	if w.RunOnce(ctx) != 0 {
		t.Fatal("ignored page fetched")
	}
	if err := f.store.UnignoreSite(ctx, f.userID, "mybank.com"); err != nil {
		t.Fatal(err)
	}
	if n := w.RunOnce(ctx); n != 1 {
		t.Fatalf("after un-ignoring: %d jobs", n)
	}
	p, _ := f.byKey("https://www.mybank.com/")
	if p.FetchStatus != "ok" || p.FetchedTitle == "" || !p.HasIcon || p.Ignored {
		t.Errorf("%+v", p)
	}
	if ff.iconCalls["www.mybank.com"] != 2 {
		t.Errorf("icon fetched %d times, want 2 (before and after)", ff.iconCalls["www.mybank.com"])
	}
}
