//go:build !dev

// This file is compiled into production builds only (no -tags dev). Its
// counterpart dev.go holds the test user, which production binaries therefore
// do not contain at all.

package auth

import (
	"context"

	"github.com/markblandford/waymark/internal/config"
	"github.com/markblandford/waymark/internal/users"
)

// DevMode reports whether this is a development build.
const DevMode = false

// NewWebAuthenticator returns the web authenticator for this build: the
// Cloudflare Access JWT.
func NewWebAuthenticator(v *Verifier) Authenticator {
	return AccessAuthenticator{Verifier: v}
}

// DevPreflight is a no-op in production builds.
func DevPreflight(config.Serve) error { return nil }

// EnsureDevUser is a no-op in production builds.
func EnsureDevUser(context.Context, *users.Store) error { return nil }
