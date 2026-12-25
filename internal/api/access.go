package api

import (
	"errors"
	"net/http"

	"github.com/hobbyquaker/BeeProject/internal/auth"
	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// currentUser returns the signed-in user of an API request. Every route registered with
// API.route has one.
func currentUser(r *http.Request) *store.User {
	u := auth.UserFromContext(r.Context())
	if u == nil {
		panic("api: handler reached without a user; is the route registered through API.route?")
	}
	return u
}

// requireProjectRole checks that the caller has at least the role min in the project and
// returns the actual role. Non-members (and unknown projects) get the contract's 404, members
// with too low a role a 403.
func (a *API) requireProjectRole(r *http.Request, projectID int64, min store.Role) (store.Role, error) {
	role, err := a.store.ProjectRole(r.Context(), a.store.DB(), projectID, currentUser(r).ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", httpx.NotFound("project not found")
		}
		return "", err
	}
	return role, checkRole(role, min)
}

// requireTaskRole is requireProjectRole for the project of a task. It returns that project's
// id too. An unknown task and a task in a project of others are the same 404.
func (a *API) requireTaskRole(r *http.Request, taskID int64, min store.Role) (projectID int64, role store.Role, err error) {
	projectID, role, err = a.store.TaskRole(r.Context(), a.store.DB(), taskID, currentUser(r).ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return 0, "", httpx.NotFound("task not found")
		}
		return 0, "", err
	}
	return projectID, role, checkRole(role, min)
}

// pathProject reads the {id} path value as a project id and checks the caller's role.
func (a *API) pathProject(r *http.Request, min store.Role) (projectID int64, role store.Role, err error) {
	if projectID, err = httpx.PathID(r, "id"); err != nil {
		return 0, "", err
	}
	role, err = a.requireProjectRole(r, projectID, min)
	return projectID, role, err
}

// projectScope is what a view covers: the project in the path (/projects/{id}/todo), at least as a
// viewer, or without one (/todo) all of the caller's projects that are not archived.
func (a *API) projectScope(r *http.Request) ([]int64, error) {
	if r.PathValue("id") == "" {
		return a.store.ActiveProjectIDs(r.Context(), a.store.DB(), currentUser(r).ID)
	}
	id, _, err := a.pathProject(r, store.RoleViewer)
	return []int64{id}, err
}

// pathTask reads the {id} path value as a task id and checks the caller's role in its project.
func (a *API) pathTask(r *http.Request, min store.Role) (taskID, projectID int64, role store.Role, err error) {
	if taskID, err = httpx.PathID(r, "id"); err != nil {
		return 0, 0, "", err
	}
	projectID, role, err = a.requireTaskRole(r, taskID, min)
	return taskID, projectID, role, err
}

func checkRole(have, min store.Role) error {
	if have.AtLeast(min) {
		return nil
	}
	switch min {
	case store.RoleOwner:
		return httpx.Forbidden("only an owner of the project can do this")
	default:
		return httpx.Forbidden("viewers cannot change anything in the project")
	}
}
