package pages

import (
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Domains returns a normalised URL's exact host (without port) and its
// registrable domain according to the Public Suffix List: "pkg.go.dev" gives
// "go.dev", "user.github.io" stays "user.github.io" because github.io is a
// public suffix. IP addresses and hosts like "localhost" are their own
// registrable domain.
//
// publicsuffix embeds the list, so this never touches the network; updating
// the module updates the list.
func Domains(key string) (host, registrable string) {
	u, err := url.Parse(key)
	if err != nil {
		return "", ""
	}
	host = strings.ToLower(u.Hostname())
	if net.ParseIP(host) != nil {
		return host, host
	}
	d, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return host, host // e.g. "localhost", or a bare public suffix
	}
	return host, d
}
