//go:build !dev

package web

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/markblandford/waymark/internal/apikeys"
	"github.com/markblandford/waymark/internal/auth"
	"github.com/markblandford/waymark/internal/auth/accesstest"
	"github.com/markblandford/waymark/internal/db"
	"github.com/markblandford/waymark/internal/pages"
	"github.com/markblandford/waymark/internal/tree"
	"github.com/markblandford/waymark/internal/users"
)

// TestProd_NoTestUserWithoutJWT runs only in production builds. It wires the
// handler exactly as serve does (auth.NewWebAuthenticator) and checks that a
// loopback request without an Access JWT is not served as any user.
func TestProd_NoTestUserWithoutJWT(t *testing.T) {
	t.Parallel()
	if auth.DevMode {
		t.Fatal("production build reports DevMode")
	}
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	us := users.NewStore(d)
	us.Bootstrap(ctx, "dev@localhost") // even if such a user exists

	srv := accesstest.New(t)
	v := &auth.Verifier{Issuer: accesstest.Issuer, Audience: accesstest.Audience,
		Keys: auth.NewKeyCache(srv.CertsURL(), slog.New(slog.NewTextHandler(io.Discard, nil)))}
	h, err := New(Deps{Users: us, Keys: apikeys.NewStore(d), Tree: tree.NewStore(d), Pages: pages.NewStore(d), WebAuth: auth.NewWebAuthenticator(v),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}

	r := httptest.NewRequest("GET", "http://127.0.0.1:8080/", nil)
	r.RemoteAddr = "127.0.0.1:50000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatalf("status %d, want 401", w.Code)
	}
}
