package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/markblandford/waymark/internal/apikeys"
)

type devicesData struct {
	Keys   []apikeys.Key
	NewKey string // set only in the response that creates a key
	Error  string
	Name   string // re-filled after a validation error
}

func (s *server) devicesPage(w http.ResponseWriter, r *http.Request, status int, d devicesData) {
	keys, err := s.Keys.List(r.Context(), currentUser(r).ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d.Keys = keys
	s.render(w, r, status, "devices.html", "Devices", d)
}

func (s *server) devices(w http.ResponseWriter, r *http.Request) {
	// ?name= suggests a name for a new key (the extension's setup links here).
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	s.devicesPage(w, r, http.StatusOK, devicesData{Name: name})
}

// createDevice shows the new key in its own response rather than redirecting,
// so the key never appears in a URL, a session or the browser history.
func (s *server) createDevice(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("name")
	plain, _, err := s.Keys.Create(r.Context(), currentUser(r).ID, name)
	if errors.Is(err, apikeys.ErrInvalidName) {
		s.devicesPage(w, r, http.StatusBadRequest, devicesData{Error: err.Error(), Name: name})
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.devicesPage(w, r, http.StatusOK, devicesData{NewKey: plain})
}

func (s *server) revokeDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		s.pageError(w, r, http.StatusNotFound, "No such key.")
		return
	}
	err := s.Keys.Revoke(r.Context(), currentUser(r).ID, id)
	if errors.Is(err, apikeys.ErrNotFound) {
		s.pageError(w, r, http.StatusNotFound, "No such key.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// 303 See Other: after a POST, tell the browser to GET the list.
	http.Redirect(w, r, "/devices", http.StatusSeeOther)
}

func (s *server) apiMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	writeJSON(w, http.StatusOK, map[string]any{"id": u.ID, "email": u.Email})
}
