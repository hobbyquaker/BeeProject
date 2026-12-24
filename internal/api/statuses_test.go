package api

import (
	"fmt"
	"slices"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

const longAgo = "2020-01-01T00:00:00.000Z"

func (c crew) statuses(t *testing.T) []store.Status {
	t.Helper()
	var d projectDetail
	c.owner.get(c.path("")).ok(t, 200, &d)
	for i, st := range d.Statuses {
		if st.Position != i {
			t.Errorf("%s has position %d, want %d", st.Name, st.Position, i)
		}
	}
	return d.Statuses
}

func (c crew) summary(t *testing.T, id int64) *store.TaskSummary {
	t.Helper()
	s, err := c.env.store.TaskSummary(ctx(), c.env.db, id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func statusPath(id int64, query string) string { return fmt.Sprintf("/statuses/%d%s", id, query) }

func TestCreateAndUpdateStatus(t *testing.T) {
	c := newCrew(t)
	tap := c.viewer.listen()
	var st store.Status
	c.owner.post(c.path("/statuses"), `{"name":" Waiting ","category":"active"}`).ok(t, 201, &st)
	if st.Name != "Waiting" || st.Category != "active" || st.Position != 5 || st.Color != "#f59e0b" || st.ProjectID != c.p.ID {
		t.Errorf("created: %+v", st)
	}
	tap.expect(t, "project.updated")
	if list := c.statuses(t); len(list) != 6 || list[5].ID != st.ID {
		t.Errorf("not appended: %+v", list)
	}
	for body, field := range map[string]string{
		`{"category":"ready"}`:                          "name",
		`{"name":"x"}`:                                  "category",
		`{"name":"x","category":"doing"}`:               "category",
		`{"name":"x","category":"ready","color":"red"}`: "color",
	} {
		if e := c.owner.post(c.path("/statuses"), body).fail(t, 422, "validation"); e.Fields[field] == "" {
			t.Errorf("%s: %v", body, e.Fields)
		}
	}
	c.owner.patch(statusPath(st.ID, ""), `{"name":"Paused","color":"#ABCDEF"}`).ok(t, 200, &st)
	if st.Name != "Paused" || st.Color != "#abcdef" || st.Category != "active" || st.Position != 5 {
		t.Errorf("updated: %+v", st)
	}
	tap.expect(t, "project.updated")
	c.owner.patch(statusPath(st.ID, ""), `{}`).ok(t, 200, nil)
	c.owner.patch(statusPath(st.ID, ""), `{"category":null}`).fail(t, 422, "validation")
	c.owner.patch(statusPath(st.ID, ""), `{"name":null}`).fail(t, 422, "validation")
	c.owner.patch(statusPath(c.p.Done, ""), `{"category":"ready"}`).fail(t, 409, "conflict")
	if got := c.statuses(t)[4].Category; got != "done" {
		t.Errorf("the refused change was kept: %s", got)
	}
	tap.none(t)
}

func TestOrderStatuses(t *testing.T) {
	c := newCrew(t)
	other := dbtest.Project(t, c.env.db, "OTHER", c.owner.ID)
	order := func(ids ...int64) *testResponse {
		return c.owner.put(c.path("/statuses/order"), map[string]any{"ids": ids})
	}
	tap := c.viewer.listen()
	want := []int64{c.p.Done, c.p.Ready, c.p.Idea, c.p.InProgress, c.p.Refine}
	var list []store.Status
	order(want...).ok(t, 200, &list)
	ids := func(list []store.Status) (out []int64) {
		for _, st := range list {
			out = append(out, st.ID)
		}
		return out
	}
	if !slices.Equal(ids(list), want) || !slices.Equal(ids(c.statuses(t)), want) {
		t.Errorf("order: %v", ids(list))
	}
	tap.expect(t, "project.updated")
	for name, bad := range map[string][]int64{
		"empty":     {},
		"missing":   want[:4],
		"duplicate": {want[0], want[1], want[2], want[3], want[3]},
		"foreign":   {want[0], want[1], want[2], want[3], other.Idea},
	} {
		if e := order(bad...).fail(t, 422, "validation"); e.Fields["ids"] == "" {
			t.Errorf("%s: %v", name, e.Fields)
		}
	}
	tap.none(t)
}

func TestDeleteStatusRules(t *testing.T) {
	c := newCrew(t)
	other := dbtest.Project(t, c.env.db, "OTHER", c.owner.ID)
	tap := c.viewer.listen()

	// Unused: no move_to needed; the positions close up.
	c.owner.delete(statusPath(c.p.Refine, "")).ok(t, 204, nil)
	tap.expect(t, "project.updated")
	if list := c.statuses(t); len(list) != 4 {
		t.Errorf("statuses: %+v", list)
	}
	task := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID, StatusID: c.p.Ready})
	for _, query := range []string{"", fmt.Sprint("?move_to=", c.p.Ready), fmt.Sprint("?move_to=", other.Ready), "?move_to=9999"} {
		if e := c.owner.delete(statusPath(c.p.Ready, query)).fail(t, 422, "validation"); e.Fields["move_to"] == "" {
			t.Errorf("%q: %v", query, e.Fields)
		}
	}
	c.owner.delete(statusPath(c.p.Ready, "?move_to=x")).fail(t, 400, "bad_request")

	// The last done status stays, and nothing of the refused deletion remains.
	done := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID, StatusID: c.p.Done})
	c.owner.delete(statusPath(c.p.Done, fmt.Sprint("?move_to=", c.p.Ready))).fail(t, 409, "conflict")
	if s := c.summary(t, done); s.StatusID != c.p.Done || s.CompletedAt == nil {
		t.Errorf("rolled back: %+v", s)
	}
	if s := c.summary(t, task); s.StatusID != c.p.Ready {
		t.Errorf("task moved: %+v", s)
	}
	tap.none(t)
}

func TestDeleteStatusMovesTasks(t *testing.T) {
	c := newCrew(t)
	add := func(spec dbtest.TaskSpec) int64 {
		spec.ProjectID = c.p.ID
		return dbtest.Task(t, c.env.db, spec)
	}
	first := add(dbtest.TaskSpec{StatusID: c.p.Ready})
	second := add(dbtest.TaskSpec{StatusID: c.p.Ready})
	parent := add(dbtest.TaskSpec{StatusID: c.p.InProgress})
	sub := add(dbtest.TaskSpec{StatusID: c.p.Ready, ParentID: parent})
	add(dbtest.TaskSpec{StatusID: c.p.Idea, ParentID: parent}) // so that the parent is not done with the other one
	there := add(dbtest.TaskSpec{StatusID: c.p.Done})
	dbtest.Exec(t, c.env.db, `UPDATE tasks SET position = 9000 WHERE id = ?`, first) // after second
	dbtest.Exec(t, c.env.db, `UPDATE tasks SET position = 7 WHERE id = ?`, sub)
	dbtest.Exec(t, c.env.db, `UPDATE tasks SET updated_at = ?`, longAgo)

	// In another project: one task waits only for first, one also for something else.
	other := dbtest.Project(t, c.env.db, "OTHER", c.stranger.ID)
	blocked := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: other.ID, AssigneeID: c.stranger.ID})
	stillBlocked := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: other.ID, AssigneeID: c.stranger.ID})
	dbtest.Dependency(t, c.env.db, blocked, first)
	dbtest.Dependency(t, c.env.db, stillBlocked, first)
	dbtest.Dependency(t, c.env.db, stillBlocked, parent)

	tap, outside := c.viewer.listen(), c.stranger.listen()
	c.owner.delete(statusPath(c.p.Ready, fmt.Sprint("?move_to=", c.p.Done))).ok(t, 204, nil)

	a, b, s, old := c.summary(t, first), c.summary(t, second), c.summary(t, sub), c.summary(t, there)
	for _, task := range []*store.TaskSummary{a, b, s} {
		if task.StatusID != c.p.Done || task.CompletedAt == nil || task.StartedAt == nil || !task.StartedAt.Equal(task.CompletedAt.Time) ||
			task.UpdatedAt.String() == longAgo {
			t.Errorf("moved task: %+v", task)
		}
	}
	if !(old.Position < b.Position && b.Position < a.Position) || s.Position != 7 {
		t.Errorf("positions: %v, %v, %v; subtask %v", old.Position, b.Position, a.Position, s.Position)
	}
	if n := dbtest.Count(t, c.env.db, `SELECT count(*) FROM activity WHERE kind = 'status_changed' AND actor_id = ? AND data = '{"from":"Ready","to":"Done"}'`, c.owner.ID); n != 3 {
		t.Errorf("%d activity rows", n)
	}

	// The moved tasks and the parent, whose subtask count changed.
	tap.expect(t, "project.updated")
	var ids []int64
	for range 4 {
		ids = append(ids, int64(tap.expect(t, "task.updated")["task"].(map[string]any)["id"].(float64)))
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []int64{first, second, parent, sub}) {
		t.Errorf("task.updated for %v", ids)
	}
	tap.none(t)

	n := outside.expect(t, "notification.created")["notification"].(map[string]any)
	if n["kind"] != "unblocked" || n["task"].(map[string]any)["id"] != float64(blocked) {
		t.Errorf("notification: %v", n)
	}
	outside.expect(t, "task.updated")
	outside.expect(t, "task.updated")
	outside.none(t)
	if c.summary(t, blocked).Blocked || !c.summary(t, stillBlocked).Blocked {
		t.Error("blocked flags")
	}
}

// Both ways a task's category can change without the task being touched directly follow the
// rules for started_at and completed_at.
func TestStatusCategoryTimes(t *testing.T) {
	categories := []string{"backlog", "ready", "active", "done"}
	for _, how := range []string{"delete", "patch"} {
		for _, from := range categories {
			for _, to := range categories {
				t.Run(how+" "+from+" to "+to, func(t *testing.T) {
					c := newCrew(t)
					status := func(category string) int64 {
						return dbtest.Exec(t, c.env.db, `INSERT INTO statuses (project_id, name, category, position) VALUES (?, 'x', ?, 9)`, c.p.ID, category)
					}
					src, dst := status(from), status(to)
					task := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID, StatusID: src})
					dbtest.Exec(t, c.env.db, `UPDATE tasks SET started_at = CASE WHEN started_at IS NULL THEN NULL ELSE ?1 END,
						completed_at = CASE WHEN completed_at IS NULL THEN NULL ELSE ?1 END`, longAgo)
					if how == "delete" {
						c.owner.delete(statusPath(src, fmt.Sprint("?move_to=", dst))).ok(t, 204, nil)
					} else {
						c.owner.patch(statusPath(src, ""), map[string]any{"category": to}).ok(t, 200, nil)
					}

					kind := func(at *store.Time) string {
						switch {
						case at == nil:
							return "none"
						case at.String() == longAgo:
							return "kept"
						}
						return "now"
					}
					was := map[string]bool{"active": true, "done": true}[from]
					started, completed := "none", "none"
					if to == "active" || to == "done" {
						started = "now"
						if was {
							started = "kept"
						}
					}
					if to == "done" {
						completed = "now"
						if from == "done" {
							completed = "kept"
						}
					}
					got := c.summary(t, task)
					if got.StatusCategory != to || kind(got.StartedAt) != started || kind(got.CompletedAt) != completed {
						t.Errorf("%s: started %s, completed %s; want %s, %s", got.StatusCategory, kind(got.StartedAt), kind(got.CompletedAt), started, completed)
					}
				})
			}
		}
	}
}

func TestStatusCategoryEvents(t *testing.T) {
	c := newCrew(t)
	blocker := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID, StatusID: c.p.Ready})
	blocked := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID, AssigneeID: c.member.ID})
	dbtest.Dependency(t, c.env.db, blocked, blocker)
	tap := c.member.listen()
	c.owner.patch(statusPath(c.p.Ready, ""), `{"category":"done"}`).ok(t, 200, nil)
	tap.expect(t, "notification.created")
	tap.expect(t, "project.updated")
	for _, want := range []int64{blocker, blocked} {
		if task := tap.expect(t, "task.updated")["task"].(map[string]any); task["id"] != float64(want) || task["blocked"] != false {
			t.Errorf("task.updated: %v, want task %d", task, want)
		}
	}
	tap.none(t)
	c.owner.patch(statusPath(c.p.Ready, ""), `{"category":"ready"}`).ok(t, 200, nil)
	if !c.summary(t, blocked).Blocked {
		t.Error("not blocked again")
	}
	if got := tap.all(); !slices.Equal(got, []string{"project.updated", "task.updated", "task.updated"}) {
		t.Errorf("events: %v", got)
	}
}
