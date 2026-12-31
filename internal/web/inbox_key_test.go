package web

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/markblandford/waymark/internal/apikeys"
)

func (e *env) newInboxKey(name string) string {
	e.t.Helper()
	plain, _, err := e.keys.Create(context.Background(), e.friend.ID, name, apikeys.ScopeInbox)
	if err != nil {
		e.t.Fatal(err)
	}
	return plain
}

func TestInboxOnlyKey_Saves(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.newInboxKey("iPhone")
	want(t, mustReq(e, key, inboxBody("https://go.dev/blog", "Go blog")), 201, `"added":true`, `"version":1`)
	if n := e.versionCount(e.friend); n != 1 {
		t.Errorf("%d versions", n)
	}
}

// Every API route but the Inbox save, including ones added later (the test
// walks the same table the server registers), refuses an Inbox-only key.
func TestInboxOnlyKey_RefusedElsewhere(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	full, _ := e.newKey(e.friend, "Laptop")
	r, _ := e.apiReq("PUT", "/api/ext/tree", full, `{"roots":{"toolbar":[{"type":"bookmark","title":"Go","url":"https://go.dev/"}],"menu":[],"other":[],"mobile":[]}}`)
	want(t, r, 200)
	before := e.versionCount(e.friend)
	key := e.newInboxKey("iPhone")
	checked := 0
	for _, rt := range apiRoutes {
		if rt.pattern == inboxRoute {
			continue
		}
		method, path, _ := strings.Cut(rt.pattern, " ")
		path = strings.ReplaceAll(path, "{id}", "1")
		body := ""
		if method != "GET" {
			body = `{}`
		}
		r, _ := e.apiReq(method, path, key, body)
		want(t, r, 403, `"error":"This key can only save to the Inbox"`, `"reason":"inbox-only-key"`)
		checked++
	}
	// Odd spellings of the one allowed route never save: the allow-list
	// refuses them (403), or the router first redirects an unclean path to
	// its clean form (307) without running any handler.
	for _, p := range []string{"/api/ext/inbox/", "/api/ext//inbox", "/api/ext/./inbox"} {
		r, _ := e.apiReq("POST", p, key, inboxBody("https://x.example/", "X"))
		if r.code != 403 && r.code != 307 {
			t.Errorf("POST %s: %d %s", p, r.code, r.body)
		}
	}
	r, _ = e.apiReq("GET", "/api/ext/inbox", key, "")
	want(t, r, 403)
	if checked < 11 {
		t.Errorf("only %d routes checked", checked)
	}
	if n := e.versionCount(e.friend); n != before {
		t.Errorf("versions changed: %d -> %d", before, n)
	}
	// A full key is unaffected.
	want(t, e.api("/api/ext/tree", full), 200)
}

func TestInboxOnlyKey_Revoked(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	plain, k, err := e.keys.Create(context.Background(), e.friend.ID, "iPhone", apikeys.ScopeInbox)
	if err != nil {
		t.Fatal(err)
	}
	e.keys.Revoke(context.Background(), e.friend.ID, k.ID)
	want(t, mustReq(e, plain, inboxBody("https://go.dev/", "Go")), 401)
}

func TestDevices_CreateInboxOnly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	page := e.web("GET", "/devices", "friend@example.com", nil)
	want(t, page, 200, `name="scope" value="full" checked`, `name="scope" value="inbox"`, "Inbox only")
	r := e.web("POST", "/devices", "friend@example.com", url.Values{"name": {"iPhone Shortcut"}, "scope": {"inbox"}})
	want(t, r, 200, "Copy this key now", "Save to WayMark Shortcut", "It can only save to your Inbox")
	keys, _ := e.keys.List(context.Background(), e.friend.ID)
	if len(keys) != 1 || keys[0].Scope != apikeys.ScopeInbox {
		t.Fatalf("keys %+v", keys)
	}
	// A key created without choosing is Full; the list shows both.
	want(t, e.web("POST", "/devices", "friend@example.com", url.Values{"name": {"Laptop"}}), 200)
	list := e.web("GET", "/devices", "friend@example.com", nil)
	want(t, list, 200, "<td>Inbox only</td>", "<td>Full</td>")
}

func TestDevices_InvalidScope(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.web("POST", "/devices", "friend@example.com", url.Values{"name": {"X"}, "scope": {"admin"}})
	want(t, r, 400, "Choose Full or Inbox only")
	if l, _ := e.keys.List(context.Background(), e.friend.ID); len(l) != 0 {
		t.Errorf("created %d keys", len(l))
	}
}
