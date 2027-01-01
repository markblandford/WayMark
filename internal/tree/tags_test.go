package tree

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"testing"
)

var tagRe = regexp.MustCompile(`^[0-9a-f]{12}$`)

func TestTags_EveryVersionGetsOne(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	if id, err := f.store.CurrentID(ctx, f.userID); err != nil || id != (ID{}) || id.String() != "0" {
		t.Fatalf("empty: %+v %q %v", id, id.String(), err)
	}
	seen := map[string]bool{}
	note := func(what string) ID {
		t.Helper()
		id, err := f.store.CurrentID(ctx, f.userID)
		if err != nil || !tagRe.MatchString(id.Tag) || seen[id.Tag] {
			t.Fatalf("%s: %+v %v", what, id, err)
		}
		seen[id.Tag] = true
		if id.String() != itoa(id.Version)+"."+id.Tag {
			t.Errorf("String %q", id.String())
		}
		return id
	}
	f.mustPush(nil, treeWith("A"))
	note("push")
	if _, err := f.store.SaveToInbox(ctx, f.userID, InboxWeb, 0, "https://x.example/", "X"); err != nil {
		t.Fatal(err)
	}
	note("inbox")
	if _, _, err := f.store.Restore(ctx, f.userID, 1); err != nil {
		t.Fatal(err)
	}
	last := note("restore")
	// The identity returned with the tree matches.
	id, _, err := f.store.CurrentTagged(ctx, f.userID)
	if err != nil || id != last {
		t.Errorf("CurrentTagged %+v, want %+v", id, last)
	}
}

func TestTags_PushBaseTag(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	f.mustPush(nil, treeWith("A"))
	cur, _ := f.store.CurrentID(ctx, f.userID)

	// The wrong tag for the current number is stale, with the current identity.
	_, _, err := f.store.PushTagged(ctx, f.userID, f.keyID, ptr(cur.Version), "000000000000", treeWith("B"))
	var stale *StaleError
	if !errors.As(err, &stale) || stale.Current != cur.Version || stale.CurrentTag != cur.Tag {
		t.Fatalf("wrong tag: %v", err)
	}
	// The right tag: a new version with a new tag.
	next, changed, err := f.store.PushTagged(ctx, f.userID, f.keyID, ptr(cur.Version), cur.Tag, treeWith("B"))
	if err != nil || !changed || next.Version != 2 || !tagRe.MatchString(next.Tag) || next.Tag == cur.Tag {
		t.Fatalf("right tag: %+v %v %v", next, changed, err)
	}
	// An identical tree returns the current identity unchanged.
	same, changed, err := f.store.PushTagged(ctx, f.userID, f.keyID, ptr(2), next.Tag, treeWith("B"))
	if err != nil || changed || same != next {
		t.Errorf("identical: %+v %v %v", same, changed, err)
	}
	// No tag: checked by number, as before.
	if v, _, err := f.push(ptr(2), treeWith("C")); err != nil || v != 3 {
		t.Errorf("number only: %d %v", v, err)
	}
}

func TestTags_Known(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	f.mustPush(nil, treeWith("A"))
	f.mustPush(ptr(1), treeWith("B"))
	v2, _ := f.store.CurrentID(ctx, f.userID)
	f.mustPush(ptr(2), treeWith("C"))
	for _, c := range []struct {
		id   ID
		want bool
	}{
		{v2, true},
		{ID{2, "000000000000"}, false},
		{ID{9, v2.Tag}, false},
		{ID{}, true}, // version 0 is everyone's starting point
	} {
		if got, err := f.store.Known(ctx, f.userID, c.id); err != nil || got != c.want {
			t.Errorf("Known(%+v) = %v, %v", c.id, got, err)
		}
	}
	// A restore from a backup: later versions disappear and are created again.
	if _, err := f.store.db.Exec(`DELETE FROM tree_versions WHERE user_id = ? AND version >= 2`, f.userID); err != nil {
		t.Fatal(err)
	}
	f.mustPush(ptr(1), treeWith("D"))
	if got, _ := f.store.Known(ctx, f.userID, v2); got {
		t.Error("the old version 2 is still known after a restore")
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
