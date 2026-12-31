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

func TestSharedLink(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("word ", 300)
	for _, c := range []struct{ name, url, title, text, wantURL, wantTitle string }{
		{"text only", "", "", "Great read https://go.dev/blog/loopvar", "https://go.dev/blog/loopvar", "Great read"},
		{"trailing punctuation", "", "", "See (https://go.dev/doc/).", "https://go.dev/doc/", "See"},
		{"closing quote", "", "", `“Go” https://go.dev/”`, "https://go.dev/", "“Go”"},
		{"separators", "", "", "Go blog - https://go.dev/blog |", "https://go.dev/blog", "Go blog"},
		{"title and text", "https://go.dev/", "Go", "Check this out", "https://go.dev/", "Go"},
		{"url given, title from text", "https://go.dev/", "", "Check this out https://go.dev/", "https://go.dev/", "Check this out"},
		{"no address", "", "", "remember to buy milk", "", "remember to buy milk"},
		{"first of two", "", "", "a http://one.example/ b https://two.example/", "http://one.example/", "a b https://two.example/"},
		{"whitespace", "", "", "  Line one\n\n line two\thttps://x.example/a?b=1 ", "https://x.example/a?b=1", "Line one line two"},
	} {
		u, ti := sharedLink(c.url, c.title, c.text)
		if u != c.wantURL || ti != c.wantTitle {
			t.Errorf("%s: got %q %q, want %q %q", c.name, u, ti, c.wantURL, c.wantTitle)
		}
	}
	_, ti := sharedLink("", "", long+"https://x.example/")
	if n := len([]rune(ti)); n > 1000 || n < 990 {
		t.Errorf("long title: %d runes", len([]rune(ti))) // cut to 1000, then trimmed
	}
}

func TestAddPage_FromShare(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	q := url.Values{"text": {"Great read https://go.dev/blog/loopvar"}}
	want(t, e.web("GET", "/add?"+q.Encode(), "friend@example.com", nil), 200,
		`value="https://go.dev/blog/loopvar"`, `value="Great read"`)
	// Separate fields win over the text.
	q = url.Values{"url": {"https://go.dev/"}, "title": {"Go"}, "text": {"Check this out"}}
	want(t, e.web("GET", "/add?"+q.Encode(), "friend@example.com", nil), 200, `value="https://go.dev/"`, `value="Go"`)
	// Nothing shared that looks like an address: the text is the title.
	want(t, e.web("GET", "/add?text=remember+to+buy+milk", "friend@example.com", nil), 200, `value="remember to buy milk"`)
	if n := e.versionCount(e.friend); n != 0 {
		t.Errorf("opening a share saved something: %d versions", n)
	}
}
