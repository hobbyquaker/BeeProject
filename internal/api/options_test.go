package api

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Tasks that depend on an option of a decision (item 90, D-46).

// optionTask is what these tests look at of a task.
type optionTask struct {
	ID        int64
	Ref       string
	Title     string
	StatusID  int64 `json:"status_id"`
	Blocked   bool
	Blockers  []int64             `json:"open_blocker_ids"`
	Decisions []store.DecisionRef `json:"waiting_decisions"`
	NotNeeded *store.NotNeeded    `json:"not_needed"`
	Subtasks  int                 `json:"subtask_count"`
	Idle      int                 `json:"subtask_not_needed_count"`

	Options []struct {
		OptionID   int64 `json:"option_id"`
		DecisionID int64 `json:"decision_id"`
		State      string
		Option     *string
		Question   *string
		Chosen     *string
		Task       struct {
			Ref        string
			Restricted bool
		}
	} `json:"depends_on_options"`
}

func (tm *team) option(t *testing.T, id int64) optionTask {
	t.Helper()
	var out optionTask
	tm.member.get(taskPath(id)).ok(t, 200, &out)
	return out
}

// need says in one word how things stand for a task: free, waits, or why it is not needed.
func (tm *team) need(t *testing.T, id int64) string {
	t.Helper()
	switch got := tm.option(t, id); {
	case got.NotNeeded != nil:
		if got.Blocked || len(got.Blockers)+len(got.Decisions) != 0 {
			t.Errorf("%s is not needed and waits: %+v", got.Title, got)
		}
		if got.NotNeeded.Question == nil || got.NotNeeded.Chosen == nil {
			return "not needed: " + got.NotNeeded.Ref
		}
		return "not needed: " + *got.NotNeeded.Question + " " + *got.NotNeeded.Chosen
	case got.Blocked:
		return "waits"
	}
	return "free"
}

func dependOn(t *testing.T, c *testClient, taskID int64, d store.Decision, option int) {
	t.Helper()
	c.post(taskPath(taskID, "/option-dependencies"), body{"option_id": d.Options[option].ID}).ok(t, 200, nil)
}

func reopen(t *testing.T, c *testClient, d store.Decision) {
	t.Helper()
	c.post(decisionPath(d.ID)+"/reopen", nil).ok(t, 200, nil)
}

func TestTaskDependsOnOption(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	bath := tm.newTask(t, body{"title": "Bath"})
	tiler := tm.newTask(t, body{"title": "Tiler", "status_id": p.Ready, "assignee_ids": []int64{tm.owner.ID}})
	vinyl := tm.newTask(t, body{"title": "Vinyl", "status_id": p.Ready, "assignee_ids": []int64{tm.owner.ID}})
	d := addDecision(t, tm.member, bath.ID, "Floor?", "Tiles", "Vinyl", "Cork")
	tm.owner.news(t)

	tap := tm.viewer.listen()
	dependOn(t, tm.member, tiler.ID, d, 0)
	wantEvents(t, tap, "task.updated BEE-1", "task.updated BEE-2",
		fmt.Sprintf("task.detail_changed %d", bath.ID), fmt.Sprintf("task.detail_changed %d", tiler.ID))
	dependOn(t, tm.member, tiler.ID, d, 0) // again: nothing
	wantEvents(t, tap)
	dependOn(t, tm.member, vinyl.ID, d, 1)
	tm.owner.news(t)

	// Open: both wait, and say for what.
	got := tm.option(t, tiler.ID)
	if !got.Blocked || len(got.Blockers) != 0 || len(got.Decisions) != 1 || *got.Decisions[0].Question != "Floor?" ||
		got.Decisions[0].ID != d.ID || got.Decisions[0].Ref != "BEE-1" || got.Decisions[0].TaskID != bath.ID {
		t.Errorf("waiting: %+v", got)
	}
	if len(got.Options) != 1 || got.Options[0].State != "open" || *got.Options[0].Option != "Tiles" || got.Options[0].Chosen != nil || got.Options[0].Task.Ref != "BEE-1" {
		t.Errorf("options: %+v", got.Options)
	}
	var list []store.Decision
	tm.viewer.get(taskPath(bath.ID, "/decisions")).ok(t, 200, nil)
	tm.viewer.get(taskPath(bath.ID, "/decisions")).ok(t, 200, &list)
	if o := list[0].Options; len(o[0].Tasks) != 1 || o[0].Tasks[0].Title != "Tiler" || o[2].Tasks == nil || len(o[2].Tasks) != 0 {
		t.Errorf("tasks of the options: %+v", o)
	}

	// Decided: one is free and its people hear of it once, the other is not needed.
	tap.events()
	decideFor(t, tm.member, d, 0)
	if a, b := tm.need(t, tiler.ID), tm.need(t, vinyl.ID); a != "free" || b != "not needed: Floor? Tiles" {
		t.Errorf("decided: %s, %s", a, b)
	}
	wantNews(t, tm.owner, "unblocked")
	wantEvents(t, tap, "task.updated BEE-1", "task.updated BEE-2", "task.updated BEE-3", fmt.Sprintf("task.detail_changed %d", bath.ID),
		fmt.Sprintf("task.detail_changed %d", tiler.ID), fmt.Sprintf("task.detail_changed %d", vinyl.ID))
	if now := tm.option(t, vinyl.ID); now.StatusID != p.Ready || now.Options[0].State != "not_chosen" || *now.Options[0].Chosen != "Tiles" {
		t.Errorf("not needed: %+v", now)
	}

	// Changed: the other way round. Reopened: both wait again, and nobody is told anything.
	decideFor(t, tm.member, d, 1)
	if a, b := tm.need(t, tiler.ID), tm.need(t, vinyl.ID); a != "not needed: Floor? Vinyl" || b != "free" {
		t.Errorf("changed: %s, %s", a, b)
	}
	wantNews(t, tm.owner, "unblocked")
	reopen(t, tm.member, d)
	if a, b := tm.need(t, tiler.ID), tm.need(t, vinyl.ID); a != "waits" || b != "waits" {
		t.Errorf("reopened: %s, %s", a, b)
	}
	wantNews(t, tm.owner)

	// A done task is done, whatever is decided.
	tm.member.patch(taskPath(tiler.ID), body{"status_id": p.Done}).ok(t, 200, nil)
	decideFor(t, tm.member, d, 1)
	if a := tm.option(t, tiler.ID); a.NotNeeded != nil {
		t.Errorf("done: %+v", a.NotNeeded)
	}
	tm.owner.news(t)

	// Taking the dependency away makes it an ordinary task again.
	decideFor(t, tm.member, d, 2)
	tm.owner.news(t)
	tm.member.delete(taskPath(vinyl.ID, fmt.Sprintf("/option-dependencies/%d", d.Options[1].ID))).ok(t, 200, nil)
	if a := tm.need(t, vinyl.ID); a != "free" {
		t.Errorf("without the dependency: %s", a)
	}
	wantNews(t, tm.owner, "unblocked", "changed:option_dependency_removed")
	tm.member.delete(taskPath(vinyl.ID, fmt.Sprintf("/option-dependencies/%d", d.Options[1].ID))).fail(t, 404, "not_found")
	log := activityOf(t, tm.viewer, vinyl.ID)
	if n := len(log); !strings.Contains(log[n-1], "option_dependency_removed") || !strings.Contains(log[n-1], `"option":"Vinyl"`) || !strings.Contains(log[n-1], `"decision_of":"BEE-1"`) {
		t.Errorf("log: %q", log)
	}
}

func TestOptionDependencyAccess(t *testing.T) {
	tm := newTeam(t)
	task := tm.newTask(t, body{"title": "Task"})
	d := addDecision(t, tm.member, task.ID, "Own?", "A")
	path := taskPath(task.ID, "/option-dependencies")
	tm.member.post(path, body{"option_id": d.Options[0].ID}).fail(t, 409, "dependency_cycle")
	tm.member.post(path, body{}).fail(t, 422, "validation")
	tm.member.post(path, body{"option_id": 999}).fail(t, 422, "validation")
	tm.viewer.post(path, body{"option_id": d.Options[0].ID}).fail(t, 403, "forbidden")
	tm.stranger.post(path, body{"option_id": d.Options[0].ID}).fail(t, 404, "not_found")

	// A decision of another project: only who sees it can use it, and only they read its words.
	ops := dbtest.Project(t, tm.db, "OPS", tm.member.ID)
	other := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: ops.ID, Title: "Secret"})
	secret := addDecision(t, tm.member, other, "Secret?", "Yes", "No")
	tm.owner.post(path, body{"option_id": secret.Options[0].ID}).fail(t, 422, "validation")
	dependOn(t, tm.member, task.ID, secret, 0)
	seen := func(c *testClient, path string) string { return c.get(path).ok(t, 200, nil).Body.String() }
	for _, path := range []string{taskPath(task.ID), tm.tasksPath(), fmt.Sprintf("/projects/%d/todo", tm.p.ID),
		fmt.Sprintf("/projects/%d/graph", tm.p.ID), taskPath(task.ID, "/activity")} {
		if text := seen(tm.owner, path); strings.Contains(text, "Secret") {
			t.Errorf("%s tells Olga: %s", path, text)
		}
	}
	if text := seen(tm.owner, tm.tasksPath()); !strings.Contains(text, `"ref":"OPS-1","question":null`) {
		t.Errorf("reference is missing: %s", text)
	}
	if o := tm.option(t, task.ID).Options[0]; o.Question == nil || *o.Question != "Secret?" {
		t.Errorf("Max: %+v", o)
	}
	decideFor(t, tm.member, secret, 1)
	if text := seen(tm.owner, tm.tasksPath()); strings.Contains(text, "Secret") || tm.need(t, task.ID) != "not needed: OPS-1" {
		t.Errorf("not needed: %s", text)
	}
	// She can take it off all the same.
	tm.owner.delete(path+fmt.Sprintf("/%d", secret.Options[0].ID)).ok(t, 200, nil)
}

// Options of one decision are alternatives, those of several decisions all have to be chosen. What is not
// needed hands that down to its subtasks and to what waits for a decision on it, and blocks nothing.
func TestNotNeededIsPassedOn(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	plan := tm.newTask(t, body{"title": "Plan"})
	floor := addDecision(t, tm.member, plan.ID, "Floor?", "Tiles", "Vinyl", "Cork")
	heating := addDecision(t, tm.member, plan.ID, "Heating?", "Yes", "No")

	either := tm.newTask(t, body{"title": "Either", "status_id": p.Ready})
	dependOn(t, tm.member, either.ID, floor, 1)
	dependOn(t, tm.member, either.ID, floor, 2)
	both := tm.newTask(t, body{"title": "Both", "status_id": p.Ready})
	dependOn(t, tm.member, both.ID, floor, 1)
	dependOn(t, tm.member, both.ID, heating, 0)

	tiles := tm.newTask(t, body{"title": "Tiles", "status_id": p.Ready})
	dependOn(t, tm.member, tiles.ID, floor, 0)
	sub := tm.newTask(t, body{"title": "Glue", "parent_id": tiles.ID, "status_id": p.Ready})
	size := addDecision(t, tm.member, sub.ID, "Size?", "Large", "Small")
	large := tm.newTask(t, body{"title": "Large", "status_id": p.Ready})
	dependOn(t, tm.member, large.ID, size, 0)
	after := tm.newTask(t, body{"title": "After", "status_id": p.Ready, "assignee_ids": []int64{tm.owner.ID}})
	tm.member.post(taskPath(after.ID, "/dependencies"), body{"blocked_by_id": tiles.ID}).ok(t, 200, nil)
	tm.owner.news(t)

	all := func() string {
		var out []string
		for _, id := range []int64{either.ID, both.ID, tiles.ID, sub.ID, large.ID, after.ID} {
			out = append(out, tm.need(t, id))
		}
		return strings.Join(out, " | ")
	}
	if got := all(); got != "waits | waits | waits | free | waits | waits" { // the summary only knows a subtask's own
		t.Errorf("open: %s", got)
	}
	decideFor(t, tm.member, floor, 2)
	if got := all(); got != "free | not needed: Floor? Cork | not needed: Floor? Cork | not needed: Floor? Cork | not needed: Floor? Cork | free" {
		t.Errorf("cork: %s", got)
	}
	wantNews(t, tm.owner, "unblocked")
	decideFor(t, tm.member, floor, 1)
	if got := all(); !strings.HasPrefix(got, "free | waits | not") {
		t.Errorf("vinyl: %s", got)
	}
	// Ticking off what is not needed frees nobody a second time.
	tm.member.patch(taskPath(sub.ID), body{"status_id": p.Done}).ok(t, 200, nil)
	wantNews(t, tm.owner)
	if got := tm.need(t, large.ID); got != "not needed: Floor? Vinyl" {
		t.Errorf("after ticking off: %s", got)
	}

	// A subtask that moves under a task that is not needed is not needed either.
	free := tm.newTask(t, body{"title": "Free"})
	tiles2 := tm.newTask(t, body{"title": "Tiles 2"})
	dependOn(t, tm.member, tiles2.ID, floor, 0)
	tm.member.patch(taskPath(free.ID), body{"parent_id": tiles2.ID}).ok(t, 200, nil)
	if got := tm.need(t, free.ID); got != "not needed: Floor? Vinyl" {
		t.Errorf("moved: %s", got)
	}
}

// A subtask that is not needed does not count for the status of its task.
func TestNotNeededSubtaskDoesNotCount(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	plan := tm.newTask(t, body{"title": "Plan"})
	d := addDecision(t, tm.member, plan.ID, "Floor?", "Tiles", "Vinyl")
	bath := tm.newTask(t, body{"title": "Bath"})
	a := tm.newTask(t, body{"title": "a", "parent_id": bath.ID, "status_id": p.Done})
	b := tm.newTask(t, body{"title": "b", "parent_id": bath.ID, "status_id": p.Ready})
	dependOn(t, tm.member, b.ID, d, 0)
	is := func(step string, status int64, counted, idle int) {
		t.Helper()
		got := tm.option(t, bath.ID)
		if got.StatusID != status || got.Subtasks != counted || got.Idle != idle {
			t.Errorf("%s: status %d (want %d), %d subtasks, %d not needed", step, got.StatusID, status, got.Subtasks, got.Idle)
		}
	}
	is("waiting", p.InProgress, 2, 0)
	decideFor(t, tm.member, d, 1)
	is("not needed", p.Done, 1, 1)
	if refs, err := tm.store.AlignParents(ctx()); err != nil || len(refs) != 0 {
		t.Errorf("align: %v, %v", refs, err)
	}
	reopen(t, tm.member, d)
	is("open again", p.InProgress, 2, 0)

	// With nothing left that counts the task keeps its status and can be set by hand.
	decideFor(t, tm.member, d, 1)
	tm.member.delete(taskPath(a.ID)).ok(t, 204, nil)
	is("none counts", p.Done, 0, 1)
	tm.member.patch(taskPath(bath.ID), body{"status_id": p.Ready}).ok(t, 200, nil)
	reopen(t, tm.member, d)
	is("it counts again", p.Ready, 1, 0)
	tm.member.patch(taskPath(bath.ID), body{"status_id": p.Done}).fail(t, 422, "status_from_subtasks")
}

func TestDeletingWhatTasksDependOn(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	plan := tm.newTask(t, body{"title": "Plan"})
	task := tm.newTask(t, body{"title": "Tiler", "status_id": p.Ready, "assignee_ids": []int64{tm.owner.ID}})
	freed := func(step string) {
		t.Helper()
		if got := tm.option(t, task.ID); len(got.Options) != 0 || got.Blocked || got.NotNeeded != nil {
			t.Errorf("%s: %+v", step, got)
		}
	}

	d := addDecision(t, tm.member, plan.ID, "Floor?", "Tiles", "Vinyl")
	dependOn(t, tm.member, task.ID, d, 0)
	tm.owner.news(t)
	tm.member.delete(decisionOptionPath(d.Options[0].ID)).ok(t, 200, nil)
	freed("option")
	wantNews(t, tm.owner, "unblocked", "changed:option_dependency_removed")

	d = addDecision(t, tm.member, plan.ID, "Floor 2?", "Tiles", "Vinyl")
	dependOn(t, tm.member, task.ID, d, 0)
	tm.owner.news(t)
	tm.member.delete(decisionPath(d.ID)).ok(t, 204, nil)
	freed("decision")
	wantNews(t, tm.owner, "unblocked", "changed:option_dependency_removed")

	d = addDecision(t, tm.member, plan.ID, "Floor 3?", "Tiles", "Vinyl")
	dependOn(t, tm.member, task.ID, d, 0)
	tm.member.post(taskPath(task.ID, "/dependencies"), body{"blocked_by_id": plan.ID}).ok(t, 200, nil)
	tm.owner.news(t)
	tm.member.delete(taskPath(plan.ID)).ok(t, 204, nil)
	freed("task")
	wantNews(t, tm.owner, "unblocked")
}

func TestOptionDependenciesInTheViews(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	plan := tm.newTask(t, body{"title": "Plan"})
	d := addDecision(t, tm.member, plan.ID, "Floor?", "Tiles", "Vinyl", "Cork")
	other := addDecision(t, tm.member, plan.ID, "Colour?", "Red")
	tiler := tm.newTask(t, body{"title": "Tiler", "status_id": p.Ready, "priority": "urgent"})
	dependOn(t, tm.member, tiler.ID, d, 0)
	vinyl := tm.newTask(t, body{"title": "Vinyl", "status_id": p.Ready})
	dependOn(t, tm.member, vinyl.ID, d, 1)
	addShoppingItem(t, tm.member, tiler.ID, shoppingBody{"name": "Tiles", "unit_price_cents": 1000})
	addCommission(t, tm.member, tiler.ID, body{"state": "quoted", "quote_cents": 5000})
	project := fmt.Sprintf("/projects/%d", p.ID)

	var todo struct {
		jsonTodo
		Decisions []struct {
			Decision          store.Decision
			Task              jsonTask
			EffectivePriority string `json:"effective_priority"`
			WaitingCount      int    `json:"waiting_count"`
		}
	}
	load := func(query string) {
		t.Helper()
		todo.jsonTodo, todo.Decisions = jsonTodo{}, nil
		tm.member.get(project+"/todo"+query).ok(t, 200, &todo)
	}
	// Open: what to do is to decide.
	load("")
	if got := todo.groups(); got != " |  | Tiler Vinyl" {
		t.Errorf("open: %s", got)
	}
	if len(todo.Decisions) != 1 || todo.Decisions[0].Decision.ID != d.ID || todo.Decisions[0].WaitingCount != 2 ||
		todo.Decisions[0].EffectivePriority != "urgent" || todo.Decisions[0].Task.Title != "Plan" {
		t.Errorf("decisions: %+v", todo.Decisions)
	}
	if load("?assignee=me"); len(todo.Decisions) != 0 {
		t.Errorf("not mine: %+v", todo.Decisions)
	}
	tm.member.patch(taskPath(plan.ID), body{"assignee_ids": []int64{tm.member.ID}}).ok(t, 200, nil)
	if load("?assignee=me"); len(todo.Decisions) != 1 {
		t.Errorf("the task with the decision is mine: %+v", todo.Decisions)
	}
	var open []store.ProjectDecision
	tm.member.get(project+"/decisions").ok(t, 200, &open)
	if open[0].Decision.ID != d.ID || open[0].EffectivePriority.String() != "urgent" || open[1].Decision.ID != other.ID {
		t.Errorf("open decisions: %+v", open)
	}

	costs := func() [2]int64 {
		t.Helper()
		var c store.ProjectCosts
		tm.member.get(project+"/costs").ok(t, 200, &c)
		return [2]int64{c.Materials.OpenCents, c.Contractors.QuotedCents}
	}
	actions := func() string {
		t.Helper()
		var o struct {
			NextActions []struct{ Action string } `json:"next_actions"`
		}
		tm.member.get(project+"/commissions").ok(t, 200, &o)
		return fmt.Sprint(o.NextActions)
	}
	if got := costs(); got != [2]int64{1000, 5000} {
		t.Errorf("costs while open: %v", got)
	}

	// Vinyl it is: the tiler is out of every plan, but still there.
	decideFor(t, tm.member, d, 1)
	if load(""); todo.groups() != "Vinyl |  | " || len(todo.Decisions) != 0 {
		t.Errorf("decided: %s, %+v", todo.groups(), todo.Decisions)
	}
	if got := costs(); got != [2]int64{0, 0} {
		t.Errorf("costs of what is not needed: %v", got)
	}
	if got := actions(); got != "[{turn_down}]" {
		t.Errorf("actions: %s", got)
	}
	var shopping struct {
		Totals struct {
			Open int64 `json:"open_cents"`
		}
		Groups []struct {
			Next bool
			Task optionTask
		}
	}
	tm.member.get(project+"/shopping").ok(t, 200, &shopping)
	if shopping.Totals.Open != 0 || len(shopping.Groups) != 1 || shopping.Groups[0].Next || shopping.Groups[0].Task.NotNeeded == nil {
		t.Errorf("shopping: %+v", shopping)
	}
	var one struct {
		Open int `json:"open_task_count"`
	}
	tm.member.get(project).ok(t, 200, &one)
	if one.Open != 2 {
		t.Errorf("%d open tasks", one.Open)
	}

	// The graph: the decision with all its branches, as long as something on it is not done.
	var graph struct {
		Nodes     []jsonTask
		Edges     []jsonEdge
		Decisions []store.GraphDecision
	}
	branches := func(query string) string {
		t.Helper()
		graph.Nodes, graph.Decisions = nil, nil
		tm.viewer.get(project+"/graph"+query).ok(t, 200, &graph)
		out := titlesOf(graph.Nodes)
		for _, g := range graph.Decisions {
			out += " / " + *g.Question + " " + g.State
			for _, o := range g.Options {
				out += fmt.Sprintf(" %s %v %d", *o.Title, o.Chosen, len(o.TaskIDs))
			}
		}
		return out
	}
	if got := branches(""); got != "Tiler Vinyl / Floor? decided Tiles false 1 Vinyl true 1 Cork false 0" {
		t.Errorf("graph: %s", got)
	}
	tm.member.patch(taskPath(vinyl.ID), body{"status_id": p.Done}).ok(t, 200, nil)
	if got := branches(""); got != "Tiler / Floor? decided Tiles false 1 Vinyl true 0 Cork false 0" {
		t.Errorf("graph with a done task: %s", got)
	}
	tm.member.patch(taskPath(tiler.ID), body{"status_id": p.Done}).ok(t, 200, nil)
	if got := branches(""); got != "" {
		t.Errorf("graph with everything done: %s", got)
	}
	if got := branches("?include_done=true"); !strings.HasPrefix(got, "Tiler Vinyl / Floor?") {
		t.Errorf("graph with done ones: %s", got)
	}
}

// The timeline without done tasks leaves out a done task whose last open subtask is not needed.
func TestTimelineWithoutDone(t *testing.T) {
	tm := newTeam(t)
	plan := tm.newTask(t, body{"title": "Plan"})
	d := addDecision(t, tm.member, plan.ID, "Floor?", "Tiles", "Vinyl")
	bath := tm.newTask(t, body{"title": "Bath"})
	tm.newTask(t, body{"title": "a", "parent_id": bath.ID, "status_id": tm.p.Done})
	b := tm.newTask(t, body{"title": "b", "parent_id": bath.ID, "status_id": tm.p.Ready})
	dependOn(t, tm.member, b.ID, d, 0)
	titles := func() []string {
		t.Helper()
		var out struct{ Tasks []jsonTask }
		tm.member.get(fmt.Sprintf("/projects/%d/timeline?include_done=false", tm.p.ID)).ok(t, 200, &out)
		return strings.Fields(titlesOf(out.Tasks))
	}
	if got := titles(); !slices.Equal(got, []string{"Plan", "Bath", "b"}) {
		t.Errorf("open: %v", got)
	}
	decideFor(t, tm.member, d, 1)
	if got := titles(); !slices.Equal(got, []string{"Plan"}) {
		t.Errorf("decided: %v", got)
	}
}

func TestDigestNamesTheAppointment(t *testing.T) {
	tm := newMailTeam(t)
	task := tm.newTask(t, body{"title": "Socket", "status_id": tm.p.Ready, "assignee_ids": []int64{tm.member.ID}})
	c := addCommission(t, tm.member, task.ID, body{"state": "commissioned", "appointment_start": "2099-02-01"})
	summary := func(locale string) string {
		t.Helper()
		var preview struct{ Text string }
		tm.member.patch("/me/settings", body{"locale": locale}).ok(t, 200, nil)
		tm.member.get("/me/settings/summary-preview?digest=daily").ok(t, 200, &preview)
		return preview.Text
	}
	text := summary("de")
	contains(t, "summary", text, "kommt am 01.02.2099")
	lacks(t, "summary", text, "01.02.2099,")
	tm.member.patch(commissionPath(c.ID), body{"appointment_start_time": "14:00"}).ok(t, 200, nil)
	contains(t, "summary", summary("de"), "kommt am 01.02.2099, 14:00 Uhr")
	contains(t, "summary", summary("en"), "comes on 1 Feb 2099, 14:00")
}

func TestDigestAndDecisions(t *testing.T) {
	tm := newMailTeam(t)
	plan := tm.newTask(t, body{"title": "Plan"})
	d := addDecision(t, tm.member, plan.ID, "Floor?", "Tiles", "Vinyl")
	task := tm.newTask(t, body{"title": "Tiler", "status_id": tm.p.Ready, "assignee_ids": []int64{tm.member.ID}, "due_date": "2026-01-01"})
	dependOn(t, tm.member, task.ID, d, 0)
	var preview struct {
		Empty bool
		Text  string
	}
	tm.member.patch("/me/settings", body{"locale": "de"}).ok(t, 200, nil)
	tm.member.get("/me/settings/summary-preview?digest=daily").ok(t, 200, &preview)
	contains(t, "summary", preview.Text, "Wartet auf die Entscheidung „Floor?“")
	decideFor(t, tm.member, d, 1)
	tm.member.get("/me/settings/summary-preview?digest=daily").ok(t, 200, &preview)
	lacks(t, "summary", preview.Text, "Tiler")
}
