// Package config reads WayMark's settings from environment variables.
//
// Settings are parsed once at startup into a plain struct, so the rest of the
// program never reads the environment directly. getenv is passed in (rather
// than calling os.Getenv) so tests can supply their own values.
package config

import (
	"errors"
	"fmt"
	"strings"
)

// Environment variable names.
const (
	EnvDB               = "WAYMARK_DB"
	EnvListen           = "WAYMARK_LISTEN"
	EnvAdminEmail       = "WAYMARK_ADMIN_EMAIL"
	EnvAccessTeamDomain = "WAYMARK_ACCESS_TEAM_DOMAIN"
	EnvAccessAUD        = "WAYMARK_ACCESS_AUD"
	EnvFetch            = "WAYMARK_FETCH"
)

const (
	DefaultDB         = "/data/waymark.db"
	DefaultListenProd = ":8080"
	DefaultListenDev  = "127.0.0.1:8080"
)

// Serve holds the settings for the "serve" subcommand.
type Serve struct {
	DBPath     string
	Listen     string
	AdminEmail string
	// AccessTeamDomain is the Cloudflare Access team domain, e.g.
	// "myteam.cloudflareaccess.com". Empty only in dev builds.
	AccessTeamDomain string
	// AccessAUD is the Access application audience tag. Empty only in dev builds.
	AccessAUD string
	// Fetch enables fetching pages' titles, descriptions and favicons
	// (WAYMARK_FETCH=off or false disables it).
	Fetch bool
}

// AccessConfigured reports whether any Access setting is present.
func (s Serve) AccessConfigured() bool {
	return s.AccessTeamDomain != "" || s.AccessAUD != ""
}

// LoadServe reads the settings for "serve". Production builds (dev == false)
// require the Access settings; dev builds use a loopback default listen address.
func LoadServe(getenv func(string) string, dev bool) (Serve, error) {
	s := Serve{
		DBPath:           value(getenv, EnvDB, DefaultDB),
		AdminEmail:       strings.TrimSpace(getenv(EnvAdminEmail)),
		AccessTeamDomain: strings.TrimSpace(getenv(EnvAccessTeamDomain)),
		AccessAUD:        strings.TrimSpace(getenv(EnvAccessAUD)),
		Fetch:            fetchEnabled(getenv(EnvFetch)),
	}
	if dev {
		s.Listen = value(getenv, EnvListen, DefaultListenDev)
		return s, nil
	}
	s.Listen = value(getenv, EnvListen, DefaultListenProd)

	var errs []error
	if s.AccessTeamDomain == "" {
		errs = append(errs, fmt.Errorf("%s is required", EnvAccessTeamDomain))
	} else if strings.Contains(s.AccessTeamDomain, "/") {
		errs = append(errs, fmt.Errorf("%s must be a host name like myteam.cloudflareaccess.com, without https:// or a path", EnvAccessTeamDomain))
	}
	if s.AccessAUD == "" {
		errs = append(errs, fmt.Errorf("%s is required", EnvAccessAUD))
	}
	// errors.Join combines several errors into one; nil if the slice is empty.
	return s, errors.Join(errs...)
}

// User holds the settings for the "user" (recovery) subcommands. They work on
// the database file only, so Access settings are deliberately not read.
type User struct {
	DBPath string
}

// LoadUser reads the settings for the "user" subcommands.
func LoadUser(getenv func(string) string) User {
	return User{DBPath: value(getenv, EnvDB, DefaultDB)}
}

func fetchEnabled(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "off", "false", "0", "no":
		return false
	}
	return true
}

func value(getenv func(string) string, key, def string) string {
	if v := strings.TrimSpace(getenv(key)); v != "" {
		return v
	}
	return def
}
