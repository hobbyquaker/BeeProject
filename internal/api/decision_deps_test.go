package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Tasks that wait for a decision as a whole (item 94).

// wholeTask is the part of a task's detail object these tests look at.
type wholeTask struct {
	optionTask
	Whole []struct {
		DecisionID int64 `json:"decision_id"`
		State      string
		Question   *string
		Chosen     *string
		Options    []store.OptionChoice
		Task       struct {
			Ref        string
			Restricted bool
		}
	} `json:"depends_on_decisions"`
}

func (tm *team) whole(t *testing.T, id int64) wholeTask {
	t.Helper()
	var out wholeTask
	tm.member.get(taskPath(id)).ok(t, 200, &out)
	return out
}

func awaitDecision(t *testing.T, c *testClient, taskID int64, d store.Decision) {
	t.Helper()
	c.post(taskPath(taskID, "/decision-dependencies"), body{"decision_id": d.ID}).ok(t, 200, nil)
}

func TestTaskWaitsForDecision(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	bath := tm.newTask(t, body{"title": "Bath"})
	paint := tm.newTask(t, body{"title": "Paint", "status_id": p.Ready, "assignee_ids": []int64{tm.owner.ID}})
	d := addDecision(t, tm.member, bath.ID, "Floor?", "Tiles", "Vinyl")
	tm.owner.news(t)

	tap := tm.viewer.listen()
	awaitDecision(t, tm.member, paint.ID, d)
	wantEvents(t, tap, "task.updated BEE-1", "task.updated BEE-2",
		fmt.Sprintf("task.detail_changed %d", bath.ID), fmt.Sprintf("task.detail_changed %d", paint.ID))
	awaitDecision(t, tm.member, paint.ID, d) // again: nothing
	wantEvents(t, tap)
	tm.owner.news(t)

	got := tm.whole(t, paint.ID)
	if !got.Blocked || len(got.Decisions) != 1 || *got.Decisions[0].Question != "Floor?" || len(got.Options) != 0 || len(got.Whole) != 1 {
		t.Fatalf("waiting: %+v", got)
	}
	if w := got.Whole[0]; w.State != "open" || *w.Question != "Floor?" || w.Chosen != nil || len(w.Options) != 2 || w.Options[1].Title != "Vinyl" || w.Task.Ref != "BEE-1" {
		t.Errorf("the decision: %+v", w)
	}
	var list []store.Decision
	tm.viewer.get(taskPath(bath.ID, "/decisions")).ok(t, 200, &list)
	if len(list[0].Tasks) != 1 || list[0].Tasks[0].Title != "Paint" || len(list[0].Options[0].Tasks) != 0 {
		t.Errorf("who waits: %+v", list[0].Tasks)
	}

	// Whatever is chosen frees it, once; it is never "not needed".
	for option := range 2 {
		decideFor(t, tm.member, d, option)
		if got := tm.need(t, paint.ID); got != "free" {
			t.Errorf("option %d: %s", option, got)
		}
		if option == 0 {
			wantNews(t, tm.owner, "unblocked")
		} else {
			wantNews(t, tm.owner)
		}
	}
	if w := tm.whole(t, paint.ID).Whole[0]; w.State != "decided" || *w.Chosen != "Vinyl" {
		t.Errorf("decided: %+v", w)
	}
	reopen(t, tm.member, d)
	if got := tm.need(t, paint.ID); got != "waits" {
		t.Errorf("reopened: %s", got)
	}

	path := taskPath(paint.ID, fmt.Sprintf("/decision-dependencies/%d", d.ID))
	tm.member.delete(path).ok(t, 200, nil)
	wantNews(t, tm.owner, "unblocked", "changed:decision_dependency_removed")
	tm.member.delete(path).fail(t, 404, "not_found")
	log := activityOf(t, tm.viewer, paint.ID)
	if n := len(log); !strings.Contains(log[n-1], "decision_dependency_removed") || !strings.Contains(log[n-1], `"question":"Floor?"`) || strings.Contains(log[n-1], "option\"") {
		t.Errorf("log: %q", log)
	}

	// With the decision goes what waited for it.
	awaitDecision(t, tm.member, paint.ID, d)
	tm.owner.news(t)
	tm.member.delete(decisionPath(d.ID)).ok(t, 204, nil)
	if got := tm.whole(t, paint.ID); got.Blocked || len(got.Whole) != 0 {
		t.Errorf("deleted: %+v", got)
	}
	wantNews(t, tm.owner, "unblocked", "changed:decision_dependency_removed")
	d = addDecision(t, tm.member, bath.ID, "Colour?")
	awaitDecision(t, tm.member, paint.ID, d)
	tm.owner.news(t)
	tm.member.delete(taskPath(bath.ID)).ok(t, 204, nil)
	if got := tm.need(t, paint.ID); got != "free" {
		t.Errorf("task deleted: %s", got)
	}
	wantNews(t, tm.owner, "unblocked")
}

// "First decide how": a decision on the task itself, made in one step.
func TestTaskWaitsForItsOwnDecision(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	bath := tm.newTask(t, body{"title": "Bath", "status_id": p.Ready, "priority": "high"})
	quotes := tm.newTask(t, body{"title": "Quotes", "parent_id": bath.ID, "status_id": p.Ready})
	lay := tm.newTask(t, body{"title": "Lay", "parent_id": bath.ID, "status_id": p.Ready})
	var d store.Decision
	tm.member.post(taskPath(bath.ID, "/decisions"), body{"question": "Tiles or vinyl?", "task_waits": true}).ok(t, 201, &d)
	if len(d.Tasks) != 1 || d.Tasks[0].ID != bath.ID || len(d.Options) != 0 {
		t.Errorf("created: %+v", d)
	}
	if got := tm.need(t, bath.ID); got != "waits" {
		t.Errorf("own decision: %s", got)
	}
	var todo struct {
		jsonTodo
		Decisions []struct {
			Decision     store.Decision
			WaitingCount int `json:"waiting_count"`
		}
	}
	load := func() string {
		t.Helper()
		todo.jsonTodo, todo.Decisions = jsonTodo{}, nil
		tm.member.get(fmt.Sprintf("/projects/%d/todo", p.ID)).ok(t, 200, &todo)
		return todo.groups()
	}
	// It holds up the subtasks too; to decide is what comes next.
	if got := load(); got != " |  | Quotes Lay" || len(todo.Decisions) != 1 || todo.Decisions[0].Decision.ID != d.ID {
		t.Errorf("todo: %s, %+v", got, todo.Decisions)
	}
	// Except for what the task needs first: that can be done before.
	tm.member.post(taskPath(bath.ID, "/dependencies"), body{"blocked_by_id": quotes.ID}).ok(t, 200, nil)
	if got := load(); got != "Quotes |  | Lay" {
		t.Errorf("todo with quotes first: %s", got)
	}
	tm.member.delete(taskPath(bath.ID, fmt.Sprintf("/dependencies/%d", quotes.ID))).ok(t, 200, nil)

	// Options come later; its own subtask can depend on one, the task itself cannot.
	tm.member.post(decisionPath(d.ID)+"/options", body{"title": "Tiles"}).ok(t, 200, &d)
	tm.member.post(decisionPath(d.ID)+"/options", body{"title": "Vinyl"}).ok(t, 200, &d)
	tm.member.post(taskPath(bath.ID, "/option-dependencies"), body{"option_id": d.Options[0].ID}).fail(t, 409, "dependency_cycle")
	dependOn(t, tm.member, lay.ID, d, 0)
	decideFor(t, tm.member, d, 1)
	if a, b := tm.need(t, bath.ID), tm.need(t, lay.ID); a != "free" || b != "not needed: Tiles or vinyl? Vinyl" {
		t.Errorf("decided: %s, %s", a, b)
	}
	if got := load(); got != "Quotes |  | " || len(todo.Decisions) != 0 {
		t.Errorf("todo when decided: %s", got)
	}
}

// A task depends on a decision as a whole or on options of it: the later one counts.
func TestNarrowAndWidenADependency(t *testing.T) {
	tm := newTeam(t)
	plan := tm.newTask(t, body{"title": "Plan"})
	task := tm.newTask(t, body{"title": "Task", "status_id": tm.p.Ready, "assignee_ids": []int64{tm.owner.ID}})
	d := addDecision(t, tm.member, plan.ID, "Floor?", "Tiles", "Vinyl", "Cork")
	forms := func() string {
		got := tm.whole(t, task.ID)
		return fmt.Sprintf("%d whole, %d options, %d waits", len(got.Whole), len(got.Options), len(got.Decisions))
	}
	awaitDecision(t, tm.member, task.ID, d)
	tm.owner.news(t)
	dependOn(t, tm.member, task.ID, d, 0)
	dependOn(t, tm.member, task.ID, d, 1)
	if got := forms(); got != "0 whole, 2 options, 1 waits" {
		t.Errorf("narrowed: %s", got)
	}
	tm.owner.news(t)
	decideFor(t, tm.member, d, 2)
	if got := tm.need(t, task.ID); got != "not needed: Floor? Cork" {
		t.Errorf("narrowed and lost: %s", got)
	}
	awaitDecision(t, tm.member, task.ID, d)
	if got := forms(); got != "1 whole, 0 options, 0 waits" || tm.need(t, task.ID) != "free" {
		t.Errorf("widened: %s", got)
	}
	wantNews(t, tm.owner, "unblocked", "changed:decision_dependency_added")
}

// Nobody waits for a decision on a task that is not needed: nobody has to take it.
func TestDecisionNobodyTakesHoldsNothingUp(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	plan := tm.newTask(t, body{"title": "Plan"})
	floor := addDecision(t, tm.member, plan.ID, "Floor?", "Tiles", "Vinyl")
	tiles := tm.newTask(t, body{"title": "Tiles", "status_id": p.Ready})
	dependOn(t, tm.member, tiles.ID, floor, 0)
	colour := addDecision(t, tm.member, tiles.ID, "Colour?", "Grey")
	paint := tm.newTask(t, body{"title": "Paint", "status_id": p.Ready, "assignee_ids": []int64{tm.owner.ID}})
	awaitDecision(t, tm.member, paint.ID, colour)
	tm.owner.news(t)
	tap := tm.viewer.listen()
	decideFor(t, tm.member, floor, 1)
	if got := tm.need(t, paint.ID); got != "free" {
		t.Errorf("paint: %s", got)
	}
	wantNews(t, tm.owner, "unblocked")
	if evs := fmt.Sprint(tap.events()); !strings.Contains(evs, "task.updated BEE-3") {
		t.Errorf("events: %s", evs)
	}
	var todo jsonTodo
	tm.member.get(fmt.Sprintf("/projects/%d/todo", p.ID)).ok(t, 200, &todo)
	if got := todo.groups(); got != "Paint |  | " {
		t.Errorf("todo: %s", got)
	}
	reopen(t, tm.member, floor)
	if got := tm.need(t, paint.ID); got != "waits" {
		t.Errorf("reopened: %s", got)
	}
}

func TestDecisionDependencyAccessAndGraph(t *testing.T) {
	tm := newTeam(t)
	task := tm.newTask(t, body{"title": "Task"})
	d := addDecision(t, tm.member, task.ID, "Own?", "A")
	path := taskPath(task.ID, "/decision-dependencies")
	tm.member.post(path, body{}).fail(t, 422, "validation")
	tm.member.post(path, body{"decision_id": 999}).fail(t, 422, "validation")
	tm.viewer.post(path, body{"decision_id": d.ID}).fail(t, 403, "forbidden")
	tm.stranger.post(path, body{"decision_id": d.ID}).fail(t, 404, "not_found")
	awaitDecision(t, tm.member, task.ID, d)
	tm.viewer.delete(path+fmt.Sprintf("/%d", d.ID)).fail(t, 403, "forbidden")

	// A decision of another project: only who sees it can use it, and only they read its words.
	ops := dbtest.Project(t, tm.db, "OPS", tm.member.ID)
	var far jsonTask
	tm.member.post(fmt.Sprintf("/projects/%d/tasks", ops.ID), body{"title": "Secret"}).ok(t, 201, &far)
	secret := addDecision(t, tm.member, far.ID, "Secret?", "Yes", "No")
	tm.owner.post(path, body{"decision_id": secret.ID}).fail(t, 422, "validation")
	awaitDecision(t, tm.member, task.ID, secret)
	var seen wholeTask
	tm.owner.get(taskPath(task.ID)).ok(t, 200, &seen)
	if len(seen.Whole) != 2 {
		t.Fatalf("seen: %+v", seen.Whole)
	}
	if w := seen.Whole[1]; w.Question != nil || w.Chosen != nil || len(w.Options) != 0 || !w.Task.Restricted {
		t.Errorf("the owner reads a decision of another project: %+v", w)
	}
	if log := strings.Join(activityOf(t, tm.owner, task.ID), "\n"); strings.Contains(log, "Secret") || !strings.Contains(log, "OPS-1") {
		t.Errorf("log: %s", log)
	}

	var graph struct {
		Nodes     []jsonTask
		Decisions []store.GraphDecision
	}
	tm.owner.get(fmt.Sprintf("/projects/%d/graph", tm.p.ID)).ok(t, 200, &graph)
	if len(graph.Nodes) != 1 || len(graph.Decisions) != 2 {
		t.Fatalf("graph: %+v", graph)
	}
	own, other := graph.Decisions[0], graph.Decisions[1]
	if fmt.Sprint(own.TaskIDs) != fmt.Sprint([]int64{task.ID}) || own.Options[0].TaskIDs == nil || len(own.Options[0].TaskIDs) != 0 {
		t.Errorf("own: %+v", own)
	}
	if len(other.TaskIDs) != 1 || other.Question != nil || other.Options[0].Title != nil {
		t.Errorf("other: %+v", other)
	}
}
