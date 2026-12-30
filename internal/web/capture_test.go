package web

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
)

var (
	webpImg = []byte("RIFF\x20\x00\x00\x00WEBPVP8 image-bytes")
	webpThm = []byte("RIFF\x10\x00\x00\x00WEBPVP8 thumb")
	jpegImg = []byte("\xFF\xD8\xFF\xE0jpeg")
)

type captureForm struct {
	url, kind, title, excerpt, text string
	image, thumb                    []byte
}

func (c captureForm) body() (string, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range map[string]string{"url": c.url, "kind": c.kind, "title": c.title, "excerpt": c.excerpt, "text": c.text} {
		mw.WriteField(k, v)
	}
	if c.image != nil {
		fw, _ := mw.CreateFormFile("image", "image.webp")
		fw.Write(c.image)
	}
	if c.thumb != nil {
		fw, _ := mw.CreateFormFile("thumb", "thumb.webp")
		fw.Write(c.thumb)
	}
	mw.Close()
	return buf.String(), mw.FormDataContentType()
}

func (e *env) postCapture(key string, c captureForm) resp {
	e.t.Helper()
	body, ct := c.body()
	r, _ := e.apiReq("POST", "/api/ext/captures", key, body, "Content-Type", ct)
	return r
}

func okCapture(url, kind string) captureForm {
	return captureForm{url: url, kind: kind, title: "Captured title", excerpt: "An excerpt", text: "The article text about vacuum.", image: webpImg, thumb: webpThm}
}

const captureTree = `{"toolbar":[{"type":"bookmark","title":"Report","url":"https://r.example/report"},` +
	`{"type":"bookmark","title":"Bank","url":"https://www.mybank.com/"}],"menu":[],"other":[],"mobile":[]}`

func TestAPICapture_Upload(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(captureTree)
	id := e.pageID("https://r.example/report")
	want(t, e.postCapture(key, okCapture("https://r.example/report", "click")), 201, `"pageId":`+id, `"kind":"click"`)
	// A recapture replaces; JPEG is accepted too.
	c := okCapture("https://r.example/report", "click")
	c.image, c.thumb, c.title = jpegImg, jpegImg, "Second"
	want(t, e.postCapture(key, c), 201)
	page := e.web("GET", "/pages/"+id, "friend@example.com", nil)
	want(t, page, 200, "<strong>Second</strong>", "Saved by you")
}

func TestAPICapture_RejectsNonImage(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(captureTree)
	for name, img := range map[string][]byte{
		"svg":  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"html": []byte(`<!doctype html><script>alert(1)</script>`),
		"png":  []byte("\x89PNG\r\n\x1a\n"),
	} {
		c := okCapture("https://r.example/report", "click")
		c.image = img
		want(t, e.postCapture(key, c), 400, "must both be WebP or both JPEG")
		_ = name
	}
	c := okCapture("https://r.example/report", "click")
	c.thumb = jpegImg // mixed types
	want(t, e.postCapture(key, c), 400)
	c = okCapture("https://r.example/report", "click")
	c.thumb = nil
	want(t, e.postCapture(key, c), 400, "thumb is missing")
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM page_captures`).Scan(&n)
	if n != 0 {
		t.Errorf("%d captures stored", n)
	}
	r, _ := e.apiReq("POST", "/api/ext/captures", key, `{"url":"x"}`)
	want(t, r, 400, "multipart")
}

func TestAPICapture_NoPage(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(captureTree)
	want(t, e.postCapture(key, okCapture("https://unknown.example/", "click")), 404, "bookmark it first")
	other, _ := e.newKey(e.admin, "admin")
	want(t, e.postCapture(other, okCapture("https://r.example/report", "click")), 404) // another user's page
	r, _ := e.apiReq("POST", "/api/ext/captures", "", "")
	want(t, r, 401)
}

func TestAPICapture_AutoNeverReplaces(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(captureTree)
	want(t, e.postCapture(key, okCapture("https://r.example/report", "click")), 201)
	c := okCapture("https://r.example/report", "auto")
	c.title = "Automatic"
	want(t, e.postCapture(key, c), 409)
	want(t, e.web("GET", "/pages/"+e.pageID("https://r.example/report"), "friend@example.com", nil), 200, "Saved by you", "<strong>Captured title</strong>")
}

func TestAPICapture_Limits(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(captureTree)
	for name, mod := range map[string]func(*captureForm){
		"kind":    func(c *captureForm) { c.kind = "bulk" },
		"title":   func(c *captureForm) { c.title = strings.Repeat("t", 1001) },
		"excerpt": func(c *captureForm) { c.excerpt = strings.Repeat("e", 2001) },
		"text":    func(c *captureForm) { c.text = strings.Repeat("x", 200_001) },
		"utf8":    func(c *captureForm) { c.text = "bad \xff" },
		"image":   func(c *captureForm) { c.image = append(append([]byte(nil), webpImg...), make([]byte, 200_000)...) },
		"thumb":   func(c *captureForm) { c.thumb = append(append([]byte(nil), webpThm...), make([]byte, 50_000)...) },
	} {
		c := okCapture("https://r.example/report", "click")
		mod(&c)
		if r := e.postCapture(key, c); r.code != 400 {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	c := okCapture("https://r.example/report", "click")
	c.text = strings.Repeat("x", 600_000)
	c.image = append(append([]byte(nil), webpImg...), make([]byte, 600_000)...)
	if r := e.postCapture(key, c); r.code != 413 {
		t.Errorf("over 1 MiB: %d", r.code)
	}
}

func TestAPICapture_AutoIgnored(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(captureTree)
	e.pagesStore().IgnoreSite(t.Context(), e.friend.ID, "mybank.com")
	want(t, e.postCapture(key, okCapture("https://www.mybank.com/", "auto")), 409)
	want(t, e.postCapture(key, okCapture("https://www.mybank.com/", "click")), 201) // a click still works
}

func TestAPICaptureNeeded(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(captureTree)
	e.pagesStore().IgnoreSite(t.Context(), e.friend.ID, "mybank.com")
	for url, body := range map[string]string{
		"https://r.example/report": `{"needed":true}`,
		"https://www.mybank.com/":  `{"needed":false,"reason":"ignored"}`,
		"https://unknown.example/": `{"needed":false,"reason":"no-page"}`,
	} {
		r, _ := e.apiReq("GET", "/api/ext/captures/needed?url="+url, key, "")
		want(t, r, 200, body)
	}
	e.postCapture(key, okCapture("https://r.example/report", "auto"))
	r, _ := e.apiReq("GET", "/api/ext/captures/needed?url=https://r.example/report", key, "")
	want(t, r, 200, `{"needed":false,"reason":"captured"}`)
}

func TestPagesList_Thumbnail(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(captureTree)
	e.postCapture(key, okCapture("https://r.example/report", "auto"))
	id := e.pageID("https://r.example/report")
	list := e.web("GET", "/pages", "friend@example.com", nil)
	want(t, list, 200, `<img class="thumb" src="/pages/`+id+`/capture.webp?size=thumb&v=`, `width="80" height="50"`)
	if strings.Count(list.body, `class="thumb"`) != 1 {
		t.Error("thumbnail on an uncaptured page")
	}
	want(t, e.web("GET", "/pages?q=vacuum", "friend@example.com", nil), 200, `class="thumb"`, "Page text: The article text about <mark>vacuum</mark>")
}

func TestPageView_Capture(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(captureTree)
	e.postCapture(key, okCapture("https://r.example/report", "auto"))
	id := e.pageID("https://r.example/report")
	want(t, e.web("GET", "/pages/"+id, "friend@example.com", nil), 200,
		`<img src="/pages/`+id+`/capture.webp?v=`, `alt="Screenshot of the page"`, "Captured automatically, ")
}

func TestCaptureImage_Scoped(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	key := e.pushPages(captureTree)
	e.postCapture(key, okCapture("https://r.example/report", "click"))
	id := e.pageID("https://r.example/report")
	for size, wantBody := range map[string][]byte{"image": webpImg, "thumb": webpThm} {
		r := httptest.NewRequest("GET", "/pages/"+id+"/capture.webp?size="+size, nil)
		r.Header.Set("Cf-Access-Jwt-Assertion", e.access.Token("friend@example.com"))
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" || w.Header().Get("X-Content-Type-Options") != "nosniff" ||
			!bytes.Equal(w.Body.Bytes(), wantBody) {
			t.Errorf("%s: %d %v", size, w.Code, w.Header())
		}
	}
	want(t, e.web("GET", "/pages/"+id+"/capture.webp", "admin@example.com", nil), 404)
	want(t, e.web("GET", "/pages/"+e.pageID("https://www.mybank.com/")+"/capture.webp", "friend@example.com", nil), 404)
}
