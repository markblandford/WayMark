package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/markblandford/waymark/internal/auth/accesstest"
)

func newVerifier(t *testing.T) (*Verifier, *accesstest.Server, *KeyCache) {
	t.Helper()
	srv := accesstest.New(t)
	kc := NewKeyCache(srv.CertsURL(), nil)
	return &Verifier{Issuer: accesstest.Issuer, Audience: accesstest.Audience, Keys: kc}, srv, kc
}

func with(claims map[string]any, k string, v any) map[string]any {
	c := map[string]any{}
	for key, val := range claims {
		c[key] = val
	}
	if v == nil {
		delete(c, k)
	} else {
		c[k] = v
	}
	return c
}

func TestVerify(t *testing.T) {
	t.Parallel()
	v, srv, _ := newVerifier(t)
	good := accesstest.Claims("me@example.com")
	now := time.Now()

	// HS256 "signed" with the RSA public key as the HMAC secret: the classic
	// algorithm-confusion attack.
	hsToken := func() string {
		pub, _ := v.Keys.Key(context.Background(), "kid-1")
		secret, _ := x509.MarshalPKIXPublicKey(pub.Key)
		hdr := map[string]any{"alg": "HS256", "kid": "kid-1", "typ": "JWT"}
		unsigned := accesstest.Unsigned(hdr, good, "")
		input := strings.TrimSuffix(unsigned, ".")
		m := hmac.New(sha256.New, secret)
		m.Write([]byte(input))
		return input + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
	}

	tests := []struct {
		name  string
		token func() string
		ok    bool
	}{
		{"valid", func() string { return srv.Sign(nil, good) }, true},
		{"aud as plain string", func() string { return srv.Sign(nil, with(good, "aud", accesstest.Audience)) }, true},
		{"expired within leeway", func() string { return srv.Sign(nil, with(good, "exp", now.Add(-30*time.Second).Unix())) }, true},
		{"missing", func() string { return "" }, false},
		{"garbage", func() string { return "not.a.jwt" }, false},
		{"tampered claims", func() string {
			return accesstest.Tamper(srv.Sign(nil, good), with(good, "email", "admin@example.com"))
		}, false},
		{"stripped signature", func() string {
			tok := srv.Sign(nil, good)
			return tok[:strings.LastIndex(tok, ".")+1]
		}, false},
		{"wrong issuer", func() string { return srv.Sign(nil, with(good, "iss", "https://other.cloudflareaccess.com")) }, false},
		{"wrong audience", func() string { return srv.Sign(nil, with(good, "aud", []string{"other-app"})) }, false},
		{"expired", func() string { return srv.Sign(nil, with(good, "exp", now.Add(-5*time.Minute).Unix())) }, false},
		{"no expiry", func() string { return srv.Sign(nil, with(good, "exp", nil)) }, false},
		{"not yet valid", func() string { return srv.Sign(nil, with(good, "nbf", now.Add(5*time.Minute).Unix())) }, false},
		{"no email", func() string { return srv.Sign(nil, with(good, "email", nil)) }, false},
		{"alg none", func() string {
			return accesstest.Unsigned(map[string]any{"alg": "none", "kid": "kid-1"}, good, "")
		}, false},
		{"alg HS256 with public key", hsToken, false},
		{"alg header mismatch on real signature", func() string {
			return srv.Sign(map[string]any{"alg": "RS512"}, good)
		}, false},
		{"unknown kid", func() string { return srv.Sign(map[string]any{"kid": "nope"}, good) }, false},
		{"no kid", func() string { return srv.Sign(map[string]any{"kid": ""}, good) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := v.Verify(context.Background(), tt.token())
			if tt.ok {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if c.Email != "me@example.com" {
					t.Errorf("email = %q", c.Email)
				}
				return
			}
			if !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("got %v, want ErrInvalidToken", err)
			}
		})
	}
}

func TestKeyCache_RotatesOnUnknownKid(t *testing.T) {
	t.Parallel()
	v, srv, kc := newVerifier(t)
	ctx := context.Background()
	if err := kc.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	// Pretend the last fetch was long ago, as it would be in production.
	kc.Now = func() time.Time { return time.Now().Add(time.Hour) }

	srv.Rotate()
	if _, err := v.Verify(ctx, srv.Token("me@example.com")); err != nil {
		t.Fatalf("token signed with rotated key: %v", err)
	}
	if n := srv.Fetches.Load(); n != 2 {
		t.Errorf("fetches = %d, want 2", n)
	}
}

func TestKeyCache_RateLimitsRefetch(t *testing.T) {
	t.Parallel()
	v, srv, kc := newVerifier(t)
	ctx := context.Background()
	if err := kc.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	clock := time.Now()
	kc.Now = func() time.Time { return clock }

	for i := range 50 {
		tok := srv.Sign(map[string]any{"kid": "bogus"}, accesstest.Claims("me@example.com"))
		if _, err := v.Verify(ctx, tok); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("request %d: got %v, want ErrInvalidToken", i, err)
		}
	}
	if n := srv.Fetches.Load(); n != 1 {
		t.Errorf("fetches within the rate limit = %d, want 1 (startup only)", n)
	}

	clock = clock.Add(31 * time.Second)
	v.Verify(ctx, srv.Sign(map[string]any{"kid": "bogus"}, accesstest.Claims("me@example.com")))
	if n := srv.Fetches.Load(); n != 2 {
		t.Errorf("fetches after the interval = %d, want 2", n)
	}
}

func TestKeyCache_NoKeysFailsClosed(t *testing.T) {
	t.Parallel()
	v, srv, _ := newVerifier(t)
	srv.Down.Store(true)
	_, err := v.Verify(context.Background(), srv.Token("me@example.com"))
	if !errors.Is(err, ErrNoKeys) {
		t.Fatalf("got %v, want ErrNoKeys", err)
	}
}

func TestKeyCache_KeepsKeysWhenRefreshFails(t *testing.T) {
	t.Parallel()
	v, srv, kc := newVerifier(t)
	ctx := context.Background()
	kc.Refresh(ctx)
	srv.Down.Store(true)
	if err := kc.Refresh(ctx); err == nil {
		t.Fatal("expected refresh error")
	}
	if _, err := v.Verify(ctx, srv.Token("me@example.com")); err != nil {
		t.Fatalf("cached key should still verify: %v", err)
	}
}
