package auth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/markblandford/waymark/internal/apikeys"
	"github.com/markblandford/waymark/internal/db"
	"github.com/markblandford/waymark/internal/users"
)

func TestAPIAuth_DeviceInContext(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	u, _ := users.NewStore(d).Create(ctx, "me@example.com")
	keys := apikeys.NewStore(d)
	plain, k, _ := keys.Create(ctx, u.ID, "Laptop Firefox", apikeys.ScopeFull)

	var gotUser users.User
	var gotKey int64
	var ok bool
	h := APIAuth(keys, func(w http.ResponseWriter, r *http.Request, status int, msg string) {
		w.WriteHeader(status)
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, _ = UserFrom(r.Context())
		gotKey, ok = DeviceFrom(r.Context())
	}))

	r := httptest.NewRequest("GET", "/api/ext/me", nil)
	r.Header.Set("Authorization", "Bearer "+plain)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !ok || gotKey != k.ID || gotUser.ID != u.ID {
		t.Fatalf("status %d, user %d, key %d (ok=%v), want key %d", w.Code, gotUser.ID, gotKey, ok, k.ID)
	}
	if _, ok := DeviceFrom(context.Background()); ok {
		t.Error("DeviceFrom on an empty context reports a device")
	}
}
