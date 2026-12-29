package web

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

// saveSnap saves a snapshot through the API and returns its ID.
func (e *env) saveSnap(key, reason, body string) string {
	e.t.Helper()
	r, _ := e.apiReq("POST", "/api/ext/snapshots", key, `{"reason":"`+reason+`","roots":`+body+`}`)
	if r.code != 201 {
		e.t.Fatalf("snapshot: %d %s", r.code, r.body)
	}
	var out struct{ ID int64 }
	json.Unmarshal([]byte(r.body), &out)
	return itoa(out.ID)
}

const onlyHere = `{"toolbar":[{"type":"folder","title":"Only here","children":[{"type":"bookmark","title":"Local","url":"https://local.example/"}]}],"menu":[],"other":[],"mobile":[]}`
const emptyRoots = `{"toolbar":[],"menu":[],"other":[],"mobile":[]}`

func TestHistoryPage_SnapshotsListed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	firefox, _ := e.newKey(e.friend, "Laptop Firefox")
	chrome, _ := e.newKey(e.friend, "Laptop Chrome")
	e.pushOK(firefox, "", "a")
	e.saveSnap(firefox, "first-sync", emptyRoots)
	e.saveSnap(chrome, "conflict", onlyHere)

	page := e.web("GET", "/history", "friend@example.com", nil)
	want(t, page, 200, "<h2>Saved snapshots</h2>")
	section := page.body[strings.Index(page.body, `<table id="snapshots">`):]
	iChrome := strings.Index(section, "<td>Laptop Chrome</td>")
	iFirefox := strings.Index(section, "<td>Laptop Firefox</td>")
	if iChrome < 0 || iFirefox < 0 || iChrome > iFirefox {
		t.Fatalf("snapshots not newest first:\n%s", section)
	}
	for _, s := range []string{"before resolving a conflict in WayMark&#39;s favour", "before using WayMark&#39;s bookmarks on first sync"} {
		if !strings.Contains(section, s) {
			t.Errorf("missing %q", s)
		}
	}
}

func TestHistoryPage_NoSnapshotsSection(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	page := e.web("GET", "/history", "friend@example.com", nil)
	want(t, page, 200)
	if strings.Contains(page.body, "Saved snapshots") {
		t.Error("empty snapshots section shown")
	}
}

func TestHistoryPage_SnapshotsWithoutVersions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.saveSnap(key, "first-sync", onlyHere)
	want(t, e.web("GET", "/history", "friend@example.com", nil), 200, "Nothing has been synced yet", "<h2>Saved snapshots</h2>")
}

func TestHistoryPage_VersionRestoredFromSnapshot(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	firefox, _ := e.newKey(e.friend, "Laptop Firefox")
	chrome, _ := e.newKey(e.friend, "Laptop Chrome")
	e.pushOK(firefox, "", "a")
	id := e.saveSnap(chrome, "conflict", onlyHere)
	e.web("POST", "/history/snapshots/"+id+"/restore", "friend@example.com", url.Values{})
	rows := tableRows(e.web("GET", "/history", "friend@example.com", nil).body)
	if len(rows) < 1 || !strings.Contains(rows[0], "<td>restored from a snapshot from Laptop Chrome</td>") {
		t.Fatalf("version row: %v", rows)
	}
}

func TestSnapshotView_ShowsTree(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "Laptop Chrome")
	id := e.saveSnap(key, "first-sync", onlyHere)
	want(t, e.web("GET", "/history/snapshots/"+id, "friend@example.com", nil), 200,
		"Snapshot from Laptop Chrome", "<strong>Only here</strong>",
		`<a href="https://local.example/" rel="noopener noreferrer">Local</a>`, "Restore this snapshot")
}

func TestSnapshotView_Missing404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adminKey, _ := e.newKey(e.admin, "k")
	id := e.saveSnap(adminKey, "first-sync", onlyHere)
	want(t, e.web("GET", "/history/snapshots/999", "friend@example.com", nil), 404)
	page := e.web("GET", "/history/snapshots/"+id, "friend@example.com", nil)
	want(t, page, 404)
	if strings.Contains(page.body, "Only here") {
		t.Error("leaked another user's snapshot")
	}
}

func TestSnapshotRestore_CreatesVersion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	firefox, _ := e.newKey(e.friend, "Laptop Firefox")
	chrome, _ := e.newKey(e.friend, "Laptop Chrome")
	for i, title := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		base := ""
		if i > 0 {
			base = itoa(int64(i))
		}
		e.pushOK(firefox, base, title)
	}
	id := e.saveSnap(chrome, "first-sync", onlyHere)

	r := e.web("POST", "/history/snapshots/"+id+"/restore", "friend@example.com", url.Values{})
	if r.code != 303 {
		t.Fatalf("status %d: %s", r.code, r.body)
	}
	page := e.web("GET", r.loc, "friend@example.com", nil)
	want(t, page, 200, "Restored the snapshot from Laptop Chrome as version 9", "<td>9 <strong>(current)</strong></td>", "<h2>Saved snapshots</h2>")
	got, _ := e.apiReq("GET", "/api/ext/tree", firefox, "")
	want(t, got, 200, `"version":9`, `"title":"Only here"`)
}

func TestSnapshotRestore_CurrentNoChange(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	id := e.saveSnap(key, "first-sync", onlyHere)
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, `{"roots":`+onlyHere+`}`)
	want(t, r, 200)
	r = e.web("POST", "/history/snapshots/"+id+"/restore", "friend@example.com", url.Values{})
	if r.code != 303 || r.loc != "/history?current=1" {
		t.Fatalf("%d %s", r.code, r.loc)
	}
	if n := e.versionCount(e.friend); n != 1 {
		t.Errorf("%d versions", n)
	}
}

func TestSnapshotRestore_OtherUser404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adminKey, _ := e.newKey(e.admin, "k")
	e.pushOK(adminKey, "", "a")
	id := e.saveSnap(adminKey, "conflict", onlyHere)
	want(t, e.web("POST", "/history/snapshots/"+id+"/restore", "friend@example.com", url.Values{}), 404)
	if n := e.versionCount(e.admin); n != 1 {
		t.Errorf("admin has %d versions", n)
	}
	if n := e.versionCount(e.friend); n != 0 {
		t.Errorf("friend has %d versions", n)
	}
}

func TestSnapshotRestore_CrossSiteRejected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	id := e.saveSnap(key, "first-sync", onlyHere)
	want(t, e.web("POST", "/history/snapshots/"+id+"/restore", "friend@example.com", url.Values{}, "Sec-Fetch-Site", "cross-site"), 403)
	if n := e.versionCount(e.friend); n != 0 {
		t.Errorf("%d versions", n)
	}
}

func TestSnapshotRestore_NoticeIgnoresOtherUsersSnapshotID(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adminKey, _ := e.newKey(e.admin, "Admin secret device")
	id := e.saveSnap(adminKey, "conflict", onlyHere)
	page := e.web("GET", "/history?restored=1&snapshot="+id, "friend@example.com", nil)
	if strings.Contains(page.body, "Admin secret device") {
		t.Error("notice named another user's device")
	}
}
