// Package accesstest fakes Cloudflare Access for tests: it serves a signing
// key set over HTTP and signs JWTs with the matching private keys.
package accesstest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	Issuer   = "https://test.cloudflareaccess.com"
	Audience = "test-aud"
)

// Server serves a key set and signs tokens.
type Server struct {
	*httptest.Server
	t *testing.T

	mu      sync.Mutex
	keys    []*rsa.PrivateKey
	kids    []string
	Fetches atomic.Int32 // number of key set requests served
	Down    atomic.Bool  // when true, the key endpoint returns 503
}

// New starts a key server with one key. It is closed when the test ends.
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{t: t}
	s.Rotate()
	s.Server = httptest.NewServer(http.HandlerFunc(s.serveKeys))
	t.Cleanup(s.Close)
	return s
}

// URL of the key set.
func (s *Server) CertsURL() string { return s.Server.URL + "/cdn-cgi/access/certs" }

// Generating a 2048-bit RSA key takes tens of milliseconds, so keys are
// generated once per test binary and shared: a server's n-th key is always
// pool key n. Each test still has its own server, so they stay independent.
var pool struct {
	sync.Mutex
	keys []*rsa.PrivateKey
}

func pooledKey(t *testing.T, n int) *rsa.PrivateKey {
	t.Helper()
	pool.Lock()
	defer pool.Unlock()
	for len(pool.keys) <= n {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		pool.keys = append(pool.keys, k)
	}
	return pool.keys[n]
}

// Rotate adds a new signing key; Sign uses the newest key. Old keys stay published.
func (s *Server) Rotate() string {
	s.t.Helper()
	s.mu.Lock()
	n := len(s.keys)
	s.mu.Unlock()
	k := pooledKey(s.t, n)
	s.mu.Lock()
	defer s.mu.Unlock()
	kid := fmt.Sprintf("kid-%d", len(s.keys)+1)
	s.keys = append(s.keys, k)
	s.kids = append(s.kids, kid)
	return kid
}

func (s *Server) serveKeys(w http.ResponseWriter, r *http.Request) {
	s.Fetches.Add(1)
	if s.Down.Load() {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	type jwk struct {
		Kid string `json:"kid"`
		Kty string `json:"kty"`
		Alg string `json:"alg"`
		Use string `json:"use"`
		N   string `json:"n"`
		E   string `json:"e"`
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	for i, k := range s.keys {
		set.Keys = append(set.Keys, jwk{
			Kid: s.kids[i], Kty: "RSA", Alg: "RS256", Use: "sig",
			N: b64(k.N.Bytes()), E: b64(big.NewInt(int64(k.E)).Bytes()),
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(set)
}

// Claims returns valid claims for email, expiring in an hour.
func Claims(email string) map[string]any {
	now := time.Now()
	return map[string]any{
		"iss":   Issuer,
		"aud":   []string{Audience},
		"email": email,
		"iat":   now.Unix(),
		"nbf":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
}

// Token returns a valid token for email signed with the newest key.
func (s *Server) Token(email string) string {
	return s.Sign(nil, Claims(email))
}

// Sign signs claims with the newest key. Header fields in hdr override the
// defaults (alg RS256, kid of the newest key).
func (s *Server) Sign(hdr map[string]any, claims map[string]any) string {
	s.mu.Lock()
	key, kid := s.keys[len(s.keys)-1], s.kids[len(s.kids)-1]
	s.mu.Unlock()

	h := map[string]any{"alg": "RS256", "kid": kid, "typ": "JWT"}
	for k, v := range hdr {
		h[k] = v
	}
	input := seg(h) + "." + seg(claims)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		s.t.Fatal(err)
	}
	return input + "." + b64(sig)
}

// Unsigned builds a token with the given header and claims and the given
// raw signature segment, for attack tests.
func Unsigned(hdr, claims map[string]any, sig string) string {
	return seg(hdr) + "." + seg(claims) + "." + sig
}

// Tamper returns token with its claims replaced but the original signature.
func Tamper(token string, claims map[string]any) string {
	p := strings.Split(token, ".")
	return p[0] + "." + seg(claims) + "." + p[2]
}

func seg(v any) string {
	b, _ := json.Marshal(v)
	return b64(b)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
