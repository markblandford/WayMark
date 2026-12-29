package db

import (
	"context"
	"path/filepath"
	"testing"
)

func tables(t *testing.T, path string) map[string]bool {
	t.Helper()
	ctx := context.Background()
	d, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	rows, err := d.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		got[n] = true
	}
	return got
}

func TestMigrate_FreshDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.db")
	got := tables(t, path)
	for _, want := range []string{"users", "api_keys", "tree_versions"} {
		if !got[want] {
			t.Errorf("table %s missing", want)
		}
	}
}

func TestMigrate_Idempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.db")
	tables(t, path)
	// Opening again must not re-run migrations (CREATE TABLE would fail).
	tables(t, path)

	d, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var v int
	if err := d.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v != 3 {
		t.Errorf("user_version = %d, want 3", v)
	}
}

func TestOpen_ForeignKeysEnforced(t *testing.T) {
	d, err := Open(context.Background(), filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	_, err = d.Exec(`INSERT INTO api_keys (user_id, name, hash, prefix, created_at) VALUES (999, 'x', x'00', 'p', 'now')`)
	if err == nil {
		t.Fatal("expected a foreign key violation")
	}
}
