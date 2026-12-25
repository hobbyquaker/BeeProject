package api

import (
	"errors"
	"net/http"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Task dependencies (docs/api.md, Tasks). Roadmap items 7 and 90.
func (a *API) registerDependencyRoutes(mux *http.ServeMux) {
	a.route(mux, "POST /tasks/{id}/dependencies", a.addDependency)
	a.route(mux, "DELETE /tasks/{id}/dependencies/{blocked_by_id}", a.removeDependency)
	a.route(mux, "POST /tasks/{id}/option-dependencies", a.addOptionDependency)
	a.route(mux, "DELETE /tasks/{id}/option-dependencies/{option_id}", a.removeOptionDependency)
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

// addOptionDependency follows the rules of addDependency; the other side is the task the decision is on.
func (a *API) addOptionDependency(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	var in struct {
		OptionID int64 `json:"option_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.OptionID < 1 {
		return httpx.Invalid("option_id", "is required")
	}
	ctx, db := r.Context(), a.store.DB()
	decisionID, err := a.store.DecisionOfOption(ctx, db, in.OptionID)
	if err == nil {
		var d *store.Decision
		if d, err = a.store.Decision(ctx, db, decisionID); err == nil {
			_, _, err = a.store.TaskRole(ctx, db, d.TaskID, currentUser(r).ID)
		}
	}
	if errors.Is(err, store.ErrNotFound) {
		return httpx.Invalid("option_id", "decision option not found")
	}
	if err != nil {
		return err
	}
	if err := a.store.AddOptionDependency(ctx, currentUser(r).ID, taskID, in.OptionID); err != nil {
		if errors.Is(err, store.ErrTaskDependencyCycle) {
			return httpx.DependencyCycle("the decision is on the task itself")
		}
		return taskError(err)
	}
	return a.writeTask(w, r, http.StatusOK, taskID)
}

// removeOptionDependency needs the member role in the task's project only, like removeDependency.
func (a *API) removeOptionDependency(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	optionID, err := httpx.PathID(r, "option_id")
	if err != nil {
		return err
	}
	if err := a.store.RemoveOptionDependency(r.Context(), currentUser(r).ID, taskID, optionID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return httpx.NotFound("dependency not found")
		}
		return err
	}
	return a.writeTask(w, r, http.StatusOK, taskID)
}
