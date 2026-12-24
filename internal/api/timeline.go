package api

import (
	"net/http"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Timeline (docs/api.md, Timeline).
func (a *API) registerTimelineRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /projects/{id}/timeline", a.getTimeline)
}

func (a *API) getTimeline(w http.ResponseWriter, r *http.Request) error {
	projectID, _, err := a.pathProject(r, store.RoleViewer)
	if err != nil {
		return err
	}
	includeDone, err := httpx.QueryBool(r, "include_done", true)
	if err != nil {
		return err
	}
	tasks, edges, err := a.store.Timeline(r.Context(), a.store.DB(), projectID, includeDone)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tasks": tasks, "edges": edges})
	return nil
}
