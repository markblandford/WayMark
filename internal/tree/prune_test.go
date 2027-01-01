package tree

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"strconv"
	"testing"
	"time"
)

var pruneNow = time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)

// versionsEvery makes n versions, numbered from 1, oldest first, one every
// step ending at last.
func versionsEvery(n int, step time.Duration, last time.Time) []stamp {
	out := make([]stamp, n)
	for i := range out {
		out[i] = stamp{ID: int64(i + 1), At: last.Add(-time.Duration(n-1-i) * step)}
	}
	return out
}

func kept(m map[int64]bool) int { return len(m) }

func TestKeepVersions_BusyFortnight(t *testing.T) {
	t.Parallel()
	// 10 a day for 20 days: every 2.4 hours, the newest just now.
	vs := versionsEvery(200, 144*time.Minute, pruneNow)
	keep := keepVersions(vs, pruneNow)
	for _, v := range vs {
		age := pruneNow.Sub(v.At)
		switch {
		case age <= 5*24*time.Hour && !keep[v.ID]:
			t.Errorf("version %d (%v old) within 5 days was pruned", v.ID, age)
		}
	}
	// Beyond 15 days: at most one per UTC month (the monthly tier).
	monthly := map[string]int{}
	for _, v := range vs {
		if pruneNow.Sub(v.At) > 15*24*time.Hour && keep[v.ID] {
			monthly[v.At.Format("2006-01")]++
		}
	}
	for m, n := range monthly {
		if n != 1 {
			t.Errorf("month %s kept %d versions beyond 15 days, want 1", m, n)
		}
	}
	// Days 6-15: exactly one per UTC day (10 days, plus at most one for a day split by each boundary).
	daily := map[string]int{}
	for _, v := range vs {
		if age := pruneNow.Sub(v.At); age > 5*24*time.Hour && age <= 15*24*time.Hour && keep[v.ID] {
			daily[v.At.Format("2006-01-02")]++
		}
	}
	for day, n := range daily {
		if n != 1 {
			t.Errorf("%s kept %d versions, want 1", day, n)
		}
	}
	if len(daily) < 10 || len(daily) > 11 {
		t.Errorf("%d daily versions kept", len(daily))
	}
	// In the daily tier, the newest of each day is the one kept.
	inDaily := func(at time.Time) bool {
		age := pruneNow.Sub(at)
		return age > 5*24*time.Hour && age <= 15*24*time.Hour
	}
	for _, v := range vs {
		if !keep[v.ID] || !inDaily(v.At) {
			continue
		}
		for _, w := range vs {
			if inDaily(w.At) && w.At.Format("2006-01-02") == v.At.Format("2006-01-02") && w.At.After(v.At) {
				t.Errorf("version %d kept but a newer one (%d) on the same day exists", v.ID, w.ID)
			}
		}
	}
}

func TestKeepVersions_TwoYearsThinToMonths(t *testing.T) {
	t.Parallel()
	vs := versionsEvery(730, 24*time.Hour, pruneNow)
	keep := keepVersions(vs, pruneNow)
	monthly := map[string]int{}
	for _, v := range vs {
		age := pruneNow.Sub(v.At)
		if age > 365*24*time.Hour && keep[v.ID] {
			t.Errorf("version %d older than a year was kept", v.ID)
		}
		if age > 15*24*time.Hour && age <= 365*24*time.Hour && keep[v.ID] {
			monthly[v.At.Format("2006-01")]++
		}
	}
	for m, n := range monthly {
		if n != 1 {
			t.Errorf("month %s kept %d versions, want 1", m, n)
		}
	}
	if len(monthly) < 12 || len(monthly) > 13 {
		t.Errorf("%d monthly versions kept", len(monthly))
	}
	// 5 + 10 + about 12: well under the ~72 ceiling.
	if n := kept(keep); n < 25 || n > 30 {
		t.Errorf("kept %d versions", n)
	}
}

func TestKeepVersions_QuietAccountKeepsTen(t *testing.T) {
	t.Parallel()
	vs := versionsEvery(12, 24*time.Hour, pruneNow.AddDate(-2, 0, 0))
	keep := keepVersions(vs, pruneNow)
	if kept(keep) != 10 || keep[1] || keep[2] || !keep[12] || !keep[3] {
		t.Errorf("kept %v", keep)
	}
}

func TestKeepVersions_CurrentAndEmpty(t *testing.T) {
	t.Parallel()
	if k := keepVersions(nil, pruneNow); len(k) != 0 {
		t.Errorf("empty: %v", k)
	}
	// The current version (the highest number) is kept even if, oddly, it isn't the newest by time.
	vs := []stamp{{ID: 50, At: pruneNow.AddDate(-3, 0, 0)}}
	for i := int64(1); i <= 20; i++ {
		vs = append(vs, stamp{ID: i, At: pruneNow.Add(-time.Duration(i) * time.Minute)})
	}
	if !keepVersions(vs, pruneNow)[50] {
		t.Error("the current version was pruned")
	}
}

func TestKeepSnapshots(t *testing.T) {
	t.Parallel()
	// 15 snapshots, 3 over a year old.
	var ss []stamp
	for i := 1; i <= 3; i++ {
		ss = append(ss, stamp{ID: int64(i), At: pruneNow.AddDate(-2, 0, i)})
	}
	for i := 4; i <= 15; i++ {
		ss = append(ss, stamp{ID: int64(i), At: pruneNow.AddDate(0, -6, i)})
	}
	keep := keepSnapshots(ss, pruneNow)
	if kept(keep) != 12 || keep[1] || keep[2] || keep[3] {
		t.Errorf("15 snapshots: kept %v", keep)
	}
	// 4 snapshots, all over a year old: all kept.
	few := ss[:3]
	few = append(few, stamp{ID: 9, At: pruneNow.AddDate(-3, 0, 0)})
	if kept(keepSnapshots(few, pruneNow)) != 4 {
		t.Error("few old snapshots were pruned")
	}
}

func TestPrune(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	clock := pruneNow.AddDate(-2, 0, 0)
	f.store.now = func() time.Time { return clock }
	// 30 versions, one a month for 30 months, ending two weeks ago... then 5 recent ones.
	for i := 1; i <= 30; i++ {
		f.mustPush(ptrOrNil(int64(i-1)), treeWith("v"+strconv.Itoa(i)))
		clock = clock.AddDate(0, 0, 24)
	}
	// A snapshot from long ago, and a version restored from it.
	clock = pruneNow.AddDate(-1, -6, 0)
	snapID, _, err := f.store.SaveSnapshot(ctx, f.userID, f.keyID, ReasonConflict, treeWith("snap"))
	if err != nil {
		t.Fatal(err)
	}
	clock = pruneNow.Add(-time.Hour)
	restored, _, err := f.store.RestoreSnapshot(ctx, f.userID, snapID)
	if err != nil {
		t.Fatal(err)
	}
	cur, _ := f.store.CurrentID(ctx, f.userID)

	nv, ns, err := f.store.Prune(ctx, f.userID, pruneNow)
	if err != nil || nv == 0 || ns != 0 {
		t.Fatalf("pruned %d versions, %d snapshots, %v", nv, ns, err)
	}
	// Kept: the newest 10 (which include the restored current version).
	list, _ := f.store.List(ctx, f.userID)
	if len(list) < 10 || list[0].Number != restored {
		t.Errorf("history after pruning: %d versions, first %+v", len(list), list[0])
	}
	if _, err := f.store.Get(ctx, f.userID, 1); !errors.Is(err, ErrPruned) {
		t.Errorf("version 1: %v", err)
	}
	// The record stays: still known to syncing with its tag.
	var tag string
	f.store.db.QueryRow(`SELECT tag FROM tree_versions WHERE user_id = ? AND version = 1`, f.userID).Scan(&tag)
	if ok, _ := f.store.Known(ctx, f.userID, ID{1, tag}); !ok || tag == "" {
		t.Error("a pruned version is no longer known")
	}
	if got, _ := f.store.CurrentID(ctx, f.userID); got != cur {
		t.Errorf("current changed: %+v", got)
	}
	// A snapshot a version was restored from can be pruned (the foreign key holds).
	if _, _, err := f.store.Prune(ctx, f.userID, pruneNow.AddDate(3, 0, 0)); err != nil {
		t.Fatal(err)
	}
	// Only one snapshot: the newest 10 rule keeps it.
	if _, err := f.store.GetSnapshot(ctx, f.userID, snapID); err != nil {
		t.Errorf("the only snapshot was pruned: %v", err)
	}
	if _, err := f.store.db.Exec(`UPDATE tree_snapshots SET tree_gz = x'', pruned_at = 't' WHERE id = ?`, snapID); err != nil {
		t.Fatalf("pruning a snapshot a version was restored from: %v", err)
	}
	if _, err := f.store.GetSnapshot(ctx, f.userID, snapID); !errors.Is(err, ErrPruned) {
		t.Errorf("pruned snapshot: %v", err)
	}
	if has, _ := f.store.HasPruned(ctx, f.userID); !has {
		t.Error("HasPruned false")
	}
	// Running again prunes nothing new.
	if nv, ns, _ := f.store.Prune(ctx, f.userID, pruneNow); nv != 0 || ns != 0 {
		t.Errorf("second run pruned %d, %d", nv, ns)
	}
}

func ptrOrNil(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

// A pruning run returns the freed space to the disk.
func TestPrune_ReleasesSpace(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	clock := pruneNow.AddDate(-3, 0, 0)
	f.store.now = func() time.Time { return clock }
	big := func(i int) Roots { // about 60 KB of incompressible titles
		r := treeWith("x")
		for j := 0; j < 300; j++ {
			r.Toolbar = append(r.Toolbar, Node{Type: "bookmark", Title: strconv.Itoa(i) + randText(200), URL: "https://x.example/"})
		}
		return r
	}
	for i := 1; i <= 40; i++ {
		f.mustPush(ptrOrNil(int64(i-1)), big(i))
		clock = clock.Add(24 * time.Hour)
	}
	var before, after, free int
	f.store.db.QueryRow("PRAGMA page_count").Scan(&before)
	p := &Pruner{Store: f.store, DB: f.store.db, Logger: slog.New(slog.DiscardHandler), Now: func() time.Time { return pruneNow }}
	p.RunOnce(context.Background())
	f.store.db.QueryRow("PRAGMA page_count").Scan(&after)
	f.store.db.QueryRow("PRAGMA freelist_count").Scan(&free)
	if after >= before*2/3 || free != 0 {
		t.Errorf("pages %d -> %d, %d still free", before, after, free)
	}
}

func randText(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)[:n]
}
