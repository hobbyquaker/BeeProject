package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Tasks, subtasks, ordering (docs/api.md, Tasks). Roadmap item 7. Viewers read, members change.
func (a *API) registerTaskRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /projects/{id}/tasks", a.listTasks)
	a.route(mux, "GET /tasks", a.listTasks)
	a.route(mux, "POST /projects/{id}/tasks", a.createTask)
	// GET /tasks/by-ref/{ref}. The literal pattern would clash with /tasks/{id}/comments and its
	// like ("by-ref" could be an id, "comments" a ref), so the router gets the general form,
	// which every such literal pattern beats, and the handler insists on "by-ref".
	a.route(mux, "GET /tasks/{id}/{ref}", a.getTaskByRef)
	a.route(mux, "GET /tasks/{id}", a.getTask)
	a.route(mux, "PATCH /tasks/{id}", a.updateTask)
	a.route(mux, "POST /tasks/{id}/move", a.moveTask)
	a.route(mux, "DELETE /tasks/{id}", a.deleteTask)
}

const (
	maxTaskTitle       = 300     // characters
	maxTaskDescription = 200_000 // bytes
)

// taskError turns the store's task errors into the contract's.
func taskError(err error) error {
	var invalid *store.TaskInvalid
	switch {
	case errors.As(err, &invalid):
		e := httpx.Invalid(invalid.Field, invalid.Message)
		if invalid.Code != "" {
			e.Code = invalid.Code
		}
		return e
	case errors.Is(err, store.ErrTaskDependencyCycle):
		return httpx.DependencyCycle("the dependency would create a cycle")
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("task not found")
	}
	return err
}

// writeTask answers with the task's detail object as the caller may see it.
func (a *API) writeTask(w http.ResponseWriter, r *http.Request, status int, taskID int64) error {
	t, err := a.store.TaskDetail(r.Context(), a.store.DB(), taskID, currentUser(r).ID)
	if err != nil {
		return taskError(err)
	}
	httpx.WriteJSON(w, status, t)
	return nil
}

func (a *API) listTasks(w http.ResponseWriter, r *http.Request) error {
	projectIDs, err := a.projectScope(r)
	if err != nil {
		return err
	}
	includeSubtasks, err := httpx.QueryBool(r, "include_subtasks", false)
	if err != nil {
		return err
	}
	includeDone, err := httpx.QueryBool(r, "include_done", true)
	if err != nil {
		return err
	}
	list, err := a.store.ProjectTasks(r.Context(), a.store.DB(), projectIDs, includeSubtasks, includeDone)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

// taskBody is the body of POST /projects/{id}/tasks and PATCH /tasks/{id}.
type taskBody struct {
	Title            httpx.Optional[string]  `json:"title"`
	Description      httpx.Optional[string]  `json:"description"`
	StatusID         httpx.Optional[int64]   `json:"status_id"`
	Priority         httpx.Optional[string]  `json:"priority"`
	AssigneeIDs      httpx.Optional[[]int64] `json:"assignee_ids"`
	AssigneeID       httpx.Optional[int64]   `json:"assignee_id"` // short for a list of one, or null for nobody
	PlannedStartDate httpx.Optional[string]  `json:"planned_start_date"`
	DueDate          httpx.Optional[string]  `json:"due_date"`
	Repeat           httpx.Optional[string]  `json:"repeat"`
	LabelIDs         httpx.Optional[[]int64] `json:"label_ids"`
	ParentID         httpx.Optional[int64]   `json:"parent_id"`
}

// fields checks the form of the values and hands them on. On creation the title is required
// and null means "use the default"; in a PATCH null clears a nullable field and is an error for
// the others.
func (b *taskBody) fields(create bool) (store.TaskFields, error) {
	var f store.TaskFields
	var v httpx.Validator
	notNull := func(set, null bool, field string) bool {
		if set && null && !create {
			v.Add(field, "cannot be null")
		}
		return set && !null
	}

	if notNull(b.Title.Set, b.Title.Null, "title") {
		title := strings.TrimSpace(b.Title.Value)
		v.Check(title != "", "title", "is required")
		v.Check(utf8.RuneCountInString(title) <= maxTaskTitle, "title", "is too long")
		f.Title = store.TaskOpt[string]{Set: true, Value: &title}
	} else if create {
		v.Add("title", "is required")
	}
	if b.Description.Set {
		description := b.Description.Value // null clears it
		v.Check(len(description) <= maxTaskDescription, "description", "is too long")
		f.Description = store.TaskOpt[string]{Set: true, Value: &description}
	}
	if notNull(b.StatusID.Set, b.StatusID.Null, "status_id") {
		f.StatusID = store.TaskOpt[int64]{Set: true, Value: b.StatusID.Ptr()}
	}
	if notNull(b.Priority.Set, b.Priority.Null, "priority") {
		p, ok := store.ParsePriority(b.Priority.Value)
		v.Check(ok, "priority", "must be urgent, high, medium or low")
		f.Priority = store.TaskOpt[store.Priority]{Set: true, Value: &p}
	}
	v.Check(!b.AssigneeIDs.Set || !b.AssigneeID.Set, "assignee_id", "cannot be sent together with assignee_ids")
	if b.AssigneeIDs.Set || b.AssigneeID.Set {
		ids := append([]int64{}, b.AssigneeIDs.Value...) // null: nobody
		if b.AssigneeID.HasValue() {
			ids = append(ids, b.AssigneeID.Value)
		}
		f.AssigneeIDs = store.TaskOpt[[]int64]{Set: true, Value: &ids}
	}
	f.ParentID = store.TaskOpt[int64]{Set: b.ParentID.Set, Value: b.ParentID.Ptr()}
	date := func(o httpx.Optional[string], field string) store.TaskOpt[string] {
		if o.HasValue() {
			v.Check(store.ValidDate(o.Value), field, "must be a date, YYYY-MM-DD")
		}
		return store.TaskOpt[string]{Set: o.Set, Value: o.Ptr()}
	}
	f.PlannedStartDate = date(b.PlannedStartDate, "planned_start_date")
	f.DueDate = date(b.DueDate, "due_date")
	v.Check(!b.Repeat.HasValue() || store.ValidRepeat(b.Repeat.Value), "repeat", "must be week, 2_weeks, month, 3_months, 6_months, year or null")
	f.Repeat = store.TaskOpt[string]{Set: b.Repeat.Set, Value: b.Repeat.Ptr()}
	if b.LabelIDs.Set {
		ids := b.LabelIDs.Value
		if ids == nil {
			ids = []int64{} // null: no labels
		}
		f.LabelIDs = store.TaskOpt[[]int64]{Set: true, Value: &ids}
	}
	return f, v.Err()
}

func (a *API) createTask(w http.ResponseWriter, r *http.Request) error {
	projectID, _, err := a.pathProject(r, store.RoleMember)
	if err != nil {
		return err
	}
	var body struct {
		taskBody
		BeforeTaskID httpx.Optional[int64] `json:"before_task_id"`
	}
	if err := httpx.Decode(w, r, &body); err != nil {
		return err
	}
	fields, err := body.fields(true)
	if err != nil {
		return err
	}
	fields.BeforeID = body.BeforeTaskID.Ptr()
	id, err := a.store.CreateTask(r.Context(), currentUser(r).ID, projectID, fields)
	if err != nil {
		return taskError(err)
	}
	return a.writeTask(w, r, http.StatusCreated, id)
}

func (a *API) getTask(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleViewer)
	if err != nil {
		return err
	}
	return a.writeTask(w, r, http.StatusOK, taskID)
}

func (a *API) getTaskByRef(w http.ResponseWriter, r *http.Request) error {
	key, number, ok := store.ParseTaskRef(r.PathValue("ref"))
	if !ok || r.PathValue("id") != "by-ref" {
		return httpx.NotFound("task not found")
	}
	taskID, err := a.store.TaskIDByRef(r.Context(), a.store.DB(), key, number)
	if err != nil {
		return taskError(err)
	}
	if _, _, err := a.requireTaskRole(r, taskID, store.RoleViewer); err != nil {
		return err
	}
	return a.writeTask(w, r, http.StatusOK, taskID)
}

func (a *API) updateTask(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	var body taskBody
	if err := httpx.Decode(w, r, &body); err != nil {
		return err
	}
	fields, err := body.fields(false)
	if err != nil {
		return err
	}
	if err := a.store.UpdateTask(r.Context(), currentUser(r).ID, taskID, fields); err != nil {
		return taskError(err)
	}
	return a.writeTask(w, r, http.StatusOK, taskID)
}

func (a *API) moveTask(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	var in struct {
		StatusID     httpx.Optional[int64] `json:"status_id"`
		BeforeTaskID httpx.Optional[int64] `json:"before_task_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if err := a.store.MoveTask(r.Context(), currentUser(r).ID, taskID, in.StatusID.Ptr(), in.BeforeTaskID.Ptr()); err != nil {
		return taskError(err)
	}
	t, err := a.store.TaskSummary(r.Context(), a.store.DB(), taskID)
	if err != nil {
		return taskError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, t)
	return nil
}

func (a *API) deleteTask(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	if err := a.store.DeleteTask(r.Context(), currentUser(r).ID, taskID); err != nil {
		return taskError(err)
	}
	httpx.NoContent(w)
	return nil
}
