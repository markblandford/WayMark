package tree

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestNormalizeInboxInput(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, url, title, wantURL, wantTitle, wantErr string
	}{
		{"scheme added", "example.com/page", "Page", "https://example.com/page", "Page", ""},
		{"https kept", " https://go.dev/ ", " Go ", "https://go.dev/", "Go", ""},
		{"http kept", "http://localhost:8080/", "x", "http://localhost:8080/", "x", ""},
		{"javascript kept", "javascript:void(0)", "bm", "javascript:void(0)", "bm", ""},
		{"blank title becomes URL", "go.dev", "  ", "https://go.dev", "https://go.dev", ""},
		{"empty URL", "  ", "t", "", "", "a URL is required"},
		{"long URL", "https://x/" + strings.Repeat("a", MaxURL), "t", "", "", "url longer"},
		{"long title", "go.dev", strings.Repeat("é", MaxTitle+1), "", "", "title longer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, ti, err := NormalizeInboxInput(tt.url, tt.title)
			if tt.wantErr != "" {
				var ve *ValidationError
				if !errors.As(err, &ve) || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("got %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || u != tt.wantURL || ti != tt.wantTitle {
				t.Fatalf("got %q %q %v", u, ti, err)
			}
		})
	}
}

func bmk(title, url string) Node { return Node{Type: TypeBookmark, Title: title, URL: url} }
func fold(title string, ch ...Node) Node {
	return Node{Type: TypeFolder, Title: title, Children: ch}
}

func TestAddToInbox_CreatesFolderAtToolbarStart(t *testing.T) {
	t.Parallel()
	in := Roots{Toolbar: []Node{fold("Work", bmk("Go", "https://go.dev/"))}}
	out, added, _ := AddToInbox(in, "https://new.example/", "New")
	if !added {
		t.Fatal("not added")
	}
	want := []Node{fold(InboxTitle, bmk("New", "https://new.example/")), fold("Work", bmk("Go", "https://go.dev/"))}
	if !reflect.DeepEqual(out.Toolbar, want) {
		t.Fatalf("toolbar = %+v", out.Toolbar)
	}
	if len(in.Toolbar) != 1 {
		t.Error("input was modified")
	}
}

func TestAddToInbox_NewestFirst(t *testing.T) {
	t.Parallel()
	in := Roots{Toolbar: []Node{fold(InboxTitle, bmk("Old", "https://old/"))}}
	out, _, _ := AddToInbox(in, "https://new/", "New")
	got := out.Toolbar[0].Children
	if len(got) != 2 || got[0].Title != "New" || got[1].Title != "Old" {
		t.Fatalf("inbox = %+v", got)
	}
	if len(in.Toolbar[0].Children) != 1 {
		t.Error("input was modified")
	}
}

func TestAddToInbox_FollowsMovedInbox(t *testing.T) {
	t.Parallel()
	in := Roots{
		Menu:  []Node{fold(InboxTitle)},
		Other: []Node{fold(InboxTitle)},
	}
	out, _, _ := AddToInbox(in, "https://x/", "X")
	if len(out.Toolbar) != 0 {
		t.Error("a new Inbox was created in the toolbar")
	}
	if len(out.Menu[0].Children) != 1 || len(out.Other[0].Children) != 0 {
		t.Error("should use the first Inbox in root order (menu before other)")
	}
	// The toolbar comes first of all.
	in.Toolbar = []Node{bmk("A", "https://a/"), fold(InboxTitle)}
	out, _, _ = AddToInbox(in, "https://y/", "Y")
	if len(out.Toolbar[1].Children) != 1 || len(out.Menu[0].Children) != 0 {
		t.Error("toolbar Inbox not preferred")
	}
}

func TestAddToInbox_NestedSameNameIsNotInbox(t *testing.T) {
	t.Parallel()
	in := Roots{Other: []Node{fold("Archive", fold(InboxTitle))}}
	out, _, _ := AddToInbox(in, "https://x/", "X")
	if len(out.Toolbar) != 1 || out.Toolbar[0].Title != InboxTitle {
		t.Fatalf("toolbar = %+v", out.Toolbar)
	}
	if len(out.Other[0].Children[0].Children) != 0 {
		t.Error("the nested folder was used")
	}
}

func TestAddToInbox_AlreadyInInbox(t *testing.T) {
	t.Parallel()
	in := Roots{Toolbar: []Node{fold(InboxTitle, fold("Later", bmk("Go", "https://go.dev/")))}}
	out, added, _ := AddToInbox(in, "https://go.dev/", "Go again")
	if added {
		t.Fatal("added twice")
	}
	if !reflect.DeepEqual(out, in) {
		t.Error("tree changed")
	}
}

func TestAddToInbox_AlsoInPaths(t *testing.T) {
	t.Parallel()
	in := Roots{
		Toolbar: []Node{fold("Work", bmk("Go", "https://go.dev/"), fold("Lang", bmk("Go", "https://go.dev/"), bmk("Go2", "https://go.dev/")))},
		Other:   []Node{bmk("Go", "https://go.dev/")},
	}
	_, added, alsoIn := AddToInbox(in, "https://go.dev/", "Go")
	want := []string{"Toolbar › Work", "Toolbar › Work › Lang", "Other bookmarks"}
	if !added || !reflect.DeepEqual(alsoIn, want) {
		t.Fatalf("added=%v alsoIn=%q", added, alsoIn)
	}
}

func TestSaveToInbox_CreatesVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	f.mustPush(nil, treeWith("a"))
	res, err := f.store.SaveToInbox(ctx, f.userID, InboxAPI, f.keyID, "https://go.dev/blog", "Go blog")
	if err != nil || !res.Added || res.Version != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	_, r, _ := f.store.Current(ctx, f.userID)
	if r.Toolbar[0].Title != InboxTitle || r.Toolbar[0].Children[0].Title != "Go blog" || r.Toolbar[1].Title != "a" {
		t.Fatalf("toolbar = %+v", r.Toolbar)
	}
}

func TestSaveToInbox_NoVersionsYet(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	res, err := f.store.SaveToInbox(context.Background(), f.userID, InboxWeb, 0, "https://x/", "X")
	if err != nil || res.Version != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestSaveToInbox_AlreadyInInboxNoVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	f.store.SaveToInbox(ctx, f.userID, InboxWeb, 0, "https://x/", "X")
	res, err := f.store.SaveToInbox(ctx, f.userID, InboxWeb, 0, "https://x/", "X again")
	if err != nil || res.Added || res.Version != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if f.versions() != 1 {
		t.Errorf("%d versions", f.versions())
	}
}

func TestSaveToInbox_TreeLimitRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	full := Roots{}
	for i := 0; i < MaxNodes; i++ {
		full.Other = append(full.Other, Node{Type: TypeSeparator})
	}
	f.mustPush(nil, full)
	_, err := f.store.SaveToInbox(ctx, f.userID, InboxWeb, 0, "https://x/", "X")
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("got %v", err)
	}
	if f.versions() != 1 {
		t.Errorf("%d versions", f.versions())
	}
}

func TestSaveToInbox_RecordsOrigin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	phone := f.newKey(f.userID, "Phone")
	f.store.SaveToInbox(ctx, f.userID, InboxAPI, phone, "https://a/", "A")
	f.store.SaveToInbox(ctx, f.userID, InboxWeb, phone /* ignored for web */, "https://b/", "B")
	l, _ := f.store.List(ctx, f.userID)
	if l[0].InboxVia != "web" || l[0].DeviceName != "" {
		t.Errorf("web save: %+v", l[0])
	}
	if l[1].InboxVia != "api" || l[1].DeviceName != "Phone" {
		t.Errorf("api save: %+v", l[1])
	}
}

func TestSaveToInbox_ConcurrentWithPush(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFixture(t)
	f.mustPush(nil, treeWith("base"))
	var wg sync.WaitGroup
	var pushErr, saveErr error
	var pushV int64
	start := make(chan struct{})
	wg.Add(2)
	go func() { defer wg.Done(); <-start; pushV, _, pushErr = f.push(ptr(1), treeWith("pushed")) }()
	go func() {
		defer wg.Done()
		<-start
		_, saveErr = f.store.SaveToInbox(ctx, f.userID, InboxWeb, 0, "https://x/", "X")
	}()
	close(start)
	wg.Wait()
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	_, cur, _ := f.store.Current(ctx, f.userID)
	var se *StaleError
	switch {
	case pushErr == nil && pushV == 2:
		// Push first, then the save built on top of it: both are in the tree.
		if cur.Toolbar[0].Title != InboxTitle || cur.Toolbar[1].Title != "pushed" {
			t.Fatalf("save did not build on the push: %+v", cur.Toolbar)
		}
	case errors.As(pushErr, &se) && se.Current == 2:
		// Save first: the push was refused, the Inbox bookmark is current.
		if cur.Toolbar[0].Title != InboxTitle {
			t.Fatalf("save lost: %+v", cur.Toolbar)
		}
	default:
		t.Fatalf("push: v=%d err=%v", pushV, pushErr)
	}
}
