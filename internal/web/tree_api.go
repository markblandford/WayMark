package web

import (
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/markblandford/waymark/internal/auth"
	"github.com/markblandford/waymark/internal/tree"
)

func etag(version int64) string { return `"` + strconv.FormatInt(version, 10) + `"` }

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

// apiTreeGet returns the current tree. The version is the ETag, so a device
// sending If-None-Match with its last version gets 304 and no body.
func (s *server) apiTreeGet(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()

	cur, err := s.Tree.CurrentVersion(ctx, u.ID)
	if err != nil {
		s.apiServerError(w, r, err)
		return
	}
	if inm := r.Header.Get("If-None-Match"); inm != "" && etagMatches(inm, etag(cur)) {
		w.Header().Set("ETag", etag(cur))
		w.WriteHeader(http.StatusNotModified)
		return
	}

	// Read version and tree together; a push may have landed in between.
	v, roots, err := s.Tree.Current(ctx, u.ID)
	if err != nil {
		s.apiServerError(w, r, err)
		return
	}
	w.Header().Set("ETag", etag(v))
	writeJSON(w, http.StatusOK, struct {
		Version int64      `json:"version"`
		Roots   tree.Roots `json:"roots"`
	}{v, roots})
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
	v, changed, err := s.Tree.Push(r.Context(), u.ID, keyID, push.Base, *push.Roots)
	var stale *tree.StaleError
	switch {
	case errors.As(err, &stale):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "stale", "current": stale.Current})
		return
	case err != nil:
		s.apiServerError(w, r, err)
		return
	}
	w.Header().Set("ETag", etag(v))
	writeJSON(w, http.StatusOK, map[string]any{"version": v, "changed": changed})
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
