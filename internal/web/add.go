package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/markblandford/waymark/internal/tree"
)

type addData struct {
	URL, Title string // pre-filled or re-filled form values
	Saved      int64  // version created by the last save
	Already    bool   // the last save was already in the Inbox
	AlsoIn     []string
	Error      string
}

// addPage shows the Add bookmark form. It never saves anything on GET, even
// with url and title in the address: those only pre-fill the form.
func (s *server) addPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d := addData{URL: q.Get("url"), Title: q.Get("title"), Already: q.Get("already") == "1", AlsoIn: q["also"]}
	d.Saved, _ = strconv.ParseInt(q.Get("saved"), 10, 64)
	if d.Saved > 0 || d.Already {
		d.URL, d.Title = "", ""
	}
	s.render(w, r, http.StatusOK, "add.html", "Add bookmark", d)
}

func (s *server) addSave(w http.ResponseWriter, r *http.Request) {
	in := addData{URL: r.FormValue("url"), Title: r.FormValue("title")}
	res, err := s.saveToInbox(r, tree.InboxWeb, 0, in.URL, in.Title)
	var invalid *tree.ValidationError
	switch {
	case errors.As(err, &invalid):
		in.Error = "Could not save: " + invalid.Msg + "."
		s.render(w, r, http.StatusBadRequest, "add.html", "Add bookmark", in)
		return
	case err != nil:
		s.serverError(w, r, err)
		return
	}
	q := url.Values{}
	if res.Added {
		q.Set("saved", strconv.FormatInt(res.Version, 10))
	} else {
		q.Set("already", "1")
	}
	for _, p := range res.AlsoIn {
		q.Add("also", p)
	}
	http.Redirect(w, r, "/add?"+q.Encode(), http.StatusSeeOther)
}
