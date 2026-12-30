package pages

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"time"
)

// MaxIgnoredSites is how many ignored-site entries a user can have.
const MaxIgnoredSites = 500

// ErrIgnored is returned when an action would contact an ignored site.
var ErrIgnored = errors.New("the site is on the ignore list")

// ignoredSQL is true when page p's host is covered by one of its owner's
// ignored sites: equal to an entry, or ending in "." + entry. It is the SQL
// twin of Covers (TestCovers runs both on the same cases). substr with a
// negative start takes the end of the string, avoiding LIKE wildcards.
const ignoredSQL = `EXISTS (SELECT 1 FROM ignored_sites i WHERE i.user_id = p.user_id
	AND (p.host = i.host OR substr(p.host, -length(i.host) - 1) = '.' || i.host))`

// Covers reports whether an ignored-site entry covers host.
func Covers(entry, host string) bool {
	return host == entry || strings.HasSuffix(host, "."+entry)
}

var errNotASite = &ValidationError{Msg: "That isn't a valid site. Enter a host name such as mybank.com, or paste an address. " +
	"For international names, use the Ignore link on the Domains page."}

// stripWWW removes a leading "www." unless only a bare suffix would remain
// ("www.com" stays as it is).
func stripWWW(h string) string {
	if rest, ok := strings.CutPrefix(h, "www."); ok && strings.Contains(rest, ".") {
		return rest
	}
	return h
}

// hostPart reduces input (a host, or a pasted address) to its lower-cased
// host without port, trailing dot or leading "www.".
func hostPart(input string) string {
	s := strings.TrimSpace(input)
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil {
			s = u.Hostname()
		}
	} else {
		if i := strings.IndexAny(s, "/?#"); i >= 0 {
			s = s[:i]
		}
		if strings.Contains(s, ":") {
			if h, _, err := net.SplitHostPort(s); err == nil {
				s = h
			}
		}
	}
	return stripWWW(strings.TrimSuffix(strings.ToLower(s), "."))
}

// ParseIgnoredSite normalises a typed entry: an ASCII host name (letters,
// digits, hyphens and dots; international names in xn-- form) or an IPv4
// address, from a host or a pasted address.
func ParseIgnoredSite(input string) (string, error) {
	h := hostPart(input)
	if a, err := netip.ParseAddr(h); err == nil {
		if a.Is4() {
			return h, nil
		}
		return "", errNotASite
	}
	if h == "" || len(h) > 253 {
		return "", errNotASite
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", errNotASite
		}
		for _, c := range []byte(label) {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", errNotASite
			}
		}
	}
	return h, nil
}

// normalizeEntry accepts a typed entry, or a host or domain exactly as stored
// for one of the user's pages (what the Ignore shortcuts send, which may be
// an international name in its stored form).
func normalizeEntry(ctx context.Context, q querier, userID int64, input string) (string, error) {
	h, err := ParseIgnoredSite(input)
	if err == nil {
		return h, nil
	}
	cand := hostPart(input)
	if cand == "" {
		return "", err
	}
	rows, qerr := q.QueryContext(ctx, `SELECT 1 FROM pages WHERE user_id = ? AND (host = ? OR host = 'www.' || ? OR domain = ?) LIMIT 1`,
		userID, cand, cand, cand)
	if qerr != nil {
		return "", qerr
	}
	defer rows.Close()
	if rows.Next() {
		return cand, nil
	}
	return "", err
}

// IgnoredSite is an entry with the number of the user's pages it covers.
type IgnoredSite struct {
	Host  string
	Pages int
}

// IgnoredSites lists the user's entries in name order, with page counts.
func (s *Store) IgnoredSites(ctx context.Context, userID int64) ([]IgnoredSite, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.host, (SELECT COUNT(*) FROM pages p WHERE p.user_id = i.user_id
		                AND (p.host = i.host OR substr(p.host, -length(i.host) - 1) = '.' || i.host))
		FROM ignored_sites i WHERE i.user_id = ? ORDER BY i.host`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IgnoredSite
	for rows.Next() {
		var e IgnoredSite
		if err := rows.Scan(&e.Host, &e.Pages); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Preview normalises an entry and counts the user's pages it would cover,
// for the confirmation page. It changes nothing.
func (s *Store) Preview(ctx context.Context, userID int64, input string) (IgnoredSite, error) {
	h, err := normalizeEntry(ctx, s.db, userID, input)
	if err != nil {
		return IgnoredSite{}, err
	}
	var n int
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pages WHERE user_id = ?
		AND (host = ? OR substr(host, -length(?) - 1) = '.' || ?)`, userID, h, h, h).Scan(&n)
	return IgnoredSite{Host: h, Pages: n}, err
}

// IsIgnored reports whether the user ignores host.
func (s *Store) IsIgnored(ctx context.Context, userID int64, host string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ignored_sites
		WHERE user_id = ? AND (? = host OR substr(?, -length(host) - 1) = '.' || host)`, userID, host, host).Scan(&n)
	return n > 0, err
}

// IgnoreResult describes an added entry.
type IgnoreResult struct {
	Host     string
	Replaced []string // narrower entries the new one replaced
	Pages    int      // the user's pages it covers
}

// IgnoreSite adds an entry and, in the same transaction, removes what was
// fetched for the pages and hosts it covers and updates search. A covered
// entry is refused; narrower entries are replaced.
func (s *Store) IgnoreSite(ctx context.Context, userID int64, input string) (IgnoreResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return IgnoreResult{}, err
	}
	defer tx.Rollback()
	h, err := normalizeEntry(ctx, tx, userID, input)
	if err != nil {
		return IgnoreResult{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT host FROM ignored_sites WHERE user_id = ?`, userID)
	if err != nil {
		return IgnoreResult{}, err
	}
	var existing []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			rows.Close()
			return IgnoreResult{}, err
		}
		existing = append(existing, e)
	}
	rows.Close()
	res := IgnoreResult{Host: h}
	for _, e := range existing {
		if Covers(e, h) {
			if e == h {
				return IgnoreResult{}, &ValidationError{Msg: fmt.Sprintf("%s is already on your ignore list.", h)}
			}
			return IgnoreResult{}, &ValidationError{Msg: fmt.Sprintf("%s is already covered by %s.", h, e)}
		}
		if Covers(h, e) {
			res.Replaced = append(res.Replaced, e)
		}
	}
	if len(existing)-len(res.Replaced)+1 > MaxIgnoredSites {
		return IgnoreResult{}, &ValidationError{Msg: fmt.Sprintf("You can ignore at most %d sites. Remove one first.", MaxIgnoredSites)}
	}
	sort.Strings(res.Replaced)
	for _, e := range res.Replaced {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ignored_sites WHERE user_id = ? AND host = ?`, userID, e); err != nil {
			return IgnoreResult{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ignored_sites (user_id, host, created_at) VALUES (?, ?, ?)`,
		userID, h, s.now().UTC().Format(time.RFC3339)); err != nil {
		return IgnoreResult{}, err
	}

	// The pages it covers: forget what was fetched, and leave them pending
	// (skipped while ignored, fetched again as if new once un-ignored).
	idRows, err := tx.QueryContext(ctx, `SELECT id FROM pages WHERE user_id = ?
		AND (host = ? OR substr(host, -length(?) - 1) = '.' || ?)`, userID, h, h, h)
	if err != nil {
		return IgnoreResult{}, err
	}
	var ids []int64
	for idRows.Next() {
		var id int64
		if err := idRows.Scan(&id); err != nil {
			idRows.Close()
			return IgnoreResult{}, err
		}
		ids = append(ids, id)
	}
	idRows.Close()
	res.Pages = len(ids)
	if len(ids) > 0 {
		ph, args := idList(ids)
		if _, err := tx.ExecContext(ctx, `UPDATE page_fetch SET status = 'pending', attempts = 0, next_at = '',
			fetched_at = NULL, title = '', description = '', error = '' WHERE page_id IN (`+ph+`)`, args...); err != nil {
			return IgnoreResult{}, err
		}
		// Automatic captures go too; captures the user asked for stay.
		if _, err := tx.ExecContext(ctx, `DELETE FROM page_captures WHERE kind = 'auto' AND page_id IN (`+ph+`)`, args...); err != nil {
			return IgnoreResult{}, err
		}
		if _, err := indexPages(ctx, tx, userID, ids...); err != nil {
			return IgnoreResult{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM favicons WHERE user_id = ?
		AND (host = ? OR substr(host, -length(?) - 1) = '.' || ?)`, userID, h, h, h); err != nil {
		return IgnoreResult{}, err
	}
	return res, tx.Commit()
}

// UnignoreSite removes an entry. Its pages are still pending, so the fetcher
// picks them up (the caller nudges it).
func (s *Store) UnignoreSite(ctx context.Context, userID int64, host string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ignored_sites WHERE user_id = ? AND host = ?`, userID, host)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
