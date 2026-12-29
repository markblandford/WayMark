// Package auth turns an incoming request into a WayMark user.
//
// Web pages are authenticated with the Cloudflare Access JWT (or the fixed
// test user in dev builds); the extension API with device API keys. Either
// way, the resolved user is put in the request context, and handlers read it
// with UserFrom without knowing how it was derived.
package auth

import (
	"context"

	"github.com/markblandford/waymark/internal/users"
)

// ctxKey is an unexported type, so no other package can read or overwrite
// the context value by accident: context keys compare by type as well as value.
type ctxKey struct{}

// WithUser returns a copy of ctx carrying u.
func WithUser(ctx context.Context, u users.User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// UserFrom returns the authenticated user, if any.
func UserFrom(ctx context.Context) (users.User, bool) {
	u, ok := ctx.Value(ctxKey{}).(users.User)
	return u, ok
}
