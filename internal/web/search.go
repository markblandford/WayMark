package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/markblandford/waymark/internal/pages"
)

// API search limits.
const (
	apiSearchDefault = 20
	apiSearchMax     = 100
)

type apiSearchResult struct {
	ID          int64  `json:"id"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Domain      string `json:"domain"`
	Description string `json:"description"`
	Bookmarked  bool   `json:"bookmarked"`
}

// apiSearch is GET /api/ext/search?q=&limit=: the key owner's pages
// matching q, most relevant first, as plain text (no highlighting).
func (s *server) apiSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := apiSearchDefault
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > apiSearchMax {
			apiError(w, r, http.StatusBadRequest, "limit must be a whole number from 1 to 100")
			return
		}
		limit = n
	}
	results := []apiSearchResult{} // [] rather than null when nothing matches
	query := strings.TrimSpace(q.Get("q"))
	if !pages.ParseQuery(query).Empty() {
		rs, err := s.Pages.Search(r.Context(), currentUser(r).ID, pages.Filter{Query: query}, limit)
		if err != nil {
			s.Logger.Error("search", "err", err)
			apiError(w, r, http.StatusInternalServerError, "search failed")
			return
		}
		for _, p := range rs {
			results = append(results, apiSearchResult{p.ID, p.Key, p.DisplayTitle(), p.Domain, p.Description, p.Bookmarked})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}
