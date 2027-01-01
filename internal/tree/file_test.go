package tree

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestFile_RoundTrip(t *testing.T) {
	t.Parallel()
	r := treeWith("Go")
	r.Menu = []Node{{Type: "separator"}, {Type: "folder", Title: "Empty"}}
	info := FileInfo{Kind: "version", Number: 42, CreatedAt: time.Date(2027, 3, 3, 9, 12, 0, 0, time.UTC), From: "Laptop Chrome"}
	b, err := EncodeFile(info, r)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"waymark": 1`, `"kind": "version"`, `"number": 42`, `"createdAt": "2027-03-03T09:12:00Z"`, `"from": "Laptop Chrome"`, `"bookmarks": 1`, `"folders": 1`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("file lacks %s:\n%s", want, b)
		}
	}
	got, gotRoots, err := DecodeFile(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotRoots.Canonical(), r.Canonical()) || got.Number != 42 || got.From != "Laptop Chrome" || got.Bookmarks != 1 || got.Folders != 1 {
		t.Errorf("round trip: %+v", got)
	}
	if name := info.FileName(); name != "waymark-version-42-2027-03-03.json" {
		t.Errorf("file name %q", name)
	}
	if l := got.Label(); l != "version 42 from Laptop Chrome, 3 Mar 2027" {
		t.Errorf("label %q", l)
	}
	s := FileInfo{Kind: "snapshot", Number: 7, CreatedAt: info.CreatedAt, From: "Laptop Chrome"}
	if s.FileName() != "waymark-snapshot-7-2027-03-03.json" || s.Label() != "snapshot from Laptop Chrome, 3 Mar 2027" {
		t.Errorf("snapshot: %q %q", s.FileName(), s.Label())
	}
}

func TestDecodeFile_Bad(t *testing.T) {
	t.Parallel()
	good, _ := EncodeFile(FileInfo{Kind: "version", Number: 1, CreatedAt: time.Now()}, treeWith("a"))
	for _, c := range []struct{ name, body, msg string }{
		{"not JSON", "hello", "isn't a WayMark file"},
		{"HTML", "<!DOCTYPE NETSCAPE-Bookmark-file-1><DL><DT><A HREF=\"https://x/\">x</A></DL>", "isn't a WayMark file"},
		{"other JSON", `{"roots":{"toolbar":[],"menu":[],"other":[],"mobile":[]}}`, "isn't a WayMark file"},
		{"newer", strings.Replace(string(good), `"waymark": 1`, `"waymark": 2`, 1), "newer version of WayMark"},
		{"no roots", `{"waymark":1}`, "has no bookmarks"},
		{"invalid tree", `{"waymark":1,"roots":{"toolbar":[{"type":"bookmark","title":"x"}],"menu":[],"other":[],"mobile":[]}}`, "bookmark has no url"},
		{"too big", `{"waymark":1,"x":"` + strings.Repeat("a", MaxBodyBytes) + `"}`, "larger than 10 MB"},
	} {
		_, _, err := DecodeFile(strings.NewReader(c.body))
		var ve *ValidationError
		if !errors.As(err, &ve) || !strings.Contains(ve.Msg, c.msg) {
			t.Errorf("%s: %v, want %q", c.name, err, c.msg)
		}
	}
	// Unknown fields are ignored: a later format may add some.
	extra := strings.Replace(string(good), `"waymark": 1`, `"waymark": 1, "note": "later"`, 1)
	if _, _, err := DecodeFile(strings.NewReader(extra)); err != nil {
		t.Errorf("unknown field refused: %v", err)
	}
}

func TestPending_RestoreFile(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	clock := time.Date(2027, 3, 3, 9, 0, 0, 0, time.UTC)
	f.store.now = func() time.Time { return clock }
	f.mustPush(nil, treeWith("current"))

	info := FileInfo{Kind: "version", Number: 42, CreatedAt: clock.AddDate(0, -1, 0), From: "Laptop Chrome", Bookmarks: 1}
	id, err := f.store.SavePending(ctx, f.userID, info, treeWith("from file"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.store.GetPending(ctx, f.userID, id)
	if err != nil || p.Label != "version 42 from Laptop Chrome, 3 Feb 2027" || p.Bookmarks != 1 {
		t.Fatalf("pending %+v %v", p, err)
	}
	if n := f.versions(); n != 1 {
		t.Errorf("saving an upload created a version: %d", n)
	}
	// Another user can't see or restore it.
	other, _ := f.users.Create(ctx, "other@example.com")
	if _, err := f.store.GetPending(ctx, other.ID, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user: %v", err)
	}
	if _, _, err := f.store.RestoreFile(ctx, other.ID, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user restore: %v", err)
	}
	// Restore: a new version from the file, the upload gone.
	v, changed, err := f.store.RestoreFile(ctx, f.userID, id)
	if err != nil || !changed || v != 2 {
		t.Fatalf("restore: %d %v %v", v, changed, err)
	}
	got, _ := f.store.Get(ctx, f.userID, 2)
	if !bytes.Equal(got.Canonical(), treeWith("from file").Canonical()) {
		t.Error("restored tree differs")
	}
	list, _ := f.store.List(ctx, f.userID)
	if list[0].RestoredFromFile != "version 42 from Laptop Chrome, 3 Feb 2027" {
		t.Errorf("origin %+v", list[0])
	}
	if _, err := f.store.GetPending(ctx, f.userID, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("upload not discarded: %v", err)
	}
	if _, _, err := f.store.RestoreFile(ctx, f.userID, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("restored twice: %v", err)
	}
	// Identical: nothing changes.
	id2, _ := f.store.SavePending(ctx, f.userID, info, treeWith("from file"))
	if _, changed, err := f.store.RestoreFile(ctx, f.userID, id2); err != nil || changed {
		t.Errorf("identical: %v %v", changed, err)
	}
	// Cancel.
	id3, _ := f.store.SavePending(ctx, f.userID, info, treeWith("x"))
	if err := f.store.DeletePending(ctx, f.userID, id3); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.GetPending(ctx, f.userID, id3); !errors.Is(err, ErrNotFound) {
		t.Errorf("cancelled upload: %v", err)
	}
	// Expiry: refused after an hour, then removed by the pruner's sweep.
	id4, _ := f.store.SavePending(ctx, f.userID, info, treeWith("y"))
	clock = clock.Add(61 * time.Minute)
	if _, err := f.store.GetPending(ctx, f.userID, id4); !errors.Is(err, ErrExpired) {
		t.Errorf("old upload: %v", err)
	}
	if n, err := f.store.ExpirePending(ctx, clock); err != nil || n != 1 {
		t.Errorf("expire: %d %v", n, err)
	}
}
