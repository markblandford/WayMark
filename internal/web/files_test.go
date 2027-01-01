package web

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/markblandford/waymark/internal/auth"
	"github.com/markblandford/waymark/internal/tree"
)

func TestHistory_DownloadVersion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "Laptop Chrome")
	e.pushOK(key, "", "a")
	r := e.web("GET", "/history/versions/1/download", "friend@example.com", nil)
	if r.code != 200 || r.hdr.Get("Content-Type") != "application/json" ||
		!regexp.MustCompile(`^attachment; filename="waymark-version-1-\d{4}-\d{2}-\d{2}\.json"$`).MatchString(r.hdr.Get("Content-Disposition")) {
		t.Fatalf("%d %v", r.code, r.hdr)
	}
	var f map[string]any
	if err := json.Unmarshal([]byte(r.body), &f); err != nil {
		t.Fatal(err)
	}
	if f["waymark"] != 1.0 || f["kind"] != "version" || f["number"] != 1.0 || f["from"] != "Laptop Chrome" || f["bookmarks"] != 1.0 || f["roots"] == nil {
		t.Errorf("file %v", f)
	}
	want(t, e.web("GET", "/history", "friend@example.com", nil), 200, `href="/history/versions/1/download"`, `aria-label="Download version 1"`)
	// Another user's version, and a pruned one.
	e.users.Create(context.Background(), "other@example.com")
	want(t, e.web("GET", "/history/versions/1/download", "other@example.com", nil), 404)
	e.pushOK(key, "1", "b")
	e.pruneFirst(1)
	want(t, e.web("GET", "/history/versions/1/download", "friend@example.com", nil), 404, "This version was pruned.")
}

func TestHistory_DownloadSnapshot(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "Laptop Chrome")
	e.pushOK(key, "", "a")
	r, _ := e.apiReq("POST", "/api/ext/snapshots", key, `{"reason":"conflict","roots":{"toolbar":[{"type":"bookmark","title":"s","url":"https://s/"}],"menu":[],"other":[],"mobile":[]}}`)
	want(t, r, 201)
	var id int64
	e.db.QueryRow(`SELECT id FROM tree_snapshots WHERE user_id = ?`, e.friend.ID).Scan(&id)
	sid := strconv.FormatInt(id, 10)
	d := e.web("GET", "/history/snapshots/"+sid+"/download", "friend@example.com", nil)
	if d.code != 200 || !strings.Contains(d.hdr.Get("Content-Disposition"), `filename="waymark-snapshot-`+sid+`-`) ||
		!strings.Contains(d.body, `"kind": "snapshot"`) || !strings.Contains(d.body, `"from": "Laptop Chrome"`) {
		t.Errorf("%d %v %s", d.code, d.hdr, d.body)
	}
	want(t, e.web("GET", "/history", "friend@example.com", nil), 200, `href="/history/snapshots/`+sid+`/download"`)
}

// upload posts a file to History's restore form, as a browser does.
func (e *env) upload(email, name string, content []byte) resp {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(content)
	mw.Close()
	r := httptest.NewRequest("POST", "/history/file", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set(auth.AccessHeader, e.access.Token(email))
	return e.serve(r)
}

// downloadV1 makes version 1 ("a") and version 2 ("b"), and returns version 1 as a file.
func downloadV1(e *env) (key string, file []byte) {
	e.t.Helper()
	key, _ = e.newKey(e.friend, "Laptop Chrome")
	e.pushOK(key, "", "a")
	e.pushOK(key, "1", "b")
	return key, []byte(e.web("GET", "/history/versions/1/download", "friend@example.com", nil).body)
}

var pendingRe = regexp.MustCompile(`/history/file/(\d+)`)

func TestRestoreFile_PreviewConfirm(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, file := downloadV1(e)
	up := e.upload("friend@example.com", "waymark-version-1.json", file)
	if up.code != 303 || !pendingRe.MatchString(up.loc) {
		t.Fatalf("upload: %d %q %s", up.code, up.loc, up.body)
	}
	preview := e.web("GET", up.loc, "friend@example.com", nil)
	want(t, preview, 200, "Version 1 from Laptop Chrome", "1 bookmark", "Your current bookmarks", "Restore this file", "Cancel")
	if n := e.versionCount(e.friend); n != 2 {
		t.Errorf("previewing created a version: %d", n)
	}
	done := e.web("POST", up.loc+"/restore", "friend@example.com", map[string][]string{})
	if done.code != 303 {
		t.Fatalf("restore: %d %s", done.code, done.body)
	}
	want(t, e.web("GET", done.loc, "friend@example.com", nil), 200, "Restored the file (version 1 from Laptop Chrome", "as version 3",
		"restored from a file (version 1 from Laptop Chrome")
	r, _ := e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, r, 200, `"version":3`, `"title":"a"`, `"from":"a file"`)
	// The upload is gone.
	want(t, e.web("GET", up.loc, "friend@example.com", nil), 404)
}

func TestRestoreFile_Cancel(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, file := downloadV1(e)
	up := e.upload("friend@example.com", "f.json", file)
	c := e.web("POST", up.loc+"/cancel", "friend@example.com", map[string][]string{})
	if c.code != 303 || c.loc != "/history" {
		t.Fatalf("cancel: %d %q", c.code, c.loc)
	}
	want(t, e.web("GET", up.loc, "friend@example.com", nil), 404)
	if n := e.versionCount(e.friend); n != 2 {
		t.Errorf("cancel created a version: %d", n)
	}
}

func TestRestoreFile_Identical(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, _ = downloadV1(e)
	cur := []byte(e.web("GET", "/history/versions/2/download", "friend@example.com", nil).body)
	up := e.upload("friend@example.com", "f.json", cur)
	done := e.web("POST", up.loc+"/restore", "friend@example.com", map[string][]string{})
	want(t, e.web("GET", done.loc, "friend@example.com", nil), 200, "already your current bookmarks")
	if n := e.versionCount(e.friend); n != 2 {
		t.Errorf("identical file created a version: %d", n)
	}
}

func TestRestoreFile_Refused(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, _ = downloadV1(e)
	for _, c := range []struct{ name, body, msg string }{
		{"html", `<!DOCTYPE NETSCAPE-Bookmark-file-1><DL></DL>`, "isn&#39;t a WayMark file"},
		{"damaged", `{"waymark":1,"roots":{"toolbar":[{"type":"bookmark","title":"x"}],"menu":[],"other":[],"mobile":[]}}`, "bookmark has no url"},
		{"too big", `{"waymark":1,"x":"` + strings.Repeat("a", tree.MaxBodyBytes) + `"}`, "larger than 10 MB"},
	} {
		r := e.upload("friend@example.com", "f", []byte(c.body))
		want(t, r, 400, c.msg)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM pending_restores`).Scan(&n)
	if n != 0 || e.versionCount(e.friend) != 2 {
		t.Errorf("a refused upload left %d pending, %d versions", n, e.versionCount(e.friend))
	}
	// No file chosen.
	want(t, e.upload("friend@example.com", "", nil), 400, "Choose a WayMark file")
}

func TestRestoreFile_OtherUserAndExpiry(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, file := downloadV1(e)
	up := e.upload("friend@example.com", "f.json", file)
	e.users.Create(context.Background(), "other@example.com")
	want(t, e.web("GET", up.loc, "other@example.com", nil), 404)
	want(t, e.web("POST", up.loc+"/restore", "other@example.com", map[string][]string{}), 404)
	// An hour later it has expired.
	if _, err := e.db.Exec(`UPDATE pending_restores SET created_at = '2000-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	want(t, e.web("GET", up.loc, "friend@example.com", nil), 404, "This upload has expired. Choose the file again.")
	want(t, e.web("POST", up.loc+"/restore", "friend@example.com", map[string][]string{}), 404, "This upload has expired")
	if n := e.versionCount(e.friend); n != 2 {
		t.Errorf("an expired upload was restored: %d versions", n)
	}
}

func TestThousands(t *testing.T) {
	t.Parallel()
	for n, want := range map[int]string{0: "0", 999: "999", 1204: "1,204", 1234567: "1,234,567", -1204: "-1,204"} {
		if got := thousands(n); got != want {
			t.Errorf("thousands(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestHistory_SyncButton(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "Laptop")
	e.pushOK(key, "", "a")
	e.pushOK(key, "1", "b")
	plain := e.web("GET", "/history", "friend@example.com", nil)
	if strings.Contains(plain.body, `id="sync-browser"`) {
		t.Error("the sync button shows without a restore")
	}
	r := e.web("POST", "/history/1/restore", "friend@example.com", map[string][]string{})
	after := e.web("GET", r.loc, "friend@example.com", nil)
	want(t, after, 200,
		`<button type="button" id="sync-browser" hidden>`, "Sync this browser now",
		`<span id="sync-browser-result" role="status"></span>`,
		`<script src="/static/history.js" defer></script>`,
		"at their next check")
	js := e.web("GET", "/static/history.js", "friend@example.com", nil)
	if js.code != 200 || !strings.HasPrefix(js.hdr.Get("Content-Type"), "text/javascript") || !strings.Contains(js.body, "sync-request") {
		t.Errorf("history.js: %d %v", js.code, js.hdr)
	}
}
