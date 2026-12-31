package apikeys

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/markblandford/waymark/internal/db"
	"github.com/markblandford/waymark/internal/users"
)

func setup(t *testing.T) (*Store, *users.Store, *sql.DB) {
	t.Helper()
	d, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return NewStore(d), users.NewStore(d), d
}

func TestGenerate_Format(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for range 100 {
		k, err := Generate()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(k, "wm_") || len(k) != 3+43 || !WellFormed(k) {
			t.Fatalf("bad key %q", k)
		}
		if seen[k] {
			t.Fatal("duplicate key")
		}
		seen[k] = true
	}
	for _, bad := range []string{"", "wm_", "xx_" + strings.Repeat("A", 43), "wm_" + strings.Repeat("A", 42), "wm_" + strings.Repeat("!", 43)} {
		if WellFormed(bad) {
			t.Errorf("WellFormed(%q) = true", bad)
		}
	}
}

func TestStore_NoPlaintextKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	keys, us, d := setup(t)
	u, _ := us.Create(ctx, "me@example.com")
	plain, _, err := keys.Create(ctx, u.ID, "Laptop Firefox", ScopeFull)
	if err != nil {
		t.Fatal(err)
	}
	secret := strings.TrimPrefix(plain, Prefix)

	// Scan every column of every row for the key or its random part.
	rows, err := d.Query("SELECT * FROM api_keys")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		rows.Scan(ptrs...)
		for i, v := range vals {
			var b []byte
			switch x := v.(type) {
			case string:
				b = []byte(x)
			case []byte:
				b = x
			}
			if bytes.Contains(b, []byte(secret)) {
				t.Errorf("column %s contains the key", cols[i])
			}
		}
	}
}

func TestCreate_NameRequired(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	keys, us, _ := setup(t)
	u, _ := us.Create(ctx, "me@example.com")
	for _, name := range []string{"", "   ", strings.Repeat("x", 101)} {
		if _, _, err := keys.Create(ctx, u.ID, name, ScopeFull); !errors.Is(err, ErrInvalidName) {
			t.Errorf("name %q: got %v", name, err)
		}
	}
	if l, _ := keys.List(ctx, u.ID); len(l) != 0 {
		t.Errorf("created %d keys", len(l))
	}
}

func TestStore_LastUsedThrottled(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	keys, us, _ := setup(t)
	clock := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	keys.SetClock(func() time.Time { return clock })
	u, _ := us.Create(ctx, "me@example.com")
	plain, _, _ := keys.Create(ctx, u.ID, "k", ScopeFull)

	lastUsed := func() time.Time {
		l, _ := keys.List(ctx, u.ID)
		return l[0].LastUsedAt
	}
	if !lastUsed().IsZero() {
		t.Fatal("new key already used")
	}

	keys.Authenticate(ctx, plain)
	if got := lastUsed(); !got.Equal(clock) {
		t.Fatalf("first use: %v", got)
	}
	first := clock

	clock = clock.Add(30 * time.Second)
	keys.Authenticate(ctx, plain)
	if got := lastUsed(); !got.Equal(first) {
		t.Errorf("within a minute it should not change: %v", got)
	}

	clock = clock.Add(31 * time.Second)
	keys.Authenticate(ctx, plain)
	if got := lastUsed(); !got.Equal(clock) {
		t.Errorf("after a minute: %v, want %v", got, clock)
	}
}

func TestRevoke_OtherOwnerNoRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	keys, us, _ := setup(t)
	a, _ := us.Create(ctx, "a@example.com")
	b, _ := us.Create(ctx, "b@example.com")
	bPlain, bKey, _ := keys.Create(ctx, b.ID, "B's key", ScopeFull)

	if err := keys.Revoke(ctx, a.ID, bKey.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
	if _, _, _, err := keys.Authenticate(ctx, bPlain); err != nil {
		t.Errorf("B's key stopped working: %v", err)
	}
	if l, _ := keys.List(ctx, a.ID); len(l) != 0 {
		t.Errorf("A sees %d keys", len(l))
	}
}

func TestAuthenticate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	keys, us, _ := setup(t)
	us.Bootstrap(ctx, "admin@example.com")
	u, _ := us.Create(ctx, "me@example.com")
	plain, k, _ := keys.Create(ctx, u.ID, "k", ScopeFull)

	got, gotKey, _, err := keys.Authenticate(ctx, plain)
	if err != nil || got.ID != u.ID || got.Email != "me@example.com" || gotKey != k.ID {
		t.Fatalf("valid key: %+v, %v", got, err)
	}

	other, _ := Generate()
	for _, bad := range []string{"", "nope", other} {
		if _, _, _, err := keys.Authenticate(ctx, bad); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("%q: got %v", bad, err)
		}
	}

	keys.Revoke(ctx, u.ID, k.ID)
	if _, _, _, err := keys.Authenticate(ctx, plain); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("revoked: got %v", err)
	}
}

func TestScope(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	keys, us, _ := setup(t)
	us.Bootstrap(ctx, "admin@example.com")
	u, _ := us.Create(ctx, "me@example.com")
	fullPlain, full, err := keys.Create(ctx, u.ID, "Laptop", ScopeFull)
	if err != nil || full.Scope != ScopeFull {
		t.Fatalf("full: %+v %v", full, err)
	}
	inboxPlain, inbox, err := keys.Create(ctx, u.ID, "iPhone", ScopeInbox)
	if err != nil || inbox.Scope != ScopeInbox {
		t.Fatalf("inbox: %+v %v", inbox, err)
	}
	for _, bad := range []Scope{"", "admin", "FULL"} {
		if _, _, err := keys.Create(ctx, u.ID, "x", bad); !errors.Is(err, ErrInvalidScope) {
			t.Errorf("scope %q: %v", bad, err)
		}
	}
	list, _ := keys.List(ctx, u.ID)
	got := map[string]Scope{}
	for _, k := range list {
		got[k.Name] = k.Scope
	}
	if got["Laptop"] != ScopeFull || got["iPhone"] != ScopeInbox || len(list) != 2 {
		t.Errorf("list %+v", list)
	}
	if _, _, s, err := keys.Authenticate(ctx, fullPlain); err != nil || s != ScopeFull {
		t.Errorf("authenticate full: %q %v", s, err)
	}
	if _, _, s, err := keys.Authenticate(ctx, inboxPlain); err != nil || s != ScopeInbox {
		t.Errorf("authenticate inbox: %q %v", s, err)
	}
}
