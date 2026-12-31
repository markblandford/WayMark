package tree

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/markblandford/waymark/internal/apikeys"
	"github.com/markblandford/waymark/internal/db"
	"github.com/markblandford/waymark/internal/users"
)

type fixture struct {
	t      *testing.T
	store  *Store
	keys   *apikeys.Store
	users  *users.Store
	db     *sql.DB
	userID int64
	keyID  int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	f := &fixture{t: t, store: NewStore(d), keys: apikeys.NewStore(d), users: users.NewStore(d), db: d}
	u, err := f.users.Create(ctx, "me@example.com")
	if err != nil {
		t.Fatal(err)
	}
	f.userID = u.ID
	f.keyID = f.newKey(u.ID, "Laptop Firefox")
	return f
}

func (f *fixture) newKey(userID int64, name string) int64 {
	f.t.Helper()
	_, k, err := f.keys.Create(context.Background(), userID, name, apikeys.ScopeFull)
	if err != nil {
		f.t.Fatal(err)
	}
	return k.ID
}

// treeWith returns a tree whose toolbar holds one bookmark titled title.
func treeWith(title string) Roots {
	return Roots{Toolbar: []Node{{Type: TypeBookmark, Title: title, URL: "https://example.com/" + title}}}
}

func ptr(v int64) *int64 { return &v }

func (f *fixture) push(base *int64, r Roots) (int64, bool, error) {
	return f.store.Push(context.Background(), f.userID, f.keyID, base, r)
}

func (f *fixture) mustPush(base *int64, r Roots) int64 {
	f.t.Helper()
	v, _, err := f.push(base, r)
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

func (f *fixture) versions() int {
	var n int
	f.db.QueryRow("SELECT COUNT(*) FROM tree_versions").Scan(&n)
	return n
}

func TestCurrent_EmptyUser(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	v, r, err := f.store.Current(context.Background(), f.userID)
	if err != nil || v != 0 {
		t.Fatalf("v=%d err=%v", v, err)
	}
	if bm, folders := r.Counts(); bm+folders != 0 {
		t.Error("roots not empty")
	}
}

func TestPush_FirstPush(t *testing.T) {
	t.Parallel()
	for name, base := range map[string]*int64{"no base": nil, "base 0": ptr(0)} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			v, changed, err := f.push(base, treeWith("a"))
			if err != nil || v != 1 || !changed {
				t.Fatalf("v=%d changed=%v err=%v", v, changed, err)
			}
		})
	}
}

func TestPush_OnTopOfCurrent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.mustPush(nil, treeWith("a"))
	v, changed, err := f.push(ptr(1), treeWith("b"))
	if err != nil || v != 2 || !changed {
		t.Fatalf("v=%d changed=%v err=%v", v, changed, err)
	}
	cur, r, _ := f.store.Current(context.Background(), f.userID)
	if cur != 2 || r.Toolbar[0].Title != "b" {
		t.Errorf("current = %d %+v", cur, r.Toolbar)
	}
}

func TestPush_StaleBase(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.mustPush(nil, treeWith("a"))
	f.mustPush(ptr(1), treeWith("b"))
	_, _, err := f.push(ptr(1), treeWith("c"))
	var se *StaleError
	if !errors.As(err, &se) || se.Current != 2 {
		t.Fatalf("got %v, want StaleError{2}", err)
	}
	if cur, _ := f.store.CurrentVersion(context.Background(), f.userID); cur != 2 {
		t.Errorf("current = %d", cur)
	}
	// A base ahead of the current version is just as stale.
	if _, _, err := f.push(ptr(9), treeWith("d")); !errors.As(err, &se) {
		t.Errorf("future base: got %v", err)
	}
}

func TestPush_NoBaseWithVersions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.mustPush(nil, treeWith("a"))
	for _, base := range []*int64{nil, ptr(0)} {
		_, _, err := f.push(base, treeWith("b"))
		var se *StaleError
		if !errors.As(err, &se) || se.Current != 1 {
			t.Errorf("base %v: got %v", base, err)
		}
	}
	if f.versions() != 1 {
		t.Errorf("%d versions", f.versions())
	}
}

func TestPush_IdenticalNoVersion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.mustPush(nil, treeWith("a"))
	v, changed, err := f.push(ptr(1), treeWith("a"))
	if err != nil || v != 1 || changed {
		t.Fatalf("v=%d changed=%v err=%v", v, changed, err)
	}
	if f.versions() != 1 {
		t.Errorf("%d versions", f.versions())
	}
}

func TestPush_RecordsDevice(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.mustPush(nil, treeWith("a"))
	l, err := f.store.List(context.Background(), f.userID)
	if err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
	if l[0].DeviceName != "Laptop Firefox" || l[0].CreatedAt.IsZero() || l[0].RestoredFrom != 0 {
		t.Errorf("version: %+v", l[0])
	}
}

func TestPush_Simultaneous(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for i := range 7 {
		f.mustPush(ptr(int64(i)), treeWith(string(rune('a'+i))))
	}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	vers := make([]int64, 2)
	start := make(chan struct{})
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start // release both goroutines together
			vers[i], _, errs[i] = f.push(ptr(7), treeWith("racer"+string(rune('0'+i))))
		}()
	}
	close(start)
	wg.Wait()

	ok, stale := 0, 0
	for i, err := range errs {
		var se *StaleError
		switch {
		case err == nil && vers[i] == 8:
			ok++
		case errors.As(err, &se) && se.Current == 8:
			stale++
		default:
			t.Errorf("push %d: v=%d err=%v", i, vers[i], err)
		}
	}
	if ok != 1 || stale != 1 {
		t.Errorf("ok=%d stale=%d, want 1 and 1", ok, stale)
	}
	if f.versions() != 8 {
		t.Errorf("%d versions, want 8", f.versions())
	}
}

func TestList_NewestFirstWithDeviceNames(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	chrome := f.newKey(f.userID, "Laptop Chrome")
	f.mustPush(nil, treeWith("a"))
	f.mustPush(ptr(1), treeWith("b"))
	if _, _, err := f.store.Push(context.Background(), f.userID, chrome, ptr(2), Roots{
		Toolbar: []Node{{Type: TypeFolder, Title: "F", Children: []Node{
			{Type: TypeBookmark, Title: "x", URL: "https://x/"}, {Type: TypeBookmark, Title: "y", URL: "https://y/"}}}},
	}); err != nil {
		t.Fatal(err)
	}

	l, err := f.store.List(context.Background(), f.userID)
	if err != nil || len(l) != 3 {
		t.Fatal(l, err)
	}
	if l[0].Number != 3 || l[1].Number != 2 || l[2].Number != 1 {
		t.Errorf("order: %d %d %d", l[0].Number, l[1].Number, l[2].Number)
	}
	if !l[0].Current || l[1].Current {
		t.Error("current marker wrong")
	}
	if l[0].DeviceName != "Laptop Chrome" || l[0].Bookmarks != 2 || l[0].Folders != 1 {
		t.Errorf("v3: %+v", l[0])
	}
	if l[1].DeviceName != "Laptop Firefox" {
		t.Errorf("v2: %+v", l[1])
	}
}

func TestList_RevokedDeviceStillNamed(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.mustPush(nil, treeWith("a"))
	if err := f.keys.Revoke(context.Background(), f.userID, f.keyID); err != nil {
		t.Fatal(err)
	}
	l, _ := f.store.List(context.Background(), f.userID)
	if l[0].DeviceName != "Laptop Firefox" {
		t.Errorf("got %q", l[0].DeviceName)
	}
}

func TestRestore_CreatesNewVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	for i, name := range []string{"one", "two", "three", "four", "wiped"} {
		f.mustPush(ptr(int64(i)), treeWith(name))
	}
	before, _ := f.store.List(ctx, f.userID)

	v, changed, err := f.store.Restore(ctx, f.userID, 4)
	if err != nil || v != 6 || !changed {
		t.Fatalf("v=%d changed=%v err=%v", v, changed, err)
	}
	cur, r, _ := f.store.Current(ctx, f.userID)
	if cur != 6 || r.Toolbar[0].Title != "four" {
		t.Errorf("current %d: %+v", cur, r.Toolbar)
	}
	after, _ := f.store.List(ctx, f.userID)
	if after[0].RestoredFrom != 4 || after[0].DeviceName != "" {
		t.Errorf("v6: %+v", after[0])
	}
	for i := range before {
		b, a := before[i], after[i+1]
		b.Current, a.Current = false, false
		if a != b {
			t.Errorf("version %d changed: %+v -> %+v", b.Number, b, a)
		}
	}
	for v := int64(1); v <= 5; v++ {
		got, _ := f.store.Get(ctx, f.userID, v)
		if got.Toolbar[0].Title != []string{"one", "two", "three", "four", "wiped"}[v-1] {
			t.Errorf("version %d tree changed", v)
		}
	}
}

func TestRestore_CurrentIsNoOp(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.mustPush(nil, treeWith("a"))
	v, changed, err := f.store.Restore(context.Background(), f.userID, 1)
	if err != nil || v != 1 || changed {
		t.Fatalf("v=%d changed=%v err=%v", v, changed, err)
	}
	if f.versions() != 1 {
		t.Errorf("%d versions", f.versions())
	}
}

func TestRestore_OtherUser404(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	f.mustPush(nil, treeWith("a"))
	b, _ := f.users.Create(ctx, "b@example.com")
	if _, _, err := f.store.Restore(ctx, b.ID, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	if _, err := f.store.Get(ctx, b.ID, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get: %v", err)
	}
	if f.versions() != 1 {
		t.Errorf("%d versions", f.versions())
	}
}
