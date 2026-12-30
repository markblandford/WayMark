// Package pages holds what WayMark keeps about a bookmarked web address
// (notes, tags, and later screenshots and more), independent of where or how
// often it is bookmarked. A page is identified by its normalised URL.
package pages

import (
	"net/url"
	"strings"
)

// RuleVersion identifies the normalisation rules below. Changing any rule
// means bumping it and re-keying existing pages in a migration.
const RuleVersion = 1

// trackingParams are removed from the query; any name starting with "utm_"
// is removed too.
var trackingParams = map[string]bool{
	"fbclid": true, "gclid": true, "gclsrc": true, "dclid": true, "msclkid": true,
	"mc_cid": true, "mc_eid": true, "igshid": true, "yclid": true, "twclid": true,
	"ttclid": true, "li_fat_id": true, "_hsenc": true, "_hsmi": true,
}

// Key returns the normalised form of an http(s) URL, or ok == false if raw is
// not an http(s) URL with a host (such URLs get no page).
//
// The rules are deliberately conservative: lowercase the scheme and host,
// drop the default port, turn an empty path into "/", and remove known
// tracking parameters. Everything else, including the fragment, the other
// query parameters with their order and encoding, and http versus https, is
// kept, because "fixing" more could merge addresses that are different pages.
func Key(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" {
		return "", false
	}

	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]" // IPv6 literal
	}
	if port := u.Port(); port != "" && !(scheme == "http" && port == "80") && !(scheme == "https" && port == "443") {
		host += ":" + port
	}

	var b strings.Builder
	b.WriteString(scheme)
	b.WriteString("://")
	if u.User != nil {
		b.WriteString(u.User.String())
		b.WriteString("@")
	}
	b.WriteString(host)

	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	b.WriteString(path)

	if q := stripTracking(u.RawQuery); q != "" {
		b.WriteString("?")
		b.WriteString(q)
	}
	if frag := u.EscapedFragment(); frag != "" {
		b.WriteString("#")
		b.WriteString(frag)
	}
	return b.String(), true
}

// stripTracking removes tracking parameters from a raw query string, keeping
// the remaining parameters in their order and with their original encoding.
// (url.Values would sort and re-encode them.)
func stripTracking(raw string) string {
	if raw == "" {
		return ""
	}
	var kept []string
	for _, part := range strings.Split(raw, "&") {
		if part == "" {
			continue
		}
		name, _, _ := strings.Cut(part, "=")
		if n, err := url.QueryUnescape(name); err == nil {
			name = n
		}
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "utm_") || trackingParams[lower] {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, "&")
}
