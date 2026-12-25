package api

import (
	"reflect"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
)

// The views over all projects: /tasks, /todo, /graph, /timeline and /projects?details=true.
func TestAllProjects(t *testing.T) {
	env := newTestEnv(t)
	olga, ben, nora := env.user("Olga"), env.user("Ben"), env.user("Nora")
	garden := dbtest.Project(t, env.db, "GAR", olga.ID)
	bath := dbtest.Project(t, env.db, "BAD", olga.ID)
	old := dbtest.Project(t, env.db, "OLD", olga.ID)
	secret := dbtest.Project(t, env.db, "SEC", ben.ID)
	dbtest.Exec(t, env.db, `UPDATE projects SET archived = 1 WHERE id = ?`, old.ID)
	dbtest.Exec(t, env.db, `UPDATE projects SET name = 'Zoo garden' WHERE id = ?`, garden.ID)
	dbtest.Exec(t, env.db, `UPDATE projects SET name = 'bath' WHERE id = ?`, bath.ID)
	dbtest.Member(t, env.db, bath.ID, ben.ID, "viewer")

	task := func(title string, project, status int64, prio int, more dbtest.TaskSpec) int64 {
		more.Title, more.ProjectID, more.StatusID, more.Priority = title, project, status, dbtest.Prio(prio)
		return dbtest.Task(t, env.db, more)
	}
	hedge := task("hedge", garden.ID, garden.Ready, 2, dbtest.TaskSpec{AssigneeIDs: []int64{olga.ID}})
	soil := task("soil", garden.ID, garden.Ready, 0, dbtest.TaskSpec{})
	tiles := task("tiles", bath.ID, bath.Ready, 3, dbtest.TaskSpec{})
	tap := task("tap", bath.ID, bath.InProgress, 1, dbtest.TaskSpec{})
	seal := task("seal", bath.ID, bath.Ready, 1, dbtest.TaskSpec{ParentID: tap})
	task("paint", bath.ID, bath.Done, 1, dbtest.TaskSpec{})
	attic := task("attic", old.ID, old.Ready, 3, dbtest.TaskSpec{})
	plan := task("plan", secret.ID, secret.Ready, 3, dbtest.TaskSpec{})
	dbtest.Dependency(t, env.db, tiles, soil) // across projects: soil inherits urgent
	dbtest.Dependency(t, env.db, seal, plan)  // Olga cannot see what it waits for
	dbtest.Dependency(t, env.db, attic, hedge)

	var list []jsonTask
	olga.get("/tasks?include_subtasks=true").ok(t, 200, &list)
	if n := titlesOf(list); len(list) != 6 {
		t.Errorf("tasks: %s", n)
	}
	list = nil
	olga.get("/tasks?include_done=false").ok(t, 200, &list)
	if n := titlesOf(list); len(list) != 4 {
		t.Errorf("open top-level tasks: %s", n)
	}
	list = nil
	ben.get("/tasks?include_subtasks=true").ok(t, 200, &list)
	if n := titlesOf(list); len(list) != 5 {
		t.Errorf("Ben's tasks: %s", n)
	}
	list = nil
	nora.get("/tasks").ok(t, 200, &list)
	if list == nil || len(list) != 0 {
		t.Errorf("nobody's tasks: %v", list)
	}

	// One ranking: what is inherited across projects counts, the archived project only as far as
	// it makes something here important.
	var got jsonTodo
	olga.get("/todo").ok(t, 200, &got)
	if s := got.titles(); s != "hedge soil | tiles seal" {
		t.Errorf("todo: %s", s)
	}
	if w := got.Blocked[1].WaitingFor; len(w) != 1 || !w[0].Restricted {
		t.Errorf("seal waits for %+v", w)
	}
	got = jsonTodo{}
	olga.get("/todo?assignee=me").ok(t, 200, &got)
	if s := got.titles(); s != "hedge | " {
		t.Errorf("mine: %s", s)
	}
	olga.get("/todo?assignee=x").fail(t, 400, "bad_request")
	got = jsonTodo{}
	nora.get("/todo").ok(t, 200, &got)
	if s := got.titles(); s != " | " {
		t.Errorf("todo without projects: %s", s)
	}

	var graph struct {
		Nodes []jsonTask `json:"nodes"`
		Edges []jsonEdge `json:"edges"`
	}
	olga.get("/graph").ok(t, 200, &graph)
	if n := titlesOf(graph.Nodes); n != "hedge soil tiles seal attic (SEC-1)" {
		t.Errorf("graph: %s", n)
	}
	if want := []jsonEdge{{hedge, attic}, {soil, tiles}, {plan, seal}}; !reflect.DeepEqual(graph.Edges, want) {
		t.Errorf("edges %v, want %v", graph.Edges, want)
	}

	var timeline struct {
		Tasks []jsonTask `json:"tasks"`
		Edges []jsonEdge `json:"edges"`
	}
	olga.get("/timeline").ok(t, 200, &timeline)
	if n := titlesOf(timeline.Tasks); n != "tiles tap seal paint hedge soil" {
		t.Errorf("timeline: %s", n)
	}
	if want := []jsonEdge{{soil, tiles}}; !reflect.DeepEqual(timeline.Edges, want) {
		t.Errorf("edges %v, want %v", timeline.Edges, want)
	}

	var projects []struct {
		Key      string           `json:"key"`
		Statuses []map[string]any `json:"statuses"`
		Labels   []map[string]any `json:"labels"`
	}
	olga.get("/projects?details=true").ok(t, 200, &projects)
	if len(projects) != 2 || projects[0].Key != "BAD" || len(projects[0].Statuses) == 0 || projects[0].Labels == nil {
		t.Errorf("projects with details: %+v", projects)
	}
	projects = nil
	olga.get("/projects").ok(t, 200, &projects)
	if len(projects) != 2 || projects[0].Statuses != nil {
		t.Errorf("projects without details: %+v", projects)
	}
	env.anonymous().get("/todo").fail(t, 401, "unauthorized")
}
