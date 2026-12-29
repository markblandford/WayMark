//go:build dev

package auth

import (
	"strings"
	"testing"

	"github.com/markblandford/waymark/internal/config"
)

func TestDevTripwire_NonLoopback(t *testing.T) {
	t.Parallel()
	for _, addr := range []string{"0.0.0.0:8080", ":8080", "192.168.1.10:8080", "[::]:8080", "example.com:8080", "garbage"} {
		err := DevPreflight(config.Serve{Listen: addr})
		if err == nil || !strings.Contains(err.Error(), "only listen on loopback") {
			t.Errorf("%s: got %v", addr, err)
		}
	}
	for _, addr := range []string{"127.0.0.1:8080", "[::1]:8080", "localhost:8080", "127.0.0.1:0"} {
		if err := DevPreflight(config.Serve{Listen: addr}); err != nil {
			t.Errorf("%s: %v", addr, err)
		}
	}
}

func TestDevTripwire_AccessConfigured(t *testing.T) {
	t.Parallel()
	for _, cfg := range []config.Serve{
		{Listen: "127.0.0.1:8080", AccessTeamDomain: "t.cloudflareaccess.com"},
		{Listen: "127.0.0.1:8080", AccessAUD: "abc"},
	} {
		err := DevPreflight(cfg)
		if err == nil || !strings.Contains(err.Error(), "cannot use Access configuration") {
			t.Errorf("%+v: got %v", cfg, err)
		}
	}
}
