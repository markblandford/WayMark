package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/markblandford/waymark/internal/db"
	"github.com/markblandford/waymark/internal/users"
)

// cli runs the command with WAYMARK_DB pointing at dbPath and returns the exit
// code and combined output.
func cli(t *testing.T, dbPath string, args ...string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	getenv := func(k string) string {
		if k == "WAYMARK_DB" {
			return dbPath
		}
		return ""
	}
	code := run(context.Background(), args, getenv, &out, &errOut)
	return code, out.String() + errOut.String()
}

func TestCLI_RecoverAdmin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.db")
	ctx := context.Background()

	// Setup: one admin whose email has changed and can no longer sign in.
	d, err := db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.NewStore(d).Bootstrap(ctx, "old@example.com"); err != nil {
		t.Fatal(err)
	}
	// Keep d open while the CLI runs, as a running server would (WAL mode).
	defer d.Close()

	if code, out := cli(t, path, "user", "add", "New@Example.com"); code != 0 {
		t.Fatalf("add: exit %d: %s", code, out)
	}
	code, out := cli(t, path, "user", "grant-admin", "new@example.com")
	if code != 0 || !strings.Contains(out, "new@example.com is now an admin") {
		t.Fatalf("grant-admin: exit %d: %s", code, out)
	}

	u, err := users.NewStore(d).ByEmail(ctx, "new@example.com")
	if err != nil || !u.IsAdmin || u.Disabled {
		t.Fatalf("recovered user: %+v, %v", u, err)
	}

	code, out = cli(t, path, "user", "list")
	if code != 0 || !strings.Contains(out, "new@example.com") || !strings.Contains(out, "old@example.com") {
		t.Fatalf("list: exit %d: %s", code, out)
	}
}

func TestCLI_AddInvalidEmail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.db")
	code, out := cli(t, path, "user", "add", "not-an-email")
	if code == 0 || !strings.Contains(out, "invalid email address") {
		t.Fatalf("exit %d: %s", code, out)
	}
	_, out = cli(t, path, "user", "list")
	if strings.Contains(out, "not-an-email") {
		t.Errorf("user was created: %s", out)
	}
}

func TestCLI_EnableAndUnknownUser(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.db")
	ctx := context.Background()
	d, err := db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := users.NewStore(d)
	s.Bootstrap(ctx, "admin@example.com")
	friend, _ := s.Create(ctx, "friend@example.com")
	s.Disable(ctx, friend.ID)

	if code, out := cli(t, path, "user", "enable", "friend@example.com"); code != 0 {
		t.Fatalf("enable: exit %d: %s", code, out)
	}
	if u, _ := s.ByID(ctx, friend.ID); u.Disabled {
		t.Error("still disabled")
	}
	if code, out := cli(t, path, "user", "enable", "nobody@example.com"); code == 0 || !strings.Contains(out, "no user") {
		t.Errorf("unknown user: exit %d: %s", code, out)
	}
}

func TestCLI_UsageErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.db")
	for _, args := range [][]string{{"user", "add"}, {"user", "frobnicate"}, {"nope"}} {
		if code, _ := cli(t, path, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}
