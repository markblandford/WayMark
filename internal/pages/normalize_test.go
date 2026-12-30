package pages

import "testing"

func TestKey(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want string
		ok       bool
	}{
		// Scheme and host case.
		{"HTTPS://Go.Dev/Doc", "https://go.dev/Doc", true},
		{"http://EXAMPLE.com/Path", "http://example.com/Path", true},
		// Default ports dropped, others kept.
		{"https://go.dev:443/", "https://go.dev/", true},
		{"http://go.dev:80/", "http://go.dev/", true},
		{"http://go.dev:443/", "http://go.dev:443/", true},
		{"https://localhost:8080/x", "https://localhost:8080/x", true},
		// Empty path becomes "/".
		{"https://go.dev", "https://go.dev/", true},
		{"https://go.dev?q=1", "https://go.dev/?q=1", true},
		// Tracking parameters removed; others kept in order and encoding.
		{"https://go.dev/?utm_source=x&utm_medium=y", "https://go.dev/", true},
		{"https://go.dev/?b=2&UTM_Campaign=z&a=1", "https://go.dev/?b=2&a=1", true},
		{"https://go.dev/?fbclid=abc&q=go%20lang", "https://go.dev/?q=go%20lang", true},
		{"https://go.dev/?gclid=1&msclkid=2&mc_eid=3", "https://go.dev/", true},
		{"https://go.dev/?q=a+b&x=%2F", "https://go.dev/?q=a+b&x=%2F", true},
		{"https://go.dev/?utm_x", "https://go.dev/", true},
		{"https://go.dev/?&&q=1&", "https://go.dev/?q=1", true},
		{"https://go.dev/?q", "https://go.dev/?q", true},
		// Fragments kept.
		{"https://go.dev/#tour", "https://go.dev/#tour", true},
		{"https://mail.example/#/inbox", "https://mail.example/#/inbox", true},
		{"https://go.dev/?utm_source=x#top", "https://go.dev/#top", true},
		// http and https stay different.
		{"http://go.dev/", "http://go.dev/", true},
		// Escaped paths kept as escaped.
		{"https://example.com/a%2Fb/c%20d", "https://example.com/a%2Fb/c%20d", true},
		{"https://example.com/caf%C3%A9", "https://example.com/caf%C3%A9", true},
		// Trailing slash on a non-empty path is significant: kept.
		{"https://go.dev/doc/", "https://go.dev/doc/", true},
		{"https://go.dev/doc", "https://go.dev/doc", true},
		// User info kept.
		{"https://user@example.com/", "https://user@example.com/", true},
		// IPv6 and IPv4.
		{"http://[::1]:8080/", "http://[::1]:8080/", true},
		{"https://192.168.1.1:443/", "https://192.168.1.1/", true},
		// Surrounding whitespace.
		{"  https://go.dev/  ", "https://go.dev/", true},
		// Not pages.
		{"javascript:alert(1)", "", false},
		{"place:parent=x", "", false},
		{"chrome://settings", "", false},
		{"file:///home/x.html", "", false},
		{"about:blank#waymark-separator", "", false},
		{"https:///nohost", "", false},
		{"not a url", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		got, ok := Key(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Key(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}
