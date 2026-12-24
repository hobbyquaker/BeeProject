package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Labels (docs/api.md, Labels). Every member may change them.
func (a *API) registerLabelRoutes(mux *http.ServeMux) {
	a.route(mux, "POST /projects/{id}/labels", a.createLabel)
	a.route(mux, "PATCH /labels/{id}", a.updateLabel)
	a.route(mux, "DELETE /labels/{id}", a.deleteLabel)
}

// pathLabel reads {id} as a label id and checks that the caller is a member of its project.
func (a *API) pathLabel(r *http.Request) (*store.Label, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	l, err := a.store.Label(r.Context(), a.store.DB(), id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, httpx.NotFound("label not found")
	}
	if err != nil {
		return nil, err
	}
	return l, a.requireRoleFor(r, "label", l.ProjectID, store.RoleMember)
}

func (a *API) createLabel(w http.ResponseWriter, r *http.Request) error {
	projectID, _, err := a.pathProject(r, store.RoleMember)
	if err != nil {
		return err
	}
	var in struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	name := strings.TrimSpace(in.Name)
	checkSettingName(&v, name, maxSettingName)
	color := checkHexColor(&v, in.Color)
	if err := v.Err(); err != nil {
		return err
	}
	l, err := a.store.CreateLabel(r.Context(), projectID, currentUser(r).ID, name, color)
	if err != nil {
		return labelError(err)
	}
	httpx.WriteJSON(w, http.StatusCreated, l)
	return nil
}

func (a *API) updateLabel(w http.ResponseWriter, r *http.Request) error {
	l, err := a.pathLabel(r)
	if err != nil {
		return err
	}
	var in struct {
		Name  httpx.Optional[string] `json:"name"`
		Color httpx.Optional[string] `json:"color"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	name := patchSettingName(&v, in.Name, maxSettingName)
	color := patchHexColor(&v, in.Color)
	if err := v.Err(); err != nil {
		return err
	}
	l, err = a.store.UpdateLabel(r.Context(), l.ID, currentUser(r).ID, name, color)
	if err != nil {
		return labelError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, l)
	return nil
}

func (a *API) deleteLabel(w http.ResponseWriter, r *http.Request) error {
	l, err := a.pathLabel(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteLabel(r.Context(), l.ID, currentUser(r).ID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func labelError(err error) error {
	if store.IsUniqueViolation(err) {
		return httpx.Conflict("the project already has a label with this name")
	}
	return err
}
