package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"sync"
	"time"
)

// KeyCache fetches Cloudflare Access signing keys and caches them.
// It implements KeySource.
//
// Keys are fetched at startup, refreshed by Run on an interval, and refetched
// on demand when a token names an unknown key ID (Cloudflare rotates keys),
// but at most once per MinRefetch so bogus key IDs cannot make us hammer
// Cloudflare.
type KeyCache struct {
	URL        string
	Client     *http.Client
	MinRefetch time.Duration
	Now        func() time.Time
	Logger     *slog.Logger

	// mu guards the fields below. A sync.Mutex's zero value is an unlocked
	// mutex, so it needs no initialisation.
	mu          sync.Mutex
	keys        map[string]JWK
	lastAttempt time.Time
}

// CertsURL returns the Access signing key URL for a team domain.
func CertsURL(teamDomain string) string {
	return "https://" + teamDomain + "/cdn-cgi/access/certs"
}

// NewKeyCache returns a cache for the key set at url with production defaults.
func NewKeyCache(url string, logger *slog.Logger) *KeyCache {
	return &KeyCache{
		URL:        url,
		Client:     &http.Client{Timeout: 10 * time.Second},
		MinRefetch: 30 * time.Second,
		Now:        time.Now,
		Logger:     logger,
	}
}

// Key implements KeySource.
func (c *KeyCache) Key(ctx context.Context, kid string) (JWK, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if k, ok := c.keys[kid]; ok {
		return k, nil
	}
	if c.Now().Sub(c.lastAttempt) >= c.MinRefetch {
		if err := c.refreshLocked(ctx); err != nil {
			c.log().Warn("refetching Access signing keys failed", "err", err)
		}
		if k, ok := c.keys[kid]; ok {
			return k, nil
		}
	}
	if len(c.keys) == 0 {
		return JWK{}, ErrNoKeys
	}
	return JWK{}, invalid("unknown key ID %q", kid)
}

// Refresh fetches the key set now. On failure the previous keys are kept.
func (c *KeyCache) Refresh(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.refreshLocked(ctx)
}

// Run refreshes the keys every interval until ctx is cancelled.
func (c *KeyCache) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := c.Refresh(ctx); err != nil {
				c.log().Warn("refreshing Access signing keys failed", "err", err)
			}
		}
	}
}

func (c *KeyCache) refreshLocked(ctx context.Context) error {
	c.lastAttempt = c.Now()
	keys, err := c.fetch(ctx)
	if err != nil {
		return err
	}
	c.keys = keys
	return nil
}

// jwkSet is the subset of Cloudflare's certs response we read.
type jwkSet struct {
	Keys []struct {
		Kid string `json:"kid"`
		Kty string `json:"kty"`
		Alg string `json:"alg"`
		N   string `json:"n"`
		E   string `json:"e"`
	} `json:"keys"`
}

func (c *KeyCache) fetch(ctx context.Context) (map[string]JWK, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", c.URL, resp.Status)
	}
	var set jwkSet
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("decode key set: %w", err)
	}

	keys := make(map[string]JWK)
	for _, k := range set.Keys {
		// Skip keys we cannot use rather than failing the whole set. A key
		// without "alg" is skipped too: the algorithm must come from the key.
		if k.Kty != "RSA" || k.Kid == "" || supportedAlgs[k.Alg] == 0 {
			continue
		}
		pub, err := rsaKey(k.N, k.E)
		if err != nil {
			continue
		}
		keys[k.Kid] = JWK{Kid: k.Kid, Alg: k.Alg, Key: pub}
	}
	if len(keys) == 0 {
		return nil, errors.New("key set contains no usable keys")
	}
	return keys, nil
}

func rsaKey(n, e string) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(n)
	if err != nil {
		return nil, err
	}
	eb, err := base64.RawURLEncoding.DecodeString(e)
	if err != nil {
		return nil, err
	}
	exp := new(big.Int).SetBytes(eb)
	if !exp.IsInt64() || exp.Int64() < 3 || exp.Int64() > 1<<31-1 {
		return nil, errors.New("bad exponent")
	}
	mod := new(big.Int).SetBytes(nb)
	if mod.BitLen() < 2048 {
		return nil, errors.New("modulus too small")
	}
	return &rsa.PublicKey{N: mod, E: int(exp.Int64())}, nil
}

func (c *KeyCache) log() *slog.Logger {
	if c.Logger != nil {
		return c.Logger
	}
	return slog.Default()
}
