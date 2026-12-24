package api

import (
	"net/http"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// GET /search (docs/api.md, Tasks). Roadmap item 7.
func (a *API) registerSearchRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /search", a.search)
}

// search looks through the tasks of the caller's projects, or of one of them.
func (a *API) search(w http.ResponseWriter, r *http.Request) error {
	limit, err := httpx.QueryInt(r, "limit", 20, 1, 100)
	if err != nil {
		return err
	}
	var project *int64
	if id, ok, err := httpx.QueryID(r, "project_id"); err != nil {
		return err
	} else if ok {
		if _, err := a.requireProjectRole(r, id, store.RoleViewer); err != nil {
			return err
		}
		project = &id
	}
	list, err := a.store.SearchTasks(r.Context(), a.store.DB(), currentUser(r).ID, boundedQuery(r.URL.Query().Get("q")), project, limit)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

// Every word of a query is several LIKE terms over all descriptions, so a query is cut to what a
// person types: maxQueryWords words, maxQueryRunes characters.
const (
	maxQueryWords = 12
	maxQueryRunes = 200
)

func boundedQuery(q string) string {
	if r := []rune(q); len(r) > maxQueryRunes {
		q = string(r[:maxQueryRunes])
	}
	if words := strings.Fields(q); len(words) > maxQueryWords {
		q = strings.Join(words[:maxQueryWords], " ")
	}
	return q
}
