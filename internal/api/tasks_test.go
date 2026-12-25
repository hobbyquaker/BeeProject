package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// tk is a task as the API sends it, summary and detail keys alike.
type tk struct {
	ID               int64
	Ref              string
	ProjectID        int64 `json:"project_id"`
	Number           int64
	ParentID         *int64 `json:"parent_id"`
	Title            string
	StatusID         int64  `json:"status_id"`
	StatusCategory   string `json:"status_category"`
	Priority         string
	Assignees        []store.User
	LabelIDs         []int64 `json:"label_ids"`
	Inherited        []int64 `json:"inherited_label_ids"`
	PlannedStartDate *string `json:"planned_start_date"`
	DueDate          *string `json:"due_date"`
	StartedAt        *string `json:"started_at"`
	CompletedAt      *string `json:"completed_at"`
	UpdatedAt        string  `json:"updated_at"`
	Repeat           *string
	RepeatNext       *store.RepeatNext `json:"repeat_next"`
	Position         float64
	SubtaskCount     int `json:"subtask_count"`
	SubtaskDoneCount int `json:"subtask_done_count"`
	Boxes            int `json:"checklist_count"`
	BoxesDone        int `json:"checklist_done_count"`
	Blocked          bool
	BlockedByCount   int `json:"blocked_by_count"`
	BlocksCount      int `json:"blocks_count"`
	Restricted       bool

	Description string
	CreatedBy   *store.User `json:"created_by"`
	Parent      *tk
	Subtasks    []tk
	BlockedBy   []tk `json:"blocked_by"`
	Blocks      []tk
	Attachments []map[string]any
}

type body = map[string]any

func taskPath(id int64, suffix ...string) string {
	return fmt.Sprintf("/tasks/%d%s", id, strings.Join(suffix, ""))
}

func (tm *team) tasksPath() string { return fmt.Sprintf("/projects/%d/tasks", tm.p.ID) }

// newTask creates a task through the API as the member.
func (tm *team) newTask(t *testing.T, in body) tk {
	t.Helper()
	if in["title"] == nil {
		in["title"] = "Task"
	}
	var out tk
	tm.member.post(tm.tasksPath(), in).ok(t, 201, &out)
	return out
}

func (tm *team) task(t *testing.T, id int64) tk {
	t.Helper()
	var out tk
	tm.member.get(taskPath(id)).ok(t, 200, &out)
	return out
}

// board returns the titles of the board per column, "Ready: a b | Done: c".
func (tm *team) column(t *testing.T, statusID int64) string {
	t.Helper()
	var list []tk
	tm.member.get(tm.tasksPath()).ok(t, 200, &list)
	var titles []string
	last := -1e18
	for _, task := range list {
		if task.StatusID == statusID {
			if task.Position <= last {
				t.Errorf("positions are not strictly ascending at %s: %v after %v", task.Title, task.Position, last)
			}
			last = task.Position
			titles = append(titles, task.Title)
		}
	}
	return strings.Join(titles, " ")
}

// events drains the tap into sorted lines such as "task.updated BEE-2" and "task.deleted 7".
func (tap *eventTap) events() []string {
	lines := []string{}
	for {
		select {
		case m, ok := <-tap.sub.C():
			if !ok {
				return lines
			}
			var data struct {
				Task         *tk
				TaskID       int64  `json:"task_id"`
				ParentID     *int64 `json:"parent_id"`
				Notification *struct{ Kind string }
			}
			json.Unmarshal(m.Data, &data)
			switch {
			case data.Task != nil:
				lines = append(lines, m.Type+" "+data.Task.Ref)
			case data.Notification != nil:
				lines = append(lines, m.Type+" "+data.Notification.Kind)
			default:
				lines = append(lines, fmt.Sprintf("%s %d", m.Type, data.TaskID))
			}
		default:
			sort.Strings(lines)
			return lines
		}
	}
}

func wantEvents(t *testing.T, tap *eventTap, want ...string) {
	t.Helper()
	sort.Strings(want)
	if got := tap.events(); !slices.Equal(got, want) {
		t.Errorf("events:\n got %q\nwant %q", got, want)
	}
}

func activityOf(t *testing.T, c *testClient, taskID int64) []string {
	t.Helper()
	var list []struct {
		TaskID int64 `json:"task_id"`
		Actor  *store.User
		Kind   string
		Data   json.RawMessage
	}
	c.get(taskPath(taskID, "/activity")).ok(t, 200, &list)
	lines := []string{}
	for _, a := range list {
		if a.TaskID != taskID || a.Actor == nil {
			t.Errorf("activity row: %+v", a)
		}
		lines = append(lines, a.Kind+" "+string(a.Data))
	}
	return lines
}

func TestTaskCreateGetList(t *testing.T) {
	tm := newTeam(t)
	bug := dbtest.Exec(t, tm.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'bug', '#f00')`, tm.p.ID)
	ui := dbtest.Exec(t, tm.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'ui', '#0f0')`, tm.p.ID)
	tap, own := tm.viewer.listen(), tm.owner.listen()

	// Defaults: first status, medium, end of the column, number 1.
	first := tm.newTask(t, body{"title": "  Lay tiles  "})
	if first.Ref != "BEE-1" || first.Number != 1 || first.Title != "Lay tiles" || first.StatusID != tm.p.Idea || first.StatusCategory != "backlog" ||
		first.Priority != "medium" || len(first.Assignees) != 0 || first.ParentID != nil || first.Position != 1024 ||
		first.StartedAt != nil || first.CompletedAt != nil || first.CreatedBy == nil || first.CreatedBy.ID != tm.member.ID ||
		first.Description != "" || first.Parent != nil {
		t.Errorf("defaults: %+v", first)
	}
	wantEvents(t, tap, "task.created BEE-1")

	// The detail object has the summary's keys and the detail keys, with empty lists, not null.
	var raw map[string]json.RawMessage
	tm.viewer.get(taskPath(first.ID)).ok(t, 200, &raw)
	for _, key := range []string{"id", "ref", "status_category", "blocked", "shopping_open_cents", "started_at", "planned_start_date",
		"description", "created_by", "parent"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("detail lacks %q", key)
		}
	}
	for _, key := range []string{"subtasks", "blocked_by", "blocks", "attachments", "label_ids", "assignees"} {
		if string(raw[key]) != "[]" {
			t.Errorf("%s = %s, want []", key, raw[key])
		}
	}

	// Everything set.
	full := tm.newTask(t, body{"title": "Paint", "description": "two **coats**, @Olga Meier", "status_id": tm.p.Ready, "priority": "urgent",
		"assignee_id": tm.owner.ID, "planned_start_date": "2027-01-10", "due_date": "2027-01-31", "label_ids": []int64{ui, bug, ui}})
	if full.Ref != "BEE-2" || full.Description != "two **coats**, @Olga Meier" || full.StatusID != tm.p.Ready || full.Priority != "urgent" ||
		len(full.Assignees) != 1 || full.Assignees[0].ID != tm.owner.ID || *full.PlannedStartDate != "2027-01-10" || *full.DueDate != "2027-01-31" ||
		!slices.Equal(full.LabelIDs, []int64{bug, ui}) || full.StartedAt != nil {
		t.Errorf("full: %+v", full)
	}
	if got := tm.owner.kinds(t); !slices.Equal(got, []string{"mentioned", "assigned"}) && !slices.Equal(got, []string{"assigned", "mentioned"}) {
		t.Errorf("owner's notifications: %v", got)
	}
	wantEvents(t, own, "task.created BEE-1", "task.created BEE-2", "notification.created assigned", "notification.created mentioned")
	if got := activityOf(t, tm.viewer, full.ID); !slices.Equal(got, []string{`task_created {"title":"Paint"}`}) {
		t.Errorf("activity: %v", got)
	}
	// Assigning to oneself notifies nobody.
	tm.newTask(t, body{"assignee_id": tm.member.ID})
	if got := tm.member.kinds(t); len(got) != 0 {
		t.Errorf("own assignment notified: %v", got)
	}

	// Created in progress or done: the start (and the end) is now.
	started := tm.newTask(t, body{"status_id": tm.p.InProgress})
	done := tm.newTask(t, body{"status_id": tm.p.Done})
	if started.StartedAt == nil || started.CompletedAt != nil || done.CompletedAt == nil || done.StartedAt == nil || *done.StartedAt != *done.CompletedAt {
		t.Errorf("created started %+v, done %+v", started, done)
	}

	// by-ref, in any case; unknown and malformed refs.
	var byRef tk
	tm.viewer.get("/tasks/by-ref/bee-2").ok(t, 200, &byRef)
	if byRef.ID != full.ID {
		t.Errorf("by-ref: %+v", byRef)
	}
	for _, ref := range []string{"BEE-99", "NOPE-1", "BEE", "BEE-x", "2"} {
		tm.member.get("/tasks/by-ref/"+ref).fail(t, 404, "not_found")
	}

	// Validation.
	other := dbtest.Project(t, tm.db, "OPS", tm.stranger.ID)
	foreignLabel := dbtest.Exec(t, tm.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'x', '#000')`, other.ID)
	foreignTask := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: other.ID})
	invalid := []struct {
		in    body
		field string
	}{
		{body{}, "title"},
		{body{"title": "   "}, "title"},
		{body{"title": strings.Repeat("x", 301)}, "title"},
		{body{"title": "x", "status_id": other.Ready}, "status_id"},
		{body{"title": "x", "status_id": 9999}, "status_id"},
		{body{"title": "x", "priority": "asap"}, "priority"},
		{body{"title": "x", "assignee_id": tm.stranger.ID}, "assignee_ids"},
		{body{"title": "x", "assignee_ids": []int64{tm.owner.ID, 9999}}, "assignee_ids"},
		{body{"title": "x", "assignee_id": tm.owner.ID, "assignee_ids": []int64{tm.member.ID}}, "assignee_id"},
		{body{"title": "x", "due_date": "31.01.2027"}, "due_date"},
		{body{"title": "x", "planned_start_date": "2027-02-30"}, "planned_start_date"},
		{body{"title": "x", "planned_start_date": "2027-02-02", "due_date": "2027-02-01"}, "planned_start_date"},
		{body{"title": "x", "label_ids": []int64{bug, foreignLabel}}, "label_ids"},
		{body{"title": "x", "parent_id": foreignTask}, "parent_id"},
		{body{"title": "x", "parent_id": 9999}, "parent_id"},
	}
	for _, tt := range invalid {
		e := tm.member.post(tm.tasksPath(), tt.in).fail(t, 422, "validation")
		if e.Fields[tt.field] == "" {
			t.Errorf("%v: fields %v, want %s", tt.in, e.Fields, tt.field)
		}
	}
	tm.member.post(tm.tasksPath(), `{"title": 5}`).fail(t, 400, "bad_request")
	// A planned start on the due date is fine; failed attempts used no numbers.
	same := tm.newTask(t, body{"planned_start_date": "2027-02-01", "due_date": "2027-02-01"})
	if same.Number != 6 {
		t.Errorf("number after failed attempts = %d, want 6", same.Number)
	}

	// The board: top-level tasks by column and position; filters.
	sub := tm.newTask(t, body{"title": "sub", "parent_id": first.ID})
	var list []tk
	tm.viewer.get(tm.tasksPath()).ok(t, 200, &list)
	var refs []string
	for _, task := range list {
		refs = append(refs, task.Ref)
	}
	if got := strings.Join(refs, " "); got != "BEE-1 BEE-3 BEE-6 BEE-2 BEE-4 BEE-5" {
		t.Errorf("board: %s", got)
	}
	if list[0].SubtaskCount != 1 {
		t.Errorf("parent on the board: %+v", list[0])
	}
	tm.viewer.get(tm.tasksPath()+"?include_subtasks=true&include_done=false").ok(t, 200, &list)
	if len(list) != 6 || !slices.ContainsFunc(list, func(x tk) bool { return x.ID == sub.ID }) || slices.ContainsFunc(list, func(x tk) bool { return x.ID == done.ID }) {
		t.Errorf("with subtasks, without done: %d tasks", len(list))
	}
	tm.viewer.get(tm.tasksPath()+"?include_done=maybe").fail(t, 400, "bad_request")

	// Permissions.
	tm.viewer.post(tm.tasksPath(), body{"title": "x"}).fail(t, 403, "forbidden")
	tm.stranger.post(tm.tasksPath(), body{"title": "x"}).fail(t, 404, "not_found")
	tm.stranger.get(tm.tasksPath()).fail(t, 404, "not_found")
	tm.stranger.get(taskPath(first.ID)).fail(t, 404, "not_found")
	tm.stranger.get("/tasks/by-ref/BEE-1").fail(t, 404, "not_found")
	tm.stranger.get(taskPath(first.ID, "/activity")).fail(t, 404, "not_found")
	tm.member.get(taskPath(9999)).fail(t, 404, "not_found")
	for _, c := range []*testClient{tm.viewer, tm.stranger} {
		code, status := "forbidden", 403
		if c == tm.stranger {
			code, status = "not_found", 404
		}
		c.patch(taskPath(first.ID), body{"title": "x"}).fail(t, status, code)
		c.post(taskPath(first.ID, "/move"), body{"status_id": tm.p.Ready}).fail(t, status, code)
		c.delete(taskPath(first.ID)).fail(t, status, code)
		c.post(taskPath(first.ID, "/dependencies"), body{"blocked_by_id": full.ID}).fail(t, status, code)
		c.delete(taskPath(first.ID, fmt.Sprintf("/dependencies/%d", full.ID))).fail(t, status, code)
	}
	if got := tm.task(t, first.ID); got.Title != "Lay tiles" || got.StatusID != tm.p.Idea {
		t.Errorf("a refused request changed the task: %+v", got)
	}
}

func TestTaskNumbersUnderConcurrency(t *testing.T) {
	tm := newTeam(t)
	const n = 24
	var wg sync.WaitGroup
	numbers := make([]int64, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var out tk
			resp := tm.member.post(tm.tasksPath(), body{"title": fmt.Sprint("task", i), "status_id": tm.p.Ready})
			if resp.Code == 201 {
				json.Unmarshal(resp.Body.Bytes(), &out)
			}
			numbers[i] = out.Number
		}()
	}
	wg.Wait()
	slices.Sort(numbers)
	for i, got := range numbers {
		if got != int64(i+1) {
			t.Fatalf("numbers %v: want 1…%d without gaps or duplicates", numbers, n)
		}
	}
	// And each got its own place at the end of the column.
	if got := len(strings.Fields(tm.column(t, tm.p.Ready))); got != n {
		t.Errorf("column has %d tasks", got)
	}
}

func TestTaskPatch(t *testing.T) {
	tm := newTeam(t)
	bug := dbtest.Exec(t, tm.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'bug', '#f00')`, tm.p.ID)
	ui := dbtest.Exec(t, tm.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'ui', '#0f0')`, tm.p.ID)
	task := tm.newTask(t, body{"title": "Paint", "label_ids": []int64{bug}, "assignee_id": tm.member.ID})
	tm.newTask(t, body{"title": "in ready", "status_id": tm.p.Ready})
	tap := tm.viewer.listen()

	var got tk
	tm.member.patch(taskPath(task.ID), body{"title": " Paint the wall ", "description": "see @Olga Meier", "priority": "high",
		"assignee_id": tm.owner.ID, "planned_start_date": "2027-03-01", "due_date": "2027-03-05", "label_ids": []int64{ui},
		"status_id": tm.p.Ready}).ok(t, 200, &got)
	if got.Title != "Paint the wall" || got.Description != "see @Olga Meier" || got.Priority != "high" || len(got.Assignees) != 1 || got.Assignees[0].ID != tm.owner.ID ||
		*got.PlannedStartDate != "2027-03-01" || *got.DueDate != "2027-03-05" || !slices.Equal(got.LabelIDs, []int64{ui}) ||
		got.StatusID != tm.p.Ready || got.UpdatedAt < task.UpdatedAt {
		t.Errorf("patched: %+v", got)
	}
	if col := tm.column(t, tm.p.Ready); col != "in ready Paint the wall" {
		t.Errorf("a task that changes its status goes to the end of the column: %s", col)
	}
	wantEvents(t, tap, "task.updated BEE-1", "task.detail_changed 1")
	if kinds := tm.owner.kinds(t); !slices.Contains(kinds, "assigned") || !slices.Contains(kinds, "mentioned") || len(kinds) != 2 {
		t.Errorf("owner's notifications: %v", kinds)
	}
	want := []string{
		`task_created {"title":"Paint"}`,
		`title_changed {"from":"Paint","to":"Paint the wall"}`,
		`description_changed {}`,
		`priority_changed {"from":"medium","to":"high"}`,
		`assignee_changed {"from":["Max"],"to":["Olga Meier"]}`,
		`planned_start_changed {"from":null,"to":"2027-03-01"}`,
		`due_date_changed {"from":null,"to":"2027-03-05"}`,
		`status_changed {"from":"Idea","to":"Ready"}`,
		`label_removed {"label":"bug"}`,
		`label_added {"label":"ui"}`,
	}
	if got := activityOf(t, tm.viewer, task.ID); !slices.Equal(got, want) {
		t.Errorf("activity:\n got %q\nwant %q", got, want)
	}

	// The same values again: nothing happens.
	before := tm.task(t, task.ID)
	tm.member.patch(taskPath(task.ID), body{"title": "Paint the wall", "priority": "high", "assignee_id": tm.owner.ID,
		"label_ids": []int64{ui}, "status_id": tm.p.Ready, "due_date": "2027-03-05", "parent_id": nil}).ok(t, 200, &got)
	if got.UpdatedAt != before.UpdatedAt || got.Position != before.Position || len(activityOf(t, tm.viewer, task.ID)) != len(want) {
		t.Errorf("a patch without changes changed something: %+v", got)
	}
	tm.member.patch(taskPath(task.ID), body{}).ok(t, 200, nil)
	wantEvents(t, tap)

	// null clears the nullable fields.
	tm.member.patch(taskPath(task.ID), body{"assignee_id": nil, "planned_start_date": nil, "due_date": nil, "description": nil, "label_ids": nil}).ok(t, 200, &got)
	if len(got.Assignees) != 0 || got.PlannedStartDate != nil || got.DueDate != nil || got.Description != "" || len(got.LabelIDs) != 0 {
		t.Errorf("cleared: %+v", got)
	}
	if log := activityOf(t, tm.viewer, task.ID); !slices.Contains(log, `assignee_changed {"from":["Olga Meier"],"to":[]}`) ||
		!slices.Contains(log, `due_date_changed {"from":"2027-03-05","to":null}`) {
		t.Errorf("activity after clearing: %q", log)
	}

	// Validation; the dates are checked against each other with what is stored.
	tm.member.patch(taskPath(task.ID), body{"due_date": "2027-03-05"}).ok(t, 200, nil)
	other := dbtest.Project(t, tm.db, "OPS", tm.stranger.ID)
	for field, in := range map[string]body{
		"title":              {"title": ""},
		"status_id":          {"status_id": other.Ready},
		"priority":           {"priority": "none"},
		"assignee_ids":       {"assignee_id": tm.stranger.ID},
		"planned_start_date": {"planned_start_date": "2027-03-06"},
		"due_date":           {"due_date": "soon"},
		"label_ids":          {"label_ids": []int64{999}},
		"parent_id":          {"parent_id": task.ID},
	} {
		if e := tm.member.patch(taskPath(task.ID), in).fail(t, 422, "validation"); e.Fields[field] == "" {
			t.Errorf("%v: fields %v", in, e.Fields)
		}
	}
	for _, field := range []string{"title", "status_id", "priority"} {
		if e := tm.member.patch(taskPath(task.ID), body{field: nil}).fail(t, 422, "validation"); e.Fields[field] == "" {
			t.Errorf("null %s: %v", field, e.Fields)
		}
	}
	tm.member.patch(taskPath(task.ID), body{"planned_start_date": "2027-03-05"}).ok(t, 200, nil)
	if e := tm.member.patch(taskPath(task.ID), body{"due_date": "2027-03-04"}).fail(t, 422, "validation"); e.Fields["planned_start_date"] == "" {
		t.Errorf("due date before the stored planned start: %v", e.Fields)
	}
	// started_at is not the client's to set.
	tm.member.patch(taskPath(task.ID), body{"started_at": "2020-01-01T00:00:00Z", "completed_at": "2020-01-01T00:00:00Z"}).ok(t, 200, &got)
	if got.StartedAt != nil || got.CompletedAt != nil {
		t.Errorf("the client set started_at: %+v", got)
	}
}

// The rule for started_at and completed_at, for PATCH and for move alike.
func TestTaskStartedAndCompleted(t *testing.T) {
	for _, mode := range []string{"patch", "move"} {
		t.Run(mode, func(t *testing.T) {
			tm := newTeam(t)
			second := dbtest.Exec(t, tm.db, `INSERT INTO statuses (project_id, name, category, position) VALUES (?, 'Review', 'active', 5)`, tm.p.ID)
			task := tm.newTask(t, body{"status_id": tm.p.Ready})
			set := func(statusID int64) tk {
				t.Helper()
				var out tk
				if mode == "patch" {
					tm.member.patch(taskPath(task.ID), body{"status_id": statusID}).ok(t, 200, &out)
				} else {
					tm.member.post(taskPath(task.ID, "/move"), body{"status_id": statusID, "before_task_id": nil}).ok(t, 200, &out)
				}
				time.Sleep(2 * time.Millisecond) // timestamps have millisecond precision
				return out
			}
			if task.StartedAt != nil || task.CompletedAt != nil {
				t.Fatalf("new task in ready: %+v", task)
			}
			a := set(tm.p.InProgress)
			if a.StartedAt == nil || a.CompletedAt != nil {
				t.Fatalf("entering active: %+v", a)
			}
			if b := set(second); b.StartedAt == nil || *b.StartedAt != *a.StartedAt {
				t.Errorf("active to another active status keeps the start: %v, was %v", b.StartedAt, *a.StartedAt)
			}
			d := set(tm.p.Done)
			if d.StartedAt == nil || *d.StartedAt != *a.StartedAt || d.CompletedAt == nil || *d.CompletedAt <= *d.StartedAt {
				t.Errorf("active to done keeps the start and sets the end: %+v", d)
			}
			back := set(tm.p.InProgress)
			if back.StartedAt == nil || *back.StartedAt != *a.StartedAt || back.CompletedAt != nil {
				t.Errorf("done back to active keeps the start, clears the end: %+v", back)
			}
			if r := set(tm.p.Ready); r.StartedAt != nil || r.CompletedAt != nil {
				t.Errorf("back to ready clears the start: %+v", r)
			}
			straight := set(tm.p.Done)
			if straight.StartedAt == nil || straight.CompletedAt == nil || *straight.StartedAt != *straight.CompletedAt || *straight.StartedAt <= *a.StartedAt {
				t.Errorf("straight to done: started_at = completed_at = now: %+v", straight)
			}
			if i := set(tm.p.Idea); i.StartedAt != nil || i.CompletedAt != nil {
				t.Errorf("done to backlog clears both: %+v", i)
			}
			if r := set(tm.p.Refine); r.StartedAt != nil {
				t.Errorf("backlog to backlog: %+v", r)
			}
			restarted := set(tm.p.InProgress)
			if restarted.StartedAt == nil || *restarted.StartedAt <= *a.StartedAt {
				t.Errorf("a second start is a new start: %+v", restarted)
			}
			log := activityOf(t, tm.viewer, task.ID)
			if len(log) != 10 || log[1] != `status_changed {"from":"Ready","to":"In Progress"}` {
				t.Errorf("activity: %q", log)
			}
		})
	}
}

func TestSubtasks(t *testing.T) {
	tm := newTeam(t)
	parent := tm.newTask(t, body{"title": "parent", "status_id": tm.p.Ready})
	other := tm.newTask(t, body{"title": "other", "status_id": tm.p.Ready})
	tap := tm.viewer.listen()

	a := tm.newTask(t, body{"title": "a", "parent_id": parent.ID})
	wantEvents(t, tap, "task.created BEE-3", "task.updated BEE-1", fmt.Sprintf("task.detail_changed %d", parent.ID))
	b := tm.newTask(t, body{"title": "b", "parent_id": parent.ID, "status_id": tm.p.Done})
	c := tm.newTask(t, body{"title": "c", "parent_id": parent.ID})
	if a.ParentID == nil || *a.ParentID != parent.ID || a.Parent == nil || a.Parent.Ref != "BEE-1" || a.Position >= b.Position {
		t.Errorf("subtask: %+v", a)
	}
	p := tm.task(t, parent.ID)
	if names(p.Subtasks) != "a b c" || p.SubtaskCount != 3 || p.SubtaskDoneCount != 1 {
		t.Errorf("parent: %s, %d/%d", names(p.Subtasks), p.SubtaskDoneCount, p.SubtaskCount)
	}
	// b is done, so the work on the parent has begun.
	if ready, active := tm.column(t, tm.p.Ready), tm.column(t, tm.p.InProgress); ready != "other" || active != "parent" {
		t.Errorf("subtasks are not on the board: %s, %s", ready, active)
	}
	if log := activityOf(t, tm.viewer, parent.ID); !slices.Contains(log, `subtask_added {"subtask":"BEE-3","title":"a"}`) {
		t.Errorf("parent's activity: %q", log)
	}

	// One level deep.
	tap.events()
	if e := tm.member.post(tm.tasksPath(), body{"title": "deep", "parent_id": a.ID}).fail(t, 422, "validation"); e.Fields["parent_id"] == "" {
		t.Errorf("subtask of a subtask: %v", e.Fields)
	}
	if e := tm.member.patch(taskPath(parent.ID), body{"parent_id": other.ID}).fail(t, 422, "validation"); e.Fields["parent_id"] == "" {
		t.Errorf("a task with subtasks became a subtask: %v", e.Fields)
	}
	if e := tm.member.patch(taskPath(other.ID), body{"parent_id": a.ID}).fail(t, 422, "validation"); e.Fields["parent_id"] == "" {
		t.Errorf("subtask of a subtask by patch: %v", e.Fields)
	}

	// A subtask getting done moves the parent's count; ordering within the parent.
	tm.member.patch(taskPath(a.ID), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	wantEvents(t, tap, "task.updated BEE-3", "task.updated BEE-1")
	var moved tk
	tm.member.post(taskPath(c.ID, "/move"), body{"before_task_id": a.ID}).ok(t, 200, &moved)
	if moved.StatusID != tm.p.Idea {
		t.Errorf("moving a subtask without status_id changed its status: %+v", moved)
	}
	wantEvents(t, tap, "task.updated BEE-5", fmt.Sprintf("task.detail_changed %d", parent.ID))
	tm.member.post(taskPath(a.ID, "/move"), body{"before_task_id": nil, "status_id": tm.p.Ready}).ok(t, 200, &moved)
	if moved.StatusID != tm.p.Ready || moved.CompletedAt != nil {
		t.Errorf("subtask moved with a status: %+v", moved)
	}
	if p = tm.task(t, parent.ID); names(p.Subtasks) != "c b a" || p.SubtaskDoneCount != 1 {
		t.Errorf("after moves: %s, done %d", names(p.Subtasks), p.SubtaskDoneCount)
	}
	if e := tm.member.post(taskPath(a.ID, "/move"), body{"before_task_id": other.ID}).fail(t, 422, "validation"); e.Fields["before_task_id"] == "" {
		t.Errorf("subtask before a top-level task: %v", e.Fields)
	}

	// Turning a task into a subtask and back.
	tap.events()
	var got tk
	tm.member.patch(taskPath(other.ID), body{"parent_id": parent.ID}).ok(t, 200, &got)
	if got.ParentID == nil || *got.ParentID != parent.ID || got.StatusID != tm.p.Ready {
		t.Errorf("now a subtask: %+v", got)
	}
	wantEvents(t, tap, "task.updated BEE-2", "task.updated BEE-1", fmt.Sprintf("task.detail_changed %d", parent.ID))
	if p = tm.task(t, parent.ID); names(p.Subtasks) != "c b a other" {
		t.Errorf("new subtask goes to the end: %s", names(p.Subtasks))
	}
	if col := tm.column(t, tm.p.Ready); col != "" {
		t.Errorf("board: %s", col)
	}
	tm.newTask(t, body{"title": "newer", "status_id": tm.p.Ready})
	tm.member.patch(taskPath(other.ID), body{"parent_id": nil}).ok(t, 200, &got)
	if got.ParentID != nil || got.Parent != nil {
		t.Errorf("top-level again: %+v", got)
	}
	if col := tm.column(t, tm.p.Ready); col != "newer other" {
		t.Errorf("back on the board at the end of its column: %s", col)
	}
	if log := activityOf(t, tm.viewer, other.ID); !slices.Contains(log, `parent_changed {"from":null,"to":"BEE-1"}`) ||
		!slices.Contains(log, `parent_changed {"from":"BEE-1","to":null}`) {
		t.Errorf("activity: %q", log)
	}

	// Deleting the parent deletes the subtasks, with an event each.
	tap.events()
	tm.member.delete(taskPath(parent.ID)).ok(t, 204, nil)
	wantEvents(t, tap, fmt.Sprintf("task.deleted %d", parent.ID), fmt.Sprintf("task.deleted %d", a.ID),
		fmt.Sprintf("task.deleted %d", b.ID), fmt.Sprintf("task.deleted %d", c.ID), "trash.changed 0")
	tm.member.get(taskPath(a.ID)).fail(t, 404, "not_found")
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM tasks`); n != 2 {
		t.Errorf("%d tasks left, want 2", n)
	}
}

// names are the titles of the tasks in order.
func names(list []tk) string {
	var out []string
	for _, x := range list {
		out = append(out, x.Title)
	}
	return strings.Join(out, " ")
}

func TestCreateTaskBefore(t *testing.T) {
	tm := newTeam(t)
	create := func(title string, extra body) tk {
		t.Helper()
		in := body{"title": title, "status_id": tm.p.Ready}
		for k, v := range extra {
			in[k] = v
		}
		return tm.newTask(t, in)
	}
	a := create("a", nil)
	b := create("b", body{"before_task_id": nil})
	x := create("x", body{"status_id": tm.p.InProgress})
	tap := tm.viewer.listen()
	create("top", body{"before_task_id": a.ID})
	wantEvents(t, tap, "task.created BEE-4")
	create("second", body{"before_task_id": a.ID})
	if col := tm.column(t, tm.p.Ready); col != "top second a b" {
		t.Errorf("created before a: %s", col)
	}

	// Subtasks: within the parent's list.
	s1 := create("s1", body{"parent_id": a.ID})
	create("s0", body{"parent_id": a.ID, "before_task_id": s1.ID})
	if p := tm.task(t, a.ID); names(p.Subtasks) != "s0 s1" {
		t.Errorf("subtasks: %s", names(p.Subtasks))
	}

	// Into the same gap again and again: the list is renumbered, the order holds.
	want := "top second"
	for i := range 40 {
		title := fmt.Sprintf("n%d", i)
		create(title, body{"before_task_id": a.ID})
		want += " " + title
	}
	if col := tm.column(t, tm.p.Ready); col != want+" a b" {
		t.Errorf("after 40 into one gap: %s", col)
	}

	// Nothing is created when the place does not exist.
	for _, in := range []body{
		{"before_task_id": x.ID},                    // another column
		{"before_task_id": s1.ID},                   // a subtask is in no column
		{"before_task_id": 9999},                    // no such task
		{"before_task_id": b.ID, "parent_id": a.ID}, // not a subtask of the parent
	} {
		in["title"], in["status_id"] = "no", tm.p.Ready
		if e := tm.member.post(tm.tasksPath(), in).fail(t, 422, "validation"); e.Fields["before_task_id"] == "" {
			t.Errorf("%v: %v", in, e.Fields)
		}
	}
	if col := tm.column(t, tm.p.Ready); strings.Contains(col, "no") {
		t.Errorf("a refused task is there: %s", col)
	}
}

func TestTaskMove(t *testing.T) {
	tm := newTeam(t)
	ids := map[string]int64{}
	for _, title := range []string{"a", "b", "c", "d"} {
		ids[title] = tm.newTask(t, body{"title": title, "status_id": tm.p.Ready}).ID
	}
	ids["x"] = tm.newTask(t, body{"title": "x", "status_id": tm.p.InProgress}).ID
	tap := tm.viewer.listen()
	move := func(title string, statusID int64, before string) tk {
		t.Helper()
		in := body{"status_id": statusID, "before_task_id": nil}
		if before != "" {
			in["before_task_id"] = ids[before]
		}
		var out tk
		tm.member.post(taskPath(ids[title], "/move"), in).ok(t, 200, &out)
		return out
	}

	before := tm.task(t, ids["d"])
	got := move("d", tm.p.Ready, "a")
	if got.Title != "d" || got.UpdatedAt != before.UpdatedAt {
		t.Errorf("reordering returns the summary and does not touch updated_at: %+v", got)
	}
	wantEvents(t, tap, "task.updated BEE-4")
	if col := tm.column(t, tm.p.Ready); col != "d a b c" {
		t.Errorf("to the front: %s", col)
	}
	move("a", tm.p.Ready, "c")
	if col := tm.column(t, tm.p.Ready); col != "d b a c" {
		t.Errorf("into the middle: %s", col)
	}
	move("d", tm.p.Ready, "")
	if col := tm.column(t, tm.p.Ready); col != "b a c d" {
		t.Errorf("to the end: %s", col)
	}
	move("b", tm.p.Ready, "a") // where it already is
	if col := tm.column(t, tm.p.Ready); col != "b a c d" {
		t.Errorf("in place: %s", col)
	}

	// Into another column: a status change with everything that belongs to it.
	tap.events()
	got = move("c", tm.p.InProgress, "x")
	if got.StatusID != tm.p.InProgress || got.StartedAt == nil || got.UpdatedAt == before.UpdatedAt {
		t.Errorf("moved to in progress: %+v", got)
	}
	wantEvents(t, tap, "task.updated BEE-3")
	if tm.column(t, tm.p.Ready) != "b a d" || tm.column(t, tm.p.InProgress) != "c x" {
		t.Errorf("columns: %s | %s", tm.column(t, tm.p.Ready), tm.column(t, tm.p.InProgress))
	}
	if log := activityOf(t, tm.viewer, ids["c"]); !slices.Contains(log, `status_changed {"from":"Ready","to":"In Progress"}`) {
		t.Errorf("activity: %q", log)
	}
	move("a", tm.p.Done, "") // into an empty column
	if tm.column(t, tm.p.Done) != "a" {
		t.Errorf("done column: %s", tm.column(t, tm.p.Done))
	}

	// What cannot be.
	bad := []body{
		{"status_id": tm.p.Ready, "before_task_id": ids["x"]}, // x is in another column
		{"status_id": tm.p.Ready, "before_task_id": ids["b"]}, // itself (the task is b)
		{"status_id": tm.p.Ready, "before_task_id": 9999},
	}
	for _, in := range bad {
		if e := tm.member.post(taskPath(ids["b"], "/move"), in).fail(t, 422, "validation"); e.Fields["before_task_id"] == "" {
			t.Errorf("%v: %v", in, e.Fields)
		}
	}
	if e := tm.member.post(taskPath(ids["b"], "/move"), body{"status_id": 9999}).fail(t, 422, "validation"); e.Fields["status_id"] == "" {
		t.Errorf("unknown status: %v", e.Fields)
	}
	if tm.column(t, tm.p.Ready) != "b d" {
		t.Errorf("a refused move changed the column: %s", tm.column(t, tm.p.Ready))
	}

	// Dropping into the same gap again and again uses the gap up; the column is renumbered
	// and the order survives. Everyone hears of the new positions.
	for i := range 40 {
		title := fmt.Sprint("n", i)
		ids[title] = tm.newTask(t, body{"title": title, "status_id": tm.p.Idea}).ID
	}
	tap.events()
	want := []string{"b"}
	rebalanced := false
	for i := range 40 {
		title := fmt.Sprint("n", i)
		move(title, tm.p.Ready, "d")
		want = append(want, title)
		if ev := tap.events(); len(ev) > 1 {
			rebalanced = true
			if len(ev) != len(want)+1 {
				t.Errorf("rebalance sent %d events for a column of %d", len(ev), len(want)+1)
			}
		}
	}
	if !rebalanced {
		t.Error("40 inserts into one gap did not renumber the column")
	}
	if col := tm.column(t, tm.p.Ready); col != strings.Join(append(want, "d"), " ") {
		t.Errorf("after many inserts: %s", col)
	}
}

func TestTaskDelete(t *testing.T) {
	tm := newTeam(t)
	ops := dbtest.Project(t, tm.db, "OPS", tm.member.ID)
	task := tm.newTask(t, body{"title": "doomed"})
	sub := tm.newTask(t, body{"title": "sub", "parent_id": task.ID})
	waiting := tm.newTask(t, body{"title": "waiting"})
	blocker := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: ops.ID, Title: "foreign blocker"})
	dbtest.Dependency(t, tm.db, waiting.ID, sub.ID)
	dbtest.Dependency(t, tm.db, task.ID, blocker)
	now := dbtest.Now()
	dbtest.Exec(t, tm.db, `INSERT INTO comments (task_id, author_id, body, created_at, updated_at) VALUES (?, ?, 'hi', ?, ?)`, task.ID, tm.owner.ID, now, now)
	if w := tm.task(t, waiting.ID); !w.Blocked {
		t.Fatal("waiting is not blocked")
	}
	tap := tm.viewer.listen()
	opsTap := tm.member.listen()

	tm.member.delete(taskPath(task.ID)).ok(t, 204, nil)
	wantEvents(t, tap, fmt.Sprintf("task.deleted %d", sub.ID), fmt.Sprintf("task.deleted %d", task.ID),
		"task.updated BEE-3", fmt.Sprintf("task.detail_changed %d", waiting.ID), "trash.changed 0")
	// The member is in both projects and also hears of the blocker in OPS.
	if ev := opsTap.events(); !slices.Contains(ev, "task.updated OPS-1") || !slices.Contains(ev, fmt.Sprintf("task.detail_changed %d", blocker)) {
		t.Errorf("events in the other project: %q", ev)
	}
	if w := tm.task(t, waiting.ID); w.Blocked || w.BlockedByCount != 0 {
		t.Errorf("waiting after the delete: %+v", w)
	}
	for _, table := range []string{"comments", "activity", "task_dependencies"} {
		if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM `+table+` WHERE task_id IN (?, ?)`, task.ID, sub.ID); n != 0 {
			t.Errorf("%d rows left in %s", n, table)
		}
	}
	tm.member.delete(taskPath(task.ID)).fail(t, 404, "not_found")

	// Deleting a subtask tells the parent.
	parent := tm.newTask(t, body{"title": "parent"})
	child := tm.newTask(t, body{"title": "child", "parent_id": parent.ID})
	tap.events()
	tm.member.delete(taskPath(child.ID)).ok(t, 204, nil)
	wantEvents(t, tap, fmt.Sprintf("task.deleted %d", child.ID), "task.updated "+parent.Ref, fmt.Sprintf("task.detail_changed %d", parent.ID), "trash.changed 0")
}

func TestDependencies(t *testing.T) {
	tm := newTeam(t)
	a := tm.newTask(t, body{"title": "a", "status_id": tm.p.Ready, "assignee_id": tm.owner.ID})
	b := tm.newTask(t, body{"title": "b", "status_id": tm.p.Ready})
	c := tm.newTask(t, body{"title": "c", "status_id": tm.p.Ready})
	dep := func(task tk) string { return taskPath(task.ID, "/dependencies") }
	tap := tm.viewer.listen()

	// a waits for b, b waits for c.
	var got tk
	tm.member.post(dep(a), body{"blocked_by_id": b.ID}).ok(t, 200, &got)
	if !got.Blocked || got.BlockedByCount != 1 || len(got.BlockedBy) != 1 || got.BlockedBy[0].Ref != "BEE-2" || got.BlockedBy[0].Title != "b" {
		t.Errorf("a: %+v", got)
	}
	wantEvents(t, tap, "task.updated BEE-1", "task.updated BEE-2", fmt.Sprintf("task.detail_changed %d", a.ID), fmt.Sprintf("task.detail_changed %d", b.ID))
	tm.member.post(dep(b), body{"blocked_by_id": c.ID}).ok(t, 200, &got)
	if got.BlocksCount != 1 || len(got.Blocks) != 1 || got.Blocks[0].ID != a.ID || len(got.BlockedBy) != 1 {
		t.Errorf("b: %+v", got)
	}
	// Again: no error, no second row, no noise.
	tap.events()
	tm.member.post(dep(a), body{"blocked_by_id": b.ID}).ok(t, 200, &got)
	wantEvents(t, tap)
	if got.BlockedByCount != 1 || len(activityOf(t, tm.viewer, a.ID)) != 2 {
		t.Errorf("a after adding the same dependency twice: %+v", got)
	}

	// Cycles: itself, direct, through others.
	for name, pair := range map[string][2]tk{"self": {a, a}, "direct": {b, a}, "transitive": {c, a}, "direct 2": {c, b}} {
		tm.member.post(dep(pair[0]), body{"blocked_by_id": pair[1].ID}).fail(t, 409, "dependency_cycle")
		if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM task_dependencies`); n != 2 {
			t.Fatalf("%s: %d dependencies, want 2", name, n)
		}
	}
	// A diamond is no cycle.
	tm.member.post(dep(a), body{"blocked_by_id": c.ID}).ok(t, 200, &got)
	if got.BlockedByCount != 2 {
		t.Errorf("diamond: %+v", got)
	}
	if e := tm.member.post(dep(a), body{"blocked_by_id": 9999}).fail(t, 422, "validation"); e.Fields["blocked_by_id"] == "" {
		t.Errorf("unknown blocker: %v", e.Fields)
	}
	tm.member.post(dep(a), body{}).fail(t, 422, "validation")
	want := []string{`task_created {"title":"b"}`, `dependency_added {"blocks":"BEE-1"}`, `dependency_added {"blocked_by":"BEE-3"}`}
	if log := activityOf(t, tm.viewer, b.ID); !slices.Equal(log, want) {
		t.Errorf("b's activity: %q", log)
	}

	// Blockers getting done: a stays blocked until the last one is done, then its assignee hears.
	tap.events()
	tm.member.patch(taskPath(c.ID), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	wantEvents(t, tap, "task.updated BEE-3", "task.updated BEE-1", "task.updated BEE-2")
	if x := tm.task(t, a.ID); !x.Blocked {
		t.Errorf("a with one open blocker left: %+v", x)
	}
	if x := tm.task(t, b.ID); x.Blocked || x.BlockedByCount != 1 {
		t.Errorf("b after c is done: %+v", x)
	}
	if kinds := tm.owner.kinds(t); slices.Contains(kinds, "unblocked") {
		t.Errorf("notified too early: %v", kinds)
	}
	tm.member.post(taskPath(b.ID, "/move"), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	wantEvents(t, tap, "task.updated BEE-2", "task.updated BEE-1")
	if x := tm.task(t, a.ID); x.Blocked || x.BlockedByCount != 2 {
		t.Errorf("a with all blockers done: %+v", x)
	}
	if kinds := tm.owner.kinds(t); kinds[0] != "unblocked" {
		t.Errorf("owner's notifications: %v", kinds)
	}
	// Reopening a blocker blocks again, without a notification.
	tm.member.patch(taskPath(b.ID), body{"status_id": tm.p.Ready}).ok(t, 200, nil)
	wantEvents(t, tap, "task.updated BEE-2", "task.updated BEE-1")
	if x := tm.task(t, a.ID); !x.Blocked {
		t.Errorf("a after b was reopened: %+v", x)
	}

	// Removing.
	tm.member.delete(taskPath(a.ID, fmt.Sprintf("/dependencies/%d", b.ID))).ok(t, 200, &got)
	if got.Blocked || got.BlockedByCount != 1 {
		t.Errorf("a after removing b: %+v", got)
	}
	wantEvents(t, tap, "task.updated BEE-1", "task.updated BEE-2", fmt.Sprintf("task.detail_changed %d", a.ID), fmt.Sprintf("task.detail_changed %d", b.ID))
	tm.member.delete(taskPath(a.ID, fmt.Sprintf("/dependencies/%d", b.ID))).fail(t, 404, "not_found")
	tm.member.delete(taskPath(b.ID, fmt.Sprintf("/dependencies/%d", a.ID))).fail(t, 404, "not_found") // the other direction never existed
	if log := activityOf(t, tm.viewer, a.ID); log[len(log)-1] != `dependency_removed {"blocked_by":"BEE-2"}` {
		t.Errorf("a's activity: %q", log)
	}
}

// A task is also free when its blocker or the dependency is deleted (roadmap item 30).
func TestUnblockedByDeleting(t *testing.T) {
	tm := newTeam(t)
	titleOf := map[int64]string{}
	open := func(title string, assignee int64) tk {
		b := body{"title": title, "status_id": tm.p.Ready}
		if assignee != 0 {
			b["assignee_id"] = assignee
		}
		task := tm.newTask(t, b)
		titleOf[task.ID] = title
		return task
	}
	unblocked := func(c *testClient) []string {
		t.Helper()
		var list notificationList
		c.get("/notifications").ok(t, 200, &list)
		titles := []string{}
		for _, n := range list.Items {
			if n.Kind == "unblocked" {
				titles = append(titles, titleOf[n.Task.ID])
			}
		}
		slices.Sort(titles)
		return titles
	}
	want := func(c *testClient, step string, titles ...string) {
		t.Helper()
		if got := unblocked(c); !slices.Equal(got, titles) {
			t.Errorf("%s: unblocked notifications for %q, want %q", step, got, titles)
		}
	}
	depPath := func(task, blocker tk) string { return taskPath(task.ID, fmt.Sprintf("/dependencies/%d", blocker.ID)) }

	// a waits for b and c. Removing one dependency leaves it blocked; deleting the other blocker frees it.
	a, b, c := open("a", tm.owner.ID), open("b", 0), open("c", 0)
	dbtest.Dependency(t, tm.db, a.ID, b.ID)
	dbtest.Dependency(t, tm.db, a.ID, c.ID)
	tm.member.delete(depPath(a, b)).ok(t, 200, nil)
	want(tm.owner, "one blocker left")
	tm.member.delete(taskPath(c.ID)).ok(t, 204, nil)
	want(tm.owner, "blocker deleted", "a")
	var list notificationList
	tm.owner.get("/notifications").ok(t, 200, &list)
	if n := list.Items[0]; n.Kind != "unblocked" || n.Task.ID != a.ID || n.Actor == nil || n.Actor.ID != tm.member.ID {
		t.Errorf("notification: %+v", n)
	}

	// Removing the last open dependency frees it too.
	d, e := open("d", tm.owner.ID), open("e", 0)
	dbtest.Dependency(t, tm.db, d.ID, e.ID)
	tm.member.delete(depPath(d, e)).ok(t, 200, nil)
	want(tm.owner, "dependency removed", "a", "d")

	// The blocker is a subtask of the deleted task.
	f, parent := open("f", tm.owner.ID), open("parent", 0)
	sub := tm.newTask(t, body{"title": "sub", "parent_id": parent.ID})
	dbtest.Dependency(t, tm.db, f.ID, sub.ID)
	tm.member.delete(taskPath(parent.ID)).ok(t, 204, nil)
	want(tm.owner, "blocking subtask deleted", "a", "d", "f")

	// Nobody is told of what they did themselves, and nobody of a task that was not blocked:
	// the blocker was done already, or the waiting task is done itself.
	g, h := open("g", tm.member.ID), open("h", 0)
	dbtest.Dependency(t, tm.db, g.ID, h.ID)
	tm.member.delete(taskPath(h.ID)).ok(t, 204, nil)
	want(tm.member, "own action")
	i, j, k := open("i", tm.owner.ID), open("j", 0), open("k", 0)
	dbtest.Dependency(t, tm.db, i.ID, j.ID)
	dbtest.Dependency(t, tm.db, i.ID, k.ID)
	tm.member.patch(taskPath(j.ID), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	tm.member.patch(taskPath(k.ID), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	want(tm.owner, "i's blockers done", "a", "d", "f", "i")
	tm.member.delete(depPath(i, j)).ok(t, 200, nil)
	tm.member.delete(taskPath(k.ID)).ok(t, 204, nil)
	want(tm.owner, "done blockers removed", "a", "d", "f", "i")
	l, m := open("l", tm.owner.ID), open("m", 0)
	dbtest.Dependency(t, tm.db, l.ID, m.ID)
	tm.member.patch(taskPath(l.ID), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	tm.member.delete(taskPath(m.ID)).ok(t, 204, nil)
	want(tm.owner, "the waiting task is done", "a", "d", "f", "i")
}

func TestDependenciesAcrossProjects(t *testing.T) {
	tm := newTeam(t)
	// OPS: Sam owns it, Max (member of BEE) is a viewer there, Olga is not in it.
	ops := dbtest.Project(t, tm.db, "OPS", tm.stranger.ID)
	dbtest.Member(t, tm.db, ops.ID, tm.member.ID, "viewer")
	secret := dbtest.Project(t, tm.db, "SEC", tm.stranger.ID)
	task := tm.newTask(t, body{"title": "ours"})
	foreign := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: ops.ID, Title: "theirs", StatusID: ops.Ready})
	hidden := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: secret.ID, Title: "hidden"})
	dep := taskPath(task.ID, "/dependencies")
	samTap := tm.stranger.listen()

	// Member here, viewer there: allowed. Not even a viewer there: as if it did not exist.
	var got tk
	tm.member.post(dep, body{"blocked_by_id": foreign}).ok(t, 200, &got)
	if !got.Blocked || got.BlockedBy[0].Ref != "OPS-1" || got.BlockedBy[0].Title != "theirs" || got.BlockedBy[0].Restricted {
		t.Errorf("for Max: %+v", got.BlockedBy)
	}
	if e := tm.member.post(dep, body{"blocked_by_id": hidden}).fail(t, 422, "validation"); e.Fields["blocked_by_id"] == "" {
		t.Errorf("hidden blocker: %v", e.Fields)
	}
	if e := tm.owner.post(dep, body{"blocked_by_id": foreign}).fail(t, 422, "validation"); e.Fields["blocked_by_id"] == "" {
		t.Errorf("Olga cannot see OPS: %v", e.Fields)
	}
	// A viewer of this project cannot make its task wait, whatever they are elsewhere.
	tm.member.post(taskPath(foreign, "/dependencies"), body{"blocked_by_id": task.ID}).fail(t, 403, "forbidden")
	// Sam sees the summary of his own task change, and nothing of BEE.
	if ev := samTap.events(); !slices.Equal(ev, []string{fmt.Sprintf("task.detail_changed %d", foreign), "task.updated OPS-1"}) {
		t.Errorf("Sam's events: %q", ev)
	}

	// Olga is not in OPS: the blocker comes in the restricted form, with nothing but id and ref.
	raw := tm.owner.get(taskPath(task.ID)).ok(t, 200, nil).Body.String()
	if want := fmt.Sprintf(`"blocked_by":[{"id":%d,"ref":"OPS-1","restricted":true}]`, foreign); !strings.Contains(raw, want) || strings.Contains(raw, "theirs") {
		t.Errorf("restricted form missing: %s", raw)
	}
	// And Sam sees BEE's task restricted in his task's "blocks".
	var theirs tk
	tm.stranger.get(taskPath(foreign)).ok(t, 200, &theirs)
	if len(theirs.Blocks) != 1 || !theirs.Blocks[0].Restricted || theirs.Blocks[0].Title != "" || theirs.Blocks[0].Ref != "BEE-1" || theirs.BlocksCount != 1 {
		t.Errorf("for Sam: %+v", theirs.Blocks)
	}
	// The logs name the other task by its reference only.
	if log := activityOf(t, tm.stranger, foreign); !slices.Equal(log, []string{`dependency_added {"blocks":"BEE-1"}`}) {
		t.Errorf("the foreign task's activity: %q", log)
	}

	// A cycle across projects is a cycle.
	dbtest.Dependency(t, tm.db, foreign, hidden)
	dbtest.Member(t, tm.db, secret.ID, tm.member.ID, "member")
	tm.member.post(taskPath(hidden, "/dependencies"), body{"blocked_by_id": task.ID}).fail(t, 409, "dependency_cycle")

	// The blocker in the other project gets done: our task is free.
	tm.stranger.patch(taskPath(foreign), body{"status_id": ops.Done}).ok(t, 200, nil)
	if x := tm.task(t, task.ID); x.Blocked {
		t.Errorf("still blocked: %+v", x)
	}
	// Olga, who cannot see OPS, can still drop the blocker from her project's task.
	tm.owner.delete(taskPath(task.ID, fmt.Sprintf("/dependencies/%d", foreign))).ok(t, 200, &got)
	if len(got.BlockedBy) != 0 {
		t.Errorf("after removal: %+v", got.BlockedBy)
	}
}

func TestSearch(t *testing.T) {
	tm := newTeam(t)
	ops := dbtest.Project(t, tm.db, "OPS", tm.stranger.ID)
	old := dbtest.Project(t, tm.db, "OLD", tm.member.ID)
	dbtest.Exec(t, tm.db, `UPDATE projects SET archived = 1 WHERE id = ?`, old.ID)
	mk := func(projectID int64, title, description string) int64 {
		time.Sleep(2 * time.Millisecond) // distinct updated_at
		return dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: projectID, Title: title, Description: description})
	}
	mk(tm.p.ID, "Paint the kitchen", "two coats")              // BEE-1
	mk(tm.p.ID, "Buy paint", "for the Küche, 100% white_matt") // BEE-2
	parent := mk(tm.p.ID, "Tiles", "see BEE-1")                // BEE-3
	mk(ops.ID, "Paint the office", "")                         // OPS-1, not Max's
	mk(old.ID, "Paint the shed", "")                           // OLD-1, archived
	for i := 4; i <= 12; i++ {
		mk(tm.p.ID, fmt.Sprint("filler ", i), "") // BEE-4 … BEE-12
	}
	dbtest.Exec(t, tm.db, `UPDATE tasks SET parent_id = ? WHERE number = 12 AND project_id = ?`, parent, tm.p.ID)

	search := func(c *testClient, query string) string {
		t.Helper()
		var list []tk
		c.get("/search?"+query).ok(t, 200, &list)
		var refs []string
		for _, x := range list {
			refs = append(refs, x.Ref)
		}
		return strings.Join(refs, " ")
	}
	tests := []struct{ query, want string }{
		{"q=paint", "BEE-2 BEE-1"},                            // title, case-insensitive, newest first; not OPS, not the archived project
		{"q=kitchen+paint", "BEE-1"},                          // every word must match
		{"q=coats", "BEE-1"},                                  // description
		{"q=k%C3%BCche", "BEE-2"},                             // umlauts in any case
		{"q=K%C3%9CCHE", "BEE-2"},                             //
		{"q=bee-1", "BEE-1 BEE-12 BEE-11 BEE-10 BEE-3"},       // exact ref first, then refs starting with it, then mentions
		{"q=BEE-12", "BEE-12"},                                // subtasks are found
		{"q=100%25", "BEE-2"},                                 // % and _ are literal
		{"q=white_", "BEE-2"},                                 //
		{"q=whiteXmatt", ""},                                  //
		{"q=%25", "BEE-2"},                                    //
		{"q=nothing+like+it", ""},                             //
		{"q=filler&limit=2", "BEE-12 BEE-11"},                 // limit
		{"q=&limit=3", "BEE-12 BEE-11 BEE-10"},                // empty: most recently updated
		{"limit=1", "BEE-12"},                                 //
		{"q=paint&project_id=" + fmt.Sprint(old.ID), "OLD-1"}, // an archived project when asked for
		{"q=shed", ""},                                        //
		{"q=tiles", "BEE-3 BEE-12"},                           // a subtask is found by its parent's title, after the parent itself
		{"q=tiles+filler", "BEE-12"},                          // "Parent: Subtask": words of both
		{"q=FILLER+tiles+12", "BEE-12"},                       //
		{"q=tiles+paint", ""},                                 // the parent's title does not stand in for other tasks
	}
	for _, tt := range tests {
		if got := search(tm.member, tt.query); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.query, got, tt.want)
		}
	}
	if got := search(tm.stranger, "q=paint"); got != "OPS-1" {
		t.Errorf("Sam finds %q", got)
	}
	if got := search(tm.viewer, "q=tiles&project_id="+fmt.Sprint(tm.p.ID)); got != "BEE-3 BEE-12" {
		t.Errorf("viewer in a project: %q", got)
	}
	if body := strings.TrimSpace(tm.member.get("/search?q=zzz").ok(t, 200, nil).Body.String()); body != "[]" {
		t.Errorf("no hits: %s", body)
	}
	tm.member.get(fmt.Sprintf("/search?q=paint&project_id=%d", ops.ID)).fail(t, 404, "not_found")
	tm.member.get("/search?project_id=x").fail(t, 400, "bad_request")
	tm.member.get("/search?limit=many").fail(t, 400, "bad_request")
	// The default limit is 20.
	for i := range 25 {
		mk(tm.p.ID, fmt.Sprint("bulk ", i), "")
	}
	if n := len(strings.Fields(search(tm.member, "q=bulk"))); n != 20 {
		t.Errorf("default limit: %d", n)
	}
}

// The board's data comes from one query; several hundred tasks must not make it slow.
func TestBoardWithManyTasks(t *testing.T) {
	tm := newTeam(t)
	tx, err := tm.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	now := dbtest.Now()
	statuses := []int64{tm.p.Idea, tm.p.Refine, tm.p.Ready, tm.p.InProgress, tm.p.Done}
	const n = 800
	for i := 1; i <= n; i++ {
		var parent any
		if i > 600 {
			parent = i - 600 // 200 subtasks
		}
		if _, err := tx.Exec(`INSERT INTO tasks (id, project_id, number, parent_id, title, status_id, position, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, i, tm.p.ID, i, parent, fmt.Sprint("task ", i), statuses[i%5], float64(i)*1024, tm.owner.ID, now, now); err != nil {
			t.Fatal(err)
		}
		if i > 1 && i%3 == 0 {
			tx.Exec(`INSERT INTO task_dependencies (task_id, blocked_by_id, created_at) VALUES (?, ?, ?)`, i, i-1, now)
		}
		if i%4 == 0 {
			tx.Exec(`INSERT INTO comments (task_id, author_id, body, created_at, updated_at) VALUES (?, ?, 'x', ?, ?)`, i, tm.owner.ID, now, now)
			tx.Exec(`INSERT INTO shopping_items (task_id, name, unit_price_cents, position, created_by, created_at, updated_at) VALUES (?, 'x', 100, 1, ?, ?, ?)`, i, tm.owner.ID, now, now)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var list []tk
	tm.viewer.get(tm.tasksPath()).ok(t, 200, &list) // warm up
	start := time.Now()
	const rounds = 5
	for range rounds {
		tm.viewer.get(tm.tasksPath()).ok(t, 200, &list)
	}
	per := time.Since(start) / rounds
	if len(list) != 600 || list[0].SubtaskCount != 1 {
		t.Errorf("%d tasks, first %+v", len(list), list[0])
	}
	t.Logf("board with %d top-level tasks: %v per request", len(list), per)
	// Generous: the race detector and a busy machine make it several times slower than usual.
	if per > 2*time.Second {
		t.Errorf("the board takes %v", per)
	}
	tm.viewer.get(tm.tasksPath()+"?include_subtasks=true").ok(t, 200, &list)
	if len(list) != n {
		t.Errorf("with subtasks: %d", len(list))
	}
}

// The progress of a task's checklists is in every summary and follows the description.
func TestTaskChecklist(t *testing.T) {
	tm := newTeam(t)
	var task, sub tk
	tm.member.post(fmt.Sprintf("/projects/%d/tasks", tm.p.ID), map[string]any{"title": "Pack", "description": "- [ ] tent\n- [x] mats"}).ok(t, 201, &task)
	tm.member.post(fmt.Sprintf("/projects/%d/tasks", tm.p.ID), map[string]any{"title": "Food", "parent_id": task.ID, "description": "- [x] tea"}).ok(t, 201, &sub)
	if task.Boxes != 2 || task.BoxesDone != 1 || sub.Boxes != 1 || sub.BoxesDone != 1 {
		t.Errorf("created: %d/%d and %d/%d", task.BoxesDone, task.Boxes, sub.BoxesDone, sub.Boxes)
	}

	tap := tm.viewer.listen()
	path := fmt.Sprintf("/tasks/%d", task.ID)
	for _, c := range []struct {
		description string
		done, count int
	}{
		{"- [x] tent\n- [x] mats", 2, 2},
		{"- [x] tent\n- [x] mats\n- [ ] stove", 2, 3},
		{"No list any more", 0, 0},
	} {
		tm.member.patch(path, map[string]any{"description": c.description}).ok(t, 200, &task)
		if task.Boxes != c.count || task.BoxesDone != c.done {
			t.Errorf("%q: %d/%d", c.description, task.BoxesDone, task.Boxes)
		}
		sent := tap.expect(t, "task.updated")["task"].(map[string]any)
		if sent["checklist_count"] != float64(c.count) || sent["checklist_done_count"] != float64(c.done) {
			t.Errorf("event for %q: %v/%v", c.description, sent["checklist_done_count"], sent["checklist_count"])
		}
		tap.expect(t, "task.detail_changed")
	}

	// A comment is not a checklist of the task.
	tm.member.post(path+"/comments", map[string]any{"body": "- [ ] pegs"}).ok(t, 201, nil)
	tm.member.get(path).ok(t, 200, &task)
	if task.Boxes != 0 || len(task.Subtasks) != 1 || task.Subtasks[0].Boxes != 1 {
		t.Errorf("after the comment: %d, subtasks %+v", task.Boxes, task.Subtasks)
	}
}
