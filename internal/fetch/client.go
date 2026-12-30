// Package fetch reads a web page's title, description and favicon from the
// server, safely: it never connects to private networks, follows few
// redirects, and stops at time and size limits.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

const (
	UserAgent    = "WayMark/1 (self-hosted bookmark manager)"
	MaxRedirects = 5
	Timeout      = 10 * time.Second
	MaxHTML      = 1 << 20 // 1 MiB
	MaxIcon      = 100_000 // bytes
)

// Error describes why a fetch did not succeed. Retry says whether trying
// again later might help (network and server errors) or not (refused
// addresses, client errors, wrong content).
type Error struct {
	Retry bool
	Msg   string
}

func (e *Error) Error() string { return e.Msg }

func refused(format string, a ...any) error {
	return &Error{Retry: false, Msg: fmt.Sprintf(format, a...)}
}
func failed(format string, a ...any) error {
	return &Error{Retry: true, Msg: fmt.Sprintf(format, a...)}
}

// ErrBlocked is returned (wrapped) when an address is in a private range.
var ErrBlocked = errors.New("address not allowed")

// extra ranges not covered by netip's Is* methods.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), // benchmarking
	netip.MustParsePrefix("fc00::/7"),      // unique local
}

// blocked reports whether connecting to a is not allowed.
func blocked(a netip.Addr) bool {
	a = a.Unmap() // treat ::ffff:10.0.0.1 like 10.0.0.1
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// Client fetches pages and icons with the safety rules applied.
type Client struct {
	http          *http.Client
	allowLoopback bool // tests only: lets httptest servers on 127.0.0.1 through
}

// New returns the production client.
func New() *Client { return newClient(false, Timeout) }

// NewForTest returns a client that also allows loopback addresses (for
// httptest servers) but still refuses every other blocked range.
func NewForTest(timeout time.Duration) *Client { return newClient(true, timeout) }

func newClient(allowLoopback bool, timeout time.Duration) *Client {
	c := &Client{allowLoopback: allowLoopback}
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		// Control runs for every connection with the IP actually being
		// dialled, after DNS. Checking here (not when resolving names) means
		// a name that resolves differently the second time, or a redirect,
		// cannot reach a private address.
		Control: func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			a, err := netip.ParseAddr(host)
			if err != nil {
				return fmt.Errorf("%w: %s", ErrBlocked, host)
			}
			if c.allowLoopback && a.Unmap().IsLoopback() {
				return nil
			}
			if blocked(a) {
				return fmt.Errorf("%w: %s", ErrBlocked, a)
			}
			return nil
		},
	}
	transport := &http.Transport{
		Proxy:                 nil, // a proxy would bypass the address check
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: timeout,
		MaxIdleConnsPerHost:   1,
	}
	c.http = &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= MaxRedirects {
				return refused("too many redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return refused("redirect to a non-web address")
			}
			return nil
		},
	}
	return c
}

// get performs a GET and classifies transport errors.
func (c *Client) get(ctx context.Context, u string, accept string) (*http.Response, error) {
	pu, err := url.Parse(u)
	if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
		return nil, refused("not a web address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, refused("bad address")
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", accept)
	resp, err := c.http.Do(req)
	if err != nil {
		var fe *Error
		switch {
		case errors.Is(err, ErrBlocked):
			return nil, refused("refused: the address is in a private or local network")
		case errors.As(err, &fe):
			return nil, fe
		case errors.Is(err, context.DeadlineExceeded) || isTimeout(err):
			return nil, failed("timed out")
		default:
			return nil, failed("could not connect")
		}
	}
	switch {
	case resp.StatusCode >= 500:
		resp.Body.Close()
		return nil, failed("the site answered %d", resp.StatusCode)
	case resp.StatusCode >= 400:
		resp.Body.Close()
		return nil, refused("the site answered %d", resp.StatusCode)
	}
	return resp, nil
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
