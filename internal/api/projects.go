package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Projects and members (docs/api.md, Projects).
func (a *API) registerProjectRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /projects", a.listProjects)
	a.route(mux, "POST /projects", a.createProject)
	a.route(mux, "POST /projects/{id}/duplicate", a.duplicateProject)
	a.route(mux, "GET /projects/{id}", a.getProject)
	a.route(mux, "PATCH /projects/{id}", a.updateProject)
	a.route(mux, "DELETE /projects/{id}", a.deleteProject)
	a.route(mux, "PUT /projects/{id}/members/{user_id}", a.putMember)
	a.route(mux, "DELETE /projects/{id}/members/{user_id}", a.deleteMember)
}

const (
	defaultCurrency  = "EUR"
	maxProjectName   = 100
	maxSettingName   = 50 // statuses and labels
	msgWrongCurrency = "must be a three-letter currency code (ISO 4217)"
	msgWrongDate     = "must be a date (YYYY-MM-DD)"
)

// projectColors are the keys of the palette for projects. What they look like is the interface's
// (web/src/lib/utils/projectColor.ts, app.css); a test compares the two lists.
var projectColors = []string{"rose", "peach", "vanilla", "pistachio", "sage", "lagoon", "sky", "lavender", "lilac", "stone"}

var (
	projectKeyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,5}$`)
	currencyPattern   = regexp.MustCompile(`^[A-Z]{3}$`)
	hexColorPattern   = regexp.MustCompile(`^#[0-9a-f]{6}$`)
)

// projectDetail is the answer of GET /projects/{id} and an entry of GET /projects?details=true. The members are part of every Project.
type projectDetail struct {
	store.Project
	Statuses []store.Status `json:"statuses"`
	Labels   []store.Label  `json:"labels"`
}

// projectDetail adds the statuses and labels to a project.
func (a *API) projectDetail(ctx context.Context, p store.Project) (projectDetail, error) {
	out, db := projectDetail{Project: p}, a.store.DB()
	var err error
	if out.Statuses, err = a.store.Statuses(ctx, db, p.ID); err != nil {
		return out, err
	}
	out.Labels, err = a.store.Labels(ctx, db, p.ID)
	return out, err
}

func (a *API) listProjects(w http.ResponseWriter, r *http.Request) error {
	archived, err := httpx.QueryBool(r, "archived", false)
	if err != nil {
		return err
	}
	details, err := httpx.QueryBool(r, "details", false)
	if err != nil {
		return err
	}
	ctx, db := r.Context(), a.store.DB()
	list, err := a.store.Projects(ctx, db, currentUser(r).ID, archived)
	if err != nil {
		return err
	}
	if details {
		out := make([]projectDetail, len(list))
		for i, p := range list {
			if out[i], err = a.projectDetail(ctx, p); err != nil {
				return err
			}
		}
		httpx.WriteJSON(w, http.StatusOK, out)
		return nil
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) createProject(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Key         string  `json:"key"`
		Name        string  `json:"name"`
		Description string  `json:"description"`
		Currency    *string `json:"currency"`
		TargetDate  *string `json:"target_date"`
		Locale      *string `json:"locale"` // language of the default statuses' names
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	p := store.NewProject{
		Key: normalCode(in.Key), Name: strings.TrimSpace(in.Name), Description: in.Description,
		Currency: defaultCurrency, TargetDate: in.TargetDate, Locale: "en",
	}
	if in.Locale != nil {
		p.Locale = *in.Locale
	}
	if in.Currency != nil {
		p.Currency = normalCode(*in.Currency)
	}
	var v httpx.Validator
	checkProjectKey(&v, p.Key)
	checkSettingName(&v, p.Name, maxProjectName)
	v.Check(currencyPattern.MatchString(p.Currency), "currency", msgWrongCurrency)
	v.Check(p.TargetDate == nil || store.ValidDate(*p.TargetDate), "target_date", msgWrongDate)
	v.Check(store.ValidProjectLocale(p.Locale), "locale", "must be de or en")
	if err := v.Err(); err != nil {
		return err
	}
	project, err := a.store.CreateProject(r.Context(), currentUser(r).ID, p)
	if store.IsUniqueViolation(err) {
		return httpx.Conflict("the project key %s is already in use", p.Key)
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, project)
	return nil
}

func (a *API) getProject(w http.ResponseWriter, r *http.Request) error {
	id, _, err := a.pathProject(r, store.RoleViewer)
	if err != nil {
		return err
	}
	ctx, db := r.Context(), a.store.DB()
	project, err := a.store.Project(ctx, db, id, currentUser(r).ID)
	if err != nil {
		return err
	}
	out, err := a.projectDetail(ctx, *project)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (a *API) updateProject(w http.ResponseWriter, r *http.Request) error {
	id, _, err := a.pathProject(r, store.RoleOwner)
	if err != nil {
		return err
	}
	var in struct {
		Name        httpx.Optional[string] `json:"name"`
		Description httpx.Optional[string] `json:"description"`
		Archived    httpx.Optional[bool]   `json:"archived"`
		Currency    httpx.Optional[string] `json:"currency"`
		TargetDate  httpx.Optional[string] `json:"target_date"`

		MultipleAssignees httpx.Optional[bool]   `json:"multiple_assignees"`
		Color             httpx.Optional[string] `json:"color"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	patch := store.ProjectPatch{
		Name:          patchSettingName(&v, in.Name, maxProjectName),
		Archived:      in.Archived.Ptr(),
		SetTargetDate: in.TargetDate.Set,
		TargetDate:    in.TargetDate.Ptr(),

		MultipleAssignees: in.MultipleAssignees.Ptr(),
		SetColor:          in.Color.Set,
		Color:             in.Color.Ptr(),
	}
	if in.Description.Set {
		patch.Description = &in.Description.Value // null empties it
	}
	v.Check(!in.Archived.Null, "archived", "must be true or false")
	v.Check(!in.MultipleAssignees.Null, "multiple_assignees", "must be true or false")
	v.Check(patch.Color == nil || slices.Contains(projectColors, *patch.Color), "color", "must be one of "+strings.Join(projectColors, ", ")+", or null")
	if in.Currency.Set {
		currency := normalCode(in.Currency.Value)
		v.Check(currencyPattern.MatchString(currency), "currency", msgWrongCurrency)
		patch.Currency = &currency
	}
	v.Check(patch.TargetDate == nil || store.ValidDate(*patch.TargetDate), "target_date", msgWrongDate)
	if err := v.Err(); err != nil {
		return err
	}
	user := currentUser(r)
	if err := a.store.UpdateProject(r.Context(), id, user.ID, patch); err != nil {
		return err
	}
	project, err := a.store.Project(r.Context(), a.store.DB(), id, user.ID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, project)
	return nil
}

func (a *API) deleteProject(w http.ResponseWriter, r *http.Request) error {
	id, _, err := a.pathProject(r, store.RoleOwner)
	if err != nil {
		return err
	}
	if err := a.store.DeleteProject(r.Context(), id, currentUser(r).ID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (a *API) putMember(w http.ResponseWriter, r *http.Request) error {
	id, _, err := a.pathProject(r, store.RoleOwner)
	if err != nil {
		return err
	}
	userID, err := httpx.PathID(r, "user_id")
	if err != nil {
		return err
	}
	var in struct {
		Role store.Role `json:"role"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if !in.Role.Valid() {
		return httpx.Invalid("role", "must be owner, member or viewer")
	}
	member, err := a.store.SetMember(r.Context(), id, currentUser(r).ID, userID, in.Role)
	if err != nil {
		return memberError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, member)
	return nil
}

// deleteMember removes someone from the project (owners), or lets the caller leave it: everyone
// may take themselves out, whatever their role. The last owner cannot go either way.
func (a *API) deleteMember(w http.ResponseWriter, r *http.Request) error {
	id, role, err := a.pathProject(r, store.RoleViewer)
	if err != nil {
		return err
	}
	userID, err := httpx.PathID(r, "user_id")
	if err != nil {
		return err
	}
	if userID != currentUser(r).ID {
		if err := checkRole(role, store.RoleOwner); err != nil {
			return err
		}
	}
	if err := a.store.RemoveMember(r.Context(), id, currentUser(r).ID, userID); err != nil {
		return memberError(err)
	}
	httpx.NoContent(w)
	return nil
}

func memberError(err error) error {
	switch {
	case errors.Is(err, store.ErrLastOwner):
		return httpx.Conflict("%s", err)
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("user not found")
	}
	return err
}

// requireRoleFor is requireProjectRole for a thing inside a project that is addressed by its
// own id (a status, a label): non-members get the same "… not found" as for an unknown id.
func (a *API) requireRoleFor(r *http.Request, what string, projectID int64, min store.Role) error {
	_, err := a.requireProjectRole(r, projectID, min)
	var he *httpx.Error
	if errors.As(err, &he) && he.Code == httpx.CodeNotFound {
		return httpx.NotFound("%s not found", what)
	}
	return err
}

// normalCode trims and upper-cases a project key or currency code.
func normalCode(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func checkProjectKey(v *httpx.Validator, key string) {
	v.Check(projectKeyPattern.MatchString(key), "key", "must be 2 to 6 letters or digits, starting with a letter")
}

func checkSettingName(v *httpx.Validator, name string, max int) {
	if v.Check(name != "", "name", "is required") {
		v.Check(utf8.RuneCountInString(name) <= max, "name", fmt.Sprintf("must not be longer than %d characters", max))
	}
}

// patchSettingName checks the name of a PATCH; nil if it is absent.
func patchSettingName(v *httpx.Validator, in httpx.Optional[string], max int) *string {
	if !in.Set {
		return nil
	}
	name := strings.TrimSpace(in.Value)
	checkSettingName(v, name, max)
	return &name
}

// checkHexColor checks and normalizes a colour.
func checkHexColor(v *httpx.Validator, color string) string {
	color = strings.ToLower(strings.TrimSpace(color))
	v.Check(hexColorPattern.MatchString(color), "color", "must be a colour like #3b82f6")
	return color
}

// patchHexColor checks the colour of a PATCH; nil if it is absent.
func patchHexColor(v *httpx.Validator, in httpx.Optional[string]) *string {
	if !in.Set {
		return nil
	}
	color := checkHexColor(v, in.Value)
	return &color
}
