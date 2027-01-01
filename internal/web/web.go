// Package web serves WayMark's HTML pages and the extension API.
package web

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/markblandford/waymark/internal/apikeys"
	"github.com/markblandford/waymark/internal/auth"
	"github.com/markblandford/waymark/internal/pages"
	"github.com/markblandford/waymark/internal/tree"
	"github.com/markblandford/waymark/internal/users"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// Deps are what the web layer needs. Passing dependencies explicitly in a
// struct (rather than using package-level globals) keeps handlers testable.
type Deps struct {
	Users   *users.Store
	Keys    *apikeys.Store
	Tree    *tree.Store
	Pages   *pages.Store
	Worker  *pages.Worker // nil when fetching is off
	Titler  Titler        // nil when fetching is off
	WebAuth auth.Authenticator
	Logger  *slog.Logger
}

type server struct {
	Deps
	tmpl *template.Template
}

// New returns the root handler.
//
//	/api/ext/*  device API key only (Cloudflare Access bypasses this path)
//	everything else: cross-origin protection, then web authentication
//	/admin/*    additionally admin-only
func New(d Deps) (http.Handler, error) {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	tmpl, err := template.New("").Funcs(template.FuncMap{
		"when":      formatTime,
		"webURL":    isWebURL,
		"linkify":   linkify,
		"labelHref": labelHref,
		"preview":   notePreview,
		"icon":      icon,
		"count":     thousands,
		// upperFirst capitalises a description for a heading.
		"upperFirst": func(s string) string {
			if s == "" {
				return s
			}
			return strings.ToUpper(s[:1]) + s[1:]
		},
		// current reports whether a path is in a section: "/pages" matches
		// "/pages" and "/pages/12" (the nav's "you are here" stripe).
		"current": func(path, section string) bool {
			return path == section || strings.HasPrefix(path, section+"/")
		},
		"labelPath": func(segs []string) string { return strings.Join(segs, pages.PathSeparator) },
	}).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	s := &server{Deps: d, tmpl: tmpl}

	// Method and wildcard patterns ("POST /devices/{id}/revoke") are built
	// into http.ServeMux since Go 1.22; no router library is needed.
	site := http.NewServeMux()
	site.HandleFunc("GET /{$}", s.home) // {$} matches "/" exactly
	site.HandleFunc("GET /devices", s.devices)
	site.HandleFunc("POST /devices", s.createDevice)
	site.HandleFunc("POST /devices/{id}/revoke", s.revokeDevice)
	site.HandleFunc("GET /pages", s.pagesList)
	site.HandleFunc("GET /static/search.js", serveStatic("static/search.js", "text/javascript; charset=utf-8"))
	site.HandleFunc("GET /static/history.js", serveStatic("static/history.js", "text/javascript; charset=utf-8"))
	site.HandleFunc("GET /static/open-props.css", serveStatic("static/open-props.css", "text/css; charset=utf-8"))
	site.HandleFunc("GET /static/waymark.css", serveStatic("static/waymark.css", "text/css; charset=utf-8"))
	site.HandleFunc("GET /static/icons.svg", serveStatic("static/icons.svg", "image/svg+xml"))
	site.HandleFunc("GET /static/waymark.svg", serveStatic("static/waymark.svg", "image/svg+xml"))
	site.HandleFunc("GET /static/waymark-small.svg", serveStatic("static/waymark-small.svg", "image/svg+xml"))
	// The web app manifest (Android install and share target) and its icons.
	// Behind Access like every page: layout.html links it with
	// crossorigin="use-credentials" so the browser sends the Access cookie.
	site.HandleFunc("GET /manifest.webmanifest", serveStatic("static/manifest.webmanifest", "application/manifest+json"))
	for _, f := range []string{"icon-192.png", "icon-512.png", "icon-maskable-512.png"} {
		site.HandleFunc("GET /static/"+f, serveStatic("static/"+f, "image/png"))
	}
	site.HandleFunc("GET /domains", s.domains)
	site.HandleFunc("GET /ignored", s.ignoredList)
	site.HandleFunc("POST /ignored", s.ignoredAdd)
	site.HandleFunc("POST /ignored/remove", s.ignoredRemove)
	site.HandleFunc("GET /ignored/confirm", s.ignoredConfirm)
	site.HandleFunc("GET /browse", s.browse)
	site.HandleFunc("GET /browse/{path...}", s.browse)
	site.HandleFunc("GET /pages/{id}", s.pageView)
	site.HandleFunc("GET /pages/{id}/capture.webp", s.captureImage)
	site.HandleFunc("POST /pages/{id}/fetch", s.pageFetch)
	site.HandleFunc("GET /removed", s.removedList)
	site.HandleFunc("POST /pages/{id}/rebookmark", s.rebookmark)
	site.HandleFunc("GET /pages/{id}/delete", s.deleteConfirm)
	site.HandleFunc("POST /pages/{id}/delete", s.deletePage)
	site.HandleFunc("GET /icons/{host}", s.icon)
	site.HandleFunc("POST /pages/{id}", s.pageSave)
	site.HandleFunc("GET /add", s.addPage)
	site.HandleFunc("POST /add", s.addSave)
	site.HandleFunc("GET /history", s.history)
	site.HandleFunc("GET /history/{version}", s.historyVersion)
	site.HandleFunc("POST /history/{version}/restore", s.historyRestore)
	site.HandleFunc("GET /history/versions/{version}/download", s.historyDownload)
	site.HandleFunc("GET /history/snapshots/{id}/download", s.historySnapshotDownload)
	site.HandleFunc("POST /history/file", s.historyFileUpload)
	site.HandleFunc("GET /history/file/{id}", s.historyFilePreview)
	site.HandleFunc("POST /history/file/{id}/restore", s.historyFileRestore)
	site.HandleFunc("POST /history/file/{id}/cancel", s.historyFileCancel)
	site.HandleFunc("GET /history/snapshots/{id}", s.historySnapshot)
	site.HandleFunc("POST /history/snapshots/{id}/restore", s.historySnapshotRestore)

	admin := auth.RequireAdmin(s.pageError)
	site.Handle("GET /admin/users", admin(http.HandlerFunc(s.adminUsers)))
	site.Handle("POST /admin/users", admin(http.HandlerFunc(s.adminAddUser)))
	site.Handle("POST /admin/users/{id}/{action}", admin(http.HandlerFunc(s.adminUserAction)))

	api := http.NewServeMux()
	for _, rt := range apiRoutes {
		api.HandleFunc(rt.pattern, func(w http.ResponseWriter, r *http.Request) { rt.handle(s, w, r) })
	}

	// CrossOriginProtection (Go 1.25+) refuses unsafe-method requests that the
	// browser marks as cross-site (Sec-Fetch-Site / Origin), which stops other
	// sites from submitting forms with the user's Access session.
	cop := http.NewCrossOriginProtection()

	root := http.NewServeMux()
	root.Handle("/api/ext/", auth.APIAuth(d.Keys, apiError, d.Logger)(inboxOnly(api)))
	root.Handle("/", cop.Handler(auth.WebAuth(d.WebAuth, d.Users, s.pageError, d.Logger)(site)))
	return securityHeaders(root), nil
}

// apiRoutes are the extension API's routes (device keys, /api/ext/*). Tests
// walk this table, so a new route is checked against Inbox-only keys.
var apiRoutes = []struct {
	pattern string
	handle  func(*server, http.ResponseWriter, *http.Request)
}{
	{"GET /api/ext/me", (*server).apiMe},
	{"GET /api/ext/tree", (*server).apiTreeGet},
	{"PUT /api/ext/tree", (*server).apiTreePut},
	{"POST /api/ext/snapshots", (*server).apiSnapshotPost},
	{inboxRoute, (*server).apiInboxPost},
	{"GET /api/ext/search", (*server).apiSearch},
	{"POST /api/ext/captures", (*server).apiCapturePost},
	{"GET /api/ext/captures/needed", (*server).apiCaptureNeeded},
	{"GET /api/ext/pages", (*server).apiPageGet},
	{"PUT /api/ext/pages/{id}", (*server).apiPagePut},
	{"GET /api/ext/pages/{id}/thumb", (*server).apiPageThumb},
	{"GET /api/ext/tags", (*server).apiTags},
}

// inboxRoute is the only route an Inbox-only key may use.
const inboxRoute = "POST /api/ext/inbox"

// inboxOnly lets an Inbox-only key (a phone Shortcut's) through to
// POST /api/ext/inbox and nothing else. It's an allow-list: new routes are
// closed to these keys unless added here, and any other spelling of the
// path is refused (it fails closed). It runs after APIAuth, so unknown or
// revoked keys still get 401.
func inboxOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.KeyScopeFrom(r.Context()) == apikeys.ScopeInbox && r.Method+" "+r.URL.Path != inboxRoute {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "This key can only save to the Inbox", "reason": "inbox-only-key"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'") // no inline styles or scripts
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// page is the data every template receives.
type page struct {
	Title  string
	User   users.User
	Data   any
	Search searchBox
	Path   string // the request path, for the nav's current section
}

// searchBox is the nav search form's state. On the Pages list it shows the
// current query and carries the other filters, so a new search keeps them.
type searchBox struct {
	Query  string
	Hidden []hiddenField
}

type hiddenField struct{ Name, Value string }

func searchBoxFor(r *http.Request) searchBox {
	if r.URL.Path != "/pages" {
		return searchBox{}
	}
	q := r.URL.Query()
	b := searchBox{Query: q.Get("q")}
	for _, name := range []string{"label", "tag", "domain", "bookmarked"} {
		for _, v := range q[name] {
			b.Hidden = append(b.Hidden, hiddenField{name, v})
		}
	}
	return b
}

// render executes a template into a buffer first, so a template error becomes
// a clean 500 rather than a half-written page.
func (s *server) render(w http.ResponseWriter, r *http.Request, status int, name, title string, data any) {
	u, _ := auth.UserFrom(r.Context())
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, page{Title: title, User: u, Data: data, Search: searchBoxFor(r), Path: r.URL.Path}); err != nil {
		s.Logger.Error("render template", "template", name, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

// pageError renders the HTML error page. It satisfies auth.ErrorFunc.
func (s *server) pageError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	s.render(w, r, status, "error.html", http.StatusText(status), msg)
}

// apiError writes a JSON error. It satisfies auth.ErrorFunc.
func apiError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s *server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.Logger.Error("request failed", "path", r.URL.Path, "err", err)
	s.pageError(w, r, http.StatusInternalServerError, "Something went wrong.")
}

// currentUser returns the authenticated user. The middleware guarantees one.
func currentUser(r *http.Request) users.User {
	u, _ := auth.UserFrom(r.Context())
	return u
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "home.html", "WayMark", nil)
}

// serveStatic serves one embedded file.
func serveStatic(name, contentType string) http.HandlerFunc {
	data, err := staticFS.ReadFile(name)
	if err != nil {
		panic(err) // embedded at build time; missing means a broken build
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Write(data)
	}
}
