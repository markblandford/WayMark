package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"regexp"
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
	for _, want := range []string{"users", "api_keys", "tree_versions", "tree_snapshots", "pages", "page_locations", "tags", "page_tags", "page_sync", "page_fetch", "favicons", "page_search", "ignored_sites", "page_captures"} {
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
	if v != 17 {
		t.Errorf("user_version = %d, want 17", v)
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

// openAt opens a fresh database migrated only up to schema version n.
func openAt(t *testing.T, n int) *sql.DB {
	t.Helper()
	q := "file:" + filepath.Join(t.TempDir(), "w.db") + "?_pragma=foreign_keys(1)&_txlock=immediate"
	d, err := sql.Open("sqlite", q)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := migrateTo(context.Background(), d, n); err != nil {
		t.Fatal(err)
	}
	return d
}

func dumpVersions(t *testing.T, d *sql.DB) [][]any {
	t.Helper()
	rows, err := d.Query(`SELECT user_id, version, created_at, api_key_id, restored_from, hash, bookmarks, folders, tree_gz
		FROM tree_versions ORDER BY user_id, version`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][]any
	for rows.Next() {
		r := make([]any, 9)
		p := make([]any, 9)
		for i := range r {
			p[i] = &r[i]
		}
		if err := rows.Scan(p...); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func TestMigrate_0004KeepsVersions(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, 3)
	for _, q := range []string{
		`INSERT INTO users (id, email, created_at) VALUES (1, 'a@example.com', 't'), (2, 'b@example.com', 't')`,
		`INSERT INTO api_keys (id, user_id, name, hash, prefix, created_at) VALUES (10, 1, 'Laptop', x'01', 'p', 't')`,
		`INSERT INTO tree_versions (user_id, version, created_at, api_key_id, restored_from, hash, bookmarks, folders, tree_gz) VALUES
			(1, 1, '2026-01-01T00:00:00Z', 10, NULL, x'aa', 3, 1, x'1f8b01'),
			(1, 2, '2026-01-02T00:00:00Z', 10, NULL, x'bb', 4, 1, x'1f8b02'),
			(1, 3, '2026-01-03T00:00:00Z', NULL, 1, x'aa', 3, 1, x'1f8b01'),
			(2, 1, '2026-01-04T00:00:00Z', 10, NULL, x'cc', 0, 0, x'1f8b03')`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	before := dumpVersions(t, d)

	if err := migrateTo(ctx, d, 4); err != nil {
		t.Fatal(err)
	}
	if after := dumpVersions(t, d); !reflect.DeepEqual(before, after) {
		t.Fatalf("versions changed:\nbefore %v\nafter  %v", before, after)
	}
	var fromSnapshot sql.NullInt64
	d.QueryRow(`SELECT restored_from_snapshot FROM tree_versions WHERE user_id = 1 AND version = 3`).Scan(&fromSnapshot)
	if fromSnapshot.Valid {
		t.Error("existing rows gained a snapshot origin")
	}

	// The new rule: exactly one origin.
	if _, err := d.Exec(`INSERT INTO tree_versions (user_id, version, created_at, api_key_id, restored_from, hash, bookmarks, folders, tree_gz)
		VALUES (1, 4, 't', 10, 2, x'dd', 0, 0, x'00')`); err == nil {
		t.Error("a version with two origins was accepted")
	}
	if _, err := d.Exec(`INSERT INTO tree_versions (user_id, version, created_at, hash, bookmarks, folders, tree_gz)
		VALUES (1, 4, 't', x'dd', 0, 0, x'00')`); err == nil {
		t.Error("a version with no origin was accepted")
	}
}

func TestMigrate_0005KeepsVersions(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, 4)
	for _, q := range []string{
		`INSERT INTO users (id, email, created_at) VALUES (1, 'a@example.com', 't')`,
		`INSERT INTO api_keys (id, user_id, name, hash, prefix, created_at) VALUES (10, 1, 'Laptop', x'01', 'p', 't')`,
		`INSERT INTO tree_snapshots (id, user_id, created_at, api_key_id, reason, hash, bookmarks, folders, tree_gz)
			VALUES (5, 1, 't', 10, 'conflict', x'ee', 1, 0, x'1f8b09')`,
		`INSERT INTO tree_versions (user_id, version, created_at, api_key_id, restored_from, restored_from_snapshot, hash, bookmarks, folders, tree_gz) VALUES
			(1, 1, '2026-01-01T00:00:00Z', 10, NULL, NULL, x'aa', 3, 1, x'1f8b01'),
			(1, 2, '2026-01-02T00:00:00Z', NULL, 1, NULL, x'aa', 3, 1, x'1f8b01'),
			(1, 3, '2026-01-03T00:00:00Z', NULL, NULL, 5, x'ee', 1, 0, x'1f8b09')`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	before := dumpVersions(t, d)
	if err := migrateTo(ctx, d, 5); err != nil {
		t.Fatal(err)
	}
	if after := dumpVersions(t, d); !reflect.DeepEqual(before, after) {
		t.Fatalf("versions changed:\nbefore %v\nafter  %v", before, after)
	}

	ins := func(version int, key, via string) error {
		_, err := d.Exec(`INSERT INTO tree_versions (user_id, version, created_at, api_key_id, inbox_via, hash, bookmarks, folders, tree_gz)
			VALUES (1, ?, 't', `+key+`, `+via+`, x'dd', 0, 0, x'00')`, version)
		return err
	}
	if err := ins(4, "10", "'api'"); err != nil {
		t.Errorf("API Inbox save with a device refused: %v", err)
	}
	if err := ins(5, "NULL", "'web'"); err != nil {
		t.Errorf("web Inbox save refused: %v", err)
	}
	for name, c := range map[string][2]string{
		"api without device": {"NULL", "'api'"},
		"web with device":    {"10", "'web'"},
		"unknown via":        {"NULL", "'mail'"},
		"no origin":          {"NULL", "NULL"},
	} {
		if err := ins(9, c[0], c[1]); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := d.Exec(`INSERT INTO tree_versions (user_id, version, created_at, restored_from, inbox_via, hash, bookmarks, folders, tree_gz)
		VALUES (1, 9, 't', 1, 'web', x'dd', 0, 0, x'00')`); err == nil {
		t.Error("a restore that is also an Inbox save was accepted")
	}
}

func TestMigrate_0011RemovesTagOnlyPages(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, 10)
	for _, q := range []string{
		`INSERT INTO users (id, email, created_at) VALUES (1, 'a@example.com', 't')`,
		`INSERT INTO pages (id, user_id, url_key, rule_version, title, host, domain, bookmarked, notes, created_at, updated_at) VALUES
			(1, 1, 'https://noted.example/', 1, 'N', 'noted.example', 'noted.example', 0, 'a note', 't', 't'),
			(2, 1, 'https://tagged.example/', 1, 'T', 'tagged.example', 'tagged.example', 0, '', 't', 't'),
			(3, 1, 'https://bookmarked.example/', 1, 'B', 'bookmarked.example', 'bookmarked.example', 1, '', 't', 't')`,
		`INSERT INTO tags (id, user_id, name) VALUES (1, 1, 'go')`,
		`INSERT INTO page_tags (page_id, tag_id) VALUES (2, 1), (3, 1)`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateTo(ctx, d, 11); err != nil {
		t.Fatal(err)
	}
	var ids []int
	rows, _ := d.Query(`SELECT id FROM pages ORDER BY id`)
	for rows.Next() {
		var id int
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	if !reflect.DeepEqual(ids, []int{1, 3}) {
		t.Errorf("pages left %v, want the noted and the bookmarked one", ids)
	}
	var tagRows int
	d.QueryRow(`SELECT COUNT(*) FROM page_tags`).Scan(&tagRows)
	if tagRows != 1 {
		t.Errorf("%d page_tags rows left", tagRows)
	}
}

func TestMigrate_0014KeyScope(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, 13)
	for _, q := range []string{
		`INSERT INTO users (id, email, created_at) VALUES (1, 'a@example.com', 't')`,
		`INSERT INTO api_keys (id, user_id, name, hash, prefix, created_at) VALUES (1, 1, 'Laptop', x'01', 'wm_a', 't')`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateTo(ctx, d, 14); err != nil {
		t.Fatal(err)
	}
	var scope string
	if err := d.QueryRow(`SELECT scope FROM api_keys WHERE id = 1`).Scan(&scope); err != nil || scope != "full" {
		t.Errorf("existing key scope %q, %v; want full", scope, err)
	}
	if _, err := d.Exec(`INSERT INTO api_keys (user_id, name, hash, prefix, created_at, scope) VALUES (1, 'P', x'02', 'wm_b', 't', 'inbox')`); err != nil {
		t.Errorf("inbox scope refused: %v", err)
	}
	if _, err := d.Exec(`INSERT INTO api_keys (user_id, name, hash, prefix, created_at, scope) VALUES (1, 'X', x'03', 'wm_c', 't', 'admin')`); err == nil {
		t.Error("unknown scope accepted")
	}
}

func TestMigrate_0015VersionTags(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, 14)
	if _, err := d.Exec(`INSERT INTO users (id, email, created_at) VALUES (1, 'a@example.com', 't')`); err != nil {
		t.Fatal(err)
	}
	for v := 1; v <= 3; v++ {
		if _, err := d.Exec(`INSERT INTO tree_versions (user_id, version, created_at, inbox_via, hash, bookmarks, folders, tree_gz)
			VALUES (1, ?, 't', 'web', x'00', 0, 0, x'00')`, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateTo(ctx, d, 15); err != nil {
		t.Fatal(err)
	}
	rows, err := d.Query(`SELECT tag FROM tree_versions ORDER BY version`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var tag string
		rows.Scan(&tag)
		if !regexp.MustCompile(`^[0-9a-f]{12}$`).MatchString(tag) || seen[tag] {
			t.Errorf("tag %q", tag)
		}
		seen[tag] = true
	}
	if len(seen) != 3 {
		t.Errorf("%d tags", len(seen))
	}
}

func TestMigrate_0016Pruned(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, 15)
	if err := migrateTo(ctx, d, 16); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"tree_versions", "tree_snapshots"} {
		var n int
		if err := d.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = 'pruned_at'`, table).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s.pruned_at: %d %v", table, n, err)
		}
	}
}

func TestOpen_IncrementalVacuum(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "w.db")
	// An existing database made without incremental vacuuming.
	plain, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plain.Exec(`CREATE TABLE junk (b BLOB); INSERT INTO junk VALUES (randomblob(100000))`); err != nil {
		t.Fatal(err)
	}
	plain.Close()
	d, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var mode int
	if err := d.QueryRow("PRAGMA auto_vacuum").Scan(&mode); err != nil || mode != 2 {
		t.Fatalf("auto_vacuum = %d, %v; want 2 (incremental)", mode, err)
	}
	// Freed pages go back to the disk on incremental_vacuum.
	var before, after, free int
	d.QueryRow("PRAGMA page_count").Scan(&before)
	if _, err := d.Exec(`DELETE FROM junk`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`PRAGMA incremental_vacuum`); err != nil {
		t.Fatal(err)
	}
	d.QueryRow("PRAGMA page_count").Scan(&after)
	d.QueryRow("PRAGMA freelist_count").Scan(&free)
	if after >= before || free != 0 {
		t.Errorf("pages %d -> %d, %d still free", before, after, free)
	}
}

func TestMigrate_0017HistoryFiles(t *testing.T) {
	ctx := context.Background()
	d := openAt(t, 16)
	for _, q := range []string{
		`INSERT INTO users (id, email, created_at) VALUES (1, 'a@example.com', 't')`,
		`INSERT INTO api_keys (id, user_id, name, hash, prefix, created_at) VALUES (1, 1, 'Laptop', x'01', 'wm_a', 't')`,
		`INSERT INTO tree_versions (user_id, version, created_at, api_key_id, hash, bookmarks, folders, tree_gz, tag)
			VALUES (1, 1, 't1', 1, x'aa', 5, 2, x'01', 'tag1')`,
		`INSERT INTO tree_versions (user_id, version, created_at, inbox_via, hash, bookmarks, folders, tree_gz, tag, pruned_at)
			VALUES (1, 2, 't2', 'web', x'bb', 6, 2, x'', 'tag2', 'p')`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateTo(ctx, d, 17); err != nil {
		t.Fatal(err)
	}
	var key, tag, pruned string
	var bm int
	if err := d.QueryRow(`SELECT COALESCE(api_key_id, ''), tag, bookmarks FROM tree_versions WHERE version = 1`).Scan(&key, &tag, &bm); err != nil || key != "1" || tag != "tag1" || bm != 5 {
		t.Errorf("version 1: %q %q %d %v", key, tag, bm, err)
	}
	if err := d.QueryRow(`SELECT tag, pruned_at FROM tree_versions WHERE version = 2`).Scan(&tag, &pruned); err != nil || tag != "tag2" || pruned != "p" {
		t.Errorf("version 2: %q %q %v", tag, pruned, err)
	}
	ins := `INSERT INTO tree_versions (user_id, version, created_at, restored_from_file, restored_from, hash, bookmarks, folders, tree_gz, tag) VALUES (1, ?, 't', 'version 42 from X', ?, x'cc', 1, 0, x'01', 't')`
	if _, err := d.Exec(ins, 3, nil); err != nil {
		t.Errorf("restored from a file refused: %v", err)
	}
	if _, err := d.Exec(ins, 4, 1); err == nil {
		t.Error("two origins accepted")
	}
	if _, err := d.Exec(`INSERT INTO pending_restores (user_id, created_at, label, bookmarks, folders, tree_gz) VALUES (1, 't', 'l', 1, 0, x'01')`); err != nil {
		t.Errorf("pending_restores: %v", err)
	}
}
