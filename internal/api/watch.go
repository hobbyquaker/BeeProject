package api

import (
	"net/http"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Watching tasks and projects (docs/api.md, Watching, e-mail and the summary). Everyone who can
// see a task can watch it: a viewer too.
func (a *API) registerWatchRoutes(mux *http.ServeMux) {
	a.route(mux, "PUT /tasks/{id}/watch", a.watchTask(true))
	a.route(mux, "DELETE /tasks/{id}/watch", a.watchTask(false))
	a.route(mux, "PUT /projects/{id}/watch", a.watchProject(true))
	a.route(mux, "DELETE /projects/{id}/watch", a.watchProject(false))
}

func (a *API) watchTask(on bool) HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		taskID, projectID, _, err := a.pathTask(r, store.RoleViewer)
		if err != nil {
			return err
		}
		user := currentUser(r).ID
		if err := a.store.SetTaskWatch(r.Context(), projectID, taskID, user, on); err != nil {
			return err
		}
		watching, reason, err := a.store.TaskWatch(r.Context(), a.store.DB(), taskID, user)
		if err != nil {
			return err
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"watching": watching, "reason": reason})
		return nil
	}
}

func (a *API) watchProject(on bool) HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		projectID, _, err := a.pathProject(r, store.RoleViewer)
		if err != nil {
			return err
		}
		if err := a.store.SetProjectWatch(r.Context(), projectID, currentUser(r).ID, on); err != nil {
			return err
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"watching": on})
		return nil
	}
}
