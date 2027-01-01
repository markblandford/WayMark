package web

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestStatic_StylesAndIcons(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for path, ct := range map[string]string{
		"/static/open-props.css":    "text/css; charset=utf-8",
		"/static/waymark.css":       "text/css; charset=utf-8",
		"/static/icons.svg":         "image/svg+xml",
		"/static/waymark.svg":       "image/svg+xml",
		"/static/waymark-small.svg": "image/svg+xml",
	} {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Cf-Access-Jwt-Assertion", e.access.Token("friend@example.com"))
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Content-Type") != ct || w.Header().Get("Cache-Control") == "" || w.Body.Len() == 0 {
			t.Errorf("%s: %d %v", path, w.Code, w.Header())
		}
	}
	page := e.web("GET", "/pages", "friend@example.com", nil)
	want(t, page, 200, `<link rel="stylesheet" href="/static/open-props.css">`, `<link rel="stylesheet" href="/static/waymark.css">`,
		`<link rel="icon" href="/static/waymark-small.svg" type="image/svg+xml">`, `class="brand"><img src="/static/waymark-small.svg"`, `<a href="/pages" aria-current="page">`, " Pages</a>")
	if strings.Count(page.body, `aria-current="page"`) < 1 || strings.Contains(e.web("GET", "/history", "friend@example.com", nil).body, `href="/pages" aria-current`) {
		t.Error("the current section is marked wrongly")
	}
}

func TestCSP_NoInlineStyles(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := httptest.NewRequest("GET", "/pages", nil)
	r.Header.Set("Cf-Access-Jwt-Assertion", e.access.Token("friend@example.com"))
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	csp := w.Header().Get("Content-Security-Policy")
	if strings.Contains(csp, "unsafe-inline") || !strings.Contains(csp, "default-src 'self'") {
		t.Errorf("CSP %q", csp)
	}
	// No template may need inline styles or scripts.
	files, _ := filepath.Glob("templates/*.html")
	bad := regexp.MustCompile(`<style|\sstyle=|<script>|\son[a-z]+=`)
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if m := bad.Find(b); m != nil {
			t.Errorf("%s uses inline %q", f, m)
		}
	}
}

func TestIcons_Labelled(t *testing.T) {
	t.Parallel()
	e, _ := setupRemoved(t)
	removedID := e.pageID("https://hr.example/salary")
	liveID := e.pageID("https://live.example/")
	paths := []string{"/pages", "/pages?q=salary&label=x", "/removed", "/pages/" + removedID, "/pages/" + liveID,
		"/pages/" + removedID + "/delete", "/devices", "/history", "/domains", "/ignored", "/browse", "/add"}
	svg := regexp.MustCompile(`<svg[^>]*>`)
	control := regexp.MustCompile(`(?s)<(a|button)\b([^>]*)>(.*?)</(?:a|button)>`)
	tags := regexp.MustCompile(`(?s)<[^>]+>`)
	for _, p := range paths {
		body := e.web("GET", p, "friend@example.com", nil).body
		for _, s := range svg.FindAllString(body, -1) {
			if strings.Contains(s, `class="icon"`) && !strings.Contains(s, `aria-hidden="true"`) {
				t.Errorf("%s: icon not hidden: %s", p, s)
			}
		}
		for _, m := range control.FindAllStringSubmatch(body, -1) {
			text := strings.TrimSpace(tags.ReplaceAllString(m[3], ""))
			if text == "" && strings.Contains(m[3], "<svg") && !strings.Contains(m[2], "aria-label=") {
				t.Errorf("%s: icon-only %s without aria-label: %s", p, m[1], m[0])
			}
		}
	}
}

func TestIcon_UnknownNamePanics(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("unknown icon accepted")
		}
	}()
	icon("not-an-icon")
}

// Every icon the templates can use is in the vendored sprite.
func TestIcon_NamesInSprite(t *testing.T) {
	t.Parallel()
	sprite, err := os.ReadFile("static/icons.svg")
	if err != nil {
		t.Fatal(err)
	}
	for name := range iconNames {
		if !strings.Contains(string(sprite), `<symbol id="`+name+`"`) {
			t.Errorf("%s missing from icons.svg", name)
		}
	}
}

// Components set display (flex buttons, links), which would otherwise
// override the browser's [hidden] rule and show hidden controls.
func TestStyles_HiddenWins(t *testing.T) {
	t.Parallel()
	css, err := os.ReadFile("static/waymark.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), "[hidden] { display: none !important; }") {
		t.Error("waymark.css must keep [hidden] { display: none !important; }")
	}
}
