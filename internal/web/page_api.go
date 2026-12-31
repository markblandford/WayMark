package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/markblandford/waymark/internal/pages"
)

// MaxPageBody bounds PUT /api/ext/pages/{id}: a 100,000-character note can
// take up to 400 KB of UTF-8.
const MaxPageBody = 512 << 10

type apiPage struct {
	ID         int64    `json:"id"`
	URL        string   `json:"url"`
	Title      string   `json:"title"`
	Notes      string   `json:"notes"`
	Tags       []string `json:"tags"`
	Edits      int64    `json:"edits"`
	Bookmarked bool     `json:"bookmarked"`
	Capture    *apiCap  `json:"capture"` // null without a capture
}

type apiCap struct {
	Kind string `json:"kind"`
	At   string `json:"at"`
}

// apiPageGet is GET /api/ext/pages?url=: the key owner's page for an address.
func (s *server) apiPageGet(w http.ResponseWriter, r *http.Request) {
	userID := currentUser(r).ID
	id, err := s.Pages.PageIDForURL(r.Context(), userID, r.URL.Query().Get("url"))
	if errors.Is(err, pages.ErrNotFound) {
		apiError(w, r, http.StatusNotFound, "no page for this address")
		return
	}
	if err != nil {
		s.Logger.Error("page by url", "err", err)
		apiError(w, r, http.StatusInternalServerError, "could not load the page")
		return
	}
	p, err := s.Pages.Get(r.Context(), userID, id)
	if err != nil {
		s.Logger.Error("page", "err", err)
		apiError(w, r, http.StatusInternalServerError, "could not load the page")
		return
	}
	tags := p.Tags
	if tags == nil {
		tags = []string{}
	}
	var c *apiCap
	if p.Capture != nil {
		c = &apiCap{p.Capture.Kind, p.Capture.At.UTC().Format(time.RFC3339)}
	}
	writeJSON(w, http.StatusOK, apiPage{p.ID, p.Key, p.DisplayTitle(), p.Notes, tags, p.Edits, p.Bookmarked, c})
}

// apiPagePut is PUT /api/ext/pages/{id}: saves the note and tags if the page
// is still at the given edit count (409 with the current values otherwise).
func (s *server) apiPagePut(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		apiError(w, r, http.StatusNotFound, "no such page")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxPageBody)
	var in struct {
		Notes *string `json:"notes"`
		Tags  string  `json:"tags"`
		Edits *int64  `json:"edits"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			apiError(w, r, http.StatusRequestEntityTooLarge, "request is larger than 512 KiB")
			return
		}
		apiError(w, r, http.StatusBadRequest, "expected JSON with notes, tags and edits")
		return
	}
	if in.Notes == nil || in.Edits == nil {
		apiError(w, r, http.StatusBadRequest, `"notes" and "edits" are required`)
		return
	}
	notes := strings.ReplaceAll(*in.Notes, "\r\n", "\n")
	tags, err := pages.ParseTags(in.Tags)
	var deleted bool
	var edits int64
	if err == nil {
		deleted, edits, err = s.Pages.Save(r.Context(), currentUser(r).ID, id, *in.Edits, notes, tags)
	}
	var invalid *pages.ValidationError
	var changed *pages.ChangedError
	switch {
	case errors.Is(err, pages.ErrNotFound):
		apiError(w, r, http.StatusNotFound, "no such page")
	case errors.As(err, &invalid):
		apiError(w, r, http.StatusBadRequest, invalid.Msg)
	case errors.As(err, &changed):
		ct := changed.Tags
		if ct == nil {
			ct = []string{}
		}
		writeJSON(w, http.StatusConflict, map[string]any{"error": "changed", "notes": changed.Notes, "tags": ct, "edits": changed.Edits})
	case err != nil:
		s.Logger.Error("saving a page", "err", err)
		apiError(w, r, http.StatusInternalServerError, "could not save")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"edits": edits, "deleted": deleted})
	}
}

// apiTags is GET /api/ext/tags: the key owner's tags, for suggestions.
func (s *server) apiTags(w http.ResponseWriter, r *http.Request) {
	tags, err := s.Pages.Tags(r.Context(), currentUser(r).ID)
	if err != nil {
		s.Logger.Error("tags", "err", err)
		apiError(w, r, http.StatusInternalServerError, "could not load tags")
		return
	}
	if tags == nil {
		tags = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags})
}

// apiPageThumb is GET /api/ext/pages/{id}/thumb: a page's capture thumbnail
// for the popup, which authenticates with its device key (the web route is
// behind Cloudflare Access).
func (s *server) apiPageThumb(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		apiError(w, r, http.StatusNotFound, "no such capture")
		return
	}
	ct, data, err := s.Pages.CaptureImage(r.Context(), currentUser(r).ID, id, "thumb")
	if errors.Is(err, pages.ErrNotFound) {
		apiError(w, r, http.StatusNotFound, "no such capture")
		return
	}
	if err != nil {
		s.Logger.Error("capture thumb", "err", err)
		apiError(w, r, http.StatusInternalServerError, "could not load the thumbnail")
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}
