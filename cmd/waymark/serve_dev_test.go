//go:build dev

package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// startDev runs a dev-build server on a random loopback port.
func startDev(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	dbPath := filepath.Join(t.TempDir(), "w.db")
	getenv := func(k string) string {
		switch k {
		case "WAYMARK_DB":
			return dbPath
		case "WAYMARK_LISTEN":
			return "127.0.0.1:0"
		}
		return ""
	}
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, getenv, slog.New(slog.NewTextHandler(io.Discard, nil)), ready)
	}()
	t.Cleanup(func() { cancel(); <-done })
	select {
	case addr := <-ready:
		return "http://" + addr
	case err := <-done:
		t.Fatalf("serve: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("server did not start")
	}
	return ""
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestDev_ServesTestUser(t *testing.T) {
	base := startDev(t)
	code, body := get(t, base+"/admin/users")
	if code != 200 || !strings.Contains(body, "dev@localhost") {
		t.Fatalf("status %d: %s", code, body)
	}
}

func TestDev_APIStillNeedsKey(t *testing.T) {
	base := startDev(t)
	if code, _ := get(t, base+"/api/ext/me"); code != 401 {
		t.Fatalf("status %d, want 401", code)
	}
}

func TestDev_ServeRefusesPublicAddress(t *testing.T) {
	getenv := func(k string) string {
		if k == "WAYMARK_LISTEN" {
			return "0.0.0.0:8080"
		}
		if k == "WAYMARK_DB" {
			return filepath.Join(t.TempDir(), "w.db")
		}
		return ""
	}
	code, out := 0, ""
	var buf strings.Builder
	code = run(context.Background(), []string{"serve"}, getenv, &buf, &buf)
	out = buf.String()
	if code != 1 || !strings.Contains(out, "only listen on loopback") {
		t.Fatalf("exit %d: %s", code, out)
	}
}
