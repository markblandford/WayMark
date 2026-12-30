package web

import (
	"net/http"
	"net/url"
)

type domainRow struct {
	Domain string
	Count  int
	Href   string
	Ignore string // confirmation link for ignoring the domain
}

func (s *server) domains(w http.ResponseWriter, r *http.Request) {
	ds, err := s.Pages.Domains(r.Context(), currentUser(r).ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	rows := make([]domainRow, 0, len(ds))
	for _, d := range ds {
		rows = append(rows, domainRow{d.Domain, d.Count, "/pages?" + url.Values{"domain": {d.Domain}}.Encode(),
			"/ignored/confirm?" + url.Values{"site": {d.Domain}, "return": {"/domains"}}.Encode()})
	}
	s.render(w, r, http.StatusOK, "domains.html", "Domains", rows)
}
