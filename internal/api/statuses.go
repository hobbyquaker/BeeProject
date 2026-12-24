package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Statuses (docs/api.md, Statuses). Only owners change them.
func (a *API) registerStatusRoutes(mux *http.ServeMux) {
	a.route(mux, "POST /projects/{id}/statuses", a.createStatus)
	a.route(mux, "PUT /projects/{id}/statuses/order", a.orderStatuses)
	a.route(mux, "PATCH /statuses/{id}", a.updateStatus)
	a.route(mux, "DELETE /statuses/{id}", a.deleteStatus)
}

const msgWrongCategory = "must be backlog, ready, active or done"

// pathStatus reads {id} as a status id and checks that the caller owns its project.
func (a *API) pathStatus(r *http.Request) (*store.Status, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	st, err := a.store.Status(r.Context(), a.store.DB(), id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, httpx.NotFound("status not found")
	}
	if err != nil {
		return nil, err
	}
	return st, a.requireRoleFor(r, "status", st.ProjectID, store.RoleOwner)
}

func (a *API) createStatus(w http.ResponseWriter, r *http.Request) error {
	projectID, _, err := a.pathProject(r, store.RoleOwner)
	if err != nil {
		return err
	}
	var in struct {
		Name     string  `json:"name"`
		Category string  `json:"category"`
		Color    *string `json:"color"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	name := strings.TrimSpace(in.Name)
	checkSettingName(&v, name, maxSettingName)
	v.Check(store.ValidCategory(in.Category), "category", msgWrongCategory)
	color := categoryColor(in.Category)
	if in.Color != nil {
		color = checkHexColor(&v, *in.Color)
	}
	if err := v.Err(); err != nil {
		return err
	}
	st, err := a.store.CreateStatus(r.Context(), projectID, currentUser(r).ID, name, in.Category, color)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, st)
	return nil
}

// categoryColor is the colour of a status created without one: that of the first default
// status of the category.
func categoryColor(category string) string {
	for _, st := range store.DefaultStatuses {
		if st.Category == category {
			return st.Color
		}
	}
	return ""
}

func (a *API) updateStatus(w http.ResponseWriter, r *http.Request) error {
	st, err := a.pathStatus(r)
	if err != nil {
		return err
	}
	var in struct {
		Name     httpx.Optional[string] `json:"name"`
		Category httpx.Optional[string] `json:"category"`
		Color    httpx.Optional[string] `json:"color"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	name := patchSettingName(&v, in.Name, maxSettingName)
	v.Check(!in.Category.Set || store.ValidCategory(in.Category.Value), "category", msgWrongCategory)
	color := patchHexColor(&v, in.Color)
	if err := v.Err(); err != nil {
		return err
	}
	st, err = a.store.UpdateStatus(r.Context(), st.ID, currentUser(r).ID, name, in.Category.Ptr(), color)
	if err != nil {
		return statusError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, st)
	return nil
}

func (a *API) orderStatuses(w http.ResponseWriter, r *http.Request) error {
	projectID, _, err := a.pathProject(r, store.RoleOwner)
	if err != nil {
		return err
	}
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	list, err := a.store.OrderStatuses(r.Context(), projectID, currentUser(r).ID, in.IDs)
	if err != nil {
		return statusError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) deleteStatus(w http.ResponseWriter, r *http.Request) error {
	st, err := a.pathStatus(r)
	if err != nil {
		return err
	}
	moveTo, _, err := httpx.QueryID(r, "move_to")
	if err != nil {
		return err
	}
	if err := a.store.DeleteStatus(r.Context(), st.ID, currentUser(r).ID, moveTo); err != nil {
		return statusError(err)
	}
	httpx.NoContent(w)
	return nil
}

func statusError(err error) error {
	switch {
	case errors.Is(err, store.ErrLastDoneStatus):
		return httpx.Conflict("%s", err)
	case errors.Is(err, store.ErrMoveToRequired), errors.Is(err, store.ErrMoveToInvalid):
		return httpx.Invalid("move_to", err.Error())
	case errors.Is(err, store.ErrStatusOrder):
		return httpx.Invalid("ids", err.Error())
	}
	return err
}
