package web

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/markblandford/waymark/internal/apikeys"
	"github.com/markblandford/waymark/internal/auth"
	"github.com/markblandford/waymark/internal/auth/accesstest"
	"github.com/markblandford/waymark/internal/db"
	"github.com/markblandford/waymark/internal/pages"
	"github.com/markblandford/waymark/internal/tree"
	"github.com/markblandford/waymark/internal/users"
)

// env is a full WayMark handler over a real temporary SQLite file, with a
// fake Cloudflare Access issuing tokens. It uses the production (Access)
// authenticator directly, so these tests run the same in both builds.
type env struct {
	t      *testing.T
	h      http.Handler
	db     *sql.DB
	users  *users.Store
	keys   *apikeys.Store
	tree   *tree.Store
	access *accesstest.Server
	admin  users.User
	friend users.User
}

// newEnv builds the handler; opts can adjust its dependencies (for example
// to plug in a fake page fetcher).
func newEnv(t *testing.T, opts ...func(*Deps)) *env {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })

	e := &env{t: t, db: d, users: users.NewStore(d), keys: apikeys.NewStore(d), tree: tree.NewStore(d), access: accesstest.New(t)}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	kc := auth.NewKeyCache(e.access.CertsURL(), quiet)
	v := &auth.Verifier{Issuer: accesstest.Issuer, Audience: accesstest.Audience, Keys: kc}

	deps := Deps{Users: e.users, Keys: e.keys, Tree: e.tree, Pages: pages.NewStore(d), WebAuth: auth.AccessAuthenticator{Verifier: v}, Logger: quiet}
	for _, o := range opts {
		o(&deps)
	}
	e.h, err = New(deps)
	if err != nil {
		t.Fatal(err)
	}

	if err := e.users.Bootstrap(ctx, "admin@example.com"); err != nil {
		t.Fatal(err)
	}
	e.admin, _ = e.users.ByEmail(ctx, "admin@example.com")
	e.friend, _ = e.users.Create(ctx, "friend@example.com")
	return e
}

type resp struct {
	code int
	body string
	loc  string
	hdr  http.Header
}

// web sends a browser-like request signed in as email ("" = no token).
// A non-nil form makes it a same-origin POST.
func (e *env) web(method, path, email string, form url.Values, hdr ...string) resp {
	e.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	r := httptest.NewRequest(method, path, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	if email != "" {
		r.Header.Set(auth.AccessHeader, e.access.Token(email))
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	return e.serve(r)
}

// api sends an extension API request with an optional bearer key.
func (e *env) api(path, key string, hdr ...string) resp {
	e.t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	return e.serve(r)
}

func (e *env) serve(r *http.Request) resp {
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return resp{code: w.Code, body: w.Body.String(), loc: w.Header().Get("Location"), hdr: w.Header()}
}

func (e *env) newKey(u users.User, name string) (string, apikeys.Key) {
	e.t.Helper()
	plain, k, err := e.keys.Create(context.Background(), u.ID, name, apikeys.ScopeFull)
	if err != nil {
		e.t.Fatal(err)
	}
	return plain, k
}

func want(t *testing.T, r resp, code int, contains ...string) {
	t.Helper()
	if r.code != code {
		t.Fatalf("status %d, want %d; body:\n%s", r.code, code, r.body)
	}
	for _, s := range contains {
		if !strings.Contains(r.body, s) {
			t.Errorf("body does not contain %q:\n%s", s, r.body)
		}
	}
}

// ---- web-authentication ----

func TestWebAuth_ValidJWT(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("GET", "/", "friend@example.com", nil), 200, "Signed in as friend@example.com")
}

func TestWebAuth_MissingJWT(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.web("GET", "/devices", "", nil)
	want(t, r, 401)
	if strings.Contains(r.body, "friend@example.com") {
		t.Error("401 page leaked user data")
	}
}

func TestWebAuth_InvalidJWT(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	good := accesstest.Claims("friend@example.com")
	for name, tok := range map[string]string{
		"garbage":      "x.y.z",
		"tampered":     accesstest.Tamper(e.access.Token("friend@example.com"), accesstest.Claims("admin@example.com")),
		"wrong aud":    e.access.Sign(nil, with(good, "aud", "other")),
		"wrong issuer": e.access.Sign(nil, with(good, "iss", "https://evil.cloudflareaccess.com")),
		"expired":      e.access.Sign(nil, with(good, "exp", int64(1))),
		"alg none":     accesstest.Unsigned(map[string]any{"alg": "none", "kid": "kid-1"}, good, ""),
	} {
		t.Run(name, func(t *testing.T) {
			want(t, e.web("GET", "/", "", nil, auth.AccessHeader, tok), 401)
		})
	}
}

func with(m map[string]any, k string, v any) map[string]any {
	c := map[string]any{}
	for kk, vv := range m {
		c[kk] = vv
	}
	c[k] = v
	return c
}

func TestWebAuth_EmailCaseInsensitive(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("GET", "/", "Friend@Example.COM", nil), 200, "Signed in as friend@example.com")
}

func TestWebAuth_UnknownEmail403(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("GET", "/", "stranger@example.com", nil), 403, "No WayMark account exists")
	if _, err := e.users.ByEmail(context.Background(), "stranger@example.com"); err == nil {
		t.Error("user was created")
	}
}

func TestWebAuth_DisabledUser403(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.users.Disable(context.Background(), e.friend.ID)
	want(t, e.web("GET", "/", "friend@example.com", nil), 403, "disabled")
}

func TestWebAuth_NoKeysFailsClosed503(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.access.Down.Store(true)
	r := e.web("GET", "/devices", "friend@example.com", nil)
	want(t, r, 503)
	if strings.Contains(r.body, "friend@example.com") {
		t.Error("503 page leaked user data")
	}
}

func TestAPIAuth_WorksWithoutAccessKeys(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.access.Down.Store(true)
	plain, _ := e.newKey(e.friend, "k")
	want(t, e.api("/api/ext/me", plain), 200, `"email":"friend@example.com"`)
}

func TestWebAuth_CrossSitePostRejected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	form := url.Values{"email": {"evil@example.com"}}
	r := e.web("POST", "/admin/users", "admin@example.com", form, "Sec-Fetch-Site", "cross-site")
	want(t, r, 403)
	if _, err := e.users.ByEmail(context.Background(), "evil@example.com"); err == nil {
		t.Error("cross-site POST created a user")
	}
}

// ---- device-api-keys ----

var keyRE = regexp.MustCompile(`wm_[A-Za-z0-9_-]{43}`)

func TestDevicesPage_KeyShownOnce(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.web("POST", "/devices", "friend@example.com", url.Values{"name": {"Laptop Firefox"}})
	want(t, r, 200, "Copy this key now", "Laptop Firefox")
	key := keyRE.FindString(r.body)
	if key == "" {
		t.Fatal("no key on the page")
	}

	r = e.web("GET", "/devices", "friend@example.com", nil)
	want(t, r, 200, "Laptop Firefox", key[:11])
	if strings.Contains(r.body, key) {
		t.Error("the list shows the full key")
	}
}

func TestDevicesPage_NameRequired(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("POST", "/devices", "friend@example.com", url.Values{"name": {"  "}}), 400, "name is required")
	if l, _ := e.keys.List(context.Background(), e.friend.ID); len(l) != 0 {
		t.Errorf("created %d keys", len(l))
	}
}

func TestDevicesPage_RevokeImmediate(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	chrome, _ := e.newKey(e.friend, "Laptop Chrome")
	firefox, fk := e.newKey(e.friend, "Laptop Firefox")

	r := e.web("POST", "/devices/"+itoa(fk.ID)+"/revoke", "friend@example.com", url.Values{})
	if r.code != 303 || r.loc != "/devices" {
		t.Fatalf("revoke: %d %s", r.code, r.loc)
	}
	want(t, e.api("/api/ext/me", firefox), 401)
	want(t, e.api("/api/ext/me", chrome), 200)
}

func TestDevicesPage_RevokeOtherUser404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adminKey, ak := e.newKey(e.admin, "Admin laptop")
	want(t, e.web("POST", "/devices/"+itoa(ak.ID)+"/revoke", "friend@example.com", url.Values{}), 404)
	want(t, e.api("/api/ext/me", adminKey), 200)
}

func TestDevicesPage_ListsOnlyOwnKeys(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.newKey(e.admin, "Admin secret laptop")
	e.newKey(e.friend, "Friend phone")
	r := e.web("GET", "/devices", "friend@example.com", nil)
	want(t, r, 200, "Friend phone")
	if strings.Contains(r.body, "Admin secret laptop") {
		t.Error("another user's key is listed")
	}
}

func TestDevicesPage_ShowsLastUsed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	plain, _ := e.newKey(e.friend, "k")
	want(t, e.web("GET", "/devices", "friend@example.com", nil), 200, "never")
	e.api("/api/ext/me", plain)
	r := e.web("GET", "/devices", "friend@example.com", nil)
	if strings.Contains(r.body, "<td>never</td>") {
		t.Error("last used still shows never")
	}
}

func TestAPIAuth_ValidKey(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	plain, _ := e.newKey(e.friend, "k")
	want(t, e.api("/api/ext/me", plain), 200,
		`"email":"friend@example.com"`, `"id":`+itoa(e.friend.ID))
}

func TestAPIAuth_MissingMalformedUnknown401(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	unknown, _ := apikeys.Generate()
	for name, key := range map[string]string{"missing": "", "no prefix": "abc123", "unknown": unknown} {
		t.Run(name, func(t *testing.T) {
			r := e.api("/api/ext/me", key)
			want(t, r, 401)
			if r.body != "{\"error\":\"unauthorized\"}\n" {
				t.Errorf("401 body reveals detail: %q", r.body)
			}
		})
	}
	// Not a bearer token at all.
	want(t, e.api("/api/ext/me", "", "Authorization", "Basic Zm9vOmJhcg=="), 401)
}

func TestAPIAuth_AccessJWTAlone401(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.api("/api/ext/me", "", auth.AccessHeader, e.access.Token("friend@example.com")), 401)
}

func TestAPIAuth_DisabledOwner401(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	plain, _ := e.newKey(e.friend, "k")
	// Disable directly in the database, bypassing the key revocation that
	// users.Disable also does, to prove the owner check on its own.
	if _, err := e.db.Exec("UPDATE users SET disabled_at = '2026-01-01T00:00:00Z' WHERE id = ?", e.friend.ID); err != nil {
		t.Fatal(err)
	}
	want(t, e.api("/api/ext/me", plain), 401)
}

// ---- user-accounts (admin page) ----

func TestAdmin_NonAdmin403(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("GET", "/admin/users", "friend@example.com", nil), 403)
	want(t, e.web("POST", "/admin/users", "friend@example.com", url.Values{"email": {"x@example.com"}}), 403)
	want(t, e.web("POST", "/admin/users/"+itoa(e.admin.ID)+"/disable", "friend@example.com", url.Values{}), 403)
	if u, _ := e.users.ByID(context.Background(), e.admin.ID); u.Disabled {
		t.Error("non-admin disabled the admin")
	}
	if _, err := e.users.ByEmail(context.Background(), "x@example.com"); err == nil {
		t.Error("non-admin added a user")
	}
}

func TestAdmin_AddUser(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.web("POST", "/admin/users", "admin@example.com", url.Values{"email": {"New@Example.com"}})
	if r.code != 303 {
		t.Fatalf("status %d: %s", r.code, r.body)
	}
	want(t, e.web("GET", r.loc, "admin@example.com", nil), 200,
		"Added new@example.com", "Cloudflare Access policy")
	u, err := e.users.ByEmail(context.Background(), "new@example.com")
	if err != nil || u.IsAdmin || u.Disabled {
		t.Errorf("new user: %+v, %v", u, err)
	}

	want(t, e.web("POST", "/admin/users", "admin@example.com", url.Values{"email": {"NEW@example.com"}}), 409, "already exists")
}

func TestAdmin_AddInvalidEmail(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("POST", "/admin/users", "admin@example.com", url.Values{"email": {"not-an-email"}}), 400, "not a valid email")
	all, _ := e.users.List(context.Background())
	if len(all) != 2 {
		t.Errorf("got %d users", len(all))
	}
}

func TestAdmin_GrantAdmin(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.web("POST", "/admin/users/"+itoa(e.friend.ID)+"/grant-admin", "admin@example.com", url.Values{})
	if r.code != 303 {
		t.Fatalf("status %d", r.code)
	}
	want(t, e.web("GET", "/admin/users", "friend@example.com", nil), 200, "All users")
}

func TestAdmin_LastAdminProtected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	id := itoa(e.admin.ID)
	want(t, e.web("POST", "/admin/users/"+id+"/remove-admin", "admin@example.com", url.Values{}), 409, "At least one enabled admin")
	want(t, e.web("POST", "/admin/users/"+id+"/disable", "admin@example.com", url.Values{}), 409, "At least one enabled admin")
	u, _ := e.users.ByID(context.Background(), e.admin.ID)
	if !u.IsAdmin || u.Disabled {
		t.Errorf("admin changed: %+v", u)
	}
}

func TestAdmin_DisableThenKeyRejected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	k1, _ := e.newKey(e.friend, "one")
	k2, _ := e.newKey(e.friend, "two")
	r := e.web("POST", "/admin/users/"+itoa(e.friend.ID)+"/disable", "admin@example.com", url.Values{})
	if r.code != 303 {
		t.Fatalf("status %d: %s", r.code, r.body)
	}
	want(t, e.api("/api/ext/me", k1), 401)
	want(t, e.api("/api/ext/me", k2), 401)
	if _, err := e.users.ByID(context.Background(), e.friend.ID); err != nil {
		t.Error("user record was deleted")
	}
}

func TestAdmin_ReenableKeepsKeysRevoked(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	k, _ := e.newKey(e.friend, "one")
	id := itoa(e.friend.ID)
	e.web("POST", "/admin/users/"+id+"/disable", "admin@example.com", url.Values{})
	r := e.web("POST", "/admin/users/"+id+"/enable", "admin@example.com", url.Values{})
	if r.code != 303 {
		t.Fatalf("status %d", r.code)
	}
	want(t, e.web("GET", "/", "friend@example.com", nil), 200)
	want(t, e.api("/api/ext/me", k), 401)
}

func TestAdmin_UnknownUser404(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want(t, e.web("POST", "/admin/users/9999/disable", "admin@example.com", url.Values{}), 404)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
