package web

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/markblandford/waymark/internal/pages"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/markblandford/waymark/internal/auth"
	"github.com/markblandford/waymark/internal/tree"
)

// etag is a version's identity, "N.tag" ("0" for no versions), quoted. The
// tag tells apart versions that share a number after a restore from backup.
func etag(id tree.ID) string { return `"` + id.String() + `"` }

// parseID reads "N.tag" (or "N", which has no tag and so never matches a
// tagged version). ok is false for anything else.
func parseID(s string) (id tree.ID, ok bool) {
	num, tag, _ := strings.Cut(s, ".")
	n, err := strconv.ParseInt(num, 10, 64)
	if err != nil || n < 0 || len(tag) > 64 {
		return tree.ID{}, false
	}
	return tree.ID{Version: n, Tag: tag}, true
}

// etagMatches reports whether an If-None-Match header lists tag. It accepts a
// comma-separated list, weak tags (W/"7") and "*".
func etagMatches(header, tag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == tag || t == "*" {
			return true
		}
	}
	return false
}

// apiTreeGet returns the current tree. The version's identity (number and
// tag) is the ETag, so a device sending If-None-Match with its last version
// gets 304 and no body. With ?synced=N.tag, the response also says whether
// that version is still in the user's history (it isn't after a restore from
// a backup), so the extension can ask before applying.
func (s *server) apiTreeGet(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()

	cur, err := s.Tree.CurrentID(ctx, u.ID)
	if err != nil {
		s.apiServerError(w, r, err)
		return
	}
	if inm := r.Header.Get("If-None-Match"); inm != "" && etagMatches(inm, etag(cur)) {
		w.Header().Set("ETag", etag(cur))
		w.WriteHeader(http.StatusNotModified)
		return
	}

	// Read the identity and tree together; a push may have landed in between.
	id, roots, err := s.Tree.CurrentTagged(ctx, u.ID)
	if err != nil {
		s.apiServerError(w, r, err)
		return
	}
	var syncedKnown *bool
	if q := r.URL.Query().Get("synced"); q != "" {
		known := false
		if sid, ok := parseID(q); ok {
			if known, err = s.Tree.Known(ctx, u.ID, sid); err != nil {
				s.apiServerError(w, r, err)
				return
			}
		}
		syncedKnown = &known
	}
	v := id.Version
	// A summary of the current version, for the extension's first-sync
	// preview (versions never change, so reading it separately is safe).
	var current *versionSummary
	if v > 0 {
		info, err := s.Tree.Info(ctx, u.ID, v)
		if err != nil {
			s.apiServerError(w, r, err)
			return
		}
		current = &versionSummary{info.Bookmarks, info.Folders, info.CreatedAt.UTC().Format(time.RFC3339), versionFrom(info)}
	}
	w.Header().Set("ETag", etag(id))
	writeJSON(w, http.StatusOK, struct {
		Version     int64           `json:"version"`
		Tag         string          `json:"tag"`
		Roots       tree.Roots      `json:"roots"`
		Current     *versionSummary `json:"current"`
		SyncedKnown *bool           `json:"syncedKnown,omitempty"`
	}{v, id.Tag, roots, current, syncedKnown})
}

type versionSummary struct {
	Bookmarks int    `json:"bookmarks"`
	Folders   int    `json:"folders"`
	CreatedAt string `json:"createdAt"`
	From      string `json:"from"`
}

// versionFrom says where a version came from, as History does.
func versionFrom(v tree.Version) string {
	switch {
	case v.RestoredFrom != 0 || v.RestoredFromSnapshot != 0:
		return "a restore"
	case v.RestoredFromFile != "":
		return "a file"
	case v.InboxVia == "web":
		return "WayMark (Inbox)"
	case v.InboxVia == "api":
		return v.DeviceName + " (Inbox)"
	case v.DeviceName != "":
		return v.DeviceName
	}
	return "an earlier device"
}

// apiTreePut stores a new version if the body's base is current.
func (s *server) apiTreePut(w http.ResponseWriter, r *http.Request) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Content-Type must be application/json"})
		return
	}
	// MaxBytesReader makes reads fail once the body passes the limit; the
	// error it returns is *http.MaxBytesError.
	r.Body = http.MaxBytesReader(w, r.Body, tree.MaxBodyBytes)
	push, err := tree.DecodePush(r.Body)
	var tooBig *http.MaxBytesError
	var invalid *tree.ValidationError
	switch {
	case errors.As(err, &tooBig):
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "tree is larger than 10 MiB"})
		return
	case errors.As(err, &invalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": invalid.Msg})
		return
	case err != nil:
		s.apiServerError(w, r, err)
		return
	}

	u := currentUser(r)
	keyID, _ := auth.DeviceFrom(r.Context())
	id, changed, err := s.Tree.PushTagged(r.Context(), u.ID, keyID, push.Base, push.BaseTag, *push.Roots)
	var stale *tree.StaleError
	switch {
	case errors.As(err, &stale):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "stale", "current": stale.Current, "currentTag": stale.CurrentTag})
		return
	case err != nil:
		s.apiServerError(w, r, err)
		return
	}
	w.Header().Set("ETag", etag(id))
	writeJSON(w, http.StatusOK, map[string]any{"version": id.Version, "tag": id.Tag, "changed": changed})
}

func (s *server) apiServerError(w http.ResponseWriter, r *http.Request, err error) {
	s.Logger.Error("API request failed", "path", r.URL.Path, "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

// apiSnapshotPost saves a safety snapshot. It never changes the current
// version, so it needs no base and never answers 409.
func (s *server) apiSnapshotPost(w http.ResponseWriter, r *http.Request) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Content-Type must be application/json"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, tree.MaxBodyBytes)
	body, err := tree.DecodeSnapshot(r.Body)
	var tooBig *http.MaxBytesError
	var invalid *tree.ValidationError
	switch {
	case errors.As(err, &tooBig):
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "tree is larger than 10 MiB"})
		return
	case errors.As(err, &invalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": invalid.Msg})
		return
	case err != nil:
		s.apiServerError(w, r, err)
		return
	}

	u := currentUser(r)
	keyID, _ := auth.DeviceFrom(r.Context())
	id, saved, err := s.Tree.SaveSnapshot(r.Context(), u.ID, keyID, body.Reason, *body.Roots)
	if err != nil {
		s.apiServerError(w, r, err)
		return
	}
	if !saved {
		cur, err := s.Tree.CurrentVersion(r.Context(), u.ID)
		if err != nil {
			s.apiServerError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"saved": false, "current": cur})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "saved": true})
}

// apiInboxPost saves a bookmark to the user's WayMark Inbox as a new version.
func (s *server) apiInboxPost(w http.ResponseWriter, r *http.Request) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Content-Type must be application/json"})
		return
	}
	// Room for a URL and a title at their maximum lengths (as for pushes).
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	var in struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request is larger than 256 KiB"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	keyID, _ := auth.DeviceFrom(r.Context())
	res, err := s.saveToInbox(r, tree.InboxAPI, keyID, in.URL, in.Title)
	var invalid *tree.ValidationError
	switch {
	case errors.As(err, &invalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": invalid.Msg})
	case err != nil:
		s.apiServerError(w, r, err)
	case !res.Added:
		writeJSON(w, http.StatusOK, map[string]any{"added": false, "reason": "already-in-inbox", "version": res.Version})
	default:
		alsoIn := res.AlsoIn
		if alsoIn == nil {
			alsoIn = []string{}
		}
		writeJSON(w, http.StatusCreated, map[string]any{"added": true, "version": res.Version, "alsoIn": alsoIn})
	}
}

// Titler fetches a page's title (internal/fetch; faked in tests).
type Titler interface {
	Title(ctx context.Context, url string) (string, error)
}

// InboxTitleWait is how long an untitled Inbox save waits for the page's title.
const InboxTitleWait = 5 * time.Second

// saveToInbox normalises the input and saves it; shared by the API and /add.
// An untitled save first tries to fetch the page's title (outside any
// database transaction), falling back to the address.
func (s *server) saveToInbox(r *http.Request, via tree.InboxVia, keyID int64, url, title string) (tree.InboxResult, error) {
	untitled := strings.TrimSpace(title) == ""
	url, title, err := tree.NormalizeInboxInput(url, title)
	if err != nil {
		return tree.InboxResult{}, err
	}
	if untitled && s.Titler != nil && !s.siteIgnored(r, url) {
		ctx, cancel := context.WithTimeout(r.Context(), InboxTitleWait)
		if t, err := s.Titler.Title(ctx, url); err == nil && strings.TrimSpace(t) != "" {
			title = t
		}
		cancel()
	}
	return s.Tree.SaveToInbox(r.Context(), currentUser(r).ID, via, keyID, url, title)
}

// siteIgnored reports whether the address's site is on the user's ignore
// list (treating an error as ignored: never contact a site we can't check).
func (s *server) siteIgnored(r *http.Request, address string) bool {
	host, _ := pages.Domains(address)
	ig, err := s.Pages.IsIgnored(r.Context(), currentUser(r).ID, host)
	if err != nil {
		s.Logger.Error("checking the ignore list", "err", err)
		return true
	}
	return ig
}
