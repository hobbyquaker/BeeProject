package api

import (
	"context"
	"net/http"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// The trash of a project (docs/api.md, Trash).
func (a *API) registerTrashRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /projects/{id}/trash", a.listTrash)
	a.route(mux, "POST /trash/{id}/restore", a.restoreTask)
	a.route(mux, "DELETE /trash/{id}", a.purgeTask)
	a.addJob("old trash", time.Hour, func(ctx context.Context) error { return a.emptyTrash(ctx, time.Now()) })
}

func (a *API) listTrash(w http.ResponseWriter, r *http.Request) error {
	id, _, err := a.pathProject(r, store.RoleMember)
	if err != nil {
		return err
	}
	list, err := a.store.Trash(r.Context(), a.store.DB(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) restoreTask(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathTrash(r, store.RoleMember)
	if err != nil {
		return err
	}
	var in struct {
		Undo bool `json:"undo"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if err := a.store.RestoreTask(r.Context(), currentUser(r).ID, id, in.Undo); err != nil {
		return err
	}
	return a.writeTask(w, r, http.StatusOK, id)
}

func (a *API) purgeTask(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathTrash(r, store.RoleOwner)
	if err != nil {
		return err
	}
	files, err := a.store.PurgeTask(r.Context(), currentUser(r).ID, id)
	if err != nil {
		return err
	}
	for _, name := range files {
		a.removeUpload(name)
	}
	httpx.NoContent(w)
	return nil
}

// pathTrash returns the id of a task in the trash, after checking the caller's role in its project.
func (a *API) pathTrash(r *http.Request, min store.Role) (int64, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return 0, err
	}
	projectID, err := a.store.TrashProjectID(r.Context(), a.store.DB(), id)
	if err != nil {
		return 0, err
	}
	_, err = a.requireResourceRole(r, projectID, min)
	return id, err
}

// emptyTrash is the periodic job: what was deleted store.TrashDays ago goes for good, with its files.
func (a *API) emptyTrash(ctx context.Context, now time.Time) error {
	files, err := a.store.EmptyTrash(ctx, now)
	if err != nil {
		return err
	}
	for _, name := range files {
		a.removeUpload(name)
	}
	return nil
}
