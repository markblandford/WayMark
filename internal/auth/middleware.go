package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/markblandford/waymark/internal/apikeys"
	"github.com/markblandford/waymark/internal/users"
)

// AccessHeader is the header Cloudflare Access sets on every request it
// proxies. The CF_Authorization cookie is deliberately ignored.
const AccessHeader = "Cf-Access-Jwt-Assertion"

// ErrNoToken means the request carried no credentials at all.
var ErrNoToken = errors.New("no Access token")

// Authenticator returns the verified email of the person making a web request.
// Errors wrap ErrNoKeys (503) or anything else (401).
type Authenticator interface {
	Email(r *http.Request) (string, error)
}

// AccessAuthenticator authenticates with the Cloudflare Access JWT.
type AccessAuthenticator struct {
	Verifier *Verifier
}

// Email implements Authenticator.
func (a AccessAuthenticator) Email(r *http.Request) (string, error) {
	tok := r.Header.Get(AccessHeader)
	if tok == "" {
		return "", ErrNoToken
	}
	c, err := a.Verifier.Verify(r.Context(), tok)
	if err != nil {
		return "", err
	}
	return c.Email, nil
}

// ErrorFunc writes an error response. Rendering lives in the web package; the
// middleware only decides the status and the message.
type ErrorFunc func(w http.ResponseWriter, r *http.Request, status int, msg string)

// Middleware wraps a handler. A func(http.Handler) http.Handler is the usual
// shape for middleware in Go: it composes by plain function calls.
type Middleware func(http.Handler) http.Handler

// WebAuth resolves web requests to an enabled user by verified email.
func WebAuth(a Authenticator, store *users.Store, onError ErrorFunc, log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			email, err := a.Email(r)
			switch {
			case errors.Is(err, ErrNoKeys):
				log.Error("cannot verify Access tokens", "err", err)
				onError(w, r, http.StatusServiceUnavailable,
					"WayMark cannot verify sign-ins right now. Try again in a minute.")
				return
			case err != nil:
				log.Info("web request refused", "path", r.URL.Path, "err", err)
				onError(w, r, http.StatusUnauthorized, "You are not signed in.")
				return
			}

			u, err := store.ByEmail(r.Context(), email)
			switch {
			case errors.Is(err, users.ErrNotFound):
				onError(w, r, http.StatusForbidden,
					"No WayMark account exists for "+strings.ToLower(email)+". Ask an admin to add you.")
				return
			case err != nil:
				log.Error("user lookup failed", "err", err)
				onError(w, r, http.StatusInternalServerError, "Something went wrong.")
				return
			case u.Disabled:
				onError(w, r, http.StatusForbidden, "This WayMark account is disabled.")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), u)))
		})
	}
}

// APIAuth resolves extension API requests to a user by device key, sent as
// "Authorization: Bearer wm_...". An Access JWT alone is never enough.
func APIAuth(keys *apikeys.Store, onError ErrorFunc, log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok {
				onError(w, r, http.StatusUnauthorized, "unauthorized")
				return
			}
			u, keyID, scope, err := keys.Authenticate(r.Context(), strings.TrimSpace(key))
			if errors.Is(err, apikeys.ErrInvalidKey) {
				onError(w, r, http.StatusUnauthorized, "unauthorized")
				return
			}
			if err != nil {
				log.Error("API key lookup failed", "err", err)
				onError(w, r, http.StatusInternalServerError, "internal error")
				return
			}
			ctx := WithKeyScope(WithDevice(WithUser(r.Context(), u), keyID), scope)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireAdmin refuses non-admins with 403. It must run after WebAuth.
func RequireAdmin(onError ErrorFunc) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if u, ok := UserFrom(r.Context()); !ok || !u.IsAdmin {
				onError(w, r, http.StatusForbidden, "Only admins can use this page.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
