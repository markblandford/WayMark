package pages

import "testing"

func TestDomains(t *testing.T) {
	t.Parallel()
	tests := []struct{ key, host, domain string }{
		{"https://go.dev/", "go.dev", "go.dev"},
		{"https://pkg.go.dev/net/http", "pkg.go.dev", "go.dev"},
		{"https://www.bbc.co.uk/news", "www.bbc.co.uk", "bbc.co.uk"},
		{"https://user.github.io/x", "user.github.io", "user.github.io"},
		{"https://a.b.user.github.io/", "a.b.user.github.io", "user.github.io"},
		{"http://192.168.1.10:8080/", "192.168.1.10", "192.168.1.10"},
		{"http://[::1]:8080/", "::1", "::1"},
		{"http://localhost:8080/", "localhost", "localhost"},
		{"https://intranet/", "intranet", "intranet"},
	}
	for _, tt := range tests {
		h, d := Domains(tt.key)
		if h != tt.host || d != tt.domain {
			t.Errorf("Domains(%q) = %q, %q; want %q, %q", tt.key, h, d, tt.host, tt.domain)
		}
	}
}
