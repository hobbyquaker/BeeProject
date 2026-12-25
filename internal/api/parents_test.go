package api

import (
	"fmt"
	"slices"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// A task with subtasks takes its status from them (item 80, D-42).
func TestParentFollowsSubtasks(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	parent := tm.newTask(t, body{"title": "Bath", "status_id": p.InProgress})
	is := func(step string, want int64) tk {
		t.Helper()
		got := tm.task(t, parent.ID)
		if got.StatusID != want {
			t.Fatalf("%s: status %d, want %d", step, got.StatusID, want)
		}
		return got
	}
	set := func(id, status int64) {
		t.Helper()
		tm.member.patch(taskPath(id), body{"status_id": status}).ok(t, 200, nil)
	}
	add := func(in body) tk {
		t.Helper()
		in["parent_id"] = parent.ID
		return tm.newTask(t, in)
	}

	// The first subtask starts where the task is, any other in the first column (D-44); neither moves the task.
	a := add(body{"title": "a"})
	b := add(body{"title": "b"})
	if a.StatusID != p.InProgress || b.StatusID != p.Idea {
		t.Errorf("new subtasks: %d, %d", a.StatusID, b.StatusID)
	}
	if now := is("first subtasks", p.InProgress); *now.StartedAt != *parent.StartedAt {
		t.Errorf("the start moved: %v", *now.StartedAt)
	}
	log := len(activityOf(t, tm.viewer, parent.ID))

	set(b.ID, p.Ready)
	set(a.ID, p.Ready)
	if now := is("nothing begun", p.Ready); now.StartedAt != nil {
		t.Errorf("start: %v", *now.StartedAt)
	}
	set(a.ID, p.Refine)
	is("the least advanced", p.Refine)
	set(a.ID, p.Done)
	begun := is("partly done", p.InProgress)
	if begun.StartedAt == nil || begun.CompletedAt != nil {
		t.Errorf("begun: %+v", begun)
	}
	tap := tm.viewer.listen()
	var saved tk
	tm.member.patch(taskPath(b.ID), body{"status_id": p.Done}).ok(t, 200, &saved)
	wantEvents(t, tap, fmt.Sprintf("task.updated %s", b.Ref), fmt.Sprintf("task.updated %s", parent.Ref))
	if saved.Parent == nil || saved.Parent.StatusID != p.Done {
		t.Errorf("the answer carries the parent as it was: %+v", saved.Parent)
	}
	if now := is("all done", p.Done); now.CompletedAt == nil || *now.StartedAt != *begun.StartedAt {
		t.Errorf("done: %+v", now)
	}
	want := []string{
		`status_changed {"from":"In Progress","to":"Ready","automatic":true}`,
		`status_changed {"from":"Ready","to":"To be refined","automatic":true}`,
		`status_changed {"from":"To be refined","to":"In Progress","automatic":true}`,
		`status_changed {"from":"In Progress","to":"Done","automatic":true}`,
	}
	if got := activityOf(t, tm.viewer, parent.ID)[log:]; !slices.Equal(got, want) {
		t.Errorf("activity:\n got %q\nwant %q", got, want)
	}

	// Moving, creating, attaching, detaching, deleting.
	tm.member.post(taskPath(b.ID, "/move"), body{"status_id": p.InProgress, "before_task_id": a.ID}).ok(t, 200, nil)
	is("moved", p.InProgress)
	set(b.ID, p.Done)
	c := add(body{"title": "c"})
	if c.StatusID != p.Idea {
		t.Errorf("a subtask for a done task: %d", c.StatusID)
	}
	is("something new to do", p.InProgress)
	tm.member.delete(taskPath(c.ID)).ok(t, 204, nil)
	is("deleted", p.Done)
	other := tm.newTask(t, body{"title": "other"})
	tm.member.patch(taskPath(other.ID), body{"parent_id": parent.ID}).ok(t, 200, nil)
	is("attached", p.InProgress)
	second := tm.newTask(t, body{"title": "second", "status_id": p.Done})
	tm.member.patch(taskPath(other.ID), body{"parent_id": second.ID}).ok(t, 200, nil)
	is("moved to another task", p.Done)
	if got := tm.task(t, second.ID); got.StatusID != p.Idea {
		t.Errorf("the task it went to: %d", got.StatusID)
	}

	// By hand it cannot be set; saying what it is already, and ordering, work.
	for _, r := range []*testResponse{
		tm.member.patch(taskPath(parent.ID), body{"status_id": p.Ready, "title": "x"}),
		tm.member.post(taskPath(parent.ID, "/move"), body{"status_id": p.Ready}),
	} {
		if e := r.fail(t, 422, store.CodeStatusFromSubtasks); e.Fields["status_id"] == "" {
			t.Errorf("fields: %v", e.Fields)
		}
	}
	first := tm.newTask(t, body{"title": "first", "status_id": p.Done, "before_task_id": parent.ID})
	tm.member.post(taskPath(parent.ID, "/move"), body{"status_id": p.Done, "before_task_id": first.ID}).ok(t, 200, nil)
	tm.member.patch(taskPath(parent.ID), body{"status_id": p.Done, "title": "Bathroom"}).ok(t, 200, nil)
	if col := tm.column(t, p.Done); col != "Bathroom first" {
		t.Errorf("order: %s", col)
	}

	// Without subtasks it keeps its status and is free again.
	tm.member.delete(taskPath(a.ID)).ok(t, 204, nil)
	tm.member.patch(taskPath(b.ID), body{"parent_id": nil}).ok(t, 200, nil)
	is("the last subtask left", p.Done)

	// The first subtask of a done task: there is more to do, and the task keeps its start.
	was := tm.task(t, parent.ID)
	if d := add(body{"title": "d"}); d.StatusID != p.InProgress {
		t.Errorf("the first subtask of a done task: %d", d.StatusID)
	}
	if now := is("begun again", p.InProgress); now.CompletedAt != nil || *now.StartedAt != *was.StartedAt {
		t.Errorf("dates: %+v", now)
	}
}

// What waits for a task is free when its last subtask is done, and who watches hears it once.
func TestParentFollowsSubtasksNews(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	parent := tm.newTask(t, body{"title": "Bath", "status_id": p.Ready})
	a := tm.newTask(t, body{"title": "a", "parent_id": parent.ID})
	b := tm.newTask(t, body{"title": "b", "parent_id": parent.ID})
	next := tm.newTask(t, body{"title": "Move in", "assignee_ids": []int64{tm.member.ID}})
	tm.owner.post(taskPath(next.ID, "/dependencies"), body{"blocked_by_id": parent.ID}).ok(t, 200, nil)
	nora, piet := tm.user("Nora"), tm.user("Piet")
	for _, c := range []*testClient{nora, piet} {
		dbtest.Member(t, tm.db, p.ID, c.ID, "member")
	}
	nora.put(fmt.Sprintf("/projects/%d/watch", p.ID), nil).ok(t, 200, nil)
	piet.put(taskPath(parent.ID, "/watch"), nil).ok(t, 200, nil)
	count := func(c *testClient) int { return len(c.kinds(t)) }

	tm.owner.patch(taskPath(a.ID), body{"status_id": p.InProgress}).ok(t, 200, nil)
	if n, w := count(nora), count(piet); n != 1 || w != 1 {
		t.Errorf("begun: Nora %d (the subtask), Piet %d (the task)", n, w)
	}
	before := count(tm.member)
	tm.owner.patch(taskPath(a.ID), body{"status_id": p.Done}).ok(t, 200, nil)
	if n, w := count(nora), count(piet); n != 2 || w != 1 || slices.Contains(tm.member.kinds(t), "unblocked") {
		t.Errorf("partly done: Nora %d, Piet %d, Max %v", n, w, tm.member.kinds(t))
	}
	tm.owner.patch(taskPath(b.ID), body{"status_id": p.Done}).ok(t, 200, nil)
	if n, w := count(nora), count(piet); n != 4 || w != 2 {
		t.Errorf("done: Nora %d (the subtask and the task), Piet %d", n, w)
	}
	free := 0
	for _, k := range tm.member.kinds(t) {
		if k == "unblocked" {
			free++
		}
	}
	if free != 1 || count(tm.member) <= before {
		t.Errorf("Max: %v", tm.member.kinds(t))
	}
}

// Changing the columns changes what follows from the subtasks.
func TestParentFollowsColumns(t *testing.T) {
	c := newCrew(t)
	p := c.p
	family := func(status int64, subtasks ...int64) int64 {
		id := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: p.ID, StatusID: status})
		for _, st := range subtasks {
			dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: p.ID, ParentID: id, StatusID: st})
		}
		return id
	}
	half := family(p.InProgress, p.Done, p.Ready)
	ideas := family(p.Idea, p.Idea, p.Refine)
	want := func(step string, h, i int64) {
		t.Helper()
		if a, b := c.summary(t, half).StatusID, c.summary(t, ideas).StatusID; a != h || b != i {
			t.Fatalf("%s: %d and %d, want %d and %d", step, a, b, h, i)
		}
	}
	c.owner.put(fmt.Sprintf("/projects/%d/statuses/order", p.ID), map[string]any{"ids": []int64{p.Refine, p.Idea, p.Ready, p.InProgress, p.Done}}).ok(t, 200, nil)
	want("order", p.InProgress, p.Refine)
	// The only active column goes, and the target is not where the task belongs.
	c.owner.delete(statusPath(p.InProgress, fmt.Sprint("?move_to=", p.Done))).ok(t, 204, nil)
	want("active column gone", p.Ready, p.Refine)
	var st store.Status
	c.owner.post(fmt.Sprintf("/projects/%d/statuses", p.ID), map[string]any{"name": "Doing", "category": "active"}).ok(t, 201, &st)
	want("active column back", st.ID, p.Refine)
	if x := c.summary(t, half); x.StartedAt == nil {
		t.Errorf("start: %+v", x)
	}
	// Its category changes under it: partly done, but there is no active column again.
	c.owner.patch(statusPath(st.ID, ""), map[string]any{"category": "done"}).ok(t, 200, nil)
	want("category", p.Ready, p.Refine)
	if x := c.summary(t, half); x.StartedAt != nil || x.CompletedAt != nil {
		t.Errorf("dates: %+v", x)
	}
}
