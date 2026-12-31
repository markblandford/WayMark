package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.web("GET", "/manifest.webmanifest", "friend@example.com", nil)
	if r.code != 200 || r.hdr.Get("Content-Type") != "application/manifest+json" || !strings.Contains(r.hdr.Get("Cache-Control"), "max-age") {
		t.Fatalf("%d %v", r.code, r.hdr)
	}
	var m struct {
		Name, ShortName, ID, StartURL, Scope, Display string
		Icons                                         []struct{ Src, Sizes, Type, Purpose string }
		ShareTarget                                   struct {
			Action, Method string
			Params         map[string]string
		}
	}
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(r.body), &raw); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	for k, v := range map[string]string{"short_name": "ShortName", "start_url": "StartURL", "share_target": "ShareTarget"} {
		if raw[k] == nil {
			t.Errorf("no %s (%s)", k, v)
		}
	}
	// Map snake_case keys onto the struct.
	fix := strings.NewReplacer(`"short_name"`, `"ShortName"`, `"start_url"`, `"StartURL"`, `"share_target"`, `"ShareTarget"`)
	if err := json.Unmarshal([]byte(fix.Replace(r.body)), &m); err != nil {
		t.Fatal(err)
	}
	if m.Name != "WayMark" || m.ShortName != "WayMark" || m.ID != "/" || m.StartURL != "/pages" || m.Scope != "/" || m.Display != "standalone" {
		t.Errorf("manifest %+v", m)
	}
	st := m.ShareTarget
	if st.Action != "/add" || st.Method != "GET" || st.Params["title"] != "title" || st.Params["text"] != "text" || st.Params["url"] != "url" {
		t.Errorf("share_target %+v", st)
	}
	maskable := false
	for _, ic := range m.Icons {
		maskable = maskable || ic.Purpose == "maskable"
		img := e.web("GET", ic.Src, "friend@example.com", nil)
		if img.code != 200 || img.hdr.Get("Content-Type") != "image/png" {
			t.Errorf("%s: %d %v", ic.Src, img.code, img.hdr)
			continue
		}
		cfg, err := png.DecodeConfig(bytes.NewReader([]byte(img.body)))
		if err != nil {
			t.Errorf("%s: %v", ic.Src, err)
			continue
		}
		if got := fmt.Sprintf("%dx%d", cfg.Width, cfg.Height); got != ic.Sizes || ic.Type != "image/png" {
			t.Errorf("%s is %s, manifest says %s %s", ic.Src, got, ic.Sizes, ic.Type)
		}
	}
	if len(m.Icons) != 3 || !maskable {
		t.Errorf("icons %+v", m.Icons)
	}
}

func TestManifest_RequiresAccess(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, p := range []string{"/manifest.webmanifest", "/static/icon-192.png", "/static/icon-maskable-512.png"} {
		if r := e.web("GET", p, "", nil); r.code != 401 {
			t.Errorf("%s without a token: %d", p, r.code)
		}
	}
}

func TestLayout_LinksManifest(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("GET", "/add", "friend@example.com", nil), 200,
		`<link rel="manifest" href="/manifest.webmanifest" crossorigin="use-credentials">`,
		`<meta name="theme-color" content="#074652">`)
}
