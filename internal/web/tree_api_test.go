package web

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/markblandford/waymark/internal/users"
)

// apiReq sends an extension API request with a body.
func (e *env) apiReq(method, path, key, body string, hdr ...string) (resp, map[string]string) {
	e.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	h := map[string]string{"ETag": w.Header().Get("ETag")}
	return resp{code: w.Code, body: w.Body.String(), loc: w.Header().Get("Location")}, h
}

// pushBody builds a push body whose toolbar has one bookmark titled title.
func pushBody(base, title string) string {
	b := `"roots":{"toolbar":[{"type":"bookmark","title":"` + title + `","url":"https://example.com/` + title +
		`"}],"menu":[],"other":[],"mobile":[]}`
	if base == "" {
		return "{" + b + "}"
	}
	return `{"base":` + base + "," + b + "}"
}

func (e *env) pushOK(key, base, title string) {
	e.t.Helper()
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, pushBody(base, title))
	if r.code != 200 {
		e.t.Fatalf("push %s/%s: %d %s", base, title, r.code, r.body)
	}
}

func jsonOf(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("not JSON: %q", s)
	}
	return m
}

func (e *env) versionCount(u users.User) int {
	l, _ := e.tree.List(context.Background(), u.ID)
	return len(l)
}

func TestTreeAPI_PullEmptyUser(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	r, h := e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, r, 200, `"version":0`, `"toolbar":[]`, `"menu":[]`, `"other":[]`, `"mobile":[]`)
	if h["ETag"] != `"0"` {
		t.Errorf("ETag %q", h["ETag"])
	}
}

func TestTreeAPI_PullCurrent(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	e.pushOK(key, "1", "b")
	r, h := e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, r, 200, `"version":2`, `"title":"b"`)
	id, _ := e.tree.CurrentID(context.Background(), e.friend.ID)
	if h["ETag"] != `"2.`+id.Tag+`"` || !strings.Contains(r.body, `"tag":"`+id.Tag+`"`) {
		t.Errorf("ETag %q, body %s", h["ETag"], r.body)
	}
}

func TestTreeAPI_NotModified304(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	id, _ := e.tree.CurrentID(context.Background(), e.friend.ID)
	tag := `"` + id.String() + `"`
	for _, inm := range []string{tag, `W/` + tag, `"0", ` + tag} {
		r, h := e.apiReq("GET", "/api/ext/tree", key, "", "If-None-Match", inm)
		if r.code != 304 || r.body != "" || h["ETag"] != tag {
			t.Errorf("If-None-Match %s: %d %q etag %q", inm, r.code, r.body, h["ETag"])
		}
	}
}

func TestTreeAPI_ChangedSinceLastPull(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	e.pushOK(key, "1", "b")
	r, _ := e.apiReq("GET", "/api/ext/tree", key, "", "If-None-Match", `"1"`)
	want(t, r, 200, `"version":2`, `"title":"b"`)
}

func TestTreeAPI_PushCreatesVersion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "Laptop Firefox")
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, pushBody("", "a"))
	want(t, r, 200, `"version":1`, `"changed":true`)
	r, h := e.apiReq("PUT", "/api/ext/tree", key, pushBody("1", "b"))
	want(t, r, 200, `"version":2`, `"changed":true`)
	id, _ := e.tree.CurrentID(context.Background(), e.friend.ID)
	if h["ETag"] != `"`+id.String()+`"` || !strings.Contains(r.body, `"tag":"`+id.Tag+`"`) {
		t.Errorf("ETag %q, body %s", h["ETag"], r.body)
	}
	l, _ := e.tree.List(context.Background(), e.friend.ID)
	if l[0].DeviceName != "Laptop Firefox" {
		t.Errorf("device = %q", l[0].DeviceName)
	}
}

func TestTreeAPI_PushIdenticalUnchanged(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, pushBody("1", "a"))
	want(t, r, 200, `"version":1`, `"changed":false`)
	if n := e.versionCount(e.friend); n != 1 {
		t.Errorf("%d versions", n)
	}
}

func TestTreeAPI_PushStale409(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	e.pushOK(key, "1", "b")
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, pushBody("1", "c"))
	want(t, r, 409)
	m := jsonOf(t, r.body)
	if m["error"] != "stale" || m["current"] != float64(2) {
		t.Errorf("body %v", m)
	}
	if n := e.versionCount(e.friend); n != 2 {
		t.Errorf("%d versions", n)
	}
}

func TestTreeAPI_PushNoBaseWithVersions409(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	e.pushOK(key, "1", "b")
	e.pushOK(key, "2", "c")
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, pushBody("", "d"))
	want(t, r, 409, `"current":3`)
}

func TestTreeAPI_PushInvalid400(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	for name, body := range map[string]string{
		"unknown root": `{"roots":{"bookmarks_bar":[],"toolbar":[],"menu":[],"other":[],"mobile":[]}}`,
		"unknown type": `{"roots":{"toolbar":[{"type":"query"}],"menu":[],"other":[],"mobile":[]}}`,
		"no url":       `{"roots":{"toolbar":[{"type":"bookmark","title":"x","url":""}],"menu":[],"other":[],"mobile":[]}}`,
		"not json":     `{`,
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := e.apiReq("PUT", "/api/ext/tree", key, body)
			want(t, r, 400)
			if m := jsonOf(t, r.body); m["error"] == "" || m["error"] == nil {
				t.Errorf("no error message: %s", r.body)
			}
		})
	}
	if n := e.versionCount(e.friend); n != 0 {
		t.Errorf("%d versions created", n)
	}
}

func TestTreeAPI_PushTooLarge413(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	big := pushBody("", strings.Repeat("x", 10<<20))
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, big)
	want(t, r, 413)
	if n := e.versionCount(e.friend); n != 0 {
		t.Errorf("%d versions created", n)
	}
}

func TestTreeAPI_PushWrongContentType415(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, pushBody("", "a"), "Content-Type", "text/plain")
	want(t, r, 415)
}

func TestTreeAPI_RoundTrip(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	roots := `{"toolbar":[{"type":"folder","title":"Work","added":"2025-03-01T10:00:00Z","children":[` +
		`{"type":"bookmark","title":"Go","url":"https://go.dev/","added":"2025-03-01T10:00:05Z"},` +
		`{"type":"separator"},{"type":"folder","title":"","children":[]},` +
		`{"type":"bookmark","title":"bm","url":"javascript:alert(1)"}]}],` +
		`"menu":[{"type":"bookmark","title":"","url":"https://menu.example/"}],"other":[],"mobile":[]}`
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, `{"roots":`+roots+`}`)
	want(t, r, 200)

	r, _ = e.apiReq("GET", "/api/ext/tree", key, "")
	want(t, r, 200)
	var got struct {
		Roots json.RawMessage `json:"roots"`
	}
	json.Unmarshal([]byte(r.body), &got)
	if string(got.Roots) != roots {
		t.Errorf("round trip changed the tree:\n got %s\nwant %s", got.Roots, roots)
	}
}

func TestTreeAPI_OwnerScoped(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adminKey, _ := e.newKey(e.admin, "a")
	friendKey, _ := e.newKey(e.friend, "f")
	for i, title := range []string{"a1", "a2", "a3", "a4", "a5"} {
		base := ""
		if i > 0 {
			base = itoa(int64(i))
		}
		e.pushOK(adminKey, base, title)
	}

	r, _ := e.apiReq("GET", "/api/ext/tree", friendKey, "")
	want(t, r, 200, `"version":0`)
	if strings.Contains(r.body, "a5") {
		t.Error("friend sees admin's tree")
	}
	r, _ = e.apiReq("PUT", "/api/ext/tree", friendKey, pushBody("", "f1"))
	want(t, r, 200, `"version":1`)

	r, _ = e.apiReq("GET", "/api/ext/tree", adminKey, "")
	want(t, r, 200, `"version":5`, `"title":"a5"`)
}

func TestTreeAPI_NeedsKey(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r, _ := e.apiReq("GET", "/api/ext/tree", "", "")
	want(t, r, 401)
	r, _ = e.apiReq("PUT", "/api/ext/tree", "", pushBody("", "a"))
	want(t, r, 401)
}

// A version's identity is its number and tag (specs/tree-sync).
func TestTreeGet_ETagHasTag(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	id, _ := e.tree.CurrentID(context.Background(), e.friend.ID)
	r, _ := e.apiReq("GET", "/api/ext/tree", key, "", "If-None-Match", `"`+id.String()+`"`)
	want(t, r, 304)
	// The number alone (an older extension), or the number with another tag
	// (the same number after a restore), gets the tree.
	for _, inm := range []string{`"1"`, `"1.000000000000"`} {
		r, _ := e.apiReq("GET", "/api/ext/tree", key, "", "If-None-Match", inm)
		want(t, r, 200, `"version":1`, `"tag":"`+id.Tag+`"`)
	}
}

func TestTreeGet_SyncedKnown(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	e.pushOK(key, "1", "b")
	v2, _ := e.tree.CurrentID(context.Background(), e.friend.ID)
	e.pushOK(key, "2", "c")
	get := func(synced string) resp {
		t.Helper()
		r, _ := e.apiReq("GET", "/api/ext/tree?synced="+synced, key, "")
		return r
	}
	want(t, get(v2.String()), 200, `"syncedKnown":true`)
	want(t, get("2.000000000000"), 200, `"syncedKnown":false`)
	want(t, get("2"), 200, `"syncedKnown":false`) // no tag: can't be confirmed
	if r, _ := e.apiReq("GET", "/api/ext/tree", key, ""); strings.Contains(r.body, "syncedKnown") {
		t.Error("syncedKnown without ?synced")
	}
	// A restore from a backup: versions 2 and 3 are created again.
	if _, err := e.db.Exec(`DELETE FROM tree_versions WHERE user_id = ? AND version >= 2`, e.friend.ID); err != nil {
		t.Fatal(err)
	}
	e.pushOK(key, "1", "d")
	want(t, get(v2.String()), 200, `"version":2`, `"syncedKnown":false`)
	// Rebuilt empty.
	if _, err := e.db.Exec(`DELETE FROM tree_versions WHERE user_id = ?`, e.friend.ID); err != nil {
		t.Fatal(err)
	}
	want(t, get(v2.String()), 200, `"version":0`, `"tag":""`, `"syncedKnown":false`)
}

func TestTreePut_BaseTag(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key, _ := e.newKey(e.friend, "k")
	e.pushOK(key, "", "a")
	v1, _ := e.tree.CurrentID(context.Background(), e.friend.ID)
	body := func(baseTag, title string) string {
		return `{"base":1,"baseTag":"` + baseTag + `","roots":{"toolbar":[{"type":"bookmark","title":"` + title + `","url":"https://x/"}],"menu":[],"other":[],"mobile":[]}}`
	}
	r, _ := e.apiReq("PUT", "/api/ext/tree", key, body("000000000000", "b"))
	want(t, r, 409, `"current":1`, `"currentTag":"`+v1.Tag+`"`)
	r, _ = e.apiReq("PUT", "/api/ext/tree", key, body(v1.Tag, "b"))
	want(t, r, 200, `"version":2`, `"changed":true`)
	// A number-only base, as older extensions send, still works.
	r, _ = e.apiReq("PUT", "/api/ext/tree", key, pushBody("2", "c"))
	want(t, r, 200, `"version":3`)
}
