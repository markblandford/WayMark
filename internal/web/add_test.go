package web

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestAddPage_Prefilled(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	page := e.web("GET", "/add?url=https://example.com/%3Cx%3E&title=Ex%22ample", "friend@example.com", nil)
	want(t, page, 200, `value="https://example.com/&lt;x&gt;"`, `value="Ex&#34;ample"`)
	if n := e.versionCount(e.friend); n != 0 {
		t.Errorf("GET saved something: %d versions", n)
	}
}

func TestAddPage_Saves(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.web("POST", "/add", "friend@example.com", url.Values{"url": {"go.dev/blog"}, "title": {"Go blog"}})
	if r.code != 303 || !strings.HasPrefix(r.loc, "/add?saved=1") {
		t.Fatalf("%d %s", r.code, r.loc)
	}
	want(t, e.web("GET", r.loc, "friend@example.com", nil), 200, "Saved to your Inbox as version 1")
	_, roots, _ := e.tree.Current(context.Background(), e.friend.ID)
	inbox := roots.Toolbar[0]
	if inbox.Title != "WayMark Inbox" || inbox.Children[0].URL != "https://go.dev/blog" || inbox.Children[0].Title != "Go blog" {
		t.Fatalf("toolbar: %+v", roots.Toolbar)
	}
	l, _ := e.tree.List(context.Background(), e.friend.ID)
	if l[0].InboxVia != "web" {
		t.Errorf("origin %+v", l[0])
	}
}

func TestAddPage_AlreadyInInbox(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	form := url.Values{"url": {"https://x.example/"}}
	e.web("POST", "/add", "friend@example.com", form)
	r := e.web("POST", "/add", "friend@example.com", form)
	want(t, e.web("GET", r.loc, "friend@example.com", nil), 200, "already in your Inbox")
	if n := e.versionCount(e.friend); n != 1 {
		t.Errorf("%d versions", n)
	}
}

func TestAddPage_AlsoIn(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, `{"roots":{"toolbar":[{"type":"folder","title":"Work","children":[`+
		`{"type":"bookmark","title":"Go","url":"https://go.dev/"}]}],"menu":[],"other":[],"mobile":[]}}`)
	want(t, r, 200)
	saved := e.web("POST", "/add", "friend@example.com", url.Values{"url": {"https://go.dev/"}})
	want(t, e.web("GET", saved.loc, "friend@example.com", nil), 200, "Also bookmarked in: Toolbar › Work.")
}

func TestAddPage_MissingURL400(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("POST", "/add", "friend@example.com", url.Values{"url": {" "}, "title": {"Kept"}}), 400,
		"Could not save: a URL is required.", `value="Kept"`)
	if n := e.versionCount(e.friend); n != 0 {
		t.Errorf("%d versions", n)
	}
}

func TestAddPage_CrossSiteRejected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.web("POST", "/add", "friend@example.com", url.Values{"url": {"https://evil.example/"}}, "Sec-Fetch-Site", "cross-site")
	want(t, r, 403)
	if n := e.versionCount(e.friend); n != 0 {
		t.Errorf("%d versions", n)
	}
}

func TestHistoryPage_InboxOrigins(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	phone, _ := e.newKey(e.friend, "Phone")
	want(t, mustReq(e, phone, inboxBody("https://a.example/", "A")), 201)
	e.web("POST", "/add", "friend@example.com", url.Values{"url": {"https://b.example/"}})
	rows := tableRows(e.web("GET", "/history", "friend@example.com", nil).body)
	if len(rows) != 2 || !strings.Contains(rows[0], "<td>added to Inbox from the web view</td>") || !strings.Contains(rows[1], "<td>added to Inbox from Phone</td>") {
		t.Fatalf("rows: %v", rows)
	}
}
