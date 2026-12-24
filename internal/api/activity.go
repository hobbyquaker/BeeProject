package api

import (
	"net/http"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// GET /tasks/{id}/activity (docs/api.md, Comments and activity). Roadmap item 7.
func (a *API) registerActivityRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /tasks/{id}/activity", a.listActivity)
}

func (a *API) listActivity(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleViewer)
	if err != nil {
		return err
	}
	list, err := a.store.TaskActivity(r.Context(), a.store.DB(), taskID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}
