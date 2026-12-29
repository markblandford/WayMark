package web

import (
	"context"
	"strings"
	"testing"
)

func snapBody(reason, title string) string {
	return `{"reason":"` + reason + `","roots":{"toolbar":[{"type":"bookmark","title":"` + title +
		`","url":"https://example.com/` + title + `"}],"menu":[],"other":[],"mobile":[]}}`
}

func (e *env) snapshotCount(userID int64) int {
	l, _ := e.tree.Snapshots(context.Background(), userID)
	return len(l)
}

func TestSnapshotAPI_Created201(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "Laptop Chrome")
	e.pushOK(key, "", "a")
	r, _ := e.apiReq("POST", "/api/ext/snapshots", key, snapBody("first-sync", "local-only"))
	want(t, r, 201, `"saved":true`, `"id":`)
	l, _ := e.tree.Snapshots(context.Background(), e.friend.ID)
	if len(l) != 1 || l[0].DeviceName != "Laptop Chrome" || l[0].Reason != "first-sync" {
		t.Errorf("snapshots: %+v", l)
	}
	if v, _ := e.tree.CurrentVersion(context.Background(), e.friend.ID); v != 1 {
		t.Errorf("current version changed to %d", v)
	}
}

func TestSnapshotAPI_NotNeeded200(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	r, _ := e.apiReq("POST", "/api/ext/snapshots", key, snapBody("conflict", "a"))
	want(t, r, 200, `"saved":false`, `"current":1`)
	if n := e.snapshotCount(e.friend.ID); n != 0 {
		t.Errorf("%d snapshots stored", n)
	}
}

func TestSnapshotAPI_Invalid400(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	for name, body := range map[string]string{
		"bad reason":   snapBody("backup", "a"),
		"with base":    `{"reason":"conflict","base":1,"roots":{"toolbar":[],"menu":[],"other":[],"mobile":[]}}`,
		"unknown type": `{"reason":"conflict","roots":{"toolbar":[{"type":"query"}],"menu":[],"other":[],"mobile":[]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := e.apiReq("POST", "/api/ext/snapshots", key, body)
			want(t, r, 400, `"error":`)
		})
	}
	if n := e.snapshotCount(e.friend.ID); n != 0 {
		t.Errorf("%d snapshots stored", n)
	}
}

func TestSnapshotAPI_TooLarge413(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	r, _ := e.apiReq("POST", "/api/ext/snapshots", key, snapBody("conflict", strings.Repeat("x", 10<<20)))
	want(t, r, 413)
	if n := e.snapshotCount(e.friend.ID); n != 0 {
		t.Errorf("%d snapshots stored", n)
	}
}

func TestSnapshotAPI_WrongContentType415(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	r, _ := e.apiReq("POST", "/api/ext/snapshots", key, snapBody("conflict", "a"), "Content-Type", "text/plain")
	want(t, r, 415)
}

func TestSnapshotAPI_NeedsKey401(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r, _ := e.apiReq("POST", "/api/ext/snapshots", "", snapBody("conflict", "a"))
	want(t, r, 401)
}

func TestSnapshotAPI_ThenPushWithOldBaseSucceeds(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	laptop, _ := e.newKey(e.friend, "Laptop")
	desktop, _ := e.newKey(e.friend, "Desktop")
	for i, title := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		base := ""
		if i > 0 {
			base = itoa(int64(i))
		}
		e.pushOK(laptop, base, title)
	}
	r, _ := e.apiReq("POST", "/api/ext/snapshots", desktop, snapBody("conflict", "desktop-only"))
	want(t, r, 201)
	r, _ = e.apiReq("PUT", "/api/ext/tree", laptop, pushBody("7", "h"))
	want(t, r, 200, `"version":8`)
}
