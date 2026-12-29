package users

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/markblandford/waymark/internal/db"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	d, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	// t.Cleanup runs after the test (and its subtests) finish.
	t.Cleanup(func() { d.Close() })
	return NewStore(d)
}

func mustCreate(t *testing.T, s *Store, email string, admin bool) User {
	t.Helper()
	ctx := context.Background()
	u, err := s.Create(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if admin {
		if err := s.SetAdmin(ctx, u.ID, true); err != nil {
			t.Fatal(err)
		}
		u.IsAdmin = true
	}
	return u
}

func TestCreate_EmailUniqueIgnoresCase(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	u := mustCreate(t, s, "me@example.com", false)
	if u.Email != "me@example.com" || u.IsAdmin || u.Disabled {
		t.Errorf("new user: %+v", u)
	}

	_, err := s.Create(context.Background(), "Me@Example.com")
	if !errors.Is(err, ErrExists) {
		t.Fatalf("got %v, want ErrExists", err)
	}
	all, _ := s.List(context.Background())
	if len(all) != 1 {
		t.Errorf("got %d users, want 1", len(all))
	}
}

func TestCreate_StoresLowercase(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	u := mustCreate(t, s, "Friend@Example.COM", false)
	if u.Email != "friend@example.com" {
		t.Errorf("got %q", u.Email)
	}
	if _, err := s.ByEmail(context.Background(), "FRIEND@example.com"); err != nil {
		t.Errorf("lookup ignoring case: %v", err)
	}
}

func TestCreate_RejectsInvalidEmail(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	for _, in := range []string{"not-an-email", "", "a@", "Me <me@example.com>", "me@example.com, you@example.com"} {
		if _, err := s.Create(context.Background(), in); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("Create(%q) = %v, want ErrInvalidEmail", in, err)
		}
	}
	all, _ := s.List(context.Background())
	if len(all) != 0 {
		t.Errorf("got %d users, want 0", len(all))
	}
}

func TestSetAdmin_RefusesLastAdmin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newStore(t)
	me := mustCreate(t, s, "me@example.com", true)

	if err := s.SetAdmin(ctx, me.ID, false); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("got %v, want ErrLastAdmin", err)
	}
	// With a second enabled admin, demotion is allowed.
	mustCreate(t, s, "other@example.com", true)
	if err := s.SetAdmin(ctx, me.ID, false); err != nil {
		t.Fatalf("demote with another admin: %v", err)
	}
}

func TestSetAdmin_DisabledOtherAdminDoesNotCount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newStore(t)
	me := mustCreate(t, s, "me@example.com", true)
	other := mustCreate(t, s, "other@example.com", true)
	if err := s.Disable(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAdmin(ctx, me.ID, false); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("got %v, want ErrLastAdmin", err)
	}
}

func TestDisable_RefusesLastAdmin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newStore(t)
	me := mustCreate(t, s, "me@example.com", true)

	if err := s.Disable(ctx, me.ID); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("got %v, want ErrLastAdmin", err)
	}
	u, _ := s.ByID(ctx, me.ID)
	if u.Disabled {
		t.Error("last admin was disabled")
	}
}

func TestDisable_RevokesKeysKeepsUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newStore(t)
	mustCreate(t, s, "me@example.com", true)
	friend := mustCreate(t, s, "friend@example.com", false)
	for i, h := range []string{"aa", "bb"} {
		_, err := s.db.Exec(`INSERT INTO api_keys (user_id, name, hash, prefix, created_at)
			VALUES (?, ?, ?, 'p', '2026-01-01T00:00:00Z')`, friend.ID, i, h)
		if err != nil {
			t.Fatal(err)
		}
	}

	if err := s.Disable(ctx, friend.ID); err != nil {
		t.Fatal(err)
	}
	u, err := s.ByID(ctx, friend.ID)
	if err != nil || !u.Disabled {
		t.Fatalf("user after disable: %+v, %v", u, err)
	}
	var active int
	s.db.QueryRow("SELECT COUNT(*) FROM api_keys WHERE user_id = ? AND revoked_at IS NULL", friend.ID).Scan(&active)
	if active != 0 {
		t.Errorf("%d keys still active", active)
	}

	// Re-enabling keeps the keys revoked.
	if err := s.Enable(ctx, friend.ID); err != nil {
		t.Fatal(err)
	}
	s.db.QueryRow("SELECT COUNT(*) FROM api_keys WHERE user_id = ? AND revoked_at IS NULL", friend.ID).Scan(&active)
	if active != 0 {
		t.Errorf("re-enable restored %d keys", active)
	}
}

func TestBootstrap_CreatesAdmin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newStore(t)
	if err := s.Bootstrap(ctx, "Me@Example.com"); err != nil {
		t.Fatal(err)
	}
	u, err := s.ByEmail(ctx, "me@example.com")
	if err != nil || !u.IsAdmin || u.Disabled {
		t.Fatalf("got %+v, %v", u, err)
	}
}

func TestBootstrap_Idempotent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newStore(t)
	if err := s.Bootstrap(ctx, "me@example.com"); err != nil {
		t.Fatal(err)
	}
	before, _ := s.List(ctx)
	if err := s.Bootstrap(ctx, "me@example.com"); err != nil {
		t.Fatal(err)
	}
	after, _ := s.List(ctx)
	if len(before) != 1 || len(after) != 1 || before[0] != after[0] {
		t.Errorf("before %+v, after %+v", before, after)
	}
}

func TestBootstrap_NewEmailKeepsOldAdmin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newStore(t)
	s.Bootstrap(ctx, "me@example.com")
	if err := s.Bootstrap(ctx, "other@example.com"); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"me@example.com", "other@example.com"} {
		u, err := s.ByEmail(ctx, e)
		if err != nil || !u.IsAdmin {
			t.Errorf("%s: %+v, %v", e, u, err)
		}
	}
}

func TestBootstrap_ReenablesDisabledEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newStore(t)
	mustCreate(t, s, "admin@example.com", true)
	me := mustCreate(t, s, "me@example.com", false)
	if err := s.Disable(ctx, me.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Bootstrap(ctx, "me@example.com"); err != nil {
		t.Fatal(err)
	}
	u, _ := s.ByID(ctx, me.ID)
	if !u.IsAdmin || u.Disabled {
		t.Errorf("got %+v", u)
	}
}

func TestBootstrap_NoAdminNoEmailFails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newStore(t)
	if err := s.Bootstrap(ctx, ""); !errors.Is(err, ErrNoAdmin) {
		t.Fatalf("empty DB: got %v, want ErrNoAdmin", err)
	}
	// An existing enabled admin satisfies the check without the setting.
	mustCreate(t, s, "me@example.com", true)
	if err := s.Bootstrap(ctx, ""); err != nil {
		t.Fatalf("with admin: %v", err)
	}
}

func TestBootstrap_InvalidEmail(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	if err := s.Bootstrap(context.Background(), "not-an-email"); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("got %v", err)
	}
}
