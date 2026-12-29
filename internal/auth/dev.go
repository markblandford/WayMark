//go:build dev

// This file is compiled only with "go build -tags dev". It replaces Access
// authentication with a fixed test user, and refuses to start in any setup
// that looks like production.

package auth

import (
	"context"
	"fmt"
	"net"
	"net/http"

	"github.com/markblandford/waymark/internal/config"
	"github.com/markblandford/waymark/internal/users"
)

// DevMode reports whether this is a development build.
const DevMode = true

// DevEmail is the fixed test user. It is an admin.
const DevEmail = "dev@localhost"

type devAuthenticator struct{}

func (devAuthenticator) Email(*http.Request) (string, error) { return DevEmail, nil }

// NewWebAuthenticator returns the dev authenticator; v is ignored.
func NewWebAuthenticator(v *Verifier) Authenticator { return devAuthenticator{} }

// DevPreflight is the tripwire: a dev build refuses to start if it is
// configured to listen beyond loopback or has Access settings.
func DevPreflight(cfg config.Serve) error {
	if cfg.AccessConfigured() {
		return fmt.Errorf("dev builds cannot use Access configuration: unset %s and %s",
			config.EnvAccessTeamDomain, config.EnvAccessAUD)
	}
	if !isLoopback(cfg.Listen) {
		return fmt.Errorf("dev builds may only listen on loopback (127.0.0.1, ::1 or localhost), not %q", cfg.Listen)
	}
	return nil
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback() // "" (all interfaces) parses to nil
}

// EnsureDevUser creates the test user as an enabled admin if needed.
func EnsureDevUser(ctx context.Context, s *users.Store) error {
	return s.Bootstrap(ctx, DevEmail)
}
