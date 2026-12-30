package pages

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/url"
	"sync"
	"time"

	"github.com/markblandford/waymark/internal/fetch"
)

// Fetcher is what the worker needs from internal/fetch (faked in tests).
type Fetcher interface {
	Page(ctx context.Context, raw string) (fetch.Details, error)
	Favicon(ctx context.Context, page *url.URL, icons []fetch.Icon) (string, []byte, error)
}

// Worker fetches pages in the background: a few at a time, never two
// requests to the same host at once, and at most one request per Interval.
type Worker struct {
	Store    *Store
	Fetch    Fetcher
	Logger   *slog.Logger
	Now      func() time.Time
	Interval time.Duration // between requests overall (500ms = 2 per second); 0 = no limit
	Workers  int
	Batch    int

	nudge chan struct{}
	mu    sync.Mutex
	hosts map[string]*sync.Mutex
	limit <-chan time.Time
}

// NewWorker returns a worker with production settings.
func NewWorker(s *Store, f Fetcher, logger *slog.Logger) *Worker {
	return &Worker{Store: s, Fetch: f, Logger: logger, Now: time.Now, Interval: 500 * time.Millisecond, Workers: 4, Batch: 20}
}

// Nudge wakes the worker if it is waiting (after new pages are created). It
// never blocks: a buffered channel of one is Go's "wake up if asleep".
func (w *Worker) Nudge() {
	w.init()
	select {
	case w.nudge <- struct{}{}:
	default:
	}
}

func (w *Worker) init() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.nudge == nil {
		w.nudge = make(chan struct{}, 1)
		w.hosts = map[string]*sync.Mutex{}
		if w.Interval > 0 {
			w.limit = time.NewTicker(w.Interval).C
		}
	}
}

// Run works until ctx is cancelled, waking on Nudge or every 30 seconds.
func (w *Worker) Run(ctx context.Context) {
	w.init()
	for {
		for w.RunOnce(ctx) > 0 && ctx.Err() == nil {
		}
		select {
		case <-ctx.Done():
			return
		case <-w.nudge:
		case <-time.After(30 * time.Second):
		}
	}
}

// RunOnce fetches one batch of due pages and returns how many it handled.
func (w *Worker) RunOnce(ctx context.Context) int {
	w.init()
	jobs, err := w.Store.Due(ctx, w.Now(), w.Batch)
	if err != nil {
		w.log().Error("listing pages to fetch", "err", err)
		return 0
	}
	sem := make(chan struct{}, max(1, w.Workers))
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			w.process(ctx, j, true)
		}()
	}
	wg.Wait()
	return len(jobs)
}

// FetchNow fetches one of the user's pages immediately ("Fetch again") and
// returns its stored outcome.
func (w *Worker) FetchNow(ctx context.Context, userID, pageID int64) (Outcome, error) {
	w.init()
	j, err := w.Store.JobFor(ctx, userID, pageID)
	if err != nil {
		return Outcome{}, err
	}
	return w.process(ctx, j, false), nil
}

func (w *Worker) hostLock(host string) *sync.Mutex {
	w.mu.Lock()
	defer w.mu.Unlock()
	m := w.hosts[host]
	if m == nil {
		m = &sync.Mutex{}
		w.hosts[host] = m
	}
	return m
}

func (w *Worker) wait(ctx context.Context) {
	if w.limit == nil {
		return
	}
	select {
	case <-w.limit:
	case <-ctx.Done():
	}
}

// process fetches one page (and its host's icon if missing) and records it.
func (w *Worker) process(ctx context.Context, j Job, background bool) Outcome {
	lock := w.hostLock(j.Host)
	lock.Lock() // one request at a time per host
	defer lock.Unlock()

	if background {
		w.wait(ctx)
	}
	// Checked again just before the request: the site may have been
	// ignored after this batch was selected. Its row stays pending.
	if w.ignored(ctx, j) {
		return Outcome{Status: "pending", Attempts: j.Attempts}
	}
	d, err := w.Fetch.Page(ctx, j.URL)
	o := Outcome{Status: "ok", Title: d.Title, Description: d.Description, Attempts: j.Attempts}
	var fe *fetch.Error
	switch {
	case err == nil:
	case errors.As(err, &fe) && !fe.Retry:
		o = Outcome{Status: "refused", Error: fe.Msg, Attempts: j.Attempts + 1}
	default:
		msg := err.Error()
		if errors.As(err, &fe) {
			msg = fe.Msg
		}
		o = Outcome{Status: "failed", Error: msg, Attempts: j.Attempts + 1}
		// Retry after 10 minutes, then 100 minutes; stop after MaxFetchAttempts.
		o.NextAt = w.Now().Add(time.Minute * time.Duration(math.Pow(10, float64(o.Attempts))))
	}
	if err := w.Store.RecordFetch(ctx, j.PageID, o, w.Now()); err != nil {
		w.log().Error("recording a fetch", "page", j.PageID, "err", err)
	}

	if o.Status == "ok" {
		if has, err := w.Store.HasIcon(ctx, j.UserID, j.Host); err == nil && (!has || !background) {
			page := d.FinalURL
			if page == nil {
				page, _ = url.Parse(j.URL)
			}
			if background {
				w.wait(ctx)
			}
			if w.ignored(ctx, j) {
				return o
			}
			if ct, data, err := w.Fetch.Favicon(ctx, page, d.Icons); err == nil {
				if err := w.Store.SaveIcon(ctx, j.UserID, j.Host, ct, data, w.Now()); err != nil {
					w.log().Error("saving an icon", "host", j.Host, "err", err)
				}
			}
		}
	}
	return o
}

// ignored reports whether the job's site is on its owner's ignore list
// (treating an error as ignored: never contact a site we can't check).
func (w *Worker) ignored(ctx context.Context, j Job) bool {
	ig, err := w.Store.IsIgnored(ctx, j.UserID, j.Host)
	if err != nil {
		w.log().Error("checking the ignore list", "host", j.Host, "err", err)
		return true
	}
	return ig
}

func (w *Worker) log() *slog.Logger {
	if w.Logger != nil {
		return w.Logger
	}
	return slog.Default()
}
