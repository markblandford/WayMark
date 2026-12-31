// Package apikeys issues and checks per-install device API keys for the
// extension API.
//
// A key is "wm_" followed by 32 random bytes in unpadded base64url (43
// characters). Only its SHA-256 hash is stored. A plain hash, not bcrypt or
// argon2, is enough: those slow down guessing of low-entropy passwords, and a
// 256-bit random key cannot be guessed.
package apikeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/markblandford/waymark/internal/users"
)

const (
	Prefix      = "wm_"
	randomBytes = 32
	encodedLen  = 43 // base64.RawURLEncoding.EncodedLen(32)
	shownPrefix = 8  // characters after "wm_" kept for display
	MaxNameLen  = 100

	// lastUsedResolution is how stale last_used_at may get before a request
	// updates it, which avoids a database write on every API call.
	lastUsedResolution = time.Minute
)

var (
	ErrInvalidName = errors.New("a key name is required (at most 100 characters)")
	ErrNotFound    = errors.New("key not found")
	// ErrInvalidKey covers every reason a presented key is refused. Callers
	// must not tell the client which check failed.
	ErrInvalidKey = errors.New("invalid API key")
	// ErrInvalidScope is a scope other than ScopeFull or ScopeInbox.
	ErrInvalidScope = errors.New("choose Full or Inbox only")
)

// Scope is what a key may do. It's chosen when the key is created and never
// changes.
type Scope string

const (
	// ScopeFull is for the browser extension: sync, search, pages.
	ScopeFull Scope = "full"
	// ScopeInbox is for a phone Shortcut: it may only save to the Inbox
	// (enforced by internal/web's inboxOnly allow-list).
	ScopeInbox Scope = "inbox"
)

// Key is a stored key's metadata. The key itself is never stored.
type Key struct {
	ID         int64
	UserID     int64
	Name       string
	Prefix     string // e.g. "wm_AbCdEfGh…" for display
	CreatedAt  time.Time
	LastUsedAt time.Time // zero if never used
	Scope      Scope
}

// Generate returns a new random key.
func Generate() (string, error) {
	b := make([]byte, randomBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return Prefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// WellFormed reports whether s looks like a key we could have issued.
func WellFormed(s string) bool {
	rest, ok := strings.CutPrefix(s, Prefix)
	if !ok || len(rest) != encodedLen {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(rest)
	return err == nil
}

// Hash returns the stored form of a key.
func Hash(key string) []byte {
	sum := sha256.Sum256([]byte(key))
	return sum[:]
}

// Store reads and writes keys.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// NewStore returns a Store backed by db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db, now: time.Now}
}

// SetClock replaces the store's clock; for tests.
func (s *Store) SetClock(now func() time.Time) { s.now = now }

func (s *Store) stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// Create issues a key for userID. The returned string is the only time the
// full key exists outside the client.
func (s *Store) Create(ctx context.Context, userID int64, name string, scope Scope) (string, Key, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > MaxNameLen {
		return "", Key{}, ErrInvalidName
	}
	if scope != ScopeFull && scope != ScopeInbox {
		return "", Key{}, ErrInvalidScope
	}
	plain, err := Generate()
	if err != nil {
		return "", Key{}, err
	}
	now := s.now()
	k := Key{
		UserID:    userID,
		Name:      name,
		Prefix:    plain[:len(Prefix)+shownPrefix],
		CreatedAt: now.UTC().Truncate(time.Second),
		Scope:     scope,
	}
	err = s.db.QueryRowContext(ctx,
		`INSERT INTO api_keys (user_id, name, hash, prefix, created_at, scope)
		 VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		userID, k.Name, Hash(plain), k.Prefix, s.stamp(now), string(scope)).Scan(&k.ID)
	if err != nil {
		return "", Key{}, err
	}
	return plain, k, nil
}

// List returns userID's active (unrevoked) keys, newest first.
func (s *Store) List(ctx context.Context, userID int64) ([]Key, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, name, prefix, created_at, COALESCE(last_used_at, ''), scope
		 FROM api_keys WHERE user_id = ? AND revoked_at IS NULL
		 ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Key
	for rows.Next() {
		var k Key
		var created, used string
		if err := rows.Scan(&k.ID, &k.UserID, &k.Name, &k.Prefix, &created, &used, &k.Scope); err != nil {
			return nil, err
		}
		k.CreatedAt, _ = time.Parse(time.RFC3339, created)
		k.LastUsedAt, _ = time.Parse(time.RFC3339, used) // zero if empty
		out = append(out, k)
	}
	return out, rows.Err()
}

// Revoke revokes one of userID's keys. A key that doesn't exist, is already
// revoked, or belongs to someone else all give ErrNotFound, so callers can't
// learn whether another user's key ID exists.
func (s *Store) Revoke(ctx context.Context, userID, keyID int64) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE api_keys SET revoked_at = ?
		 WHERE id = ? AND user_id = ? AND revoked_at IS NULL`,
		s.stamp(s.now()), keyID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Authenticate returns the owner of an active key whose owner is enabled,
// plus the key's ID and scope, and records the use. Any failure is ErrInvalidKey (or a
// database error).
func (s *Store) Authenticate(ctx context.Context, key string) (users.User, int64, Scope, error) {
	if !WellFormed(key) {
		return users.User{}, 0, "", ErrInvalidKey
	}
	var u users.User
	var keyID int64
	var scope Scope
	err := s.db.QueryRowContext(ctx,
		`SELECT k.id, k.scope, u.id, u.email, u.is_admin
		 FROM api_keys k JOIN users u ON u.id = k.user_id
		 WHERE k.hash = ? AND k.revoked_at IS NULL AND u.disabled_at IS NULL`,
		Hash(key)).Scan(&keyID, &scope, &u.ID, &u.Email, &u.IsAdmin)
	if errors.Is(err, sql.ErrNoRows) {
		return users.User{}, 0, "", ErrInvalidKey
	}
	if err != nil {
		return users.User{}, 0, "", err
	}

	// Only write if the stored time is older than the resolution. RFC 3339
	// UTC strings sort in time order, so a string comparison is correct.
	now := s.now()
	_, err = s.db.ExecContext(ctx,
		`UPDATE api_keys SET last_used_at = ?
		 WHERE id = ? AND (last_used_at IS NULL OR last_used_at <= ?)`,
		s.stamp(now), keyID, s.stamp(now.Add(-lastUsedResolution)))
	if err != nil {
		return users.User{}, 0, "", err
	}
	return u, keyID, scope, nil
}
