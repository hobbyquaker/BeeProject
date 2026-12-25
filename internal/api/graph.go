package api

import (
	"net/http"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
)

// Dependency graph (docs/api.md, Dependency graph).
func (a *API) registerGraphRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /projects/{id}/graph", a.getGraph)
	a.route(mux, "GET /graph", a.getGraph)
}

func (a *API) getGraph(w http.ResponseWriter, r *http.Request) error {
	projectIDs, err := a.projectScope(r)
	if err != nil {
		return err
	}
	includeDone, err := httpx.QueryBool(r, "include_done", false)
	if err != nil {
		return err
	}
	nodes, edges, err := a.store.DependencyGraph(r.Context(), a.store.DB(), projectIDs, currentUser(r).ID, includeDone)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"nodes": nodes, "edges": edges})
	return nil
}
