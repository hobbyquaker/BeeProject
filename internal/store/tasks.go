package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Tasks (roadmap item 7): the detail object, creating, changing, moving and deleting tasks.
// Every change runs in one transaction, writes its activity rows there and publishes the
// events of the contract after the commit, including task.updated for every other task whose
// derived fields moved (a parent's subtask counts, the blocked flag of waiting tasks, …).

// PositionGap is the distance between neighbouring positions after a fresh insert or a rebalance.
const PositionGap = 1024.0

// minPositionGap: when two neighbours are closer than this, the list is renumbered instead of
// halving the gap once more.
const minPositionGap = 1e-3

// TaskInvalid is a change the data does not allow (a status of another project, a parent that
// is a subtask itself, …). The API answers it as a validation error for the field.
type TaskInvalid struct {
	Field, Message string
	Code           string // the API's error code where it is not "validation"
}

// CodeOneAssignee is the error code for a second assignee in a project that allows one per task.
const CodeOneAssignee = "one_assignee"

func (e *TaskInvalid) Error() string { return e.Field + ": " + e.Message }

func invalidTask(field, format string, args ...any) error {
	return &TaskInvalid{Field: field, Message: fmt.Sprintf(format, args...)}
}

// ErrTaskDependencyCycle is returned by AddTaskDependency when the new edge would close a cycle
// (a task blocking itself counts).
var ErrTaskDependencyCycle = errors.New("dependency cycle")

// TaskOpt is one field of a task change: absent (Set false), cleared (Set, Value nil) or a value.
type TaskOpt[T any] struct {
	Set   bool
	Value *T
}

// TaskFields are the editable fields of a task, for CreateTask and UpdateTask. Fields that are
// not Set stay as they are (or get their default on creation). The caller has checked the form
// of the values (a non-empty title, calendar dates); the store checks them against the data.
// Title, Description, StatusID, Priority, AssigneeIDs and LabelIDs carry a value whenever they are Set.
type TaskFields struct {
	Title            TaskOpt[string]
	Description      TaskOpt[string]
	StatusID         TaskOpt[int64]
	Priority         TaskOpt[Priority]
	AssigneeIDs      TaskOpt[[]int64] // the whole list, in order
	PlannedStartDate TaskOpt[string]
	DueDate          TaskOpt[string]
	Repeat           TaskOpt[string] // an interval of ValidRepeat; cleared: never
	LabelIDs         TaskOpt[[]int64]
	ParentID         TaskOpt[int64]
	// BeforeID is the task a new one goes in front of (nil: the end of the list). CreateTask
	// only; an existing task is placed with MoveTask.
	BeforeID *int64
}

// Task is the detail object: the summary plus description, relations and attachments.
type Task struct {
	TaskSummary
	Description string
	CreatedBy   *User
	Parent      *TaskSummary
	Subtasks    []TaskSummary
	BlockedBy   []TaskSummary
	Blocks      []TaskSummary
	// DependsOnOptions are the options of decisions the task is only needed for (needs.go).
	DependsOnOptions []OptionDependency
	// DependsOnDecisions are the decisions the task waits for, whatever is chosen.
	DependsOnDecisions []DecisionDependency
	Attachments        []Attachment
	// Watching and WatchReason are the viewer's (watch.go); Watchers is everybody who watches.
	Watching    bool
	WatchReason *string
	Watchers    []User
}

// MarshalJSON writes the summary's keys followed by the detail keys. It has to exist: the
// embedded TaskSummary brings its own MarshalJSON, which would otherwise be the Task's.
func (t Task) MarshalJSON() ([]byte, error) {
	summary, err := json.Marshal(t.TaskSummary)
	if err != nil {
		return nil, err
	}
	detail, err := json.Marshal(struct {
		Description string        `json:"description"`
		CreatedBy   *User         `json:"created_by"`
		Parent      *TaskSummary  `json:"parent"`
		Subtasks    []TaskSummary `json:"subtasks"`
		BlockedBy   []TaskSummary `json:"blocked_by"`
		Blocks      []TaskSummary `json:"blocks"`

		DependsOnOptions   []OptionDependency   `json:"depends_on_options"`
		DependsOnDecisions []DecisionDependency `json:"depends_on_decisions"`

		Attachments []Attachment `json:"attachments"`
		Watching    bool         `json:"watching"`
		WatchReason *string      `json:"watch_reason"`
		Watchers    []User       `json:"watchers"`
	}{t.Description, t.CreatedBy, t.Parent, t.Subtasks, t.BlockedBy, t.Blocks, t.DependsOnOptions, t.DependsOnDecisions, t.Attachments, t.Watching, t.WatchReason, t.Watchers})
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(summary)+len(detail))
	out = append(out, summary[:len(summary)-1]...)
	out = append(out, ',')
	return append(out, detail[1:]...), nil
}

// TaskDetail returns the task as its detail view shows it to the viewer: dependencies in
// projects the viewer is not a member of come in the restricted form. ErrNotFound if the task
// does not exist. The number of queries does not depend on the task.
func (s *Store) TaskDetail(ctx context.Context, q Queryer, taskID, viewerID int64) (*Task, error) {
	sum, err := s.TaskSummary(ctx, q, taskID)
	if err != nil {
		return nil, err
	}
	t := &Task{TaskSummary: *sum}
	var creator nullableUser
	dest := append([]any{&t.Description}, creator.dest()...)
	err = q.QueryRowContext(ctx, `
		SELECT t.description, c.id, c.name, c.email, c.avatar_url
		FROM tasks t LEFT JOIN users c ON c.id = t.created_by WHERE t.id = ?`, taskID).Scan(dest...)
	if err != nil {
		return nil, notFound(err)
	}
	t.CreatedBy = creator.user()
	if sum.ParentID != nil {
		if t.Parent, err = s.TaskSummary(ctx, q, *sum.ParentID); err != nil {
			return nil, err
		}
	}
	if t.Subtasks, err = s.TaskSummaries(ctx, q, `WHERE t.parent_id = ? ORDER BY t.position, t.id`, taskID); err != nil {
		return nil, err
	}
	if t.BlockedBy, err = s.TaskSummaries(ctx, q,
		`JOIN task_dependencies dep ON dep.blocked_by_id = t.id WHERE dep.task_id = ? ORDER BY dep.created_at, t.id`, taskID); err != nil {
		return nil, err
	}
	if t.Blocks, err = s.TaskSummaries(ctx, q,
		`JOIN task_dependencies dep ON dep.task_id = t.id WHERE dep.blocked_by_id = ? ORDER BY dep.created_at, t.id`, taskID); err != nil {
		return nil, err
	}
	if err = s.RestrictTaskSummaries(ctx, q, viewerID, t.BlockedBy, t.Blocks); err != nil {
		return nil, err
	}
	if t.DependsOnOptions, err = s.TaskOptionDependencies(ctx, q, taskID, viewerID); err != nil {
		return nil, err
	}
	if t.DependsOnDecisions, err = s.TaskDecisionDependencies(ctx, q, taskID, viewerID); err != nil {
		return nil, err
	}
	if t.Attachments, err = s.TaskAttachments(ctx, q, taskID); err != nil {
		return nil, err
	}
	if t.Watching, t.WatchReason, err = s.TaskWatch(ctx, q, taskID, viewerID); err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err // not found: the viewer is not a member, and watches nothing
	}
	if t.Watchers, err = s.TaskWatchers(ctx, q, taskID); err != nil {
		return nil, err
	}
	return t, nil
}

// TaskIDByRef resolves a reference such as BEE-42 (project key, number). ErrNotFound if there
// is no such task.
func (s *Store) TaskIDByRef(ctx context.Context, q Queryer, projectKey string, number int64) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `
		SELECT t.id FROM tasks t JOIN projects p ON p.id = t.project_id
		WHERE p.key = ? AND t.number = ?`, projectKey, number).Scan(&id)
	return id, notFound(err)
}

// ProjectTasks returns the board's data: the projects' top-level tasks (with the subtasks when
// includeSubtasks is set), without the done ones unless includeDone is set, in board order:
// by column, then by position. It is one query, however many tasks and projects there are.
func (s *Store) ProjectTasks(ctx context.Context, q Queryer, projectIDs []int64, includeSubtasks, includeDone bool) ([]TaskSummary, error) {
	in, args := In(projectIDs)
	tail := `WHERE t.project_id IN (` + in + `)`
	if !includeSubtasks {
		tail += ` AND t.parent_id IS NULL`
	}
	if !includeDone {
		tail += ` AND s.category <> 'done'`
	}
	return s.TaskSummaries(ctx, q, tail+` ORDER BY s.position, t.position, t.id`, args...)
}

// taskRow is the stored task with what changes need to know about its status and project.
type taskRow struct {
	ID, ProjectID, Number int64
	ProjectKey            string
	ParentID              *int64
	Title, Description    string
	StatusID              int64
	StatusName, Category  string
	Priority              Priority
	PlannedStart, Due     *string
	Repeat                *string
	RepeatDay             *int
	Position              float64
	UpdatedAt             Time
}

func (r *taskRow) ref() string { return TaskRef(r.ProjectKey, r.Number) }

func (s *Store) taskRow(ctx context.Context, q Queryer, id int64) (*taskRow, error) {
	var r taskRow
	err := q.QueryRowContext(ctx, `
		SELECT t.id, t.project_id, t.number, p.key, t.parent_id, t.title, t.description, t.status_id, s.name, s.category,
		       t.priority, t.planned_start_date, t.due_date, t.repeat_every, t.repeat_day, t.position, t.updated_at
		FROM tasks t JOIN projects p ON p.id = t.project_id JOIN statuses s ON s.id = t.status_id
		WHERE t.id = ?`, id).
		Scan(&r.ID, &r.ProjectID, &r.Number, &r.ProjectKey, &r.ParentID, &r.Title, &r.Description, &r.StatusID, &r.StatusName, &r.Category,
			&r.Priority, &r.PlannedStart, &r.Due, &r.Repeat, &r.RepeatDay, &r.Position, &r.UpdatedAt)
	if err != nil {
		return nil, notFound(err)
	}
	return &r, nil
}

// saveTaskRow writes every column of the row that a change can touch directly; started_at and
// completed_at follow the status (statusApplied).
func (s *Store) saveTaskRow(ctx context.Context, tx *Tx, r *taskRow) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE tasks SET parent_id = ?, title = ?, description = ?, status_id = ?, priority = ?,
		       planned_start_date = ?, due_date = ?, repeat_every = ?, repeat_day = ?, position = ?, updated_at = ?
		WHERE id = ?`,
		r.ParentID, r.Title, r.Description, r.StatusID, r.Priority,
		r.PlannedStart, r.Due, r.Repeat, r.RepeatDay, r.Position, r.UpdatedAt, r.ID)
	return err
}

type taskStatus struct {
	ID             int64
	Name, Category string
}

// projectStatus returns a status of the project; statusID 0 means the project's first status.
func (s *Store) projectStatus(ctx context.Context, q Queryer, projectID, statusID int64) (*taskStatus, error) {
	var st taskStatus
	var err error
	if statusID == 0 {
		err = q.QueryRowContext(ctx, `SELECT id, name, category FROM statuses WHERE project_id = ? ORDER BY position, id LIMIT 1`,
			projectID).Scan(&st.ID, &st.Name, &st.Category)
	} else {
		err = q.QueryRowContext(ctx, `SELECT id, name, category FROM statuses WHERE project_id = ? AND id = ?`,
			projectID, statusID).Scan(&st.ID, &st.Name, &st.Category)
	}
	if err != nil {
		if err = notFound(err); errors.Is(err, ErrNotFound) {
			return nil, invalidTask("status_id", "is not a status of this project")
		}
		return nil, err
	}
	return &st, nil
}

// changeStatus moves the row to another status and logs it. The caller saves the row and then
// calls statusApplied.
func (s *Store) changeStatus(ctx context.Context, tx *Tx, r *taskRow, statusID, actorID int64, now Time) error {
	st, err := s.projectStatus(ctx, tx, r.ProjectID, statusID)
	if err != nil {
		return err
	}
	from := r.StatusName
	r.StatusID, r.StatusName, r.Category = st.ID, st.Name, st.Category
	r.UpdatedAt = now
	return s.AddActivity(ctx, tx, r.ID, actorID, ActStatusChanged, Change{From: from, To: st.Name})
}

// statusApplied is called after a task was saved in another status. Through applyCategory, the
// same code that follows a change to a status itself, it sets started_at and completed_at by
// the contract's rule (set on entering active, kept through done and when coming back from done
// to active, cleared in backlog and ready, equal to completed_at when going straight to done)
// and sends the "unblocked" notifications. It returns the other tasks whose derived fields
// changed: the parent's subtask_done_count, the blocked flag of the tasks it blocks.
func (s *Store) statusApplied(ctx context.Context, tx *Tx, actorID int64, taskID int64, from, to string) ([]int64, error) {
	if from == to {
		return nil, nil
	}
	return s.applyCategory(ctx, tx, actorID, []int64{taskID}, from, to)
}

// endPosition is the position after the last task of a list: the subtasks of parentID, or the
// top-level tasks of a board column.
func (s *Store) endPosition(ctx context.Context, q Queryer, projectID, statusID int64, parentID *int64) (float64, error) {
	var pos float64
	var err error
	if parentID != nil {
		err = q.QueryRowContext(ctx, `SELECT coalesce(max(position), 0) + ? FROM tasks WHERE parent_id = ?`, PositionGap, *parentID).Scan(&pos)
	} else {
		err = q.QueryRowContext(ctx, `SELECT coalesce(max(position), 0) + ? FROM tasks WHERE project_id = ? AND status_id = ? AND parent_id IS NULL`,
			PositionGap, projectID, statusID).Scan(&pos)
	}
	return pos, err
}

// placeInList finds the position for the task `taskID` (0: one that does not exist yet) before the
// task beforeID of a list, or at its end (nil). The list is the subtasks of parentID, or the
// top-level tasks of a board column. When there is no room left between the neighbours the list is
// renumbered; `touched` are the tasks that got another position by that.
func (s *Store) placeInList(ctx context.Context, tx *Tx, projectID, statusID int64, parentID *int64, taskID int64, beforeID *int64) (position float64, touched []int64, err error) {
	var rows *sql.Rows
	if parentID != nil {
		rows, err = tx.QueryContext(ctx, `SELECT id, position FROM tasks WHERE parent_id = ? AND id <> ? ORDER BY position, id`,
			*parentID, taskID)
	} else {
		rows, err = tx.QueryContext(ctx, `
			SELECT id, position FROM tasks
			WHERE project_id = ? AND status_id = ? AND parent_id IS NULL AND id <> ? ORDER BY position, id`,
			projectID, statusID, taskID)
	}
	if err != nil {
		return 0, nil, err
	}
	type entry struct {
		id  int64
		pos float64
	}
	var list []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.id, &e.pos); err != nil {
			rows.Close()
			return 0, nil, err
		}
		list = append(list, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}

	at := len(list) // the index the task is inserted at
	if beforeID != nil {
		at = -1
		for i, e := range list {
			if e.id == *beforeID {
				at = i
			}
		}
		if at < 0 {
			if parentID != nil {
				return 0, nil, invalidTask("before_task_id", "is not another subtask of the same task")
			}
			return 0, nil, invalidTask("before_task_id", "is not another task of that column")
		}
	}
	switch {
	case len(list) == 0:
		position = PositionGap
	case at == len(list):
		position = list[at-1].pos + PositionGap
	case at == 0:
		position = list[0].pos - PositionGap
	case list[at].pos-list[at-1].pos >= minPositionGap:
		position = (list[at-1].pos + list[at].pos) / 2
	default:
		// No room left between the neighbours: renumber the whole list.
		for i, e := range list {
			n := i + 1
			if i >= at {
				n++
			}
			if pos := float64(n) * PositionGap; pos != e.pos {
				if _, err := tx.ExecContext(ctx, `UPDATE tasks SET position = ? WHERE id = ?`, pos, e.id); err != nil {
					return 0, nil, err
				}
				touched = append(touched, e.id)
			}
		}
		position = float64(at+1) * PositionGap
	}
	return position, touched, nil
}

// checkParent validates parentID as the parent of a task of the project and returns its row.
func (s *Store) checkParent(ctx context.Context, q Queryer, projectID, parentID int64) (*taskRow, error) {
	parent, err := s.taskRow(ctx, q, parentID)
	if errors.Is(err, ErrNotFound) || (err == nil && parent.ProjectID != projectID) {
		return nil, invalidTask("parent_id", "is not a task of this project")
	}
	if err != nil {
		return nil, err
	}
	if parent.ParentID != nil {
		return nil, invalidTask("parent_id", "is a subtask itself; subtasks are one level deep")
	}
	return parent, nil
}

// taskAssigneeIDs returns the task's assignees in order.
func taskAssigneeIDs(ctx context.Context, q Queryer, taskID int64) ([]int64, error) {
	return queryIDs(ctx, q, `SELECT user_id FROM task_assignees WHERE task_id = ? ORDER BY position, user_id`, taskID)
}

// setTaskAssignees replaces the assignees of a task (none yet for a new one) and returns the ids
// that are new on it. Only those have to be members of the project: people who left it stay on
// their tasks until somebody takes them off.
//
// In a project with one person per task, nobody can be added to a list that would then have more
// than one. What was assigned before the limit stays, and can be taken off one by one.
func (s *Store) setTaskAssignees(ctx context.Context, tx *Tx, projectID, taskID int64, want []int64) (added []int64, changed bool, err error) {
	have, err := taskAssigneeIDs(ctx, tx, taskID)
	if err != nil || slices.Equal(have, want) {
		return nil, false, err
	}
	for _, id := range want {
		if !slices.Contains(have, id) {
			added = append(added, id)
		}
	}
	if len(added) > 0 {
		ph, args := In(added)
		var members int
		var multiple bool
		if err := tx.QueryRowContext(ctx, `
			SELECT multiple_assignees, (SELECT count(*) FROM project_members WHERE project_id = p.id AND user_id IN (`+ph+`))
			FROM projects p WHERE id = ?`, append(args, projectID)...).Scan(&multiple, &members); err != nil {
			return nil, false, err
		}
		if members != len(added) {
			return nil, false, invalidTask("assignee_ids", "names somebody who is not a member of the project")
		}
		if !multiple && len(want) > 1 {
			return nil, false, &TaskInvalid{Field: "assignee_ids", Message: "the project allows one person per task", Code: CodeOneAssignee}
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM task_assignees WHERE task_id = ?`, taskID); err != nil {
		return nil, false, err
	}
	for i, id := range want {
		if _, err := tx.ExecContext(ctx, `INSERT INTO task_assignees (task_id, user_id, position) VALUES (?, ?, ?)`, taskID, id, i); err != nil {
			return nil, false, err
		}
	}
	return added, true, nil
}

// assigneeNames returns the names of the task's assignees in order, never nil.
func assigneeNames(ctx context.Context, q Queryer, taskID int64) ([]string, error) {
	users, err := queryUsers(ctx, q, `
		SELECT u.id, u.name, u.email, u.avatar_url FROM task_assignees ta JOIN users u ON u.id = ta.user_id
		WHERE ta.task_id = ? ORDER BY ta.position, ta.user_id`, taskID)
	names := make([]string, len(users))
	for i, u := range users {
		names[i] = u.Name
	}
	return names, err
}

// labelNames returns the names of the given labels of the project by id; a label that is not
// the project's is the validation error for label_ids.
func (s *Store) labelNames(ctx context.Context, q Queryer, projectID int64, ids []int64) (map[int64]string, error) {
	names := map[int64]string{}
	if len(ids) == 0 {
		return names, nil
	}
	ph, args := In(ids)
	rows, err := q.QueryContext(ctx, `SELECT id, name FROM labels WHERE project_id = ? AND id IN (`+ph+`)`, append([]any{projectID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, ok := names[id]; !ok {
			return nil, invalidTask("label_ids", "%d is not a label of this project", id)
		}
	}
	return names, nil
}

func errSubtaskRepeats() error {
	return invalidTask("repeat", "a subtask cannot repeat; the task it belongs to can, with all its subtasks")
}

func checkDates(plannedStart, due *string) error {
	if plannedStart != nil && due != nil && *plannedStart > *due {
		return invalidTask("planned_start_date", "must not be after the due date")
	}
	return nil
}

// CreateTask creates a task (or, with ParentID, a subtask) before the task BeforeID of its list,
// or at the end, and returns its id. Title must be set. A subtask without a status gets the one
// of newSubtaskStatus, any other task the project's first. Events: task.created, for a subtask
// task.updated and task.detail_changed for the parent, and after a rebalance of the positions
// task.updated for every task of the list.
func (s *Store) CreateTask(ctx context.Context, actorID, projectID int64, in TaskFields) (int64, error) {
	var id int64
	err := s.Tx(ctx, func(tx *Tx) error {
		if !in.Title.Set || in.Title.Value == nil {
			return invalidTask("title", "is required")
		}
		var statusID int64
		var parent *taskRow
		var err error
		if in.ParentID.Value != nil {
			if parent, err = s.checkParent(ctx, tx, projectID, *in.ParentID.Value); err != nil {
				return err
			}
		}
		if in.StatusID.Value != nil {
			statusID = *in.StatusID.Value
		} else if parent != nil {
			if statusID, err = s.newSubtaskStatus(ctx, tx, parent); err != nil {
				return err
			}
		}
		st, err := s.projectStatus(ctx, tx, projectID, statusID)
		if err != nil {
			var inv *TaskInvalid
			if statusID == 0 && errors.As(err, &inv) {
				return ErrNotFound // no such project (a project always has a status)
			}
			return err
		}
		var labelIDs []int64
		if in.LabelIDs.Value != nil {
			labelIDs = uniqueIDs(*in.LabelIDs.Value)
		}
		if _, err := s.labelNames(ctx, tx, projectID, labelIDs); err != nil {
			return err
		}
		if err := checkDates(in.PlannedStartDate.Value, in.DueDate.Value); err != nil {
			return err
		}
		if in.Repeat.Value != nil && parent != nil {
			return errSubtaskRepeats()
		}
		priority := PriorityMedium
		if in.Priority.Value != nil {
			priority = *in.Priority.Value
		}
		description := ""
		if in.Description.Value != nil {
			description = *in.Description.Value
		}
		number, err := s.NextTaskNumber(ctx, tx, projectID)
		if err != nil {
			return err
		}
		var position float64
		var touched []int64
		if in.BeforeID != nil {
			position, touched, err = s.placeInList(ctx, tx, projectID, st.ID, in.ParentID.Value, 0, in.BeforeID)
		} else {
			position, err = s.endPosition(ctx, tx, projectID, st.ID, in.ParentID.Value)
		}
		if err != nil {
			return err
		}
		now := Now()
		res, err := tx.ExecContext(ctx, `
			INSERT INTO tasks (id, project_id, number, parent_id, title, description, status_id, priority,
			                   planned_start_date, due_date, repeat_every, position, created_by, created_at, updated_at)
			VALUES (`+newID("tasks")+`, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, number, in.ParentID.Value, *in.Title.Value, description, st.ID, priority,
			in.PlannedStartDate.Value, in.DueDate.Value, in.Repeat.Value, position, actorID, now, now)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		var assigned []int64
		if in.AssigneeIDs.Value != nil {
			if assigned, _, err = s.setTaskAssignees(ctx, tx, projectID, id, uniqueIDs(*in.AssigneeIDs.Value)); err != nil {
				return err
			}
		}
		// A task created in an active or done status counts as started (and completed) now.
		if _, err := s.statusApplied(ctx, tx, actorID, id, CategoryBacklog, st.Category); err != nil {
			return err
		}
		for _, labelID := range labelIDs {
			if _, err := tx.ExecContext(ctx, `INSERT INTO task_labels (task_id, label_id) VALUES (?, ?)`, id, labelID); err != nil {
				return err
			}
		}
		if err := s.AddActivity(ctx, tx, id, actorID, ActTaskCreated, map[string]any{"title": *in.Title.Value}); err != nil {
			return err
		}
		if parent != nil {
			var key string
			if err := tx.QueryRowContext(ctx, `SELECT key FROM projects WHERE id = ?`, projectID).Scan(&key); err != nil {
				return err
			}
			err := s.AddActivity(ctx, tx, parent.ID, actorID, ActSubtaskAdded,
				map[string]any{"subtask": TaskRef(key, number), "title": *in.Title.Value})
			if err != nil {
				return err
			}
			more, err := s.followSubtasks(ctx, tx, actorID, parent.ID)
			if err != nil {
				return err
			}
			touched = append(touched, more...)
		}
		for _, userID := range assigned {
			if err := s.Notify(ctx, tx, userID, NotifyAssigned, id, actorID); err != nil {
				return err
			}
		}
		if _, err := s.NotifyMentions(ctx, tx, projectID, id, actorID, "", description); err != nil {
			return err
		}
		tx.AfterCommit(func() {
			s.PublishTaskCreated(ctx, actorID, id)
			s.PublishTaskUpdated(ctx, actorID, touched...)
			if parent != nil {
				s.PublishTaskUpdated(ctx, actorID, parent.ID)
				s.PublishTaskDetailChanged(projectID, actorID, parent.ID)
			}
		})
		return nil
	})
	return id, err
}

// UpdateTask applies the Set fields to a task. Nothing happens (no activity, no event) for
// fields that already have the given value. Events: task.updated for the task and for every
// task whose derived fields changed with it; task.detail_changed where the detail view shows
// more than the summary (description, a parent's subtask list).
func (s *Store) UpdateTask(ctx context.Context, actorID, taskID int64, in TaskFields) error {
	return s.Tx(ctx, func(tx *Tx) error {
		cur, err := s.taskRow(ctx, tx, taskID)
		if err != nil {
			return err
		}
		next := *cur
		now := Now()
		changed := false
		var touched, detail, assigned []int64
		log := func(kind string, data any) error {
			changed = true
			return s.AddActivity(ctx, tx, taskID, actorID, kind, data)
		}

		if in.Title.Value != nil && *in.Title.Value != cur.Title {
			next.Title = *in.Title.Value
			if err := log(ActTitleChanged, Change{From: cur.Title, To: next.Title}); err != nil {
				return err
			}
		}
		if in.Description.Value != nil && *in.Description.Value != cur.Description {
			next.Description = *in.Description.Value
			detail = append(detail, taskID)
			if err := log(ActDescriptionChanged, nil); err != nil {
				return err
			}
		}
		if in.Priority.Value != nil && *in.Priority.Value != cur.Priority {
			next.Priority = *in.Priority.Value
			if err := log(ActPriorityChanged, Change{From: cur.Priority.String(), To: next.Priority.String()}); err != nil {
				return err
			}
		}
		if in.AssigneeIDs.Value != nil {
			from, err := assigneeNames(ctx, tx, taskID)
			if err != nil {
				return err
			}
			var assigneesChanged bool
			want := uniqueIDs(*in.AssigneeIDs.Value)
			if assigned, assigneesChanged, err = s.setTaskAssignees(ctx, tx, cur.ProjectID, taskID, want); err != nil {
				return err
			}
			if assigneesChanged {
				changed = true
				to, err := assigneeNames(ctx, tx, taskID)
				if err != nil {
					return err
				}
				// Another order of the same people is nothing to tell.
				if len(assigned) > 0 || len(from) != len(to) {
					if err := log(ActAssigneeChanged, Change{From: from, To: to}); err != nil {
						return err
					}
				}
			}
		}
		if in.PlannedStartDate.Set && !equalPtr(in.PlannedStartDate.Value, cur.PlannedStart) {
			next.PlannedStart = in.PlannedStartDate.Value
			if err := log(ActPlannedStartChanged, Change{From: anyPtr(cur.PlannedStart), To: anyPtr(next.PlannedStart)}); err != nil {
				return err
			}
		}
		if in.DueDate.Set && !equalPtr(in.DueDate.Value, cur.Due) {
			next.Due = in.DueDate.Value
			if err := log(ActDueDateChanged, Change{From: anyPtr(cur.Due), To: anyPtr(next.Due)}); err != nil {
				return err
			}
		}
		if in.PlannedStartDate.Set || in.DueDate.Set {
			if err := checkDates(next.PlannedStart, next.Due); err != nil {
				return err
			}
		}

		parentChanged := in.ParentID.Set && !equalPtr(in.ParentID.Value, cur.ParentID)
		if parentChanged {
			var from, to any
			if cur.ParentID != nil {
				old, err := s.taskRow(ctx, tx, *cur.ParentID)
				if err != nil {
					return err
				}
				from = old.ref()
				touched = append(touched, old.ID)
				detail = append(detail, old.ID)
			}
			if in.ParentID.Value != nil {
				if *in.ParentID.Value == taskID {
					return invalidTask("parent_id", "a task cannot be its own subtask")
				}
				parent, err := s.checkParent(ctx, tx, cur.ProjectID, *in.ParentID.Value)
				if err != nil {
					return err
				}
				var subtasks int
				if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM tasks WHERE parent_id = ?`, taskID).Scan(&subtasks); err != nil {
					return err
				}
				if subtasks > 0 {
					return invalidTask("parent_id", "the task has subtasks itself; subtasks are one level deep")
				}
				to = parent.ref()
				touched = append(touched, parent.ID)
				detail = append(detail, parent.ID)
				err = s.AddActivity(ctx, tx, parent.ID, actorID, ActSubtaskAdded, map[string]any{"subtask": cur.ref(), "title": next.Title})
				if err != nil {
					return err
				}
			}
			next.ParentID = in.ParentID.Value
			if err := log(ActParentChanged, Change{From: from, To: to}); err != nil {
				return err
			}
		}

		if !equalPtr(next.Due, cur.Due) || !equalPtr(next.PlannedStart, cur.PlannedStart) {
			next.RepeatDay = nil // somebody chose the day anew
		}
		repeat := cur.Repeat
		if in.Repeat.Set {
			repeat = in.Repeat.Value
		}
		if next.ParentID != nil && repeat != nil {
			if in.Repeat.Value != nil {
				return errSubtaskRepeats()
			}
			repeat = nil // a task that becomes a subtask stops
		}
		if !equalPtr(repeat, cur.Repeat) {
			if cur.Repeat == nil {
				if follower, err := queryIDs(ctx, tx, `SELECT id FROM tasks WHERE repeat_of = ?`, taskID); err != nil {
					return err
				} else if len(follower) > 0 {
					return invalidTask("repeat", "goes on with the task that followed this one")
				}
			}
			next.Repeat = repeat
			tx.repeats = append(tx.repeats, txRepeat{taskID, actorID}) // of a done task the next one is made at once
			if err := log(ActRepeatChanged, Change{From: anyPtr(cur.Repeat), To: anyPtr(repeat)}); err != nil {
				return err
			}
		}

		statusChanged := in.StatusID.Value != nil && *in.StatusID.Value != cur.StatusID
		if statusChanged {
			if err := checkStatusIsFree(ctx, tx, taskID); err != nil {
				return err
			}
			if err := s.changeStatus(ctx, tx, &next, *in.StatusID.Value, actorID, now); err != nil {
				return err
			}
			changed = true
		}
		// A task that changes its list goes to the end of the new one.
		if parentChanged || (statusChanged && next.ParentID == nil) {
			if next.Position, err = s.endPosition(ctx, tx, next.ProjectID, next.StatusID, next.ParentID); err != nil {
				return err
			}
		}

		if in.LabelIDs.Value != nil {
			labelsChanged, err := s.setTaskLabels(ctx, tx, cur, uniqueIDs(*in.LabelIDs.Value), actorID)
			if err != nil {
				return err
			}
			if labelsChanged { // they hold for its subtasks too
				changed = true
				subtasks, err := queryIDs(ctx, tx, `SELECT id FROM tasks WHERE parent_id = ? ORDER BY position, id`, taskID)
				if err != nil {
					return err
				}
				touched = append(touched, subtasks...)
			}
		}

		if !changed {
			return nil
		}
		next.UpdatedAt = now
		before := &needs{}
		if parentChanged { // what the parent depends on holds for its subtasks
			if before, err = s.needsBefore(ctx, tx, taskID); err != nil {
				return err
			}
		}
		if err := s.saveTaskRow(ctx, tx, &next); err != nil {
			return err
		}
		more, err := s.needsAfter(ctx, tx, actorID, before)
		if err != nil {
			return err
		}
		touched = append(touched, more...)
		for _, userID := range assigned {
			if err := s.Notify(ctx, tx, userID, NotifyAssigned, taskID, actorID); err != nil {
				return err
			}
		}
		if next.Description != cur.Description {
			if _, err := s.NotifyMentions(ctx, tx, cur.ProjectID, taskID, actorID, cur.Description, next.Description); err != nil {
				return err
			}
		}
		if more, err = s.statusApplied(ctx, tx, actorID, taskID, cur.Category, next.Category); err != nil {
			return err
		}
		touched = append(touched, more...)
		if parentChanged || statusChanged {
			var parents []int64
			for _, p := range []*int64{next.ParentID, cur.ParentID} {
				if p != nil {
					parents = append(parents, *p)
				}
			}
			if more, err = s.followSubtasks(ctx, tx, actorID, parents...); err != nil {
				return err
			}
			touched = append(touched, more...)
		}
		tx.AfterCommit(func() {
			s.PublishTaskUpdated(ctx, actorID, append([]int64{taskID}, touched...)...)
			for _, id := range uniqueIDs(detail) {
				s.PublishTaskDetailChanged(cur.ProjectID, actorID, id)
			}
		})
		return nil
	})
}

// setTaskLabels replaces the labels of a task and logs what was added and removed.
func (s *Store) setTaskLabels(ctx context.Context, tx *Tx, t *taskRow, want []int64, actorID int64) (changed bool, err error) {
	have, err := queryIDs(ctx, tx, `SELECT label_id FROM task_labels WHERE task_id = ? ORDER BY label_id`, t.ID)
	if err != nil {
		return false, err
	}
	haveSet, wantSet := map[int64]bool{}, map[int64]bool{}
	for _, id := range have {
		haveSet[id] = true
	}
	var added, removed []int64
	for _, id := range want {
		wantSet[id] = true
		if !haveSet[id] {
			added = append(added, id)
		}
	}
	for _, id := range have {
		if !wantSet[id] {
			removed = append(removed, id)
		}
	}
	if len(added) == 0 && len(removed) == 0 {
		return false, nil
	}
	// Only the new labels must be the project's; the names of the removed ones are for the log.
	names, err := s.labelNames(ctx, tx, t.ProjectID, added)
	if err != nil {
		return false, err
	}
	oldNames, err := s.labelNames(ctx, tx, t.ProjectID, removed)
	if err != nil {
		return false, err
	}
	for _, id := range removed {
		if _, err := tx.ExecContext(ctx, `DELETE FROM task_labels WHERE task_id = ? AND label_id = ?`, t.ID, id); err != nil {
			return false, err
		}
		if err := s.AddActivity(ctx, tx, t.ID, actorID, ActLabelRemoved, map[string]any{"label": oldNames[id]}); err != nil {
			return false, err
		}
	}
	for _, id := range added {
		if _, err := tx.ExecContext(ctx, `INSERT INTO task_labels (task_id, label_id) VALUES (?, ?)`, t.ID, id); err != nil {
			return false, err
		}
		if err := s.AddActivity(ctx, tx, t.ID, actorID, ActLabelAdded, map[string]any{"label": names[id]}); err != nil {
			return false, err
		}
	}
	return true, nil
}

// MoveTask places a task before another one of its list, or at the end (beforeID nil). The
// list of a top-level task is its board column, and statusID (if not nil) moves it to another
// column first, with everything a status change means (refused for a task with subtasks). The list of a subtask is its parent's
// subtasks; statusID then only changes the status.
//
// Events: task.updated for the task, for every task whose derived fields changed and, after a
// rebalance of the positions, for every task of the list; task.detail_changed for the parent of
// a subtask.
func (s *Store) MoveTask(ctx context.Context, actorID, taskID int64, statusID, beforeID *int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		cur, err := s.taskRow(ctx, tx, taskID)
		if err != nil {
			return err
		}
		next := *cur
		if statusID != nil && *statusID != cur.StatusID {
			if err := checkStatusIsFree(ctx, tx, taskID); err != nil {
				return err
			}
			if err := s.changeStatus(ctx, tx, &next, *statusID, actorID, Now()); err != nil {
				return err
			}
		}

		var touched []int64
		next.Position, touched, err = s.placeInList(ctx, tx, next.ProjectID, next.StatusID, next.ParentID, taskID, beforeID)
		if err != nil {
			return err
		}
		if err := s.saveTaskRow(ctx, tx, &next); err != nil {
			return err
		}
		more, err := s.statusApplied(ctx, tx, actorID, taskID, cur.Category, next.Category)
		if err != nil {
			return err
		}
		touched = append(touched, more...)
		if next.ParentID != nil && next.StatusID != cur.StatusID {
			if more, err = s.followSubtasks(ctx, tx, actorID, *next.ParentID); err != nil {
				return err
			}
			touched = append(touched, more...)
		}
		tx.AfterCommit(func() {
			s.PublishTaskUpdated(ctx, actorID, append([]int64{taskID}, touched...)...)
			if next.ParentID != nil {
				s.PublishTaskDetailChanged(next.ProjectID, actorID, *next.ParentID)
			}
		})
		return nil
	})
}

// DeleteTask moves a task into the trash (trash.go) with its subtasks and everything that hangs on them.
// Events: task.deleted for the subtasks and the task, trash.changed; task.updated and task.detail_changed for the
// parent and for the tasks that had a dependency with a deleted one. A task that waited for a
// deleted one and has no open blocker left is free: its assignee gets the "unblocked" notification.
//
// The undo of the assistant's proposals only deletes tasks it made and nobody has touched: those are not kept.
func (s *Store) DeleteTask(ctx context.Context, actorID, taskID int64) error {
	return s.Tx(ctx, func(tx *Tx) error { return s.deleteTask(ctx, tx, actorID, taskID, !IsViaAssistant(ctx)) })
}

// deleteTask with keep moves the task into the trash, without it the task is gone.
func (s *Store) deleteTask(ctx context.Context, tx *Tx, actorID, taskID int64, keep bool) error {
	cur, err := s.taskRow(ctx, tx, taskID)
	if err != nil {
		return err
	}
	subtasks, err := queryIDs(ctx, tx, `SELECT id FROM tasks WHERE parent_id = ? ORDER BY position, id`, taskID)
	if err != nil {
		return err
	}
	gone := append([]int64{taskID}, subtasks...)
	ph, args := In(gone)
	// The tasks on the far end of a dependency, with their project (for the events).
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT t.id, t.project_id FROM tasks t
		WHERE t.id NOT IN (`+ph+`) AND (
		      t.id IN (SELECT task_id FROM task_dependencies WHERE blocked_by_id IN (`+ph+`))
		   OR t.id IN (SELECT blocked_by_id FROM task_dependencies WHERE task_id IN (`+ph+`)))
		ORDER BY t.id`, append(append(append([]any{}, args...), args...), args...)...)
	if err != nil {
		return err
	}
	type neighbour struct{ id, project int64 }
	var neighbours []neighbour
	for rows.Next() {
		var n neighbour
		if err := rows.Scan(&n.id, &n.project); err != nil {
			rows.Close()
			return err
		}
		neighbours = append(neighbours, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// Those of them that are blocked now may be free once the task is gone: their assignees
	// hear of it like when the last blocker gets done.
	neighbourIDs := make([]int64, len(neighbours))
	for i, n := range neighbours {
		neighbourIDs[i] = n.id
	}
	wereBlocked, err := s.idleAmong(ctx, tx, neighbourIDs)
	if err != nil {
		return err
	}
	// The decisions of the deleted tasks go with them, and what depended on them is free.
	waited, err := queryIDs(ctx, tx, `
		SELECT DISTINCT od.task_id FROM `+onDecisionsSQL+` od JOIN decisions d ON d.id = od.decision_id
		WHERE d.task_id IN (`+ph+`) AND od.task_id NOT IN (`+ph+`) ORDER BY od.task_id`, append(slices.Clone(args), args...)...)
	if err != nil {
		return err
	}
	before, err := s.needsBefore(ctx, tx, waited...)
	if err != nil {
		return err
	}
	wereBlocked = slices.DeleteFunc(wereBlocked, func(id int64) bool { return slices.Contains(before.idle, id) }) // once is enough
	holders, err := queryIDs(ctx, tx, `
		SELECT DISTINCT d.task_id FROM `+onDecisionsSQL+` od JOIN decisions d ON d.id = od.decision_id
		WHERE od.task_id IN (`+ph+`) AND d.task_id NOT IN (`+ph+`) ORDER BY d.task_id`, append(slices.Clone(args), args...)...)
	if err != nil {
		return err
	}
	content, err := trashContent(ctx, tx, gone)
	if err != nil {
		return err
	}
	// The done task that this one follows says so.
	followed, err := queryIDs(ctx, tx, `SELECT repeat_of FROM tasks WHERE id = ? AND repeat_of IS NOT NULL`, taskID)
	if err != nil {
		return err
	}
	// Pictures in the text of a repeating task are files of the one they were added to. Where the text
	// lives on in another task, also one in the trash, they stay as inline images, which go when no text shows them any more.
	if _, err := tx.ExecContext(ctx, `
		UPDATE attachments SET task_id = NULL WHERE task_id IN (`+ph+`) AND (EXISTS (
			SELECT 1 FROM tasks t WHERE t.project_id = attachments.project_id AND t.id NOT IN (`+ph+`)
			AND instr(t.description, '/attachments/' || attachments.id || '/raw') > 0)
			OR EXISTS (SELECT 1 FROM trash x WHERE x.project_id = attachments.project_id
			AND instr(x.data, '/attachments/' || attachments.id || '/raw') > 0))`, append(slices.Clone(args), args...)...); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM tasks WHERE id = ?`, taskID); err != nil {
		return err
	}
	if keep {
		if err := s.intoTrash(ctx, tx, actorID, cur, content); err != nil {
			return err
		}
	}
	if err := s.notifyNowUnblocked(ctx, tx, actorID, wereBlocked); err != nil {
		return err
	}
	updated, err := s.needsAfter(ctx, tx, actorID, before)
	if err != nil {
		return err
	}
	if keep {
		updated = append(updated, followed...)
	}
	if cur.ParentID != nil {
		more, err := s.followSubtasks(ctx, tx, actorID, *cur.ParentID)
		if err != nil {
			return err
		}
		updated = append(updated, more...)
	}
	s.tasksChanged(ctx, tx, actorID, nil, append(waited, holders...))
	tx.AfterCommit(func() {
		for _, id := range subtasks {
			s.PublishTaskDeleted(cur.ProjectID, actorID, id, &taskID)
		}
		s.PublishTaskDeleted(cur.ProjectID, actorID, taskID, cur.ParentID)
		if cur.ParentID != nil {
			updated = append(updated, *cur.ParentID)
			s.PublishTaskDetailChanged(cur.ProjectID, actorID, *cur.ParentID)
		}
		for _, n := range neighbours {
			updated = append(updated, n.id)
			s.PublishTaskDetailChanged(n.project, actorID, n.id)
		}
		s.PublishTaskUpdated(ctx, actorID, updated...)
		if keep {
			s.publishTrashChanged(cur.ProjectID, actorID)
		}
	})
	return nil
}

// anyPtr turns a nil pointer into an untyped nil, so it is sent as JSON null.
func anyPtr[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// uniqueIDs drops duplicates and keeps the order.
func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// SearchTasks finds tasks in the projects the user is a member of: every word of the query must
// occur in the title, the description, the reference (BEE-42) or, for a subtask, the title of its
// parent: the interface shows a subtask as "Parent: Subtask" (roadmap item 47), so "gästezimmer
// vorhänge" finds the subtask "Vorhänge montieren" of "Gästezimmer". An exact reference comes
// first, then references that start with the query, then title matches, then the rest; within
// that the most recently updated first. An empty query lists the most recently updated tasks. With
// projectID the search stays in that project; without it archived projects are left out.
func (s *Store) SearchTasks(ctx context.Context, q Queryer, userID int64, query string, projectID *int64, limit int) ([]TaskSummary, error) {
	const ref = `(p.key || '-' || t.number)`
	tail := `JOIN project_members pm ON pm.project_id = t.project_id AND pm.user_id = ?
	         LEFT JOIN tasks pt ON pt.id = t.parent_id WHERE `
	args := []any{userID}
	if projectID != nil {
		tail += `t.project_id = ?`
		args = append(args, *projectID)
	} else {
		tail += `p.archived = 0`
	}
	query = strings.Join(strings.Fields(query), " ")
	for _, word := range strings.Fields(query) {
		// LIKE ignores case for ASCII only, so words with other letters are tried in the
		// spellings people use: as typed, lower case, capitalised, upper case.
		var alternatives []string
		for _, variant := range caseVariants(word) {
			pattern := "%" + likeEscape(variant) + "%"
			alternatives = append(alternatives, `t.title LIKE ? ESCAPE '\' OR t.description LIKE ? ESCAPE '\' OR `+ref+` LIKE ? ESCAPE '\' OR pt.title LIKE ? ESCAPE '\'`)
			args = append(args, pattern, pattern, pattern, pattern)
		}
		tail += ` AND (` + strings.Join(alternatives, " OR ") + `)`
	}
	tail += ` ORDER BY `
	if query != "" {
		tail += `CASE WHEN ` + ref + ` LIKE ? ESCAPE '\' THEN 0 WHEN ` + ref + ` LIKE ? ESCAPE '\' THEN 1
		              WHEN t.title LIKE ? ESCAPE '\' THEN 2 ELSE 3 END, `
		esc := likeEscape(query)
		args = append(args, esc, esc+"%", "%"+esc+"%")
	}
	tail += `t.updated_at DESC, t.id DESC LIMIT ?`
	args = append(args, limit)
	return s.TaskSummaries(ctx, q, tail, args...)
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func caseVariants(word string) []string {
	ascii := true
	for _, r := range word {
		if r >= 0x80 {
			ascii = false
		}
	}
	if ascii {
		return []string{word}
	}
	lower := strings.ToLower(word)
	first, size := utf8.DecodeRuneInString(lower)
	capitalised := string(unicode.ToUpper(first)) + lower[size:]
	out := []string{word}
	for _, v := range []string{lower, capitalised, strings.ToUpper(word)} {
		dup := false
		for _, have := range out {
			dup = dup || have == v
		}
		if !dup {
			out = append(out, v)
		}
	}
	return out
}
