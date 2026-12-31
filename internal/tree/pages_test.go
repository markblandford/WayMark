package tree

import (
	"context"
	"testing"

	"github.com/markblandford/waymark/internal/pages"
)

func (f *fixture) pageKeys() map[string]bool {
	f.t.Helper()
	// Bookmarked pages, and removed ones (listed separately).
	ps := pages.NewStore(f.db)
	l, err := ps.List(context.Background(), f.userID, pages.Filter{})
	if err != nil {
		f.t.Fatal(err)
	}
	removed, err := ps.List(context.Background(), f.userID, pages.Filter{Removed: true})
	if err != nil {
		f.t.Fatal(err)
	}
	out := map[string]bool{}
	for _, p := range append(l, removed...) {
		out[p.Key] = p.Bookmarked
	}
	return out
}

func TestPush_UpdatesPages(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.mustPush(nil, Roots{Toolbar: []Node{fold("Work", bmk("Go", "https://go.dev"))}})
	if got := f.pageKeys(); !got["https://go.dev/"] || len(got) != 1 {
		t.Fatalf("pages %v", got)
	}
	// An identical push creates no version and does not touch pages.
	f.mustPush(ptr(1), Roots{Toolbar: []Node{fold("Work", bmk("Go", "https://go.dev"))}})
	f.mustPush(ptr(1), Roots{Toolbar: []Node{bmk("Rust", "https://rust-lang.org/")}})
	if got := f.pageKeys(); got["https://go.dev/"] || !got["https://rust-lang.org/"] {
		t.Fatalf("after second version: %v", got)
	}
}

func TestRestore_BringsBackAnnotatedPage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	ps := pages.NewStore(f.db)
	f.mustPush(nil, Roots{Toolbar: []Node{bmk("Go", "https://go.dev/")}})
	l, _ := ps.List(ctx, f.userID, pages.Filter{})
	ps.Save(ctx, f.userID, l[0].ID, l[0].Edits, "my note", []string{"lang"})

	f.mustPush(ptr(1), Roots{}) // bookmark removed
	if got := f.pageKeys(); got["https://go.dev/"] {
		t.Fatalf("still bookmarked: %v", got)
	}
	if _, ok := f.pageKeys()["https://go.dev/"]; !ok {
		t.Fatal("annotated page was deleted")
	}
	if _, _, err := f.store.Restore(ctx, f.userID, 1); err != nil {
		t.Fatal(err)
	}
	p, _ := ps.Get(ctx, f.userID, l[0].ID)
	if !p.Bookmarked || p.Notes != "my note" || len(p.Tags) != 1 {
		t.Fatalf("after restore: %+v", p)
	}
}

func TestInboxSave_CreatesPage(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if _, err := f.store.SaveToInbox(context.Background(), f.userID, InboxWeb, 0, "https://inbox.example/", "In"); err != nil {
		t.Fatal(err)
	}
	if got := f.pageKeys(); !got["https://inbox.example/"] {
		t.Fatalf("pages %v", got)
	}
}

func TestBackfill_ExistingVersions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	f.mustPush(nil, Roots{Other: []Node{bmk("Old", "https://old.example/"), bmk("Bm", "javascript:x")}})
	// Simulate data from before pages existed.
	if _, err := f.db.Exec(`DELETE FROM pages; DELETE FROM page_sync`); err != nil {
		t.Fatal(err)
	}
	for range 2 { // idempotent
		if err := f.store.BackfillPages(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.pageKeys(); len(got) != 1 || !got["https://old.example/"] {
		t.Fatalf("pages %v", got)
	}
}

func TestBackfill_AddsLabelsToExistingPages(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	ps := pages.NewStore(f.db)
	f.mustPush(nil, Roots{Toolbar: []Node{fold("Work", fold("Go", bmk("Go", "https://go.dev/")))}})
	l, _ := ps.List(ctx, f.userID, pages.Filter{})
	ps.Save(ctx, f.userID, l[0].ID, l[0].Edits, "note", []string{"tag"})
	// Simulate pages built before labels: no label keys, format 1.
	if _, err := f.db.Exec(`UPDATE page_locations SET label_key = ''; UPDATE page_sync SET format = 1`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := f.store.BackfillPages(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var key string
	var format int
	f.db.QueryRow(`SELECT label_key FROM page_locations`).Scan(&key)
	f.db.QueryRow(`SELECT format FROM page_sync WHERE user_id = ?`, f.userID).Scan(&format)
	if key != pages.LabelKey([]string{"Work", "Go"}) || format != pages.SyncFormat {
		t.Fatalf("label_key %q format %d", key, format)
	}
	p, _ := ps.Get(ctx, f.userID, l[0].ID)
	if p.Notes != "note" || len(p.Tags) != 1 || p.ID != l[0].ID {
		t.Errorf("content lost: %+v", p)
	}
}
