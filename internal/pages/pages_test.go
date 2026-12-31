package pages

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/markblandford/waymark/internal/db"
	"github.com/markblandford/waymark/internal/users"
)

type fx struct {
	t      *testing.T
	db     *sql.DB
	store  *Store
	userID int64
	other  int64
}

func newFx(t *testing.T) *fx {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	us := users.NewStore(d)
	a, _ := us.Create(ctx, "a@example.com")
	b, _ := us.Create(ctx, "b@example.com")
	return &fx{t: t, db: d, store: NewStore(d), userID: a.ID, other: b.ID}
}

func (f *fx) sync(userID int64, bms ...Bookmark) {
	f.t.Helper()
	tx, err := f.db.Begin()
	if err != nil {
		f.t.Fatal(err)
	}
	if err := SyncTx(context.Background(), tx, userID, bms, time.Now()); err != nil {
		tx.Rollback()
		f.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) list(filter Filter) []Page {
	f.t.Helper()
	l, err := f.store.List(context.Background(), f.userID, filter)
	if err != nil {
		f.t.Fatal(err)
	}
	return l
}

func (f *fx) byKey(key string) (Page, bool) {
	// Bookmarked pages, then removed ones (the default list leaves those out).
	for _, p := range append(f.list(Filter{}), f.list(Filter{Removed: true})...) {
		if p.Key == key {
			full, _ := f.store.Get(context.Background(), f.userID, p.ID)
			return full, true
		}
	}
	return Page{}, false
}

func bm(url, title string, path ...string) Bookmark {
	return Bookmark{URL: url, Title: title, Path: path}
}

func TestSync_OnePagePerKey(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID,
		bm("https://go.dev/", "Go", "Toolbar", "Work"),
		bm("HTTPS://GO.DEV:443?utm_source=x", "Go again", "Other bookmarks"),
		bm("https://pkg.go.dev/net/http", "net/http", "Toolbar"),
	)
	l := f.list(Filter{})
	if len(l) != 2 {
		t.Fatalf("%d pages: %+v", len(l), l)
	}
	p, ok := f.byKey("https://go.dev/")
	if !ok || p.Title != "Go" || !p.Bookmarked || p.Domain != "go.dev" || p.Host != "go.dev" {
		t.Fatalf("page: %+v", p)
	}
	if !reflect.DeepEqual(p.Locations, []string{"Toolbar › Work", "Other bookmarks"}) {
		t.Errorf("locations %q", p.Locations)
	}
	p2, _ := f.byKey("https://pkg.go.dev/net/http")
	if p2.Domain != "go.dev" || p2.Host != "pkg.go.dev" {
		t.Errorf("domains %+v", p2)
	}
	var rv int
	f.db.QueryRow(`SELECT rule_version FROM pages LIMIT 1`).Scan(&rv)
	if rv != RuleVersion {
		t.Errorf("rule version %d", rv)
	}
}

func TestSync_NonHTTPIgnored(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("javascript:alert(1)", "bm"), bm("place:x", "q"), bm("about:blank#waymark-separator", "──"))
	if l := f.list(Filter{}); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
}

func TestSync_EmptyPageDeletedWhenUnbookmarked(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"), bm("https://b.example/", "B"))
	f.sync(f.userID, bm("https://b.example/", "B"))
	if _, ok := f.byKey("https://a.example/"); ok {
		t.Error("empty page kept")
	}
}

func TestSync_PageWithContentKept(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A", "Toolbar"), bm("https://t.example/", "T", "Toolbar"))
	a, _ := f.byKey("https://a.example/")
	tagged, _ := f.byKey("https://t.example/")
	f.saveCurrent(ctx, f.userID, a.ID, "remember this", nil)
	f.saveCurrent(ctx, f.userID, tagged.ID, "", []string{"Go"})

	f.sync(f.userID) // both bookmarks removed
	gone, ok := f.byKey("https://a.example/")
	if !ok || gone.Bookmarked || gone.Notes != "remember this" || len(gone.Locations) != 0 {
		t.Fatalf("kept page: %+v ok=%v", gone, ok)
	}
	if _, ok := f.byKey("https://t.example/"); ok {
		t.Fatal("tag-only page kept: only notes keep a page")
	}
	if l := f.list(Filter{Removed: true}); len(l) != 1 {
		t.Errorf("not-bookmarked filter: %d", len(l))
	}

	f.sync(f.userID, bm("https://a.example/", "A", "Other bookmarks")) // bookmarked again
	back, _ := f.byKey("https://a.example/")
	if !back.Bookmarked || back.ID != a.ID || back.Notes != "remember this" || !reflect.DeepEqual(back.Locations, []string{"Other bookmarks"}) {
		t.Fatalf("back: %+v", back)
	}
}

func TestSync_5000BookmarksFast(t *testing.T) {
	// Not parallel: it measures time, so it runs before this package's
	// parallel tests start. Other packages still run alongside, so it checks
	// how time grows (linear, not quadratic) rather than a fixed budget: 5x
	// the bookmarks should take about 5x as long, never ~25x.
	bms := func(n int) []Bookmark {
		var out []Bookmark
		for i := range n {
			out = append(out, bm(fmt.Sprintf("https://site%d.example/page/%d", i%300, i), fmt.Sprintf("Page %d", i), "Other bookmarks", fmt.Sprintf("F%d", i%100)))
		}
		return out
	}
	timeSyncs := func(n int) (first, second time.Duration, f *fx) {
		f = newFx(t)
		all := bms(n)
		start := time.Now()
		f.sync(f.userID, all...)
		first = time.Since(start)
		start = time.Now()
		f.sync(f.userID, all[:n*49/50]...) // a later version with 2% removed
		second = time.Since(start)
		return first, second, f
	}
	small1, small2, _ := timeSyncs(1000)
	big1, big2, f := timeSyncs(5000)
	if !raceEnabled {
		const maxRatio = 12 // linear is ~5; quadratic would be ~25
		if big1 > maxRatio*small1 || big2 > maxRatio*small2 {
			t.Errorf("sync grows faster than linear: 1,000 bookmarks %v/%v, 5,000 %v/%v", small1, small2, big1, big2)
		}
		if big1 > 10*time.Second || big2 > 10*time.Second {
			t.Errorf("5,000 bookmarks took %v and %v", big1, big2)
		}
	}
	if n := len(f.list(Filter{})); n != 4900 {
		t.Errorf("%d pages", n)
	}
}

func TestParseTags(t *testing.T) {
	t.Parallel()
	got, err := ParseTags(" Go, learning ,go,, Reading ,  two   words ")
	if err != nil || !reflect.DeepEqual(got, []string{"Go", "learning", "Reading", "two words"}) {
		t.Fatalf("%q %v", got, err)
	}
	if got, _ := ParseTags(""); len(got) != 0 {
		t.Errorf("empty: %q", got)
	}
	var ve *ValidationError
	if _, err := ParseTags(strings.Repeat("x", MaxTagName+1)); !errors.As(err, &ve) {
		t.Errorf("long tag: %v", err)
	}
}

func TestSetTags_CaseInsensitiveDisplayFirst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"), bm("https://b.example/", "B"))
	a, _ := f.byKey("https://a.example/")
	b, _ := f.byKey("https://b.example/")
	f.saveCurrent(ctx, f.userID, a.ID, "", []string{"Go"})
	f.saveCurrent(ctx, f.userID, b.ID, "", []string{"go", "GO"})
	b, _ = f.byKey("https://b.example/")
	if !reflect.DeepEqual(b.Tags, []string{"Go"}) {
		t.Errorf("tags %q", b.Tags)
	}
	if tags, _ := f.store.Tags(ctx, f.userID); !reflect.DeepEqual(tags, []string{"Go"}) {
		t.Errorf("user tags %q", tags)
	}
	if l := f.list(Filter{Tag: "gO"}); len(l) != 2 {
		t.Errorf("filter: %d", len(l))
	}
}

func TestSetNotes_TooLong(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"))
	a, _ := f.byKey("https://a.example/")
	f.saveCurrent(ctx, f.userID, a.ID, "kept", nil)
	_, err := f.saveCurrent(ctx, f.userID, a.ID, strings.Repeat("é", MaxNotes+1), nil)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("got %v", err)
	}
	if p, _ := f.byKey("https://a.example/"); p.Notes != "kept" {
		t.Errorf("note changed: %q", p.Notes)
	}
}

func TestSave_EmptyUnbookmarkedPageDeleted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"))
	a, _ := f.byKey("https://a.example/")
	f.saveCurrent(ctx, f.userID, a.ID, "note", []string{"x"})
	f.sync(f.userID)
	deleted, err := f.saveCurrent(ctx, f.userID, a.ID, "", nil)
	if err != nil || !deleted {
		t.Fatalf("deleted=%v err=%v", deleted, err)
	}
	if _, ok := f.byKey("https://a.example/"); ok {
		t.Error("page still there")
	}
	// A bookmarked page is never deleted for being empty.
	f.sync(f.userID, bm("https://b.example/", "B"))
	b, _ := f.byKey("https://b.example/")
	if deleted, _ := f.saveCurrent(ctx, f.userID, b.ID, "", nil); deleted {
		t.Error("bookmarked page deleted")
	}
}

func TestList_Filters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://z.example/", "zebra"), bm("https://a.example/", "Apple"), bm("https://m.example/", "mango"))
	l := f.list(Filter{})
	titles := []string{l[0].Title, l[1].Title, l[2].Title}
	if !reflect.DeepEqual(titles, []string{"Apple", "mango", "zebra"}) {
		t.Errorf("order %q", titles)
	}
	m, _ := f.byKey("https://m.example/")
	f.saveCurrent(ctx, f.userID, m.ID, "", []string{"Fruit"})
	if l := f.list(Filter{Tag: "fruit"}); len(l) != 1 || l[0].Title != "mango" || !reflect.DeepEqual(l[0].Tags, []string{"Fruit"}) {
		t.Errorf("tag filter %+v", l)
	}
	if l := f.list(Filter{Removed: true}); len(l) != 0 {
		t.Errorf("not bookmarked %+v", l)
	}
}

func TestPages_OwnerScoped(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://go.dev/", "Go"))
	f.sync(f.other, bm("https://go.dev/", "Go for B"))
	a, _ := f.byKey("https://go.dev/")
	if _, err := f.store.Get(ctx, f.other, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get: %v", err)
	}
	if _, err := f.saveCurrent(ctx, f.other, a.ID, "hijack", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("save: %v", err)
	}
	if p, _ := f.byKey("https://go.dev/"); p.Notes != "" || p.Title != "Go" {
		t.Errorf("A's page changed: %+v", p)
	}
	lb, _ := f.store.List(ctx, f.other, Filter{})
	if len(lb) != 1 || lb[0].ID == a.ID {
		t.Errorf("B's pages: %+v", lb)
	}
}

func labelKeys(t *testing.T, d *sql.DB, key string) []string {
	t.Helper()
	rows, err := d.Query(`SELECT l.label_key FROM page_locations l JOIN pages p ON p.id = l.page_id
		WHERE p.url_key = ? ORDER BY l.position`, key)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		rows.Scan(&k)
		out = append(out, k)
	}
	return out
}

func TestSync_LabelKeys(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID,
		bm("https://go.dev/doc", "Doc", "Toolbar", "Work", "Go"),
		bm("https://go.dev/doc", "Doc", "Other bookmarks", "Reading"),
		bm("https://w.example/", "W1", "Toolbar", "Work"),
		bm("https://w2.example/", "W2", "Other bookmarks", "Work"),
		bm("https://root.example/", "Root", "Toolbar"),
		bm("https://sep.example/", "Sep", "Toolbar", "A › B"),
		bm("https://nested.example/", "Nested", "Toolbar", "A", "B"),
	)
	check := func(key string, want ...string) {
		t.Helper()
		if got := labelKeys(t, f.db, key); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
	check("https://go.dev/doc", LabelKey([]string{"Work", "Go"}), "Reading")
	check("https://w.example/", "Work")
	check("https://w2.example/", "Work") // same path, different root: same label
	check("https://root.example/", "")   // directly in a root: no label
	check("https://sep.example/", "A › B")
	check("https://nested.example/", LabelKey([]string{"A", "B"}))
	var format int
	f.db.QueryRow(`SELECT format FROM page_sync WHERE user_id = ?`, f.userID).Scan(&format)
	if format != SyncFormat {
		t.Errorf("format %d", format)
	}
}

// saveCurrent saves a page's note and tags from its current edit count, as a
// form opened just now would (tests that aren't about conflicts).
func (f *fx) saveCurrent(ctx context.Context, userID, id int64, notes string, tags []string) (bool, error) {
	f.t.Helper()
	var edits int64
	f.db.QueryRow(`SELECT edits FROM pages WHERE id = ?`, id).Scan(&edits)
	deleted, _, err := f.store.Save(ctx, userID, id, edits, notes, tags)
	return deleted, err
}

func TestSave_EditCountConflict(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"))
	p, _ := f.byKey("https://a.example/")
	if p.Edits != 0 {
		t.Fatalf("new page has %d edits", p.Edits)
	}
	// Two forms opened at count 0: the first save wins, the second is refused.
	_, edits, err := f.store.Save(ctx, f.userID, p.ID, 0, "first", []string{"one"})
	if err != nil || edits != 1 {
		t.Fatalf("first save: %d %v", edits, err)
	}
	_, _, err = f.store.Save(ctx, f.userID, p.ID, 0, "second", nil)
	var ch *ChangedError
	if !errors.As(err, &ch) || ch.Notes != "first" || strings.Join(ch.Tags, ",") != "one" || ch.Edits != 1 {
		t.Fatalf("second save: %v %+v", err, ch)
	}
	got, _ := f.byKey("https://a.example/")
	if got.Notes != "first" || got.Edits != 1 {
		t.Errorf("refused save changed the page: %+v", got)
	}
	// Saving again from the current count (after merging) succeeds.
	if _, edits, err := f.store.Save(ctx, f.userID, p.ID, ch.Edits, "first + second", []string{"one", "two"}); err != nil || edits != 2 {
		t.Errorf("merged save: %d %v", edits, err)
	}
	// Another user's page, or no page: not found, not a conflict.
	if _, _, err := f.store.Save(ctx, f.other, p.ID, 2, "x", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user: %v", err)
	}
	if _, _, err := f.store.Save(ctx, f.userID, 9999, 0, "x", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("no page: %v", err)
	}
}

func TestSave_SyncDoesNotBump(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A", "Toolbar", "Old"))
	p, _ := f.byKey("https://a.example/")
	// Sync (rename and move), fetch and capture don't count as edits.
	f.sync(f.userID, bm("https://a.example/", "A renamed", "Toolbar", "New"))
	f.store.RecordFetch(ctx, p.ID, Outcome{Status: "ok", Title: "T"}, time.Now())
	f.capture("https://a.example/", "click", "C", "")
	if got, _ := f.byKey("https://a.example/"); got.Edits != 0 {
		t.Fatalf("edits = %d", got.Edits)
	}
	if _, _, err := f.store.Save(ctx, f.userID, p.ID, 0, "note", nil); err != nil {
		t.Errorf("save after sync refused: %v", err)
	}
}

func TestSync_RemovedAt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"))
	p, _ := f.byKey("https://a.example/")
	if !p.RemovedAt.IsZero() {
		t.Fatal("bookmarked page has a removal date")
	}
	f.saveCurrent(ctx, f.userID, p.ID, "keep", nil)
	f.sync(f.userID)
	p, _ = f.byKey("https://a.example/")
	if p.Bookmarked || p.RemovedAt.IsZero() {
		t.Fatalf("removed: %+v", p)
	}
	f.sync(f.userID, bm("https://a.example/", "A"))
	p, _ = f.byKey("https://a.example/")
	if !p.Bookmarked || !p.RemovedAt.IsZero() {
		t.Errorf("bookmarked again: %+v", p)
	}
}

func TestList_RemovedOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "Alpha"), bm("https://b.example/", "Beta"), bm("https://c.example/", "Gamma"))
	for _, k := range []string{"https://a.example/", "https://b.example/"} {
		p, _ := f.byKey(k)
		f.saveCurrent(ctx, f.userID, p.ID, "note", nil)
	}
	f.store.now = func() time.Time { return time.Now() }
	f.sync(f.userID, bm("https://b.example/", "Beta"), bm("https://c.example/", "Gamma")) // Alpha removed first
	f.db.Exec(`UPDATE pages SET removed_at = '2026-01-01T00:00:00Z' WHERE url_key = 'https://a.example/'`)
	f.sync(f.userID, bm("https://c.example/", "Gamma")) // then Beta
	var titles []string
	for _, p := range f.list(Filter{Removed: true}) {
		titles = append(titles, p.Title)
	}
	if strings.Join(titles, ",") != "Beta,Alpha" {
		t.Errorf("removed order %v", titles)
	}
	if l := f.list(Filter{}); len(l) != 1 || l[0].Title != "Gamma" {
		t.Errorf("default list %+v", l)
	}
	if n, _ := f.store.CountRemoved(ctx, f.userID); n != 2 {
		t.Errorf("count %d", n)
	}
}

func TestSearch_RemovedScope(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://kept.example/", "Kubernetes kept"), bm("https://live.example/", "Kubernetes live"))
	p, _ := f.byKey("https://kept.example/")
	f.saveCurrent(ctx, f.userID, p.ID, "note", nil)
	f.sync(f.userID, bm("https://live.example/", "Kubernetes live"))
	wantTitles(t, "default", f.search("kubernetes"), "Kubernetes live")
	wantTitles(t, "removed", f.search("kubernetes", Filter{Removed: true}), "Kubernetes kept")
	wantTitles(t, "only exclusions", f.search("-zzz", Filter{Removed: true}), "Kubernetes kept")
}

func TestDomains_ExcludeRemoved(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://go.dev/a", "A"), bm("https://go.dev/b", "B"))
	p, _ := f.byKey("https://go.dev/a")
	f.saveCurrent(ctx, f.userID, p.ID, "note", []string{"onlyremoved"})
	f.sync(f.userID, bm("https://go.dev/b", "B"))
	ds, _ := f.store.Domains(ctx, f.userID)
	if len(ds) != 1 || ds[0].Count != 1 {
		t.Errorf("domains %+v", ds)
	}
	if tags, _ := f.store.Tags(ctx, f.userID); len(tags) != 0 {
		t.Errorf("tags only on removed pages listed: %v", tags)
	}
}

func TestDeleteRemoved(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFx(t)
	f.sync(f.userID, bm("https://gone.example/", "Gone"), bm("https://live.example/", "Live"))
	g, _ := f.byKey("https://gone.example/")
	l, _ := f.byKey("https://live.example/")
	f.saveCurrent(ctx, f.userID, g.ID, "note", []string{"t"})
	f.sync(f.userID, bm("https://live.example/", "Live"))
	if err := f.store.DeleteRemoved(ctx, f.userID, l.ID); !errors.Is(err, ErrBookmarked) {
		t.Errorf("bookmarked page: %v", err)
	}
	if err := f.store.DeleteRemoved(ctx, f.other, g.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user: %v", err)
	}
	if err := f.store.DeleteRemoved(ctx, f.userID, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.byKey("https://gone.example/"); ok {
		t.Error("page still there")
	}
	var tagRows int
	f.db.QueryRow(`SELECT COUNT(*) FROM page_tags`).Scan(&tagRows)
	if tagRows != 0 {
		t.Errorf("%d page_tags rows left", tagRows)
	}
	sameKeys(t, "search row gone", f.indexed(f.userID, "gone"))
}
