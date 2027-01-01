package tree

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/markblandford/waymark/internal/pages"
)

// ErrNotFound means the user has no such version.
var ErrNotFound = errors.New("tree version not found")

// StaleError means a push was based on a version that is no longer current.
// Use errors.As to get the current version number.
type StaleError struct {
	Current    int64
	CurrentTag string // the current version's tag ("" for version 0)
}

func (e *StaleError) Error() string {
	return fmt.Sprintf("stale base: current version is %d", e.Current)
}

// Version describes one stored version, without its tree.
type Version struct {
	Number       int64
	CreatedAt    time.Time
	DeviceName   string // set for pushes, even if the key was later revoked
	RestoredFrom int64  // set for restores of a version
	// Set for restores of a snapshot, with the device that saved the snapshot.
	RestoredFromSnapshot int64
	SnapshotDevice       string
	// Set for restores of an uploaded file: its description, such as
	// "version 42 from Laptop Chrome, 3 Mar 2027".
	RestoredFromFile string
	// Set for Inbox saves: "api" (DeviceName is the device) or "web".
	InboxVia  string
	Bookmarks int
	Folders   int
	Current   bool
}

// Store reads and writes tree versions.
type Store struct {
	db  *sql.DB
	now func() time.Time
	// OnVersion, if set, is called after a new version is committed (the
	// page fetcher uses it to wake up). It must not block.
	OnVersion func()
}

// committed reports a new version to OnVersion.
func (s *Store) committed(changed bool, err error) {
	if err == nil && changed && s.OnVersion != nil {
		s.OnVersion()
	}
}

// ID identifies a version: its number and random tag. After a database is
// restored from a backup, later numbers are created again with new tags, so
// the number alone can't tell two versions apart. Version 0 (no versions)
// has an empty tag.
type ID struct {
	Version int64
	Tag     string
}

// String is "N.tag", or "0" for no versions.
func (id ID) String() string {
	if id.Version == 0 {
		return "0"
	}
	return strconv.FormatInt(id.Version, 10) + "." + id.Tag
}

// newTag returns 12 random lowercase hex characters.
func newTag() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// latestID returns the user's newest version's identity (zero if none).
func latestID(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, userID int64) (ID, error) {
	var id ID
	err := q.QueryRowContext(ctx,
		`SELECT version, tag FROM tree_versions WHERE user_id = ? ORDER BY version DESC LIMIT 1`,
		userID).Scan(&id.Version, &id.Tag)
	if errors.Is(err, sql.ErrNoRows) {
		return ID{}, nil
	}
	return id, err
}

// CurrentID returns the identity of the user's current version, zero if none.
func (s *Store) CurrentID(ctx context.Context, userID int64) (ID, error) {
	return latestID(ctx, s.db, userID)
}

// CurrentTagged returns the current version's identity and tree, read in one
// transaction so they match.
func (s *Store) CurrentTagged(ctx context.Context, userID int64) (ID, Roots, error) {
	var id ID
	var roots Roots
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if id, err = latestID(ctx, tx, userID); err != nil || id.Version == 0 {
			return err
		}
		var gz []byte
		if err := tx.QueryRowContext(ctx, `SELECT tree_gz FROM tree_versions WHERE user_id = ? AND version = ?`,
			userID, id.Version).Scan(&gz); err != nil {
			return err
		}
		raw, err := gunzip(gz)
		if err != nil {
			return fmt.Errorf("version %d: %w", id.Version, err)
		}
		roots, err = Decode(raw)
		return err
	})
	return id, roots, err
}

// Known reports whether the user's history has the version id, with that
// tag. Version 0 is always known: it's where every history starts.
func (s *Store) Known(ctx context.Context, userID int64, id ID) (bool, error) {
	if id.Version == 0 {
		return true, nil
	}
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM tree_versions WHERE user_id = ? AND version = ? AND tag = ?`,
		userID, id.Version, id.Tag).Scan(&n)
	return n > 0, err
}

// NewStore returns a Store backed by db.
func NewStore(db *sql.DB) *Store { return &Store{db: db, now: time.Now} }

// latest returns the user's newest version number and hash (0, nil if none).
// q is a *sql.DB or *sql.Tx.
func latest(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, userID int64) (int64, []byte, error) {
	var v int64
	var h []byte
	err := q.QueryRowContext(ctx,
		`SELECT version, hash FROM tree_versions WHERE user_id = ? ORDER BY version DESC LIMIT 1`,
		userID).Scan(&v, &h)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, nil
	}
	return v, h, err
}

// CurrentVersion returns the user's current version number, 0 if none. It is
// cheap: it never touches the stored tree.
func (s *Store) CurrentVersion(ctx context.Context, userID int64) (int64, error) {
	v, _, err := latest(ctx, s.db, userID)
	return v, err
}

// Current returns the user's current version and tree. A user with no
// versions gets version 0 and empty roots.
func (s *Store) Current(ctx context.Context, userID int64) (int64, Roots, error) {
	v, err := s.CurrentVersion(ctx, userID)
	if err != nil || v == 0 {
		return 0, Roots{}, err
	}
	r, err := s.Get(ctx, userID, v)
	return v, r, err
}

// Get returns one of the user's versions.
func (s *Store) Get(ctx context.Context, userID, version int64) (Roots, error) {
	var gz []byte
	var pruned bool
	err := s.db.QueryRowContext(ctx,
		`SELECT tree_gz, pruned_at IS NOT NULL FROM tree_versions WHERE user_id = ? AND version = ?`,
		userID, version).Scan(&gz, &pruned)
	if errors.Is(err, sql.ErrNoRows) {
		return Roots{}, ErrNotFound
	}
	if err != nil {
		return Roots{}, err
	}
	if pruned {
		return Roots{}, ErrPruned
	}
	raw, err := gunzip(gz)
	if err != nil {
		return Roots{}, fmt.Errorf("version %d: %w", version, err)
	}
	return Decode(raw)
}

// Push stores roots as the user's next version if base is the current
// version (or base is absent/0 and the user has no versions). An identical
// tree creates nothing and returns changed == false. A stale base returns
// *StaleError. roots must already be validated.
func (s *Store) Push(ctx context.Context, userID, keyID int64, base *int64, roots Roots) (version int64, changed bool, err error) {
	id, changed, err := s.PushTagged(ctx, userID, keyID, base, "", roots)
	return id.Version, changed, err
}

// PushTagged is Push with the base's tag. With a baseTag, the base must be
// the current version's number and tag; without one, only the number is
// checked (older extensions). It returns the resulting current identity.
func (s *Store) PushTagged(ctx context.Context, userID, keyID int64, base *int64, baseTag string, roots Roots) (id ID, changed bool, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		cur, curHash, err := latest(ctx, tx, userID)
		if err != nil {
			return err
		}
		curID, err := latestID(ctx, tx, userID)
		if err != nil {
			return err
		}
		ok := (base == nil && cur == 0) || (base != nil && *base == cur && (baseTag == "" || baseTag == curID.Tag))
		if !ok {
			return &StaleError{Current: cur, CurrentTag: curID.Tag}
		}
		if _, changed, err = s.insert(ctx, tx, userID, cur, curHash, roots, origin{keyID: keyID}); err != nil {
			return err
		}
		id, err = latestID(ctx, tx, userID)
		return err
	})
	s.committed(changed, err)
	return id, changed, err
}

// Restore makes a copy of one of the user's versions the new current
// version. Restoring a tree identical to the current one changes nothing.
func (s *Store) Restore(ctx context.Context, userID, from int64) (version int64, changed bool, err error) {
	roots, err := s.Get(ctx, userID, from)
	if err != nil {
		return 0, false, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		cur, curHash, err := latest(ctx, tx, userID)
		if err != nil {
			return err
		}
		version, changed, err = s.insert(ctx, tx, userID, cur, curHash, roots, origin{fromVersion: from})
		return err
	})
	s.committed(changed, err)
	return version, changed, err
}

// origin says where a new version comes from; exactly one field is set.
type origin struct {
	keyID        int64    // pushed by this device key
	fromVersion  int64    // restored from this version
	fromSnapshot int64    // restored from this snapshot
	fromFile     string   // restored from an uploaded file: its description
	inbox        InboxVia // an Inbox save (keyID is set for InboxAPI)
}

func orNullText(v string) sql.NullString { return sql.NullString{String: v, Valid: v != ""} }

// orNull turns 0 into SQL NULL.
func orNull(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: v != 0} }

// insert adds version cur+1 unless roots hashes to curHash.
func (s *Store) insert(ctx context.Context, tx *sql.Tx, userID, cur int64, curHash []byte,
	roots Roots, o origin) (int64, bool, error) {
	canon := roots.Canonical()
	h := Hash(canon)
	if cur > 0 && bytes.Equal(h, curHash) {
		return cur, false, nil
	}
	gz, err := gzipBytes(canon)
	if err != nil {
		return 0, false, err
	}
	bm, folders := roots.Counts()
	next := cur + 1
	tag, err := newTag()
	if err != nil {
		return 0, false, err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO tree_versions
		   (user_id, version, created_at, api_key_id, restored_from, restored_from_snapshot, restored_from_file, inbox_via, hash, bookmarks, folders, tree_gz, tag)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, next, s.now().UTC().Format(time.RFC3339),
		orNull(o.keyID), orNull(o.fromVersion), orNull(o.fromSnapshot), orNullText(o.fromFile), orNullText(string(o.inbox)), h, bm, folders, gz, tag)
	if err != nil {
		return 0, false, err
	}
	// Pages always match the current version: same transaction.
	if err := pages.SyncTx(ctx, tx, userID, roots.Bookmarks(), s.now()); err != nil {
		return 0, false, fmt.Errorf("sync pages: %w", err)
	}
	return next, true, nil
}

const versionCols = `SELECT v.version, v.created_at, COALESCE(k.name, ''), COALESCE(v.restored_from, 0),
		        COALESCE(v.restored_from_snapshot, 0), COALESCE(sk.name, ''), COALESCE(v.restored_from_file, ''), COALESCE(v.inbox_via, ''), v.bookmarks, v.folders
		 FROM tree_versions v
		 LEFT JOIN api_keys k ON k.id = v.api_key_id
		 LEFT JOIN tree_snapshots s ON s.id = v.restored_from_snapshot
		 LEFT JOIN api_keys sk ON sk.id = s.api_key_id`

func scanVersion(sc interface{ Scan(...any) error }) (Version, error) {
	var v Version
	var created string
	if err := sc.Scan(&v.Number, &created, &v.DeviceName, &v.RestoredFrom,
		&v.RestoredFromSnapshot, &v.SnapshotDevice, &v.RestoredFromFile, &v.InboxVia, &v.Bookmarks, &v.Folders); err != nil {
		return Version{}, err
	}
	v.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return v, nil
}

// List returns the user's versions, newest first.
func (s *Store) List(ctx context.Context, userID int64) ([]Version, error) {
	rows, err := s.db.QueryContext(ctx, versionCols+`
		 WHERE v.user_id = ? AND v.pruned_at IS NULL
		 ORDER BY v.version DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Version
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if len(out) > 0 {
		out[0].Current = true
	}
	return out, rows.Err()
}

// Info describes one of the user's versions.
func (s *Store) Info(ctx context.Context, userID, version int64) (Version, error) {
	v, err := scanVersion(s.db.QueryRowContext(ctx, versionCols+`
		 WHERE v.user_id = ? AND v.version = ?`, userID, version))
	if errors.Is(err, sql.ErrNoRows) {
		return Version{}, ErrNotFound
	}
	if err != nil {
		return Version{}, err
	}
	cur, err := s.CurrentVersion(ctx, userID)
	v.Current = cur == version
	return v, err
}

func (s *Store) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	// BeginTx takes the write lock immediately (_txlock=immediate in the DSN),
	// so concurrent pushes queue here and the base check cannot race.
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

func gzipBytes(b []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(b); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gunzip(b []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}
