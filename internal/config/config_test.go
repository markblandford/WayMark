package config

import (
	"strings"
	"testing"
)

// env returns a getenv function backed by a map.
func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoad_RequiresAccessConfigInProd(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr []string
	}{
		{"both missing", map[string]string{}, []string{EnvAccessTeamDomain, EnvAccessAUD}},
		{"aud missing", map[string]string{EnvAccessTeamDomain: "t.cloudflareaccess.com"}, []string{EnvAccessAUD}},
		{"team missing", map[string]string{EnvAccessAUD: "abc"}, []string{EnvAccessTeamDomain}},
		{"team is a URL", map[string]string{EnvAccessTeamDomain: "https://t.cloudflareaccess.com", EnvAccessAUD: "abc"}, []string{EnvAccessTeamDomain}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadServe(env(tt.env), false)
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, want := range tt.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not name %s", err, want)
				}
			}
		})
	}

	s, err := LoadServe(env(map[string]string{EnvAccessTeamDomain: "t.cloudflareaccess.com", EnvAccessAUD: "abc"}), false)
	if err != nil {
		t.Fatalf("valid config: %v", err)
	}
	if s.Listen != DefaultListenProd || s.DBPath != DefaultDB {
		t.Errorf("defaults: got listen %q db %q", s.Listen, s.DBPath)
	}
}

func TestLoad_DevDoesNotRequireAccess(t *testing.T) {
	s, err := LoadServe(env(map[string]string{}), true)
	if err != nil {
		t.Fatal(err)
	}
	if s.Listen != DefaultListenDev {
		t.Errorf("dev listen default: got %q", s.Listen)
	}
}

func TestLoad_FetchSwitch(t *testing.T) {
	for v, want := range map[string]bool{"": true, "on": true, "true": true, "off": false, "OFF": false, "false": false, "0": false} {
		s, _ := LoadServe(env(map[string]string{EnvFetch: v}), true)
		if s.Fetch != want {
			t.Errorf("%s=%q: Fetch=%v", EnvFetch, v, s.Fetch)
		}
	}
}

func TestLoad_UserCommandsIgnoreAccess(t *testing.T) {
	// Broken Access settings must not stop recovery commands.
	u := LoadUser(env(map[string]string{EnvDB: "/tmp/x.db", EnvAccessTeamDomain: "https://broken/"}))
	if u.DBPath != "/tmp/x.db" {
		t.Errorf("got %q", u.DBPath)
	}
}
