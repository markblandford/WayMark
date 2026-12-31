package pages

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

var webp = []byte("RIFF\x10\x00\x00\x00WEBPVP8 ")

func (f *fx) capture(url, kind, title, text string) (int64, error) {
	f.t.Helper()
	return f.store.SaveCapture(context.Background(), f.userID, url, CaptureInput{
		Kind: kind, Title: title, Excerpt: "An excerpt", Text: text, ImageType: "image/webp", Image: webp, Thumb: webp,
	})
}

func TestCapture_StoreReplace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/article", "Article"))
	id, err := f.capture("https://A.example/article?utm_source=x", "auto", "  Old   title ", "old text")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := f.store.Get(ctx, f.userID, id)
	if p.Capture == nil || p.Capture.Kind != "auto" || p.Capture.At.IsZero() || p.FetchedTitle != "Old title" {
		t.Fatalf("%+v %+v", p, p.Capture)
	}
	f.store.now = func() time.Time { return time.Now().Add(time.Hour) }
	if _, err := f.capture("https://a.example/article", "click", "New title", "new text"); err != nil {
		t.Fatal(err)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM page_captures`).Scan(&n)
	p, _ = f.store.Get(ctx, f.userID, id)
	if n != 1 || p.Capture.Kind != "click" || p.FetchedTitle != "New title" {
		t.Errorf("%d rows, %+v", n, p.Capture)
	}
	ct, data, err := f.store.CaptureImage(ctx, f.userID, id, "thumb")
	if err != nil || ct != "image/webp" || string(data) != string(webp) {
		t.Errorf("thumb %q %v", ct, err)
	}
	if _, _, err := f.store.CaptureImage(ctx, f.other, id, "image"); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user's image: %v", err)
	}
	if _, err := f.capture("https://nopage.example/", "click", "x", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("no page: %v", err)
	}
}

func TestCapture_AutoNeverReplaces(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"), bm("https://www.mybank.com/", "Bank"))
	if need, _, _ := f.store.CaptureNeeded(ctx, f.userID, "https://a.example/"); !need {
		t.Error("uncaptured page not needed")
	}
	f.capture("https://a.example/", "click", "Mine", "")
	if _, err := f.capture("https://a.example/", "auto", "Auto", ""); !errors.Is(err, ErrCaptureNotNeeded) {
		t.Errorf("auto over click: %v", err)
	}
	p, _ := f.byKey("https://a.example/")
	if p.Capture.Kind != "click" || p.FetchedTitle != "Mine" {
		t.Errorf("%+v", p.Capture)
	}
	f.ignore("mybank.com")
	for url, why := range map[string]string{
		"https://a.example/": NotNeededCaptured, "https://www.mybank.com/": NotNeededIgnored,
		"https://unknown.example/": NotNeededNoPage, "not a url": NotNeededNoPage,
	} {
		if need, reason, err := f.store.CaptureNeeded(ctx, f.userID, url); need || reason != why || err != nil {
			t.Errorf("needed(%s) = %v %q %v, want %q", url, need, reason, err, why)
		}
	}
	if _, err := f.capture("https://www.mybank.com/", "auto", "Bank", ""); !errors.Is(err, ErrCaptureNotNeeded) {
		t.Errorf("auto on ignored site: %v", err)
	}
	if _, err := f.capture("https://www.mybank.com/", "click", "Bank", ""); err != nil {
		t.Errorf("click on ignored site refused: %v", err)
	}
}

func TestSync_CapturesDoNotKeepPage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://click.example/", "Click"), bm("https://auto.example/", "Auto"), bm("https://noted.example/", "Noted"))
	f.capture("https://click.example/", "click", "Click", "")
	f.capture("https://auto.example/", "auto", "Auto", "")
	f.capture("https://noted.example/", "click", "Noted", "")
	n, _ := f.byKey("https://noted.example/")
	f.saveCurrent(ctx, f.userID, n.ID, "a note", nil)
	f.sync(f.userID)
	for _, k := range []string{"https://click.example/", "https://auto.example/"} {
		if _, ok := f.byKey(k); ok {
			t.Errorf("%s kept for its capture", k)
		}
	}
	if p, ok := f.byKey("https://noted.example/"); !ok || p.Bookmarked || p.Capture == nil {
		t.Errorf("noted page: %v %+v", ok, p)
	}
	var left int
	f.db.QueryRow(`SELECT COUNT(*) FROM page_captures`).Scan(&left)
	if left != 1 {
		t.Errorf("%d captures left, want the noted page's", left)
	}
}

func TestDisplay_CaptureOverFetched(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://r.example/report", "https://r.example/report"))
	p, _ := f.byKey("https://r.example/report")
	f.store.RecordFetch(ctx, p.ID, Outcome{Status: "ok", Title: "Sign in", Description: "Log in to continue"}, time.Now())
	p, _ = f.byKey("https://r.example/report")
	if p.DisplayTitle() != "Sign in" {
		t.Fatalf("before: %q", p.DisplayTitle())
	}
	f.capture("https://r.example/report", "click", "Quarterly report", "")
	p, _ = f.byKey("https://r.example/report")
	if p.DisplayTitle() != "Quarterly report" || p.Description != "An excerpt" {
		t.Errorf("after: %q %q", p.DisplayTitle(), p.Description)
	}
	l := f.list(Filter{})
	if len(l) != 1 || l[0].DisplayTitle() != "Quarterly report" || l[0].Capture == nil {
		t.Errorf("list: %+v", l)
	}
}

func TestSearch_CapturedText(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://db.example/wal", "Database notes"))
	f.capture("https://db.example/wal", "auto", "Durability", "Postgres writes changes to the write-ahead log before data files.")
	wantTitles(t, "phrase in text", f.search(`"write-ahead log"`), "Database notes")
	wantTitles(t, "captured title", f.search("durability"), "Database notes")
	wantTitles(t, "excerpt", f.search("excerpt"), "Database notes")
}

func TestSearch_RankTitleOverPageText(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "An article"), bm("https://v.example/", "Postgres vacuum"))
	f.capture("https://a.example/", "auto", "An article", "Long text that mentions vacuum once among many other words about databases.")
	wantTitles(t, "rank", f.search("vacuum"), "Postgres vacuum", "An article")
}

func TestSearch_PageTextSnippet(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://q.example/", "Query tuning"))
	f.capture("https://q.example/", "auto", "Query tuning", "In this case the planner chose a sequential scan over the index.")
	rs := f.search("sequential")
	if len(rs) != 1 || rs[0].Match.Snippet == nil || rs[0].Match.Snippet.Field != "Page text" {
		t.Fatalf("%+v", rs)
	}
	if h := string(rs[0].Match.Snippet.HTML); h == "" || !strings.Contains(h, "<mark>sequential</mark>") {
		t.Errorf("snippet %s", h)
	}
}

func TestIgnoreSite_RemovesAutoCaptures(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://mybank.com/a", "A"), bm("https://mybank.com/b", "B"))
	f.capture("https://mybank.com/a", "auto", "Auto", "auto text balance")
	f.capture("https://mybank.com/b", "click", "Click", "click text")
	f.ignore("mybank.com")
	a, _ := f.byKey("https://mybank.com/a")
	b, _ := f.byKey("https://mybank.com/b")
	if a.Capture != nil || b.Capture == nil || b.Capture.Kind != "click" {
		t.Errorf("a %+v, b %+v", a.Capture, b.Capture)
	}
	sameKeys(t, "auto text gone from search", f.indexed(f.userID, "balance"))
}
