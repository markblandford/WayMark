package web

import (
	"context"
	"strings"
	"testing"
)

func inboxBody(url, title string) string {
	return `{"url":"` + url + `","title":"` + title + `"}`
}

func TestInboxAPI_Created201(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	phone, _ := e.newKey(e.friend, "Phone")
	e.pushOK(phone, "", "a")
	r, _ := e.apiReq("POST", "/api/ext/inbox", phone, inboxBody("https://go.dev/blog", "Go blog"))
	want(t, r, 201, `"added":true`, `"version":2`, `"alsoIn":[]`)
	tree, _ := e.apiReq("GET", "/api/ext/tree", phone, "")
	want(t, tree, 200, `"toolbar":[{"type":"folder","title":"WayMark Inbox","children":[{"type":"bookmark","title":"Go blog","url":"https://go.dev/blog"}]}`)
	l, _ := e.tree.List(context.Background(), e.friend.ID)
	if l[0].InboxVia != "api" || l[0].DeviceName != "Phone" {
		t.Errorf("origin: %+v", l[0])
	}
}

func TestInboxAPI_AlreadyInInbox200(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	want(t, mustReq(e, key, inboxBody("https://x.example/", "X")), 201)
	r := mustReq(e, key, inboxBody("https://x.example/", "X again"))
	want(t, r, 200, `"added":false`, `"reason":"already-in-inbox"`, `"version":1`)
	if n := e.versionCount(e.friend); n != 1 {
		t.Errorf("%d versions", n)
	}
}

func mustReq(e *env, key, body string) resp {
	r, _ := e.apiReq("POST", "/api/ext/inbox", key, body)
	return r
}

func TestInboxAPI_AlsoIn(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, `{"roots":{"toolbar":[{"type":"folder","title":"Work","children":[`+
		`{"type":"bookmark","title":"Go","url":"https://go.dev/"}]}],"menu":[],"other":[],"mobile":[]}}`)
	want(t, r, 200)
	want(t, mustReq(e, key, inboxBody("https://go.dev/", "Go")), 201, `"alsoIn":["Toolbar › Work"]`)
}

func TestInboxAPI_Invalid400(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	for name, body := range map[string]string{
		"empty url":     inboxBody("  ", "t"),
		"unknown field": `{"url":"https://x/","folder":"Work"}`,
		"not json":      `{`,
		"long url":      inboxBody("https://x/"+strings.Repeat("a", 65_536), "t"),
		"long title":    inboxBody("https://x/", strings.Repeat("t", 1_001)),
	} {
		t.Run(name, func(t *testing.T) {
			want(t, mustReq(e, key, body), 400, `"error":`)
		})
	}
	if n := e.versionCount(e.friend); n != 0 {
		t.Errorf("%d versions", n)
	}
}

func TestInboxAPI_TooLarge413(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	want(t, mustReq(e, key, inboxBody("https://x/", strings.Repeat("t", 300<<10))), 413)
}

func TestInboxAPI_WrongContentType415(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	r, _ := e.apiReq("POST", "/api/ext/inbox", key, inboxBody("https://x/", "X"), "Content-Type", "text/plain")
	want(t, r, 415)
}

func TestInboxAPI_NeedsKey401(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, mustReq(e, "", inboxBody("https://x/", "X")), 401)
}

func TestInboxAPI_ThenPushWithOldBase409(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	laptop, _ := e.newKey(e.friend, "Laptop")
	phone, _ := e.newKey(e.friend, "Phone")
	for i, title := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		base := ""
		if i > 0 {
			base = itoa(int64(i))
		}
		e.pushOK(laptop, base, title)
	}
	want(t, mustReq(e, phone, inboxBody("https://saved.example/", "Saved")), 201, `"version":8`)
	r, _ := e.apiReq("PUT", "/api/ext/tree", laptop, pushBody("7", "h"))
	want(t, r, 409, `"current":8`)
	pulled, _ := e.apiReq("GET", "/api/ext/tree", laptop, "")
	want(t, pulled, 200, `"title":"Saved"`)
}
