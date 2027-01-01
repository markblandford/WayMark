// Package db opens the SQLite database and applies schema migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" driver with database/sql
)

// The //go:embed directive compiles the migration files into the binary, so
// the single static binary carries its own schema.
//
//go:embed migrations/*.sql
var migrationFS embed.FS

// Open opens (creating if needed) the database file at path and applies all
// pending migrations.
//
// Pragmas are set in the DSN so they apply to every pooled connection:
//   - foreign_keys: enforce REFERENCES constraints (off by default in SQLite)
//   - journal_mode=WAL: lets the recovery CLI and the server use the file together
//   - busy_timeout: wait instead of failing immediately when the file is locked
//
// _txlock=immediate makes every transaction take the write lock at BEGIN, so
// read-then-write checks (such as "is this the last admin?") cannot race.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Set("_txlock", "immediate")
	dsn := "file:" + path + "?" + q.Encode()

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	if err := Migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	if err := incrementalVacuum(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// incrementalVacuum makes sure the database uses incremental vacuuming, so
// space freed by history pruning can be returned to the disk (PRAGMA
// incremental_vacuum, run by tree.Pruner). Switching an existing database
// needs one full VACUUM, which rewrites the file: it happens once, at the
// first start after upgrading. A new, empty database switches instantly.
func incrementalVacuum(ctx context.Context, db *sql.DB) error {
	var mode int
	if err := db.QueryRowContext(ctx, "PRAGMA auto_vacuum").Scan(&mode); err != nil {
		return fmt.Errorf("read auto_vacuum: %w", err)
	}
	if mode == 2 {
		return nil
	}
	slog.Info("converting the database to incremental vacuuming; this happens once and may take a few seconds")
	// One connection for both statements: the mode only takes effect through
	// a VACUUM on the same database.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "PRAGMA auto_vacuum = INCREMENTAL"); err != nil {
		return fmt.Errorf("set auto_vacuum: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "VACUUM"); err != nil {
		return fmt.Errorf("vacuum (converting to incremental vacuuming): %w", err)
	}
	return nil
}

// Migrate applies every migration whose number is above PRAGMA user_version,
// each in its own transaction, and bumps user_version as it goes.
// Files are named NNNN_description.sql.
func Migrate(ctx context.Context, db *sql.DB) error {
	return migrateTo(ctx, db, -1)
}

// migrateTo applies migrations up to and including number upTo (-1 for all).
// Tests use it to stop at an older schema.
func migrateTo(ctx context.Context, db *sql.DB, upTo int) error {
	names, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)

	var current int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}

	for _, name := range names {
		base := strings.TrimPrefix(name, "migrations/")
		num, err := strconv.Atoi(strings.SplitN(base, "_", 2)[0])
		if err != nil {
			return fmt.Errorf("migration %s: name must start with a number", base)
		}
		if num <= current {
			continue
		}
		if upTo >= 0 && num > upTo {
			break
		}
		body, err := migrationFS.ReadFile(name)
		if err != nil {
			return err
		}
		if err := apply(ctx, db, num, string(body)); err != nil {
			return fmt.Errorf("migration %s: %w", base, err)
		}
		current = num
	}
	return nil
}

func apply(ctx context.Context, db *sql.DB, num int, body string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback after a successful Commit is a no-op, so deferring it is the
	// idiomatic way to guarantee cleanup on every error path.
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, body); err != nil {
		return err
	}
	// PRAGMA does not accept bound parameters; num comes from our own file name.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", num)); err != nil {
		return err
	}
	return tx.Commit()
}
