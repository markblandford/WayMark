package web

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/markblandford/waymark/internal/pages"
)

// MaxCaptureBody bounds a capture upload (two small images and the text).
const MaxCaptureBody = 1 << 20

// imageType detects WebP or JPEG from the bytes; anything else is "".
func imageType(b []byte) string {
	switch {
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "image/jpeg"
	}
	return ""
}

// readPart reads one uploaded file, refusing it past max bytes.
func readPart(r *http.Request, name string, max int) ([]byte, error) {
	f, _, err := r.FormFile(name)
	if err != nil {
		return nil, fmt.Errorf("%s is missing", name)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, fmt.Errorf("%s is larger than %d bytes", name, max)
	}
	return b, nil
}

// apiCapturePost is POST /api/ext/captures (multipart): url, kind, title,
// excerpt, text, and the files image and thumb.
func (s *server) apiCapturePost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxCaptureBody)
	if err := r.ParseMultipartForm(MaxCaptureBody); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			apiError(w, r, http.StatusRequestEntityTooLarge, "capture is larger than 1 MiB")
			return
		}
		apiError(w, r, http.StatusBadRequest, "expected a multipart/form-data capture")
		return
	}
	in := pages.CaptureInput{
		Kind: r.FormValue("kind"), Title: r.FormValue("title"), Excerpt: r.FormValue("excerpt"), Text: r.FormValue("text"),
	}
	bad := func(msg string) { apiError(w, r, http.StatusBadRequest, msg) }
	switch {
	case in.Kind != "click" && in.Kind != "auto":
		bad(`"kind" must be "click" or "auto"`)
		return
	case utf8.RuneCountInString(in.Title) > pages.MaxCaptureTitle:
		bad(fmt.Sprintf("title is longer than %d characters", pages.MaxCaptureTitle))
		return
	case utf8.RuneCountInString(in.Excerpt) > pages.MaxCaptureExcerpt:
		bad(fmt.Sprintf("excerpt is longer than %d characters", pages.MaxCaptureExcerpt))
		return
	case len(in.Text) > pages.MaxCaptureText:
		bad(fmt.Sprintf("text is larger than %d bytes", pages.MaxCaptureText))
		return
	case !utf8.ValidString(in.Title + in.Excerpt + in.Text):
		bad("title, excerpt and text must be UTF-8")
		return
	}
	var err error
	if in.Image, err = readPart(r, "image", pages.MaxCaptureImage); err != nil {
		bad(err.Error())
		return
	}
	if in.Thumb, err = readPart(r, "thumb", pages.MaxCaptureThumb); err != nil {
		bad(err.Error())
		return
	}
	in.ImageType = imageType(in.Image)
	if in.ImageType == "" || imageType(in.Thumb) != in.ImageType {
		bad("image and thumb must both be WebP or both JPEG")
		return
	}
	id, err := s.Pages.SaveCapture(r.Context(), currentUser(r).ID, r.FormValue("url"), in)
	switch {
	case errors.Is(err, pages.ErrNotFound):
		apiError(w, r, http.StatusNotFound, "no page for this address: bookmark it first")
		return
	case errors.Is(err, pages.ErrCaptureNotNeeded):
		apiError(w, r, http.StatusConflict, err.Error())
		return
	case err != nil:
		s.Logger.Error("saving a capture", "err", err)
		apiError(w, r, http.StatusInternalServerError, "could not save the capture")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"pageId": id, "kind": in.Kind})
}

// apiCaptureNeeded is GET /api/ext/captures/needed?url=.
func (s *server) apiCaptureNeeded(w http.ResponseWriter, r *http.Request) {
	need, reason, err := s.Pages.CaptureNeeded(r.Context(), currentUser(r).ID, r.URL.Query().Get("url"))
	if err != nil {
		s.Logger.Error("capture needed", "err", err)
		apiError(w, r, http.StatusInternalServerError, "could not check")
		return
	}
	if need {
		writeJSON(w, http.StatusOK, map[string]bool{"needed": true})
		return
	}
	// The reason lets the extension ask again later about a bookmark that
	// simply hasn't synced yet ("no-page").
	writeJSON(w, http.StatusOK, map[string]any{"needed": false, "reason": reason})
}

// captureImage serves a page's capture image or thumbnail to its owner.
func (s *server) captureImage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	size := r.URL.Query().Get("size")
	if size != "thumb" {
		size = "image"
	}
	ct, data, err := s.Pages.CaptureImage(r.Context(), currentUser(r).ID, id, size)
	if errors.Is(err, pages.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}
