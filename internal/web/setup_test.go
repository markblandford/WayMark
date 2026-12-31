package web

import (
	"net/url"
	"strings"
	"testing"
)

func TestAPITreeGet_Current(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "Laptop Chrome")
	r, _ := e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, r, 200, `"version":0`, `"current":null`)

	e.apiReq("PUT", "/api/ext/tree", key, pushBody("", "One"))
	r, _ = e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, r, 200, `"current":{"bookmarks":1,"folders":0,"createdAt":"`, `"from":"Laptop Chrome"}`)

	e.web("POST", "/add", "friend@example.com", url.Values{"url": {"https://inbox.example/"}})
	r, _ = e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, r, 200, `"from":"WayMark (Inbox)"`, `"bookmarks":2`)

	e.web("POST", "/history/1/restore", "friend@example.com", url.Values{})
	r, _ = e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, r, 200, `"from":"a restore"`, `"bookmarks":1`)
}

func TestDevices_NameFromQuery(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("GET", "/devices?name=Firefox+on+this+computer", "friend@example.com", nil), 200,
		`value="Firefox on this computer"`)
	long := e.web("GET", "/devices?name="+strings.Repeat("x", 150), "friend@example.com", nil)
	want(t, long, 200, `value="`+strings.Repeat("x", 100)+`"`)
	want(t, e.web("GET", "/devices?name=%3Cscript%3E", "friend@example.com", nil), 200, `value="&lt;script&gt;"`)
}
