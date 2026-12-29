package web

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestHistoryPage_NoVersions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("GET", "/history", "friend@example.com", nil), 200, "Nothing has been synced yet")
}

func TestHistoryPage_NewestFirst(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	firefox, _ := e.newKey(e.friend, "Laptop Firefox")
	chrome, _ := e.newKey(e.friend, "Laptop Chrome")
	e.pushOK(firefox, "", "a")
	e.pushOK(firefox, "1", "b")
	r, _ := e.apiReq("PUT", "/api/ext/tree", chrome, `{"base":2,"roots":{"toolbar":[{"type":"folder","title":"F","children":[`+
		`{"type":"bookmark","title":"x","url":"https://x/"},{"type":"bookmark","title":"y","url":"https://y/"}]}],`+
		`"menu":[],"other":[],"mobile":[]}}`)
	want(t, r, 200)

	page := e.web("GET", "/history", "friend@example.com", nil)
	want(t, page, 200, "Laptop Chrome", "Laptop Firefox")
	rows := tableRows(page.body)
	if len(rows) != 3 {
		t.Fatalf("%d rows:\n%s", len(rows), page.body)
	}
	for i, wantCells := range [][]string{
		{"<td>3 <strong>(current)</strong></td>", "<td>Laptop Chrome</td>", "<td>2</td>\n      <td>1</td>"},
		{"<td>2</td>", "<td>Laptop Firefox</td>", "<td>1</td>\n      <td>0</td>", "Restore version 2"},
		{"<td>1</td>", "<td>Laptop Firefox</td>", "Restore version 1"},
	} {
		for _, c := range wantCells {
			if !strings.Contains(rows[i], c) {
				t.Errorf("row %d lacks %q:\n%s", i, c, rows[i])
			}
		}
	}
	if strings.Contains(rows[0], "Restore version 3") {
		t.Error("current version offers Restore")
	}
}

// tableRows returns the <tr> blocks inside <tbody>.
func tableRows(html string) []string {
	start := strings.Index(html, "<tbody>")
	end := strings.Index(html, "</tbody>")
	if start < 0 || end < 0 {
		return nil
	}
	var rows []string
	for _, r := range strings.Split(html[start:end], "<tr>")[1:] {
		rows = append(rows, r)
	}
	return rows
}

func TestHistoryPage_RevokedDeviceStillNamed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, k := e.newKey(e.friend, "Old Tablet")
	e.pushOK(key, "", "a")
	e.keys.Revoke(context.Background(), e.friend.ID, k.ID)
	want(t, e.web("GET", "/history", "friend@example.com", nil), 200, "Old Tablet")
}

func TestHistoryView_ShowsTree(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "first")
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, `{"base":1,"roots":{"toolbar":[{"type":"folder","title":"Work","children":[`+
		`{"type":"bookmark","title":"Go","url":"https://go.dev/"},{"type":"separator"}]}],`+
		`"menu":[],"other":[{"type":"bookmark","title":"<b>x</b>","url":"https://x/"}],"mobile":[]}}`)
	want(t, r, 200)
	e.pushOK(key, "2", "later")

	page := e.web("GET", "/history/2", "friend@example.com", nil)
	want(t, page, 200, "Version 2", "Toolbar", "<strong>Work</strong>",
		`<a href="https://go.dev/" rel="noopener noreferrer">Go</a>`, `class="separator"`,
		"Other bookmarks", "&lt;b&gt;x&lt;/b&gt;", "Restore this version")
	if strings.Contains(page.body, "<h2>Mobile</h2>") {
		t.Error("empty root shown")
	}
	if strings.Contains(page.body, "<b>x</b>") {
		t.Error("title not escaped")
	}
}

func TestHistoryView_BookmarkletAsText(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, `{"roots":{"toolbar":[`+
		`{"type":"bookmark","title":"Bookmarklet","url":"javascript:alert(1)"}],"menu":[],"other":[],"mobile":[]}}`)
	want(t, r, 200)
	page := e.web("GET", "/history/1", "friend@example.com", nil)
	want(t, page, 200, "Bookmarklet", "<code>javascript:alert(1)</code>")
	if strings.Contains(page.body, `href="javascript`) || strings.Contains(page.body, "ZgotmplZ") {
		t.Errorf("bookmarklet rendered as a link:\n%s", page.body)
	}
}

func TestHistoryView_Missing404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("GET", "/history/99", "friend@example.com", nil), 404)
	want(t, e.web("GET", "/history/abc", "friend@example.com", nil), 404)
}

func TestHistoryView_OtherUser404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.admin, "k")
	e.pushOK(key, "", "admin-secret")
	page := e.web("GET", "/history/1", "friend@example.com", nil)
	want(t, page, 404)
	if strings.Contains(page.body, "admin-secret") {
		t.Error("leaked another user's tree")
	}
}

func TestHistoryRestore_CreatesVersion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	for i, title := range []string{"one", "two", "three", "four", "wiped"} {
		base := ""
		if i > 0 {
			base = itoa(int64(i))
		}
		e.pushOK(key, base, title)
	}

	r := e.web("POST", "/history/4/restore", "friend@example.com", url.Values{})
	if r.code != 303 {
		t.Fatalf("status %d: %s", r.code, r.body)
	}
	page := e.web("GET", r.loc, "friend@example.com", nil)
	want(t, page, 200, "Restored version 4 as version 6", "<td>6 <strong>(current)</strong></td>", "restored from version 4",
		"apply it at their next check", "asks which bookmarks to keep")
	if strings.Contains(page.body, "pick it up") {
		t.Error("restore notice still promises browsers will pick it up")
	}

	got, _ := e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, got, 200, `"version":6`, `"title":"four"`)
}

func TestHistoryRestore_CurrentNoChange(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	r := e.web("POST", "/history/1/restore", "friend@example.com", url.Values{})
	if r.code != 303 {
		t.Fatalf("status %d", r.code)
	}
	want(t, e.web("GET", r.loc, "friend@example.com", nil), 200, "already your current bookmarks")
	if n := e.versionCount(e.friend); n != 1 {
		t.Errorf("%d versions", n)
	}
}

func TestHistoryRestore_OtherUser404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.admin, "k")
	e.pushOK(key, "", "a")
	e.pushOK(key, "1", "b")
	e.pushOK(key, "2", "c")
	want(t, e.web("POST", "/history/1/restore", "friend@example.com", url.Values{}), 404)
	if n := e.versionCount(e.admin); n != 3 {
		t.Errorf("admin now has %d versions", n)
	}
	if n := e.versionCount(e.friend); n != 0 {
		t.Errorf("friend now has %d versions", n)
	}
}

func TestHistoryRestore_DevicePicksUp(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	for i, title := range []string{"one", "two", "three", "good", "bad"} {
		base := ""
		if i > 0 {
			base = itoa(int64(i))
		}
		e.pushOK(key, base, title)
	}
	e.web("POST", "/history/4/restore", "friend@example.com", url.Values{})

	r, _ := e.apiReq("PUT", "/api/ext/tree", key, pushBody("5", "device-change"))
	want(t, r, 409, `"current":6`)
	r, _ = e.apiReq("GET", "/api/ext/tree", key, "", "If-None-Match", `"5"`)
	want(t, r, 200, `"version":6`, `"title":"good"`)
}

func TestHistory_CrossSiteRestoreRejected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	e.pushOK(key, "1", "b")
	r := e.web("POST", "/history/1/restore", "friend@example.com", url.Values{}, "Sec-Fetch-Site", "cross-site")
	want(t, r, 403)
	if n := e.versionCount(e.friend); n != 2 {
		t.Errorf("%d versions", n)
	}
}
