package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/markblandford/waymark/internal/apikeys"
	"github.com/markblandford/waymark/internal/auth"
	"github.com/markblandford/waymark/internal/config"
	"github.com/markblandford/waymark/internal/db"
	"github.com/markblandford/waymark/internal/fetch"
	"github.com/markblandford/waymark/internal/pages"
	"github.com/markblandford/waymark/internal/tree"
	"github.com/markblandford/waymark/internal/users"
	"github.com/markblandford/waymark/internal/web"
)

func runServe(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if len(args) > 0 {
		fmt.Fprintf(stderr, "serve takes no arguments\n\n%s", usage)
		return 2
	}
	logger := slog.New(slog.NewTextHandler(stderr, nil))
	if err := serve(ctx, getenv, logger, nil); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

// serve runs the server until ctx is cancelled. If ready is non-nil, the
// bound address is sent on it once the server is listening (for tests).
func serve(ctx context.Context, getenv func(string) string, logger *slog.Logger, ready chan<- string) error {
	cfg, err := config.LoadServe(getenv, auth.DevMode)
	if err != nil {
		return err
	}
	if err := auth.DevPreflight(cfg); err != nil {
		return err
	}

	d, err := db.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer d.Close()

	userStore := users.NewStore(d)
	if err := auth.EnsureDevUser(ctx, userStore); err != nil {
		return err
	}
	if err := userStore.Bootstrap(ctx, cfg.AdminEmail); err != nil {
		return err
	}

	treeStore := tree.NewStore(d)
	// History pruning (specs/tree-history): at startup, then hourly.
	go (&tree.Pruner{Store: treeStore, DB: d, Logger: logger}).Run(ctx, time.Hour)
	if err := treeStore.BackfillPages(ctx); err != nil {
		return err
	}
	if err := pages.ReconcileSearch(ctx, d, logger); err != nil {
		return err
	}
	pageStore := pages.NewStore(d)

	// The page fetcher reads titles, descriptions and favicons in the
	// background, woken whenever a new version may have created pages.
	var worker *pages.Worker
	var titler web.Titler
	if cfg.Fetch {
		client := fetch.New()
		worker = pages.NewWorker(pageStore, client, logger)
		treeStore.OnVersion = worker.Nudge
		titler = client
		go worker.Run(ctx)
	} else {
		logger.Info("page fetching is off (WAYMARK_FETCH=off)")
	}

	var verifier *auth.Verifier
	if !auth.DevMode {
		kc := auth.NewKeyCache(auth.CertsURL(cfg.AccessTeamDomain), logger)
		// A failed first fetch is not fatal: web requests get 503 until keys
		// arrive, and the extension API keeps working.
		if err := kc.Refresh(ctx); err != nil {
			logger.Warn("could not fetch Access signing keys; web pages will return 503 until they can be fetched", "err", err)
		}
		go kc.Run(ctx, time.Hour)
		verifier = &auth.Verifier{
			Issuer:   "https://" + cfg.AccessTeamDomain,
			Audience: cfg.AccessAUD,
			Keys:     kc,
		}
	}

	handler, err := web.New(web.Deps{
		Users:   userStore,
		Keys:    apikeys.NewStore(d),
		Tree:    treeStore,
		Pages:   pageStore,
		Worker:  worker,
		Titler:  titler,
		WebAuth: auth.NewWebAuthenticator(verifier),
		Logger:  logger,
	})
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	// Serve in a goroutine; the main goroutine waits for shutdown.
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	mode := "production"
	if auth.DevMode {
		mode = "development (fixed test user, no Access)"
	}
	logger.Info("WayMark listening", "addr", ln.Addr().String(), "mode", mode)
	if ready != nil {
		ready <- ln.Addr().String()
	}

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
