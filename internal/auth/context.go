// Package auth turns an incoming request into a WayMark user.
//
// Web pages are authenticated with the Cloudflare Access JWT (or the fixed
// test user in dev builds); the extension API with device API keys. Either
// way, the resolved user is put in the request context, and handlers read it
// with UserFrom without knowing how it was derived.
package auth

import (
	"context"

	"github.com/markblandford/waymark/internal/apikeys"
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

// deviceKey is the context key for the device (API key) ID; a distinct type
// from ctxKey, so the two values cannot collide.
type deviceKey struct{}

// WithDevice returns a copy of ctx carrying the ID of the device key that
// authenticated the request.
func WithDevice(ctx context.Context, keyID int64) context.Context {
	return context.WithValue(ctx, deviceKey{}, keyID)
}

// DeviceFrom returns the authenticating device key's ID, if the request came
// through the extension API.
func DeviceFrom(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(deviceKey{}).(int64)
	return id, ok
}

// scopeKey is the context key for the authenticating device key's scope.
type scopeKey struct{}

// WithKeyScope returns a copy of ctx carrying the scope of the device key
// that authenticated the request.
func WithKeyScope(ctx context.Context, s apikeys.Scope) context.Context {
	return context.WithValue(ctx, scopeKey{}, s)
}

// KeyScopeFrom returns the authenticating device key's scope, or "" if the
// request didn't come through the extension API.
func KeyScopeFrom(ctx context.Context) apikeys.Scope {
	s, _ := ctx.Value(scopeKey{}).(apikeys.Scope)
	return s
}
