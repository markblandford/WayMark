package web

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

const notesTree = `{"toolbar":[{"type":"bookmark","title":"Go docs","url":"https://go.dev/doc"}],"menu":[],"other":[],"mobile":[]}`

func TestAPIPageGet(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(notesTree)
	r, _ := e.apiReq("GET", "/api/ext/pages?url=https://GO.dev/doc?utm_source=x", key, "")
	want(t, r, 200)
	var p apiPage
	json.Unmarshal([]byte(r.body), &p)
	if itoa(p.ID) != e.pageID("https://go.dev/doc") || p.URL != "https://go.dev/doc" || p.Title != "Go docs" || p.Notes != "" ||
		p.Tags == nil || len(p.Tags) != 0 || p.Edits != 0 || !p.Bookmarked || p.Capture != nil {
		t.Errorf("%+v (%s)", p, r.body)
	}
	r, _ = e.apiReq("GET", "/api/ext/pages?url=https://unknown.example/", key, "")
	want(t, r, 404)
	e.postCapture(key, okCapture("https://go.dev/doc", "click"))
	r, _ = e.apiReq("GET", "/api/ext/pages?url=https://go.dev/doc", key, "")
	want(t, r, 200, `"capture":{"kind":"click","at":"`)
}

func TestAPIPageThumb(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(notesTree)
	id := e.pageID("https://go.dev/doc")
	r, _ := e.apiReq("GET", "/api/ext/pages/"+id+"/thumb", key, "")
	want(t, r, 404) // no capture yet
	e.postCapture(key, okCapture("https://go.dev/doc", "click"))
	req := httptest.NewRequest("GET", "/api/ext/pages/"+id+"/thumb", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" || w.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!bytes.Equal(w.Body.Bytes(), webpThm) {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	other, _ := e.newKey(e.admin, "admin")
	r, _ = e.apiReq("GET", "/api/ext/pages/"+id+"/thumb", other, "")
	want(t, r, 404)
	r, _ = e.apiReq("GET", "/api/ext/pages/"+id+"/thumb", "", "")
	want(t, r, 401)
}

func TestAPIPagePut(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(notesTree)
	id := e.pageID("https://go.dev/doc")
	r, _ := e.apiReq("PUT", "/api/ext/pages/"+id, key, `{"notes":"read chapter 3\r\nthen 4","tags":" books, Go ,books","edits":0}`)
	want(t, r, 200, `{"deleted":false,"edits":1}`)
	r, _ = e.apiReq("GET", "/api/ext/pages?url=https://go.dev/doc", key, "")
	want(t, r, 200, `"notes":"read chapter 3\nthen 4"`, `"tags":["books","Go"]`, `"edits":1`)
	// Saving a note doesn't capture.
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM page_captures`).Scan(&n)
	if n != 0 {
		t.Error("a capture appeared")
	}
	for _, body := range []string{`{"tags":"x","edits":1}`, `{"notes":"x"}`, `{"notes":"x","edits":1,"extra":1}`, `not json`} {
		r, _ = e.apiReq("PUT", "/api/ext/pages/"+id, key, body)
		want(t, r, 400)
	}
}

func TestAPIPagePut_Conflict(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(notesTree)
	id := e.pageID("https://go.dev/doc")
	e.apiReq("PUT", "/api/ext/pages/"+id, key, `{"notes":"B","tags":"web","edits":0}`)
	r, _ := e.apiReq("PUT", "/api/ext/pages/"+id, key, `{"notes":"A","tags":"","edits":0}`)
	want(t, r, 409, `"error":"changed"`, `"notes":"B"`, `"tags":["web"]`, `"edits":1`)
	g, _ := e.apiReq("GET", "/api/ext/pages?url=https://go.dev/doc", key, "")
	want(t, g, 200, `"notes":"B"`)
}

func TestAPIPage_OtherUser404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.pushPages(notesTree)
	id := e.pageID("https://go.dev/doc")
	other, _ := e.newKey(e.admin, "admin")
	r, _ := e.apiReq("GET", "/api/ext/pages?url=https://go.dev/doc", other, "")
	want(t, r, 404)
	r, _ = e.apiReq("PUT", "/api/ext/pages/"+id, other, `{"notes":"hijack","edits":0}`)
	want(t, r, 404)
	r, _ = e.apiReq("PUT", "/api/ext/pages/abc", other, `{"notes":"x","edits":0}`)
	want(t, r, 404)
	r, _ = e.apiReq("GET", "/api/ext/tags", "", "")
	want(t, r, 401)
}

func TestAPIPagePut_TooLong(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(notesTree)
	id := e.pageID("https://go.dev/doc")
	r, _ := e.apiReq("PUT", "/api/ext/pages/"+id, key, `{"notes":"`+strings.Repeat("x", 100_001)+`","edits":0}`)
	want(t, r, 400, "a note can be at most 100000 characters")
	r, _ = e.apiReq("PUT", "/api/ext/pages/"+id, key, `{"notes":"`+strings.Repeat("x", 600_000)+`","edits":0}`)
	want(t, r, 413)
	r, _ = e.apiReq("PUT", "/api/ext/pages/"+id, key, `{"notes":"x","tags":"`+strings.Repeat("t", 101)+`","edits":0}`)
	want(t, r, 400, "a tag")
}

func TestAPITags(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(notesTree)
	r, _ := e.apiReq("GET", "/api/ext/tags", key, "")
	want(t, r, 200, `{"tags":[]}`)
	e.apiReq("PUT", "/api/ext/pages/"+e.pageID("https://go.dev/doc"), key, `{"notes":"","tags":"Reading, go","edits":0}`)
	r, _ = e.apiReq("GET", "/api/ext/tags", key, "")
	want(t, r, 200, `{"tags":["go","Reading"]}`)
}
