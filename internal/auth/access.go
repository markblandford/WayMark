package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	_ "crypto/sha256" // registers crypto.SHA256 so hash.New works
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

var (
	// ErrInvalidToken means the request must be refused with 401.
	ErrInvalidToken = errors.New("invalid Access token")
	// ErrNoKeys means no Access signing key is available, so tokens cannot be
	// checked at all; the request must be refused with 503 (fail closed).
	ErrNoKeys = errors.New("no Access signing keys available")
)

// JWK is one Access signing key. Alg is the only algorithm a token signed
// with this key may use.
type JWK struct {
	Kid string
	Alg string
	Key *rsa.PublicKey
}

// KeySource looks up signing keys by key ID. It returns ErrNoKeys when it has
// no keys at all, and an error wrapping ErrInvalidToken for an unknown kid.
type KeySource interface {
	Key(ctx context.Context, kid string) (JWK, error)
}

// supportedAlgs maps an algorithm name to the hash used with RSA PKCS #1 v1.5.
// Cloudflare Access signs with RS256. If it adds an algorithm, add it here.
var supportedAlgs = map[string]crypto.Hash{
	"RS256": crypto.SHA256,
}

// Verifier validates Cloudflare Access JWTs.
type Verifier struct {
	Issuer   string // e.g. "https://myteam.cloudflareaccess.com"
	Audience string // the Access application audience tag
	Keys     KeySource
	Leeway   time.Duration    // allowed clock skew; 0 means DefaultLeeway
	Now      func() time.Time // nil means time.Now
}

// DefaultLeeway is the clock skew allowed on exp and nbf.
const DefaultLeeway = 60 * time.Second

// Claims are the JWT claims WayMark uses.
type Claims struct {
	Issuer    string   `json:"iss"`
	Audience  audience `json:"aud"`
	Email     string   `json:"email"`
	ExpiresAt *int64   `json:"exp"`
	NotBefore *int64   `json:"nbf"`
}

// audience accepts both forms the JWT spec allows: "x" and ["x", "y"].
type audience []string

func (a *audience) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*a = audience{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*a = many
	return nil
}

type header struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

// invalid wraps ErrInvalidToken with a reason for logs. The reason is never
// shown to the client.
func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidToken, fmt.Sprintf(format, args...))
}

// Verify checks the token's signature and claims and returns the claims.
// The error wraps ErrNoKeys or ErrInvalidToken.
func (v *Verifier) Verify(ctx context.Context, token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, invalid("not a JWS compact token")
	}

	var h header
	if err := decodeSegment(parts[0], &h); err != nil {
		return Claims{}, invalid("header: %v", err)
	}
	if h.Kid == "" {
		return Claims{}, invalid("no key ID")
	}

	key, err := v.Keys.Key(ctx, h.Kid)
	if err != nil {
		return Claims{}, err
	}
	// The algorithm comes from the key, never from the token. A token that
	// claims "none" or "HS256" (to trick us into treating the public key as an
	// HMAC secret) simply fails this comparison.
	if h.Alg != key.Alg {
		return Claims{}, invalid("algorithm %q does not match key algorithm %q", h.Alg, key.Alg)
	}
	hash, ok := supportedAlgs[key.Alg]
	if !ok {
		return Claims{}, invalid("unsupported algorithm %q", key.Alg)
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Claims{}, invalid("signature encoding: %v", err)
	}
	hasher := hash.New()
	hasher.Write([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key.Key, hash, hasher.Sum(nil), sig); err != nil {
		return Claims{}, invalid("bad signature")
	}

	// Only now, with the signature verified, do we trust the payload.
	var c Claims
	if err := decodeSegment(parts[1], &c); err != nil {
		return Claims{}, invalid("claims: %v", err)
	}
	if err := v.checkClaims(c); err != nil {
		return Claims{}, err
	}
	return c, nil
}

func (v *Verifier) checkClaims(c Claims) error {
	now := time.Now()
	if v.Now != nil {
		now = v.Now()
	}
	leeway := v.Leeway
	if leeway == 0 {
		leeway = DefaultLeeway
	}

	if c.Issuer != v.Issuer {
		return invalid("issuer %q", c.Issuer)
	}
	if !slices.Contains(c.Audience, v.Audience) {
		return invalid("audience %v", c.Audience)
	}
	if c.ExpiresAt == nil {
		return invalid("no expiry")
	}
	if now.After(time.Unix(*c.ExpiresAt, 0).Add(leeway)) {
		return invalid("expired")
	}
	if c.NotBefore != nil && now.Before(time.Unix(*c.NotBefore, 0).Add(-leeway)) {
		return invalid("not valid yet")
	}
	if strings.TrimSpace(c.Email) == "" {
		return invalid("no email claim")
	}
	return nil
}

func decodeSegment(seg string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
