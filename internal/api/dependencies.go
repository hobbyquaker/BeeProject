package api

import (
	"errors"
	"net/http"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Task dependencies (docs/api.md, Tasks). Roadmap item 7.
func (a *API) registerDependencyRoutes(mux *http.ServeMux) {
	a.route(mux, "POST /tasks/{id}/dependencies", a.addDependency)
	a.route(mux, "DELETE /tasks/{id}/dependencies/{blocked_by_id}", a.removeDependency)
}

// addDependency needs the member role in the task's project and at least viewer in the
// blocker's. A blocker the caller cannot see is the same as one that does not exist.
func (a *API) addDependency(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	var in struct {
		BlockedByID int64 `json:"blocked_by_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.BlockedByID < 1 {
		return httpx.Invalid("blocked_by_id", "is required")
	}
	if _, _, err := a.store.TaskRole(r.Context(), a.store.DB(), in.BlockedByID, currentUser(r).ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return httpx.Invalid("blocked_by_id", "task not found")
		}
		return err
	}
	if err := a.store.AddTaskDependency(r.Context(), currentUser(r).ID, taskID, in.BlockedByID); err != nil {
		return taskError(err)
	}
	return a.writeTask(w, r, http.StatusOK, taskID)
}

// removeDependency needs the member role in the task's project only: a member can also drop a
// blocker from a project they cannot see (it is listed in the restricted form, with its id).
func (a *API) removeDependency(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	blockerID, err := httpx.PathID(r, "blocked_by_id")
	if err != nil {
		return err
	}
	if err := a.store.RemoveTaskDependency(r.Context(), currentUser(r).ID, taskID, blockerID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return httpx.NotFound("dependency not found")
		}
		return err
	}
	return a.writeTask(w, r, http.StatusOK, taskID)
}
