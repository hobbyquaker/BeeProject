package api

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// jsonTask is the part of a TaskSummary these tests look at; Title is empty when restricted.
type jsonTask struct {
	ID               int64   `json:"id"`
	Ref              string  `json:"ref"`
	Title            string  `json:"title"`
	Restricted       bool    `json:"restricted"`
	PlannedStartDate *string `json:"planned_start_date"`
	DueDate          *string `json:"due_date"`
	StartedAt        *string `json:"started_at"`
	CompletedAt      *string `json:"completed_at"`

	Commissioned *struct{ Contractor *string } `json:"commissioned"`
}

type jsonTodo struct {
	Next []struct {
		Task              jsonTask  `json:"task"`
		EffectivePriority string    `json:"effective_priority"`
		BoostedBy         *jsonTask `json:"boosted_by"`
		UnblocksCount     int       `json:"unblocks_count"`
		Parent            *jsonTask `json:"parent"`
		CommissionAction  *struct {
			Action     string           `json:"action"`
			Commission store.Commission `json:"commission"`
		} `json:"commission_action"`
	} `json:"next"`
	Waiting []struct {
		Task              jsonTask         `json:"task"`
		EffectivePriority string           `json:"effective_priority"`
		UnblocksCount     int              `json:"unblocks_count"`
		Parent            *jsonTask        `json:"parent"`
		Commission        store.Commission `json:"commission"`
		RequestedCount    int              `json:"requested_count"`
	} `json:"waiting_for_provider"`
	Blocked []struct {
		Task              jsonTask   `json:"task"`
		EffectivePriority string     `json:"effective_priority"`
		WaitingFor        []jsonTask `json:"waiting_for"`
		Parent            *jsonTask  `json:"parent"`
	} `json:"blocked"`
}

// titles lists both groups as "next | blocked".
func (l jsonTodo) titles() string {
	var next, blocked []string
	for _, e := range l.Next {
		next = append(next, e.Task.Title)
	}
	for _, e := range l.Blocked {
		blocked = append(blocked, e.Task.Title)
	}
	return strings.Join(next, " ") + " | " + strings.Join(blocked, " ")
}

type jsonEdge struct{ From, To int64 }

func titlesOf(tasks []jsonTask) string {
	var out []string
	for _, t := range tasks {
		if t.Restricted {
			out = append(out, "("+t.Ref+")")
		} else {
			out = append(out, t.Title)
		}
	}
	return strings.Join(out, " ")
}

func TestTodo(t *testing.T) {
	env := newTestEnv(t)
	olga, ben := env.user("Olga"), env.user("Ben")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	dbtest.Member(t, env.db, p.ID, ben.ID, "viewer")
	secret := dbtest.Project(t, env.db, "SEC", olga.ID) // Ben cannot see it

	task := func(title string, spec dbtest.TaskSpec) int64 {
		spec.Title = title
		if spec.ProjectID == 0 {
			spec.ProjectID = p.ID
		}
		return dbtest.Task(t, env.db, spec)
	}
	kitchen := task("kitchen", dbtest.TaskSpec{StatusID: p.InProgress, AssigneeID: olga.ID})
	task("tiles", dbtest.TaskSpec{StatusID: p.Ready, ParentID: kitchen})
	task("lamp", dbtest.TaskSpec{StatusID: p.Ready, ParentID: kitchen, AssigneeID: ben.ID})
	plan := task("plan", dbtest.TaskSpec{StatusID: p.Idea, Priority: dbtest.Prio(0)})
	party := task("party", dbtest.TaskSpec{ProjectID: secret.ID, StatusID: secret.Ready, Priority: dbtest.Prio(3)})
	garden := task("garden", dbtest.TaskSpec{StatusID: p.Ready, AssigneeIDs: []int64{ben.ID, olga.ID}})
	task("someday", dbtest.TaskSpec{StatusID: p.Idea})
	task("over", dbtest.TaskSpec{StatusID: p.Done})
	dbtest.Dependency(t, env.db, party, plan)
	dbtest.Dependency(t, env.db, garden, plan)
	dbtest.Dependency(t, env.db, garden, party)

	path := fmt.Sprintf("/projects/%d/todo", p.ID)
	var got jsonTodo
	olga.get(path).ok(t, 200, &got)
	if got.titles() != "plan tiles lamp | garden" {
		t.Fatalf("todo: %s", got.titles())
	}
	first := got.Next[0]
	if first.EffectivePriority != "urgent" || first.BoostedBy == nil || first.BoostedBy.Title != "party" ||
		first.UnblocksCount != 2 || first.Parent != nil {
		t.Errorf("plan: %+v", first)
	}
	if e := got.Next[1]; e.Parent == nil || e.Parent.Title != "kitchen" || e.BoostedBy != nil || e.EffectivePriority != "medium" {
		t.Errorf("tiles: %+v", e)
	}
	if e := got.Blocked[0]; titlesOf(e.WaitingFor) != "plan party" || e.EffectivePriority != "medium" {
		t.Errorf("garden: %+v", e)
	}

	// Ben sees the same list, but only the reference of the task in Olga's other project.
	got = jsonTodo{}
	ben.get(path).ok(t, 200, &got)
	if b := got.Next[0].BoostedBy; b == nil || !b.Restricted || b.Ref != "SEC-1" || b.Title != "" {
		t.Errorf("boosted_by for Ben: %+v", b)
	}
	if w := titlesOf(got.Blocked[0].WaitingFor); w != "plan (SEC-1)" {
		t.Errorf("waiting_for for Ben: %s", w)
	}

	// The filter does not change the ranking; "tiles" has nobody itself and counts as Olga's.
	for filter, want := range map[string]string{
		"me":                    "tiles | garden",
		fmt.Sprint(ben.ID):      "lamp | garden", // garden is Ben's and Olga's
		"unassigned":            "plan | ",
		fmt.Sprint(ben.ID + 99): " | ",
	} {
		var got jsonTodo
		olga.get(path+"?assignee="+filter).ok(t, 200, &got)
		if got.titles() != want {
			t.Errorf("assignee=%s: %q, want %q", filter, got.titles(), want)
		}
		if got.Next == nil || got.Waiting == nil || got.Blocked == nil {
			t.Errorf("assignee=%s: null instead of an empty list", filter)
		}
	}
	olga.get(path+"?assignee=somebody").fail(t, 400, "bad_request")
}

// groups lists all three groups as "next | waiting | blocked", the next ones with their action.
func (l jsonTodo) groups() string {
	var next, waiting, blocked []string
	for _, e := range l.Next {
		line := e.Task.Title
		if e.CommissionAction != nil {
			line += ":" + e.CommissionAction.Action
		}
		next = append(next, line)
	}
	for _, e := range l.Waiting {
		waiting = append(waiting, e.Task.Title)
	}
	for _, e := range l.Blocked {
		blocked = append(blocked, e.Task.Title)
	}
	return strings.Join(next, " ") + " | " + strings.Join(waiting, " ") + " | " + strings.Join(blocked, " ")
}

// The staircase: a painter booked as a subtask, the railing waits for them, the lamp does not.
func TestTodoWaitingForProvider(t *testing.T) {
	env := newTestEnv(t)
	olga, ben := env.user("Olga"), env.user("Ben")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	dbtest.Member(t, env.db, p.ID, ben.ID, "viewer")
	task := func(title string, spec dbtest.TaskSpec) int64 {
		spec.Title, spec.ProjectID = title, p.ID
		return dbtest.Task(t, env.db, spec)
	}
	type m = map[string]any
	path := fmt.Sprintf("/projects/%d/todo", p.ID)
	check := func(what, query, want string) jsonTodo {
		t.Helper()
		var got jsonTodo
		ben.get(path+query).ok(t, 200, &got)
		if got.groups() != want {
			t.Errorf("%s: %s, want %s", what, got.groups(), want)
		}
		return got
	}

	stairs := task("stairs", dbtest.TaskSpec{StatusID: p.InProgress, Priority: dbtest.Prio(2), AssigneeID: olga.ID})
	paint := task("paint", dbtest.TaskSpec{StatusID: p.InProgress, ParentID: stairs})
	railing := task("railing", dbtest.TaskSpec{StatusID: p.Ready, ParentID: stairs})
	task("lamp", dbtest.TaskSpec{StatusID: p.Ready, ParentID: stairs})
	dbtest.Dependency(t, env.db, railing, paint)
	garden := task("garden", dbtest.TaskSpec{StatusID: p.Ready, Priority: dbtest.Prio(0)})
	roof := task("roof", dbtest.TaskSpec{StatusID: p.Ready, Priority: dbtest.Prio(3)})
	addCommission(t, olga, roof, m{"state": "commissioned"})
	addCommission(t, olga, garden, m{"state": "commissioned", "appointment_start": day(2)})
	booking := addCommission(t, olga, paint, m{"state": "commissioned", "appointment_start": day(5), "quote_cents": 1000})

	got := check("booked", "", "lamp | garden paint roof | railing") // by appointment, none last
	if e := got.Waiting[1]; e.Commission.ID != booking.ID || e.Parent == nil || e.Parent.Title != "stairs" ||
		e.EffectivePriority != "high" || e.UnblocksCount != 1 || e.Commission.OpenCents == nil || *e.Commission.OpenCents != 1000 {
		t.Errorf("paint: %+v", e)
	}
	check("of Olga", fmt.Sprintf("?assignee=%d", olga.ID), "lamp | paint | railing")

	// What is Olga's to do shows on the task, but does not move it back.
	olga.post(fmt.Sprintf("/tasks/%d/shopping-items", paint), m{"name": "primer"}).ok(t, 201, nil)
	olga.post(fmt.Sprintf("/tasks/%d/decisions", paint), m{"question": "Which white?"}).ok(t, 201, nil)
	check("with shopping and a decision", "", "lamp | garden paint roof | railing")
	var shopping struct {
		Groups []struct{ Next bool }
	}
	olga.get(fmt.Sprintf("/projects/%d/shopping", p.ID)).ok(t, 200, &shopping)
	if len(shopping.Groups) != 1 || !shopping.Groups[0].Next {
		t.Errorf("the material has to be there before the painter: %+v", shopping.Groups)
	}

	// The parent stands for itself while no subtask is listed.
	dbtest.Exec(t, env.db, `UPDATE tasks SET status_id = ? WHERE parent_id = ?`, p.Idea, stairs)
	own := addCommission(t, olga, stairs, m{"state": "commissioned", "appointment_start": day(1)})
	check("the parent itself", "", " | stairs garden roof | ")
	olga.delete(commissionPath(own.ID)).ok(t, 204, nil)
	dbtest.Exec(t, env.db, `UPDATE tasks SET status_id = ? WHERE parent_id = ?`, p.Ready, stairs)

	// Quotes: one waits for them too, behind those who are booked, until ten days are over or one arrives.
	asked := func(id int64, contractor string, days int) store.Commission {
		c := addCommission(t, olga, id, m{"title": contractor, "state": "requested", "appointment_start": day(1)})
		dbtest.Exec(t, env.db, `UPDATE commissions SET state_since = ? WHERE id = ?`, store.TimeOf(time.Now().AddDate(0, 0, -days)), c.ID)
		return c
	}
	fence := task("fence", dbtest.TaskSpec{StatusID: p.Ready, Priority: dbtest.Prio(3)})
	shed := task("shed", dbtest.TaskSpec{StatusID: p.Ready, Priority: dbtest.Prio(0)})
	asked(fence, "Schmidt", 2)
	first := asked(shed, "Huber", 4)
	second := asked(shed, "Kurz", 3)
	got = check("quotes requested", "", "lamp | garden paint roof shed fence | railing") // asked first, first
	if e := got.Waiting[3]; e.Commission.ID != first.ID || e.RequestedCount != 2 || e.Task.Commissioned != nil {
		t.Errorf("shed: %+v", e)
	}
	if e := got.Waiting[2]; e.RequestedCount != 0 {
		t.Errorf("roof: %+v", e)
	}
	dbtest.Exec(t, env.db, `UPDATE commissions SET state_since = ? WHERE id = ?`,
		store.TimeOf(time.Now().AddDate(0, 0, -store.QuoteOverdueDays)), first.ID)
	check("no answer for ten days", "", "lamp shed:wait_for_quote | garden paint roof fence | railing")
	olga.patch(commissionPath(first.ID), m{"state": "rejected"}).ok(t, 200, nil)
	check("the other one is still fresh", "", "lamp | garden paint roof shed fence | railing")
	olga.patch(commissionPath(second.ID), m{"state": "quoted", "quote_cents": 5}).ok(t, 200, nil)
	check("a quote arrived", "", "lamp shed:decide | garden paint roof fence | railing")
	olga.patch(commissionPath(second.ID), m{"state": "commissioned"}).ok(t, 200, nil)
	asked(shed, "Brandt", 1)
	got = check("booked, and a quote on its way", "", "lamp | shed garden paint roof fence | railing") // now the date counts
	if e := got.Waiting[0]; e.Commission.ID != second.ID || e.RequestedCount != 1 {
		t.Errorf("shed, booked: %+v", e)
	}
	dbtest.Exec(t, env.db, `DELETE FROM tasks WHERE id IN (?, ?)`, fence, shed)

	// The appointment is over: is it done?
	olga.patch(commissionPath(booking.ID), m{"appointment_start": day(-2), "appointment_end": day(-1)}).ok(t, 200, nil)
	check("over", "", "paint:confirm_done lamp | garden roof | railing")
	olga.patch(commissionPath(booking.ID), m{"appointment_end": day(0)}).ok(t, 200, nil)
	check("the last day", "", "lamp | paint garden roof | railing")
}

// The todo view and the bookings overview draw the same line: a task waits if and only if it
// has next_actions and none of them is the user's.
func TestTodoAgreesWithNextActions(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	type m = map[string]any
	// One of each action, one that asks for nothing, and quotes on both sides of the ten days.
	kinds := []struct {
		name  string
		in    m
		since int // days ago
	}{
		{"find", m{"state": "planned"}, 0},
		{"wait_for_quote", m{"state": "requested"}, store.QuoteOverdueDays - 1},
		{"chase", m{"state": "requested"}, store.QuoteOverdueDays},
		{"decide", m{"state": "quoted", "appointment_start": day(3)}, 0},
		{"undated", m{"state": "commissioned"}, 0},
		{"ahead", m{"state": "commissioned", "appointment_start": day(3)}, 0},
		{"running", m{"state": "commissioned", "appointment_start": day(-3), "appointment_end": day(0)}, 0},
		{"over", m{"state": "commissioned", "appointment_start": day(-1)}, 0},
		{"unpaid", m{"state": "done", "quote_cents": 100}, 0},
		{"paid", m{"state": "done", "quote_cents": 100, "paid": true}, 0},
		{"rejected", m{"state": "rejected"}, 0},
	}
	for _, a := range kinds {
		for _, b := range kinds { // both orders, and the same one twice
			id := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, StatusID: p.Ready, Title: a.name + "+" + b.name})
			for i, k := range []struct {
				in    m
				since int
			}{{a.in, a.since}, {b.in, b.since}} {
				in := m{"title": fmt.Sprint("job ", i)}
				for key, v := range k.in {
					in[key] = v
				}
				c := addCommission(t, olga, id, in)
				dbtest.Exec(t, env.db, `UPDATE commissions SET state_since = ? WHERE id = ?`,
					store.TimeOf(time.Now().AddDate(0, 0, -k.since)), c.ID)
			}
		}
	}

	var overview struct {
		NextActions []struct {
			Action     string
			Commission store.Commission
			Task       jsonTask
		} `json:"next_actions"`
	}
	olga.get(fmt.Sprintf("/projects/%d/commissions", p.ID)).ok(t, 200, &overview)
	// By task: who is waited for (by commission, the action) and what is the user's.
	theirs, own := map[int64]map[int64]string{}, map[int64]map[int64]string{}
	overdue := time.Now().AddDate(0, 0, -store.QuoteOverdueDays).Format(store.DateFormat)
	for _, a := range overview.NextActions {
		c := a.Commission
		if want := c.State == "requested" && c.StateSince.Local().Format(store.DateFormat) <= overdue; c.QuoteOverdue != want {
			t.Errorf("%s, %s since %v: quote_overdue is %v", a.Task.Title, c.State, c.StateSince, c.QuoteOverdue)
		}
		turn := own
		if a.Action == "wait_for_appointment" || a.Action == "wait_for_quote" && !c.QuoteOverdue {
			turn = theirs
		}
		if turn[a.Task.ID] == nil {
			turn[a.Task.ID] = map[int64]string{}
		}
		turn[a.Task.ID][c.ID] = a.Action
	}

	var got jsonTodo
	olga.get(fmt.Sprintf("/projects/%d/todo", p.ID)).ok(t, 200, &got)
	if n := len(got.Next) + len(got.Waiting); n != len(kinds)*len(kinds) || len(got.Waiting) == 0 {
		t.Fatalf("%d tasks, %d of them waiting", n, len(got.Waiting))
	}
	for _, e := range got.Waiting {
		waits := theirs[e.Task.ID]
		if own[e.Task.ID] != nil || waits[e.Commission.ID] == "" {
			t.Errorf("%s waits for %+v, but the overview has %v and to do %v", e.Task.Title, e.Commission, waits, own[e.Task.ID])
		}
		requested, booked := 0, false
		for _, action := range waits {
			if action == "wait_for_quote" {
				requested++
			} else {
				booked = true
			}
		}
		if e.RequestedCount != requested || booked != (e.Commission.State == "commissioned") || booked != (e.Task.Commissioned != nil) {
			t.Errorf("%s: %d quotes and %s, the overview has %v", e.Task.Title, e.RequestedCount, e.Commission.State, waits)
		}
	}
	for _, e := range got.Next {
		mine := own[e.Task.ID]
		if theirs[e.Task.ID] != nil && mine == nil {
			t.Errorf("%s is next, but there is nothing to do", e.Task.Title)
		}
		if a := e.CommissionAction; (a != nil) != (mine != nil) || a != nil && mine[a.Commission.ID] != a.Action {
			t.Errorf("%s: action %+v, the overview has %v", e.Task.Title, a, mine)
		}
	}
}

func TestGraph(t *testing.T) {
	env := newTestEnv(t)
	olga, ben := env.user("Olga"), env.user("Ben")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	dbtest.Member(t, env.db, p.ID, ben.ID, "viewer")
	secret := dbtest.Project(t, env.db, "SEC", olga.ID)
	task := func(title string, project, status, parent int64) int64 {
		return dbtest.Task(t, env.db, dbtest.TaskSpec{Title: title, ProjectID: project, StatusID: status, ParentID: parent})
	}
	a := task("a", p.ID, p.Ready, 0)
	b := task("b", p.ID, p.Ready, a)
	c := task("c", p.ID, p.Done, 0)
	task("alone", p.ID, p.Ready, 0)
	x := task("x", secret.ID, secret.Ready, 0)
	y := task("y", secret.ID, secret.Ready, 0)
	z := task("z", secret.ID, secret.Ready, 0)
	dbtest.Dependency(t, env.db, x, b) // b blocks x
	dbtest.Dependency(t, env.db, b, y) // y blocks b
	dbtest.Dependency(t, env.db, z, x) // elsewhere, not part of this graph
	dbtest.Dependency(t, env.db, a, c) // done

	var got struct {
		Nodes []jsonTask `json:"nodes"`
		Edges []jsonEdge `json:"edges"`
	}
	path := fmt.Sprintf("/projects/%d/graph", p.ID)
	olga.get(path).ok(t, 200, &got)
	if n := titlesOf(got.Nodes); n != "b x y" {
		t.Errorf("nodes: %s", n)
	}
	if want := []jsonEdge{{b, x}, {y, b}}; !reflect.DeepEqual(got.Edges, want) {
		t.Errorf("edges %v, want %v", got.Edges, want)
	}
	got.Nodes, got.Edges = nil, nil
	ben.get(path+"?include_done=true").ok(t, 200, &got)
	if n := titlesOf(got.Nodes); n != "a b c (SEC-1) (SEC-2)" {
		t.Errorf("nodes for Ben with done: %s", n)
	}
	if want := []jsonEdge{{b, x}, {c, a}, {y, b}}; !reflect.DeepEqual(got.Edges, want) {
		t.Errorf("edges %v, want %v", got.Edges, want)
	}
	olga.get(path+"?include_done=maybe").fail(t, 400, "bad_request")
}

func TestTimeline(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	other := dbtest.Project(t, env.db, "OTH", olga.ID)
	task := func(title string, status, parent int64) int64 {
		return dbtest.Task(t, env.db, dbtest.TaskSpec{Title: title, ProjectID: p.ID, StatusID: status, ParentID: parent,
			PlannedStartDate: "2027-01-10", DueDate: "2027-01-31"})
	}
	over := task("over", p.Done, 0)
	doing := task("doing", p.InProgress, 0)
	first := task("first", p.Done, doing)
	second := task("second", p.Ready, doing)
	idea := task("idea", p.Idea, 0)
	closed := task("closed", p.Done, 0) // done, but with an open subtask
	rest := task("rest", p.Ready, closed)
	far := dbtest.Task(t, env.db, dbtest.TaskSpec{Title: "far", ProjectID: other.ID})
	dbtest.Exec(t, env.db, `UPDATE tasks SET position = 1 WHERE id = ?`, second)
	dbtest.Dependency(t, env.db, second, first)
	dbtest.Dependency(t, env.db, idea, second)
	dbtest.Dependency(t, env.db, idea, far)
	dbtest.Dependency(t, env.db, rest, over)

	type timeline struct {
		Tasks []jsonTask `json:"tasks"`
		Edges []jsonEdge `json:"edges"`
	}
	path := fmt.Sprintf("/projects/%d/timeline", p.ID)
	var got timeline
	olga.get(path).ok(t, 200, &got)
	if n := titlesOf(got.Tasks); n != "idea doing second first over closed rest" {
		t.Errorf("tasks: %s", n)
	}
	if want := []jsonEdge{{over, rest}, {first, second}, {second, idea}}; !reflect.DeepEqual(got.Edges, want) {
		t.Errorf("edges %v, want %v", got.Edges, want)
	}
	for _, task := range got.Tasks {
		if task.PlannedStartDate == nil || *task.PlannedStartDate != "2027-01-10" || task.DueDate == nil {
			t.Errorf("%s: the planned dates are missing: %+v", task.Title, task)
		}
		started := strings.Contains("doing first over closed", task.Title)
		completed := started && task.Title != "doing"
		if (task.StartedAt != nil) != started || (task.CompletedAt != nil) != completed {
			t.Errorf("%s: started_at %v, completed_at %v", task.Title, task.StartedAt, task.CompletedAt)
		}
	}

	got = timeline{}
	olga.get(path+"?include_done=false").ok(t, 200, &got)
	if n := titlesOf(got.Tasks); n != "idea doing second closed rest" {
		t.Errorf("tasks without done: %s", n)
	}
	if want := []jsonEdge{{second, idea}}; !reflect.DeepEqual(got.Edges, want) {
		t.Errorf("edges %v, want %v", got.Edges, want)
	}
	olga.get(path+"?include_done=maybe").fail(t, 400, "bad_request")
}

func TestTodoGraphTimelineAccess(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	mia, vic, nina := env.user("Mia"), env.user("Vic"), env.user("Nina")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	dbtest.Member(t, env.db, p.ID, mia.ID, "member")
	dbtest.Member(t, env.db, p.ID, vic.ID, "viewer")
	for view, empty := range map[string]string{
		"todo":     `{"blocked":[],"decisions":[],"next":[],"waiting_for_provider":[]}`,
		"graph":    `{"nodes":[],"edges":[],"decisions":[]}`,
		"timeline": `{"edges":[],"tasks":[]}`,
	} {
		path := fmt.Sprintf("/projects/%d/%s", p.ID, view)
		for _, c := range []*testClient{olga, mia, vic} {
			if got := strings.TrimSpace(c.get(path).ok(t, 200, nil).Body.String()); got != empty {
				t.Errorf("%s of an empty project for %s: %s", view, c.Name, got)
			}
		}
		nina.get(path).fail(t, 404, "not_found")
		env.anonymous().get(path).fail(t, 401, "unauthorized")
		olga.get("/projects/999/"+view).fail(t, 404, "not_found")
	}
}
