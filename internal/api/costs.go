package api

import (
	"net/http"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// The cost summary (docs/api.md, Contractors and commissions).
func (a *API) registerCostRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /projects/{id}/costs", a.projectCosts)
}

func (a *API) projectCosts(w http.ResponseWriter, r *http.Request) error {
	projectID, _, err := a.pathProject(r, store.RoleViewer)
	if err != nil {
		return err
	}
	costs, err := a.store.ProjectCosts(r.Context(), a.store.DB(), projectID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, costs)
	return nil
}
