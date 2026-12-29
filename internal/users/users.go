// Package users stores WayMark users and enforces the rules about them
// (email validation, uniqueness, at least one enabled admin). The admin page
// and the recovery CLI both go through this package, so they share the rules.
package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

// Sentinel errors. Callers compare with errors.Is, which also matches when
// the error has been wrapped with extra context via fmt.Errorf("...: %w", err).
var (
	ErrInvalidEmail = errors.New("invalid email address")
	ErrExists       = errors.New("a user with that email already exists")
	ErrNotFound     = errors.New("user not found")
	ErrLastAdmin    = errors.New("at least one enabled admin is required")
	ErrDisabled     = errors.New("cannot grant admin to a disabled user; enable them first")
	ErrNoAdmin      = errors.New("no enabled admin exists: set WAYMARK_ADMIN_EMAIL or create one with 'waymark user add' and 'waymark user grant-admin'")
)

// User is a WayMark account.
type User struct {
	ID        int64
	Email     string
	IsAdmin   bool
	Disabled  bool
	CreatedAt time.Time
}

// Store reads and writes users. The zero value is not usable; use NewStore.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// NewStore returns a Store backed by db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db, now: time.Now}
}

// NormalizeEmail validates a bare email address and returns it lowercased.
// Display names ("Me <me@example.com>") are rejected: we want the address only.
func NormalizeEmail(s string) (string, error) {
	s = strings.TrimSpace(s)
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || a.Name != "" {
		return "", fmt.Errorf("%w: %q", ErrInvalidEmail, s)
	}
	return strings.ToLower(s), nil
}

const userCols = "id, email, is_admin, disabled_at IS NOT NULL, created_at"

// scanner is satisfied by both *sql.Row and *sql.Rows.
type scanner interface{ Scan(dest ...any) error }

func scanUser(s scanner) (User, error) {
	var u User
	var created string
	if err := s.Scan(&u.ID, &u.Email, &u.IsAdmin, &u.Disabled, &created); err != nil {
		return User{}, err
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return u, nil
}

func (s *Store) stamp() string { return s.now().UTC().Format(time.RFC3339) }

// Create adds an enabled, non-admin user.
func (s *Store) Create(ctx context.Context, email string) (User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	row := s.db.QueryRowContext(ctx,
		`INSERT INTO users (email, created_at) VALUES (?, ?)
		 ON CONFLICT (email) DO NOTHING
		 RETURNING `+userCols, email, s.stamp())
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrExists
	}
	return u, err
}

// ByEmail finds a user by email, ignoring case.
func (s *Store) ByEmail(ctx context.Context, email string) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx,
		"SELECT "+userCols+" FROM users WHERE email = ?", strings.ToLower(strings.TrimSpace(email))))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// ByID finds a user by internal ID.
func (s *Store) ByID(ctx context.Context, id int64) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userCols+" FROM users WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// List returns all users ordered by email.
func (s *Store) List(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+userCols+" FROM users ORDER BY email")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SetAdmin grants or removes admin rights. Granting requires an enabled user;
// removing is refused if it would leave no enabled admin.
func (s *Store) SetAdmin(ctx context.Context, id int64, admin bool) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		u, err := scanUser(tx.QueryRowContext(ctx, "SELECT "+userCols+" FROM users WHERE id = ?", id))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if admin && u.Disabled {
			return ErrDisabled
		}
		if !admin {
			if err := requireOtherAdmin(ctx, tx, u); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, "UPDATE users SET is_admin = ? WHERE id = ?", admin, id)
		return err
	})
}

// Disable disables a user and revokes all of their device API keys in the
// same transaction. Their other data is kept. Refused for the last enabled admin.
func (s *Store) Disable(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		u, err := scanUser(tx.QueryRowContext(ctx, "SELECT "+userCols+" FROM users WHERE id = ?", id))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if u.Disabled {
			return nil
		}
		if err := requireOtherAdmin(ctx, tx, u); err != nil {
			return err
		}
		now := s.stamp()
		if _, err := tx.ExecContext(ctx, "UPDATE users SET disabled_at = ? WHERE id = ?", now, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			"UPDATE api_keys SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL", now, id)
		return err
	})
}

// Enable re-enables a user. Keys revoked when they were disabled stay revoked.
func (s *Store) Enable(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "UPDATE users SET disabled_at = NULL WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Bootstrap runs at startup. If adminEmail is set, it ensures that user exists,
// is enabled and is an admin; it never demotes or disables anyone else.
// It then fails with ErrNoAdmin if there is still no enabled admin.
func (s *Store) Bootstrap(ctx context.Context, adminEmail string) error {
	if strings.TrimSpace(adminEmail) != "" {
		email, err := NormalizeEmail(adminEmail)
		if err != nil {
			return fmt.Errorf("WAYMARK_ADMIN_EMAIL: %w", err)
		}
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO users (email, is_admin, created_at) VALUES (?, 1, ?)
			 ON CONFLICT (email) DO UPDATE SET is_admin = 1, disabled_at = NULL`,
			email, s.stamp())
		if err != nil {
			return fmt.Errorf("bootstrap admin: %w", err)
		}
	}
	n, err := countEnabledAdmins(ctx, s.db)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoAdmin
	}
	return nil
}

// querier is satisfied by both *sql.DB and *sql.Tx.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func countEnabledAdmins(ctx context.Context, q querier) (int, error) {
	var n int
	err := q.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM users WHERE is_admin = 1 AND disabled_at IS NULL").Scan(&n)
	return n, err
}

// requireOtherAdmin refuses if u is currently the only enabled admin.
func requireOtherAdmin(ctx context.Context, tx *sql.Tx, u User) error {
	if !u.IsAdmin || u.Disabled {
		return nil
	}
	n, err := countEnabledAdmins(ctx, tx)
	if err != nil {
		return err
	}
	if n <= 1 {
		return ErrLastAdmin
	}
	return nil
}

func (s *Store) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
