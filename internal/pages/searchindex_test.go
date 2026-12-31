package pages

import (
	"context"
	"sort"
	"testing"
	"time"
)

// indexed returns the URLs of the user's pages whose index row matches an
// FTS5 expression (the raw index, before the query parser).
func (f *fx) indexed(userID int64, match string) []string {
	f.t.Helper()
	rows, err := f.db.Query(`SELECT p.url_key FROM page_search s JOIN pages p ON p.id = s.rowid
		WHERE page_search MATCH ? AND p.user_id = ? ORDER BY p.url_key`, match, userID)
	if err != nil {
		f.t.Fatal(err)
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

func sameKeys(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	sort.Strings(want)
	if len(got) != len(want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
		return
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("%s: got %v, want %v", what, got, want)
			return
		}
	}
}

func TestSearch_FolderRename(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A", "Toolbar", "Infra"))
	sameKeys(t, "before", f.indexed(f.userID, "infra"), "https://a.example/")
	f.sync(f.userID, bm("https://a.example/", "A", "Toolbar", "Platform"))
	sameKeys(t, "platform", f.indexed(f.userID, "platform"), "https://a.example/")
	sameKeys(t, "infra", f.indexed(f.userID, "infra"))
}

func TestSearch_AfterSave(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "A"))
	p, _ := f.byKey("https://a.example/")
	if _, err := f.saveCurrent(context.Background(), f.userID, p.ID, "ask Sam about quotas", []string{"Capacity"}); err != nil {
		t.Fatal(err)
	}
	sameKeys(t, "note", f.indexed(f.userID, "quotas"), "https://a.example/")
	sameKeys(t, "tag", f.indexed(f.userID, "tags:capacity"), "https://a.example/")
}

func TestSearch_DeletedPage(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://kube.example/", "Kubernetes"), bm("https://kept.example/", "Kubernetes notes"))
	p, _ := f.byKey("https://kept.example/")
	f.saveCurrent(context.Background(), f.userID, p.ID, "keep me", nil)
	f.sync(f.userID) // both unbookmarked; only the one with a note is kept
	sameKeys(t, "after removal", f.indexed(f.userID, "kubernetes"), "https://kept.example/")
	f.saveCurrent(context.Background(), f.userID, p.ID, "", nil) // now deleted by Save
	sameKeys(t, "after save", f.indexed(f.userID, "kubernetes"))
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM page_search`).Scan(&n)
	if n != 0 {
		t.Errorf("%d index rows left", n)
	}
}

func TestSearch_AfterFetch(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "https://a.example/"))
	p, _ := f.byKey("https://a.example/")
	err := f.store.RecordFetch(context.Background(), p.ID, Outcome{Status: "ok", Title: "Terraform guide", Description: "Modules and state"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	sameKeys(t, "fetched title", f.indexed(f.userID, "title:terraform"), "https://a.example/")
	sameKeys(t, "description", f.indexed(f.userID, "description:modules"), "https://a.example/")
}

func TestIndex_UnchangedWritesNothing(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	bms := []Bookmark{bm("https://a.example/", "A", "Toolbar", "Work"), bm("https://b.example/", "B")}
	f.sync(f.userID, bms...)
	ctx := context.Background()
	if n, err := indexPages(ctx, f.db, f.userID); err != nil || n != 0 {
		t.Errorf("unchanged: %d written, %v", n, err)
	}
	bms[1].Title = "B renamed"
	f.sync(f.userID, bms...) // SyncTx indexes the rename itself
	if n, _ := indexPages(ctx, f.db, f.userID); n != 0 {
		t.Errorf("after sync: %d written", n)
	}
	// Only the renamed page is rewritten by an index pass over stale data.
	f.db.Exec(`UPDATE pages SET title = 'C' WHERE url_key = 'https://b.example/'`)
	if n, _ := indexPages(ctx, f.db, f.userID); n != 1 {
		t.Errorf("one changed: %d written", n)
	}
}

func TestIndex_MarkersStripped(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "Fake mark"))
	var title string
	f.db.QueryRow(`SELECT title FROM page_search`).Scan(&title)
	if title != "Fake mark\n\n" {
		t.Errorf("indexed title %q", title)
	}
}

func TestReconcileSearch_Backfill(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "Alpha"))
	f.sync(f.other, bm("https://b.example/", "Alpha"))
	f.db.Exec(`DELETE FROM page_search`) // as after migration 0009
	if err := ReconcileSearch(context.Background(), f.db, nil); err != nil {
		t.Fatal(err)
	}
	sameKeys(t, "user", f.indexed(f.userID, "alpha"), "https://a.example/")
	sameKeys(t, "other", f.indexed(f.other, "alpha"), "https://b.example/")
}

func TestReconcileSearch_RepairsStale(t *testing.T) {
	t.Parallel()
	f := newFx(t)
	f.sync(f.userID, bm("https://a.example/", "Alpha"))
	// As an older binary would leave it: data changed without the index,
	// and a row for a page that no longer exists.
	f.db.Exec(`UPDATE pages SET title = 'Beta'`)
	f.db.Exec(`DROP TRIGGER page_search_delete`)
	f.db.Exec(`INSERT INTO page_search (rowid, title) VALUES (999, 'Ghost')`)
	if err := ReconcileSearch(context.Background(), f.db, nil); err != nil {
		t.Fatal(err)
	}
	sameKeys(t, "beta", f.indexed(f.userID, "beta"), "https://a.example/")
	sameKeys(t, "alpha", f.indexed(f.userID, "alpha"))
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM page_search WHERE page_search MATCH 'ghost'`).Scan(&n)
	if n != 0 {
		t.Error("orphan row kept")
	}
}
