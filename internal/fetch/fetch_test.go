package fetch

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestBlocked(t *testing.T) {
	t.Parallel()
	for _, s := range []string{
		"127.0.0.1", "127.8.9.10", "::1", "10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.1.1",
		"169.254.169.254", "fe80::1", "fc00::1", "fd12:3456::1", "0.0.0.0", "0.1.2.3", "::",
		"100.64.0.1", "100.127.255.254", "192.0.0.8", "198.18.0.1", "224.0.0.1", "ff02::1",
		"::ffff:10.0.0.1", "::ffff:127.0.0.1", "::ffff:169.254.169.254",
	} {
		if !blocked(netip.MustParseAddr(s)) {
			t.Errorf("%s not blocked", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "93.184.216.34", "172.32.0.1", "100.128.0.1", "2606:4700::1111", "::ffff:8.8.8.8"} {
		if blocked(netip.MustParseAddr(s)) {
			t.Errorf("%s blocked", s)
		}
	}
}

func isRefused(err error) bool {
	var fe *Error
	return errors.As(err, &fe) && !fe.Retry
}

func TestClient_RefusesLoopbackAndPrivate(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the production client reached a loopback server")
	}))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	c := New()
	ctx := context.Background()
	for _, u := range []string{srv.URL, "http://localhost" + port + "/", "http://[::1]" + port + "/", "http://192.168.1.1/", "http://169.254.169.254/latest"} {
		if _, err := c.Page(ctx, u); !isRefused(err) || !strings.Contains(err.Error(), "private or local") {
			t.Errorf("%s: got %v", u, err)
		}
	}
	for _, u := range []string{"ftp://example.com/", "javascript:alert(1)", "file:///etc/passwd"} {
		if _, err := c.Page(ctx, u); !isRefused(err) {
			t.Errorf("%s: got %v", u, err)
		}
	}
}

func TestClient_RedirectIntoPrivateRefused(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
	}))
	defer srv.Close()
	// The test client allows loopback (the test server) but nothing else private.
	_, err := NewForTest(2*time.Second).Page(context.Background(), srv.URL)
	if !isRefused(err) || !strings.Contains(err.Error(), "private or local") {
		t.Fatalf("got %v", err)
	}
}

func TestClient_TooManyRedirects(t *testing.T) {
	t.Parallel()
	n := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		http.Redirect(w, r, fmt.Sprintf("%s/r%d", srv.URL, n), http.StatusFound)
	}))
	defer srv.Close()
	_, err := NewForTest(2*time.Second).Page(context.Background(), srv.URL)
	if !isRefused(err) || !strings.Contains(err.Error(), "too many redirects") {
		t.Fatalf("got %v", err)
	}
	if n > MaxRedirects+1 {
		t.Errorf("%d requests", n)
	}
}

func TestClient_Timeout(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer func() { close(release); srv.Close() }()
	start := time.Now()
	_, err := NewForTest(200*time.Millisecond).Page(context.Background(), srv.URL)
	var fe *Error
	if !errors.As(err, &fe) || !fe.Retry || fe.Msg != "timed out" {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Error("did not stop at the timeout")
	}
}

func TestClient_ServerErrorRetryClientErrorNot(t *testing.T) {
	t.Parallel()
	code := 503
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
	defer srv.Close()
	c := NewForTest(2 * time.Second)
	var fe *Error
	if _, err := c.Page(context.Background(), srv.URL); !errors.As(err, &fe) || !fe.Retry {
		t.Errorf("503: %v", err)
	}
	code = 404
	if _, err := c.Page(context.Background(), srv.URL); !isRefused(err) {
		t.Errorf("404: %v", err)
	}
}

func parse(t *testing.T, s string) Details {
	t.Helper()
	base, _ := url.Parse("https://site.example/a/page")
	return ParseHead(strings.NewReader(s), base)
}

func TestParseHead(t *testing.T) {
	t.Parallel()
	d := parse(t, `<!doctype html><html><head><meta charset="utf-8"><title>
	   Go  &amp; Friends </title><meta name="Description" content="  A   page about Go.  ">
	   <meta property="og:title" content="OG title"><link rel="icon" href="/fav.png" type="image/png" sizes="16x16 32x32">
	   <link rel="shortcut icon" href="https://cdn.example/x.ico"></head><body><title>not this</title></body></html>`)
	if d.Title != "Go & Friends" || d.Description != "A page about Go." {
		t.Errorf("title %q desc %q", d.Title, d.Description)
	}
	if len(d.Icons) != 2 || d.Icons[0].URL != "https://site.example/fav.png" || d.Icons[0].Size != 32 || d.Icons[1].URL != "https://cdn.example/x.ico" {
		t.Errorf("icons %+v", d.Icons)
	}

	og := parse(t, `<head><meta property="og:title" content="OG T"><meta property="og:description" content="OG D"></head>`)
	if og.Title != "OG T" || og.Description != "OG D" {
		t.Errorf("og fallback: %+v", og)
	}
	none := parse(t, `<html><body><p>hello</p></body></html>`)
	if none.Title != "" || none.Description != "" {
		t.Errorf("missing both: %+v", none)
	}
	long := parse(t, "<title>"+strings.Repeat("x", 2000)+"</title>")
	if n := len([]rune(long.Title)); n != MaxTitle {
		t.Errorf("long title cut to %d runes", n)
	}
	bad := parse(t, "<title>caf\xe9</title>") // Latin-1, not UTF-8
	if bad.Title != "caf�" {
		t.Errorf("invalid UTF-8: %q", bad.Title)
	}
	js := parse(t, `<head><link rel="icon" href="javascript:alert(1)"><link rel="icon" href="data:image/png;base64,xx"></head>`)
	if len(js.Icons) != 0 {
		t.Errorf("non-web icon links kept: %+v", js.Icons)
	}
}

func TestPage_HugeHeadTruncated(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<head>"+strings.Repeat("<meta name=x content=y>", 120_000)+"<title>too late</title></head>")
	}))
	defer srv.Close()
	d, err := NewForTest(5*time.Second).Page(context.Background(), srv.URL)
	if err != nil || d.Title != "" {
		t.Fatalf("title %q err %v (the title is beyond the 1 MiB limit)", d.Title, err)
	}
}

func TestPage_NotHTML(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		w.Write([]byte("%PDF-1.4"))
	}))
	defer srv.Close()
	_, err := NewForTest(2*time.Second).Page(context.Background(), srv.URL)
	if !isRefused(err) || !strings.Contains(err.Error(), "not an HTML page") {
		t.Fatalf("got %v", err)
	}
}

var pngBytes = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)
var icoBytes = append([]byte{0, 0, 1, 0, 1, 0}, make([]byte, 64)...)

func iconServer(t *testing.T, routes map[string][]byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/whatever") // the header is ignored
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFavicon_PNGFromLink(t *testing.T) {
	t.Parallel()
	srv := iconServer(t, map[string][]byte{"/big.png": pngBytes, "/small.ico": icoBytes})
	page, _ := url.Parse(srv.URL + "/article")
	ct, data, err := NewForTest(2*time.Second).Favicon(context.Background(), page, []Icon{
		{URL: srv.URL + "/small.ico", Type: "image/x-icon", Size: 16},
		{URL: srv.URL + "/big.png", Type: "image/png", Size: 32},
	})
	if err != nil || ct != "image/png" || len(data) != len(pngBytes) {
		t.Fatalf("ct %q len %d err %v", ct, len(data), err)
	}
}

func TestFavicon_FallbackICO(t *testing.T) {
	t.Parallel()
	srv := iconServer(t, map[string][]byte{"/favicon.ico": icoBytes})
	page, _ := url.Parse(srv.URL + "/a/b")
	ct, _, err := NewForTest(2*time.Second).Favicon(context.Background(), page, nil)
	if err != nil || ct != "image/x-icon" {
		t.Fatalf("ct %q err %v", ct, err)
	}
}

func TestFavicon_SVGRefused(t *testing.T) {
	t.Parallel()
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	srv := iconServer(t, map[string][]byte{"/i.svg": svg, "/favicon.ico": svg})
	page, _ := url.Parse(srv.URL + "/")
	_, _, err := NewForTest(2*time.Second).Favicon(context.Background(), page, []Icon{{URL: srv.URL + "/i.svg", Type: "image/svg+xml"}})
	if !isRefused(err) {
		t.Fatalf("got %v", err)
	}
}

func TestFavicon_TooLarge(t *testing.T) {
	t.Parallel()
	big := append(append([]byte(nil), pngBytes...), make([]byte, MaxIcon)...)
	srv := iconServer(t, map[string][]byte{"/favicon.ico": big})
	page, _ := url.Parse(srv.URL + "/")
	_, _, err := NewForTest(2*time.Second).Favicon(context.Background(), page, nil)
	if !isRefused(err) || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("got %v", err)
	}
}
