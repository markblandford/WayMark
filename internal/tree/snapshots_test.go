package tree

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDecodeSnapshot(t *testing.T) {
	t.Parallel()
	roots := `"roots":{"toolbar":[],"menu":[],"other":[],"mobile":[]}`
	tests := []struct {
		name, body, wantErr string
	}{
		{"valid first-sync", `{"reason":"first-sync",` + roots + `}`, ""},
		{"valid conflict", `{"reason":"conflict",` + roots + `}`, ""},
		{"unknown reason", `{"reason":"backup",` + roots + `}`, `"reason" must be`},
		{"missing reason", `{` + roots + `}`, `"reason" must be`},
		{"base present", `{"reason":"conflict","base":3,` + roots + `}`, `unknown field "base"`},
		{"missing roots", `{"reason":"conflict"}`, `missing "roots"`},
		{"unknown node type", `{"reason":"conflict","roots":{"toolbar":[{"type":"query"}],"menu":[],"other":[],"mobile":[]}}`, "unknown node type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DecodeSnapshot(strings.NewReader(tt.body))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var ve *ValidationError
			if !errors.As(err, &ve) || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got %v, want ValidationError containing %q", err, tt.wantErr)
			}
		})
	}
}

func (f *fixture) snapshots() int {
	var n int
	f.db.QueryRow("SELECT COUNT(*) FROM tree_snapshots").Scan(&n)
	return n
}

func TestSaveSnapshot_StoredNotCurrent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	for i := range 7 {
		f.mustPush(ptr(int64(i)), treeWith(string(rune('a'+i))))
	}
	id, saved, err := f.store.SaveSnapshot(ctx, f.userID, f.keyID, ReasonFirstSync, treeWith("only-in-browser"))
	if err != nil || !saved || id == 0 {
		t.Fatalf("id=%d saved=%v err=%v", id, saved, err)
	}
	cur, r, _ := f.store.Current(ctx, f.userID)
	if cur != 7 || r.Toolbar[0].Title != "g" {
		t.Errorf("current changed: %d %+v", cur, r.Toolbar)
	}
	got, err := f.store.GetSnapshot(ctx, f.userID, id)
	if err != nil || got.Toolbar[0].Title != "only-in-browser" {
		t.Errorf("snapshot tree: %+v %v", got.Toolbar, err)
	}
}

func TestSaveSnapshot_DoesNotAffectVersionCheck(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	other := f.newKey(f.userID, "Other browser")
	for i := range 7 {
		f.mustPush(ptr(int64(i)), treeWith(string(rune('a'+i))))
	}
	if _, _, err := f.store.SaveSnapshot(ctx, f.userID, other, ReasonConflict, treeWith("snap")); err != nil {
		t.Fatal(err)
	}
	v, changed, err := f.push(ptr(7), treeWith("next"))
	if err != nil || v != 8 || !changed {
		t.Fatalf("push after snapshot: v=%d changed=%v err=%v", v, changed, err)
	}
}

func TestSaveSnapshot_IdenticalToCurrentSkipped(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	f.mustPush(nil, treeWith("a"))
	id, saved, err := f.store.SaveSnapshot(ctx, f.userID, f.keyID, ReasonFirstSync, treeWith("a"))
	if err != nil || saved || id != 0 {
		t.Fatalf("id=%d saved=%v err=%v", id, saved, err)
	}
	if f.snapshots() != 0 {
		t.Errorf("%d snapshots stored", f.snapshots())
	}
}

func TestSaveSnapshot_NoVersionsYet(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	_, saved, err := f.store.SaveSnapshot(context.Background(), f.userID, f.keyID, ReasonFirstSync, Roots{})
	if err != nil || !saved {
		t.Fatalf("saved=%v err=%v", saved, err)
	}
}

func TestSnapshots_RecordDeviceAndReason(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	chrome := f.newKey(f.userID, "Laptop Chrome")
	f.store.SaveSnapshot(ctx, f.userID, f.keyID, ReasonFirstSync, treeWith("older"))
	f.store.SaveSnapshot(ctx, f.userID, chrome, ReasonConflict, Roots{Toolbar: []Node{{Type: TypeFolder, Title: "F",
		Children: []Node{{Type: TypeBookmark, Title: "x", URL: "https://x/"}}}}})
	if err := f.keys.Revoke(ctx, f.userID, chrome); err != nil {
		t.Fatal(err)
	}

	l, err := f.store.Snapshots(ctx, f.userID)
	if err != nil || len(l) != 2 {
		t.Fatal(l, err)
	}
	newest := l[0]
	if newest.DeviceName != "Laptop Chrome" || newest.Reason != ReasonConflict || newest.Bookmarks != 1 || newest.Folders != 1 || newest.CreatedAt.IsZero() {
		t.Errorf("newest: %+v", newest)
	}
	if l[1].DeviceName != "Laptop Firefox" || l[1].Reason != ReasonFirstSync {
		t.Errorf("older: %+v", l[1])
	}
	info, err := f.store.SnapshotInfo(ctx, f.userID, newest.ID)
	if err != nil || !reflect.DeepEqual(info, newest) {
		t.Errorf("info %+v, %v", info, err)
	}
	if newest.Reason.Describe() != "before resolving a conflict in WayMark's favour" {
		t.Errorf("describe: %q", newest.Reason.Describe())
	}
}

func TestSnapshot_OtherUserNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	id, _, _ := f.store.SaveSnapshot(ctx, f.userID, f.keyID, ReasonFirstSync, treeWith("a"))
	b, _ := f.users.Create(ctx, "b@example.com")
	if _, err := f.store.SnapshotInfo(ctx, b.ID, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("info: %v", err)
	}
	if _, err := f.store.GetSnapshot(ctx, b.ID, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("get: %v", err)
	}
	if _, _, err := f.store.RestoreSnapshot(ctx, b.ID, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("restore: %v", err)
	}
	if l, _ := f.store.Snapshots(ctx, b.ID); len(l) != 0 {
		t.Errorf("B sees %d snapshots", len(l))
	}
}

func TestRestoreSnapshot_CreatesVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	for i := range 8 {
		f.mustPush(ptr(int64(i)), treeWith(string(rune('a'+i))))
	}
	id, _, _ := f.store.SaveSnapshot(ctx, f.userID, f.keyID, ReasonFirstSync, treeWith("replaced"))
	before, _ := f.store.List(ctx, f.userID)

	v, changed, err := f.store.RestoreSnapshot(ctx, f.userID, id)
	if err != nil || v != 9 || !changed {
		t.Fatalf("v=%d changed=%v err=%v", v, changed, err)
	}
	cur, r, _ := f.store.Current(ctx, f.userID)
	if cur != 9 || r.Toolbar[0].Title != "replaced" {
		t.Errorf("current %d %+v", cur, r.Toolbar)
	}
	after, _ := f.store.List(ctx, f.userID)
	for i := range before {
		b, a := before[i], after[i+1]
		b.Current, a.Current = false, false
		if a != b {
			t.Errorf("version %d changed", b.Number)
		}
	}
	if f.snapshots() != 1 {
		t.Error("snapshot was consumed")
	}
}

func TestRestoreSnapshot_IdenticalNoOp(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	id, _, _ := f.store.SaveSnapshot(ctx, f.userID, f.keyID, ReasonFirstSync, treeWith("a"))
	f.mustPush(nil, treeWith("a"))
	v, changed, err := f.store.RestoreSnapshot(ctx, f.userID, id)
	if err != nil || v != 1 || changed {
		t.Fatalf("v=%d changed=%v err=%v", v, changed, err)
	}
}

func TestList_RestoredFromSnapshotNamesDevice(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	chrome := f.newKey(f.userID, "Laptop Chrome")
	f.mustPush(nil, treeWith("a"))
	id, _, _ := f.store.SaveSnapshot(ctx, f.userID, chrome, ReasonConflict, treeWith("chrome-only"))
	f.store.RestoreSnapshot(ctx, f.userID, id)
	f.keys.Revoke(ctx, f.userID, chrome)

	l, _ := f.store.List(ctx, f.userID)
	got := l[0]
	if got.RestoredFromSnapshot != id || got.SnapshotDevice != "Laptop Chrome" || got.DeviceName != "" || got.RestoredFrom != 0 {
		t.Errorf("version 2: %+v", got)
	}
}
