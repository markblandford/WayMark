package web

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/markblandford/waymark/internal/users"
)

type adminData struct {
	Users []users.User
	Added string // email just added; shows the Access-policy reminder
	Error string
	Email string // re-filled after a validation error
}

func (s *server) adminPage(w http.ResponseWriter, r *http.Request, status int, d adminData) {
	all, err := s.Users.List(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d.Users = all
	s.render(w, r, status, "admin_users.html", "Users", d)
}

func (s *server) adminUsers(w http.ResponseWriter, r *http.Request) {
	s.adminPage(w, r, http.StatusOK, adminData{Added: r.URL.Query().Get("added")})
}

func (s *server) adminAddUser(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	u, err := s.Users.Create(r.Context(), email)
	switch {
	case errors.Is(err, users.ErrInvalidEmail):
		s.adminPage(w, r, http.StatusBadRequest, adminData{Error: "That is not a valid email address.", Email: email})
		return
	case errors.Is(err, users.ErrExists):
		s.adminPage(w, r, http.StatusConflict, adminData{Error: "A user with that email already exists.", Email: email})
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/users?added="+url.QueryEscape(u.Email), http.StatusSeeOther)
}

func (s *server) adminUserAction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		s.pageError(w, r, http.StatusNotFound, "No such user.")
		return
	}
	ctx := r.Context()
	var err error
	switch r.PathValue("action") {
	case "disable":
		err = s.Users.Disable(ctx, id)
	case "enable":
		err = s.Users.Enable(ctx, id)
	case "grant-admin":
		err = s.Users.SetAdmin(ctx, id, true)
	case "remove-admin":
		err = s.Users.SetAdmin(ctx, id, false)
	default:
		s.pageError(w, r, http.StatusNotFound, "Unknown action.")
		return
	}
	switch {
	case errors.Is(err, users.ErrNotFound):
		s.pageError(w, r, http.StatusNotFound, "No such user.")
	case errors.Is(err, users.ErrLastAdmin):
		s.adminPage(w, r, http.StatusConflict, adminData{Error: "At least one enabled admin is required."})
	case errors.Is(err, users.ErrDisabled):
		s.adminPage(w, r, http.StatusConflict, adminData{Error: "Enable this user before making them an admin."})
	case err != nil:
		s.serverError(w, r, err)
	default:
		http.Redirect(w, r, "/admin/users", http.StatusSeeOther)
	}
}
