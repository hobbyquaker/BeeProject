package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// The trash (item 103).

// magic is in every text of the task that goes to the trash, and nowhere else.
const magic = "Zauberwort"

// restoredTask is a task with what it hangs together with.
type restoredTask struct {
	store.TaskSummary
	Subtasks    []store.TaskSummary `json:"subtasks"`
	BlockedBy   []store.TaskSummary `json:"blocked_by"`
	Blocks      []store.TaskSummary `json:"blocks"`
	Options     []struct{}          `json:"depends_on_options"`
	Watchers    []store.User        `json:"watchers"`
	Attachments []attachmentJSON    `json:"attachments"`
}

// attic is a project with one task that has everything a task can have, and others around it.
type attic struct {
	*assistantRig
	olga, max, vera *testClient
	p, garden       dbtest.ProjectFixture
	root, sub, done int64 // the task, its subtask, and the done one it follows
	before, after   int64 // a task it waits for, one that waits for its subtask
	foreign, option int64 // one of another project that waits for it, one that hangs on an option of its decision
	whole           int64 // one that waits for its decision
	label, provider int64
	file, inText    attachmentJSON
	feed            string
}

func (a *attic) path(format string) string { return strings.ReplaceAll(format, "{p}", itoa(a.p.ID)) }

func (a *attic) make(t *testing.T, title string, more body) int64 {
	t.Helper()
	in := body{"title": title, "status_id": a.p.Ready}
	for k, v := range more {
		in[k] = v
	}
	var got tk
	a.max.post(a.path("/projects/{p}/tasks"), in).ok(t, 201, &got)
	return got.ID
}

func newAttic(t *testing.T) *attic {
	t.Helper()
	a := &attic{assistantRig: newAssistantRig(t)}
	a.olga, a.max, a.vera = a.user("Olga"), a.user("Max"), a.user("Vera")
	a.p = dbtest.Project(t, a.db, "DAC", a.olga.ID)
	a.garden = dbtest.Project(t, a.db, "GAR", a.olga.ID)
	dbtest.Member(t, a.db, a.p.ID, a.max.ID, "member")
	dbtest.Member(t, a.db, a.p.ID, a.vera.ID, "viewer")
	c := a.max
	var label store.Label
	c.post(a.path("/projects/{p}/labels"), body{"name": "innen", "color": "#ff0000"}).ok(t, 201, &label)
	a.label = label.ID

	// The task is the next one of a repeating one that was done.
	a.done = a.make(t, "Vorigen Monat", body{"repeat": "month", "due_date": day(-3)})
	c.patch(taskPath(a.done), body{"status_id": a.p.Done}).ok(t, 200, nil)
	var done restoredTask
	c.get(taskPath(a.done)).ok(t, 200, &done)
	a.root = done.RepeatNext.ID
	a.before = a.make(t, "Leiter holen", nil)
	a.after = a.make(t, "Aufräumen", nil)
	a.option = a.make(t, "Pinsel kaufen", nil)
	a.whole = a.make(t, "Farbe mischen", nil)
	a.foreign = dbtest.Task(t, a.db, dbtest.TaskSpec{ProjectID: a.garden.ID, Title: "Leiter zurück"})

	team := &team{testEnv: a.testEnv, member: c, p: a.p}
	a.inText = team.picture(t, "wand.png", 0)
	a.file = team.picture(t, magic+".png", a.root)
	c.patch(taskPath(a.root), body{"title": magic + " streichen", "priority": "urgent", "label_ids": []int64{a.label},
		"assignee_ids": []int64{a.max.ID, a.olga.ID}, "planned_start_date": day(0), "due_date": day(2),
		"description": "- [x] " + magic + " abkleben\n\n![](" + a.inText.URL + ")"}).ok(t, 200, nil)
	a.sub = a.make(t, magic+" grundieren", body{"parent_id": a.root, "status_id": a.p.InProgress, "due_date": day(1), "assignee_ids": []int64{a.max.ID}})

	a.olga.post(taskPath(a.root, "/comments"), body{"body": "@Max " + magic + " ist da"}).ok(t, 201, nil)
	a.olga.post(taskPath(a.sub, "/comments"), body{"body": magic}).ok(t, 201, nil)
	a.vera.put(taskPath(a.root, "/watch"), nil).ok(t, 200, nil)
	addShoppingItem(t, c, a.root, shoppingBody{"name": magic + " Rolle", "quantity": 2, "unit_price_cents": 450})
	addShoppingItem(t, c, a.sub, shoppingBody{"name": magic + " Grund", "state": "bought", "unit_price_cents": 1200})
	provider := addContractor(t, c, map[string]any{"name": "Malerei Muster"})
	a.provider = provider.ID
	booked := addCommission(t, c, a.root, map[string]any{"title": magic + " Decke", "contractor_id": a.provider, "state": "commissioned",
		"quote_cents": 30000, "appointment_start": day(3), "appointment_start_time": "14:00", "appointment_end_time": "15:30", "note": "mit Gerüst"})
	c.post(commissionPath(booked.ID)+"/payments", body{"amount_cents": 5000, "date": day(0)}).ok(t, 201, nil)
	addCommission(t, c, a.root, map[string]any{"title": magic + " Boden", "state": "requested"})

	own := addDecision(t, c, a.root, "Welche Farbe?", "Blau", "Grün")
	c.patch(decisionPath(own.ID), body{"context": magic + " deckt gut"}).ok(t, 200, nil)
	dependOn(t, c, a.option, own, 1)
	awaitDecision(t, c, a.whole, own)
	other := addDecision(t, c, a.before, "Woher die Leiter?", "Nachbar", "Baumarkt")
	dependOn(t, c, a.root, other, 0)
	c.post(taskPath(a.root, "/dependencies"), body{"blocked_by_id": a.before}).ok(t, 200, nil)
	c.post(taskPath(a.after, "/dependencies"), body{"blocked_by_id": a.sub}).ok(t, 200, nil)
	a.olga.post(taskPath(a.foreign, "/dependencies"), body{"blocked_by_id": a.root}).ok(t, 200, nil)

	a.feed = subscribe(t, c)
	c.patch("/me/calendar", body{"all_tasks": true}).ok(t, 200, nil)
	return a
}

// views are the addresses that show the task or something of it to Max, by route.
func (a *attic) views() map[string][]string {
	p := func(paths ...string) []string {
		for i := range paths {
			paths[i] = a.path(paths[i])
		}
		return paths
	}
	return map[string][]string{
		"GET /projects/{id}/tasks":            p("/projects/{p}/tasks", "/projects/{p}/tasks?include_subtasks=true"),
		"GET /tasks":                          p("/tasks", "/tasks?include_subtasks=true"),
		"GET /projects/{id}/todo":             p("/projects/{p}/todo"),
		"GET /todo":                           p("/todo", "/todo?assignee=me"),
		"GET /projects/{id}/graph":            p("/projects/{p}/graph"),
		"GET /graph":                          p("/graph"),
		"GET /projects/{id}/timeline":         p("/projects/{p}/timeline"),
		"GET /timeline":                       p("/timeline"),
		"GET /search":                         p("/search?q=Zauber", "/search?q=", "/search?q=DAC-2", "/search?q=grundieren"),
		"GET /projects/{id}/shopping":         p("/projects/{p}/shopping"),
		"GET /projects/{id}/decisions":        p("/projects/{p}/decisions"),
		"GET /projects/{id}/commissions":      p("/projects/{p}/commissions"),
		"GET /contractors/{id}/commissions":   {fmt.Sprintf("/contractors/%d/commissions", a.provider)},
		"GET /notifications":                  {"/notifications", "/notifications?unread=true"},
		"GET /me/settings/summary-preview":    {"/me/settings/summary-preview?digest=daily", "/me/settings/summary-preview?digest=weekly"},
		"GET /tasks/{id}":                     {taskPath(a.after), taskPath(a.option), taskPath(a.whole)},
		"calendar":                            {a.feed},
		"GET /tasks/{id}/comments":            {taskPath(a.root, "/comments"), taskPath(a.sub, "/comments")},
		"GET /tasks/{id}/activity":            {taskPath(a.root, "/activity")},
		"GET /tasks/{id}/shopping-items":      {taskPath(a.root, "/shopping-items")},
		"GET /tasks/{id}/decisions":           {taskPath(a.root, "/decisions")},
		"GET /tasks/{id}/commissions":         {taskPath(a.root, "/commissions")},
		"GET /tasks/{id}/{ref}":               {"/tasks/by-ref/DAC-2"},
		"GET /attachments/{id}/raw":           {a.file.URL},
		"GET /projects/{id}/costs":            p("/projects/{p}/costs"),
		"GET /projects/{id}":                  p("/projects/{p}"),
		"GET /projects":                       {"/projects?details=true"},
		"POST /projects/{id}/duplicate, test": nil,
	}
}

// gone are the routes of views that answer 404 for what is in the trash.
var goneWithTheTask = []string{"GET /tasks/{id}/comments", "GET /tasks/{id}/activity", "GET /tasks/{id}/shopping-items", "GET /tasks/{id}/decisions",
	"GET /tasks/{id}/commissions", "GET /tasks/{id}/{ref}", "GET /attachments/{id}/raw"}

// withoutTasks are the routes that have nothing of a task in them. Whoever adds a route puts it here or into
// views: the test below asks.
var withoutTasks = []string{"GET /assistant/attachments/{id}/{form}", "GET /assistant/config", "GET /assistant/conversations",
	"GET /assistant/conversations/{id}", "GET /assistant/conversations/{id}/events", "GET /assistant/instructions", "GET /assistant/notes",
	"GET /assistant/prompt", "GET /assistant/status", "GET /contractors", "GET /events", "GET /instance", "GET /me", "GET /me/calendar", "GET /me/push",
	"GET /me/settings", "GET /users", "GET /wiki/export", "GET /wiki/history", "GET /wiki/media/{name}", "GET /wiki/mirror",
	"GET /wiki/pages/{path...}", "GET /wiki/search", "GET /wiki/tree",
	"GET /projects/{id}/trash"} // the one place where it is, looked at on its own

func TestTrashViewsAreComplete(t *testing.T) {
	views := (&attic{}).views()
	files, _ := filepath.Glob("*.go")
	n := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`a\.route\(mux, "(GET [^"]+)"`).FindAllSubmatch(src, -1) {
			n++
			if route := string(m[1]); views[route] == nil && !slices.Contains(withoutTasks, route) {
				t.Errorf("%s: can it show a task in the trash? Add it to views or to withoutTasks.", route)
			}
		}
	}
	if n < 45 {
		t.Errorf("%d routes found", n)
	}
}

// dump is the content of the database, one line per row, without what the trash itself keeps and what
// changes by looking.
func dump(t *testing.T, env *testEnv) []string {
	t.Helper()
	var lines []string
	tables, err := env.db.Query(`SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%'
		AND name NOT LIKE 'assistant_%' AND name NOT LIKE 'wiki_%' AND name NOT IN ('trash', 'last_ids', 'sessions', 'calendar_feeds', 'schema_migrations') ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for tables.Next() {
		var name string
		if err := tables.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	tables.Close()
	for _, name := range names {
		rows, err := env.db.Query(`SELECT * FROM ` + name)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			values, dest := make([]any, len(cols)), make([]any, len(cols))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := rows.Scan(dest...); err != nil {
				t.Fatal(err)
			}
			line := name
			for i, c := range cols {
				line += fmt.Sprintf(" %s=%T:%v", c, values[i], values[i])
			}
			lines = append(lines, line)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(lines)
	return lines
}

func sameRows(t *testing.T, got, want []string) {
	t.Helper()
	for _, l := range want {
		if !slices.Contains(got, l) {
			t.Errorf("missing: %s", l)
		}
	}
	for _, l := range got {
		if !slices.Contains(want, l) {
			t.Errorf("new: %s", l)
		}
	}
}

// answers reads all views.
func (a *attic) answers(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for route, paths := range a.views() {
		for _, path := range paths {
			r := a.max.get(path)
			out[route+" "+path] = fmt.Sprint(r.Code, " ", strings.ReplaceAll(r.Body.String(), "\r\n ", ""))
		}
	}
	return out
}

// toolsSee is everything the assistant's reading tools tell the model.
func (a *attic) toolsSee(t *testing.T) string {
	t.Helper()
	names := []string{}
	var cs []fakellm.Call
	for _, c := range [][2]string{{"list_projects", `{}`}, {"get_project", `{"project":"DAC"}`}, {"list_tasks", `{"project":"DAC","include_done":true}`},
		{"get_tasks", `{"refs":["DAC-2","DAC-4","DAC-7"],"comments":true,"history":true}`}, {"get_todo", `{"project":"DAC"}`},
		{"get_timeline", `{"project":"DAC","include_done":true}`}, {"get_dependencies", `{"project":"DAC"}`},
		{"get_shopping", `{"project":"DAC"}`}, {"get_decisions", `{"project":"DAC","state":"all"}`}, {"get_bookings", `{"project":"DAC"}`},
		{"list_providers", `{"history":true}`}, {"search", `{"query":"Zauber"}`}} {
		names = append(names, c[0])
		cs = append(cs, call(c[0], c[1]))
	}
	a.script(calls("Sieh dich um", cs...), says("", "Fertig."))
	from := len(a.fake.Requests())
	evs := a.max.ask(t, a.max.conversation(t), "Sieh dich um", map[string]any{"project": "DAC"})
	for _, name := range names {
		if e := toolEvent(evs, name); !e.Done || e.Failed {
			t.Fatalf("%s did not run: %+v (%s)", name, e, eventKinds(evs))
		}
	}
	var b strings.Builder
	for _, req := range a.fake.Requests()[from:] {
		var v any
		if err := json.Unmarshal(req, &v); err != nil {
			t.Fatal(err)
		}
		flatten(&b, v)
	}
	return b.String()
}

var money = regexp.MustCompile(`_cents":[1-9]`)

// A task in the trash is nowhere: not in a view, a count, a sum, a search, the calendar, the summary, a
// notification, a tool of the assistant or a copy of the project, and nothing waits for it. Undo brings
// back every row as it was.
func TestTrashNowhereAndBack(t *testing.T) {
	a := newAttic(t)
	before, rows := a.answers(t), dump(t, a.testEnv)
	for name, text := range before {
		switch {
		case !strings.HasPrefix(text, "200"):
			t.Errorf("%s: %s", name, text)
		case strings.Contains(name, "/costs"):
			if !money.MatchString(text) {
				t.Errorf("no costs to begin with: %s", text)
			}
		case strings.HasPrefix(name, "GET /projects/{id} "), strings.HasPrefix(name, "GET /projects "), strings.Contains(name, "/raw"):
		case !strings.Contains(text, magic):
			t.Errorf("%s does not show the task to begin with: %s", name, text)
		}
	}
	if text := a.toolsSee(t); strings.Count(text, magic) < 20 {
		t.Errorf("the assistant sees little of the task to begin with: %d", strings.Count(text, magic))
	}

	a.max.delete(taskPath(a.root)).ok(t, 204, nil)

	for name, text := range a.answers(t) {
		route := strings.Join(strings.Fields(name)[:2], " ")
		if strings.HasPrefix(name, "calendar") {
			route = "calendar"
		}
		want := "200"
		if slices.Contains(goneWithTheTask, route) {
			want = "404"
		}
		if !strings.HasPrefix(text, want) || strings.Contains(text, magic) || strings.Contains(text, `"DAC-2"`) {
			t.Errorf("%s: %s", name, text)
		}
		if strings.Contains(name, "/costs") && money.MatchString(text) {
			t.Errorf("it still costs something: %s", text)
		}
	}
	for _, id := range []int64{a.root, a.sub} {
		a.max.get(taskPath(id)).fail(t, 404, "not_found")
		a.max.patch(taskPath(id), body{"title": "x"}).fail(t, 404, "not_found")
		a.max.put(taskPath(id, "/watch"), nil).fail(t, 404, "not_found")
		a.max.post(taskPath(a.before, "/dependencies"), body{"blocked_by_id": id}).fail(t, 422, "validation")
	}
	for _, id := range []int64{a.after, a.whole, a.option, a.done} {
		var x restoredTask
		a.max.get(taskPath(id)).ok(t, 200, &x)
		if x.Blocked || x.NotNeeded != nil || x.BlockedByCount != 0 || x.RepeatNext != nil {
			t.Errorf("%s still has to do with it: %+v", x.Ref, x.TaskSummary)
		}
	}
	var p struct {
		OpenTaskCount int `json:"open_task_count"`
	}
	a.max.get(a.path("/projects/{p}")).ok(t, 200, &p)
	if p.OpenTaskCount != 4 {
		t.Errorf("%d open tasks, want 4", p.OpenTaskCount)
	}
	if text := a.toolsSee(t); strings.Contains(text, magic) {
		t.Errorf("the assistant sees it:\n%s", text)
	}
	// What there is no view for yet: no row anywhere names it.
	for _, line := range dump(t, a.testEnv) {
		if strings.Contains(line, magic) || strings.Contains(line, fmt.Sprintf(" task_id=int64:%d ", a.root)) || strings.Contains(line, fmt.Sprintf(" task_id=int64:%d ", a.sub)) {
			t.Errorf("a row is left: %s", line)
		}
	}

	var trash []store.TrashedTask
	a.max.get(a.path("/projects/{p}/trash")).ok(t, 200, &trash)
	if len(trash) != 1 || trash[0].TaskID != a.root || trash[0].Ref != "DAC-2" || trash[0].Title != magic+" streichen" || trash[0].SubtaskCount != 1 ||
		trash[0].ParentTitle != nil || trash[0].DeletedBy.ID != a.max.ID || trash[0].ExpiresAt.Sub(trash[0].DeletedAt.Time) != 30*24*time.Hour {
		t.Errorf("trash: %+v", trash)
	}

	// Undo: every row of every table is as it was, and so is every answer.
	a.max.post(fmt.Sprintf("/trash/%d/restore", a.root), body{"undo": true}).ok(t, 200, nil)
	sameRows(t, dump(t, a.testEnv), rows)
	for name, text := range a.answers(t) {
		if text != before[name] {
			t.Errorf("%s\nis  %s\nwas %s", name, text, before[name])
		}
	}
	a.max.get(a.path("/projects/{p}/trash")).ok(t, 200, &trash)
	if len(trash) != 0 {
		t.Errorf("still in the trash: %+v", trash)
	}

	// Restored from the settings it is the same, only at the end of its column, and old news is not mailed.
	a.max.delete(taskPath(a.root)).ok(t, 204, nil)
	a.make(t, "Später dazu", nil)
	later := dump(t, a.testEnv)
	a.olga.post(fmt.Sprintf("/trash/%d/restore", a.root), body{}).ok(t, 200, nil)
	settle := func(lines []string) []string {
		out := []string{}
		for _, l := range lines {
			if strings.HasPrefix(l, "tasks ") && strings.Contains(l, magic+" streichen") {
				l = regexp.MustCompile(` position=\S+`).ReplaceAllString(l, "")
			}
			if strings.HasPrefix(l, "notifications ") {
				l = regexp.MustCompile(` (mail|push)_at=\S+`).ReplaceAllString(l, "")
			}
			if !strings.HasPrefix(l, "projects ") { // the next number
				out = append(out, l)
			}
		}
		return out
	}
	want := settle(rows)
	for _, l := range settle(later) {
		if !slices.Contains(want, l) && strings.Contains(l, fmt.Sprintf("task_id=int64:%d", a.root)) == false && isNewTask(t, a, l) {
			want = append(want, l)
		}
	}
	sameRows(t, settle(dump(t, a.testEnv)), want)
	if n := dbtest.Count(t, a.db, `SELECT count(*) FROM tasks t WHERE position > (SELECT position FROM tasks WHERE id = ?) AND parent_id IS NULL
		AND status_id = (SELECT status_id FROM tasks WHERE id = ?)`, a.root, a.root); n != 0 {
		t.Errorf("%d tasks are after it", n)
	}
	if n := dbtest.Count(t, a.db, `SELECT count(*) FROM notifications WHERE task_id = ? AND (mail_at IS NULL OR push_at IS NULL)`, a.root); n != 0 {
		t.Errorf("%d old notifications wait for a mail or a push", n)
	}
}

// isNewTask says whether a row belongs to the task "Später dazu".
func isNewTask(t *testing.T, a *attic, line string) bool {
	t.Helper()
	var id int64
	if err := a.db.QueryRow(`SELECT id FROM tasks WHERE title = 'Später dazu'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return strings.Contains(line, fmt.Sprintf("task_id=int64:%d ", id)) || strings.HasPrefix(line, "tasks ") && strings.Contains(line, "Später dazu")
}

// A copy of the project has nothing of it.
// What was deleted before bookings had times of day comes back without them.
func TestRestoreABookingFromBeforeTheTimes(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BAD", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: "Dach"})
	addCommission(t, olga, task, map[string]any{"title": "Ziegel", "state": "commissioned", "appointment_start": "2027-02-01", "appointment_start_time": "14:00"})
	olga.delete(taskPath(task)).ok(t, 204, nil)
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM trash WHERE data ->> '$.rows.commissions[0].appointment_start_time' = '14:00'`); n != 1 {
		t.Fatal("the time is not in the trash")
	}
	dbtest.Exec(t, env.db, `UPDATE trash SET data = json_remove(data, '$.rows.commissions[0].appointment_start_time', '$.rows.commissions[0].appointment_end_time')`)
	olga.post(fmt.Sprintf("/trash/%d/restore", task), map[string]any{}).ok(t, 200, nil)
	var list []store.Commission
	olga.get(taskPath(task, "/commissions")).ok(t, 200, &list)
	if len(list) != 1 || list[0].AppointmentStart == nil || *list[0].AppointmentStart != "2027-02-01" || list[0].AppointmentStartTime != nil || list[0].AppointmentEndTime != nil {
		t.Errorf("restored: %+v", list)
	}
}

func TestTrashIsNotDuplicated(t *testing.T) {
	a := newAttic(t)
	a.max.delete(taskPath(a.root)).ok(t, 204, nil)
	var copied store.Project
	a.max.post(a.path("/projects/{p}/duplicate"), body{"key": "NEU", "name": "Neu"}).ok(t, 201, &copied)
	if text := describe(t, a.max, copied.ID); strings.Contains(text, magic) || !strings.Contains(text, "Aufräumen") {
		t.Error(text)
	}
	var trash []store.TrashedTask
	a.max.get(fmt.Sprintf("/projects/%d/trash", copied.ID)).ok(t, 200, &trash)
	if len(trash) != 0 {
		t.Errorf("the trash was copied: %+v", trash)
	}
}

func restore(t *testing.T, c *testClient, id int64) restoredTask {
	t.Helper()
	var task restoredTask
	c.post(fmt.Sprintf("/trash/%d/restore", id), body{}).ok(t, 200, &task)
	return task
}

// What a task was connected with may have changed while it was in the trash.
func TestRestoreIntoAChangedProject(t *testing.T) {
	a := newAttic(t)
	c := a.max
	c.patch(taskPath(a.sub), body{"status_id": a.p.Refine}).ok(t, 200, nil)
	c.delete(taskPath(a.root)).ok(t, 204, nil)
	// The column is gone, the label and the provider too, and Vera and Olga's garden are elsewhere.
	a.olga.delete(statusPath(a.p.Refine, "?move_to="+itoa(a.p.Idea))).ok(t, 204, nil)
	c.delete(fmt.Sprintf("/labels/%d", a.label)).ok(t, 204, nil)
	c.delete(contractorPath(a.provider)).ok(t, 204, nil)
	a.olga.delete(fmt.Sprintf("/projects/%d/members/%d", a.p.ID, a.vera.ID)).ok(t, 204, nil)
	a.olga.delete(fmt.Sprintf("/projects/%d", a.garden.ID)).ok(t, 204, nil)
	// The plan was turned round: what it waited for now waits for what waited for it.
	c.post(taskPath(a.before, "/dependencies"), body{"blocked_by_id": a.after}).ok(t, 200, nil)
	c.post(taskPath(a.after, "/dependencies"), body{"blocked_by_id": a.option}).ok(t, 200, nil)

	got := restore(t, c, a.root)
	if got.Ref != "DAC-2" || got.StatusID != a.p.Idea || len(got.LabelIDs) != 0 || len(got.Assignees) != 2 || got.Repeat == nil ||
		len(got.Subtasks) != 1 || got.Subtasks[0].StatusID != a.p.Idea || got.Subtasks[0].StartedAt != nil {
		t.Errorf("restored: %+v", got)
	}
	for _, w := range got.Watchers {
		if w.ID == a.vera.ID {
			t.Error("Vera has left and still watches")
		}
	}
	// after → sub exists again; before → after → (sub) and root → before are no cycle through the subtask
	if len(got.BlockedBy) != 1 || len(got.Blocks) != 0 {
		t.Errorf("dependencies: by %d, blocks %d", len(got.BlockedBy), len(got.Blocks))
	}
	var bookings []store.Commission
	c.get(taskPath(a.root, "/commissions")).ok(t, 200, &bookings)
	if len(bookings) != 2 || bookings[0].Contractor != nil || len(bookings[0].Payments) != 1 {
		t.Errorf("bookings: %+v", bookings)
	}
	if n := dbtest.Count(t, a.db, `SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Errorf("%d broken references", n)
	}
}

func TestRestoreDependencies(t *testing.T) {
	tm := newTeam(t)
	c := tm.member
	mk := func(title string) int64 { return tm.newTask(t, body{"title": title}).ID }
	wait := func(task, blocker int64) {
		c.post(taskPath(task, "/dependencies"), body{"blocked_by_id": blocker}).ok(t, 200, nil)
	}
	blockers := func(id int64) string {
		var x restoredTask
		c.get(taskPath(id)).ok(t, 200, &x)
		out := ""
		for _, b := range x.BlockedBy {
			out += b.Title
		}
		return out
	}
	one, two, three := mk("1"), mk("2"), mk("3")
	wait(one, two)
	wait(two, three)

	// One that would close a cycle stays away, the other comes back.
	c.delete(taskPath(two)).ok(t, 204, nil)
	wait(three, one)
	restore(t, c, two)
	if got := blockers(one) + "|" + blockers(two) + "|" + blockers(three); got != "2||1" && got != "|3|1" {
		t.Errorf("after a turn: %s", got)
	}

	// Both ends in the trash: the dependency is there again once both are, whichever comes first.
	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		x, y := mk("x"), mk("y")
		wait(x, y)
		d := addDecision(t, c, y, "Q", "a", "b")
		dependOn(t, c, x, d, 0)
		both := []int64{x, y}
		c.delete(taskPath(x)).ok(t, 204, nil)
		c.delete(taskPath(y)).ok(t, 204, nil)
		restore(t, c, both[order[0]])
		restore(t, c, both[order[1]])
		var got restoredTask
		c.get(taskPath(x)).ok(t, 200, &got)
		if len(got.BlockedBy) != 1 || len(got.Options) != 1 {
			t.Errorf("order %v: blocked by %d, options %d", order, len(got.BlockedBy), len(got.Options))
		}
	}

	// The other end deleted for good: the dependency goes with it, and nobody gets it by accident.
	x, y := mk("x"), mk("y")
	wait(x, y)
	c.delete(taskPath(x)).ok(t, 204, nil)
	c.delete(taskPath(y)).ok(t, 204, nil)
	tm.owner.delete(fmt.Sprintf("/trash/%d", y)).ok(t, 204, nil)
	if z := mk("z"); z <= y {
		t.Errorf("the id %d of a deleted task went to a new one", y)
	}
	restore(t, c, x)
	if got := blockers(x); got != "" {
		t.Errorf("waits for %q", got)
	}
}

func TestRestoreSubtask(t *testing.T) {
	tm := newTeam(t)
	c := tm.member
	parent := tm.newTask(t, body{"title": "Gästezimmer", "status_id": tm.p.Ready}).ID
	a := tm.newTask(t, body{"title": "Wände", "parent_id": parent, "status_id": tm.p.Done}).ID
	b := tm.newTask(t, body{"title": "Vorhänge", "parent_id": parent, "status_id": tm.p.Ready}).ID
	status := func(id int64) int64 { return tm.task(t, id).StatusID }

	// Without its open subtask the task is done, with it it is not.
	c.delete(taskPath(b)).ok(t, 204, nil)
	var trash []store.TrashedTask
	c.get(fmt.Sprintf("/projects/%d/trash", tm.p.ID)).ok(t, 200, &trash)
	if status(parent) != tm.p.Done || len(trash) != 1 || trash[0].ParentTitle == nil || *trash[0].ParentTitle != "Gästezimmer" {
		t.Fatalf("status %d, trash %+v", status(parent), trash)
	}
	tap := tm.viewer.listen()
	if got := restore(t, c, b); got.ParentID == nil || *got.ParentID != parent || status(parent) != tm.p.InProgress {
		t.Errorf("restored: %+v", got.TaskSummary)
	}
	events := tap.events()
	for _, want := range []string{"task.created BEE-3", "task.updated BEE-1", fmt.Sprintf("task.detail_changed %d", parent), "trash.changed 0"} {
		if !slices.Contains(events, want) {
			t.Errorf("no %s in %q", want, events)
		}
	}

	// The parent went to the trash as well: whichever comes first. A subtask alone becomes a task.
	c.delete(taskPath(b)).ok(t, 204, nil)
	c.delete(taskPath(parent)).ok(t, 204, nil)
	restore(t, c, parent)
	if got := restore(t, c, b); got.ParentID == nil {
		t.Error("not under its parent, which is there")
	}
	c.delete(taskPath(b)).ok(t, 204, nil)
	c.delete(taskPath(parent)).ok(t, 204, nil)
	if got := restore(t, c, b); got.ParentID != nil || got.StatusID != tm.p.Ready {
		t.Errorf("a subtask without its parent: %+v", got.TaskSummary)
	}
	if got := restore(t, c, parent); len(got.Subtasks) != 1 || got.Subtasks[0].ID != a {
		t.Errorf("the parent: %+v", got.Subtasks)
	}
	// The parent has become a subtask itself.
	c.delete(taskPath(a)).ok(t, 204, nil)
	c.patch(taskPath(parent), body{"parent_id": b}).ok(t, 200, nil)
	if got := restore(t, c, a); got.ParentID != nil {
		t.Error("a subtask of a subtask")
	}
}

// Deleting the current task of a repetition ends it, restoring brings it back.
func TestTrashRepeat(t *testing.T) {
	tm := newTeam(t)
	c := tm.member
	first := tm.newTask(t, body{"title": "Filter", "status_id": tm.p.Ready, "repeat": "month", "due_date": dayFrom(1)})
	c.patch(taskPath(first.ID), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	next := tm.follower(t, first.ID)
	c.delete(taskPath(next.ID)).ok(t, 204, nil)
	// Opened and done again: nothing follows, the repetition lies in the trash.
	c.patch(taskPath(first.ID), body{"status_id": tm.p.Ready}).ok(t, 200, nil)
	c.patch(taskPath(first.ID), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM tasks`); n != 1 {
		t.Fatalf("%d tasks", n)
	}
	got := restore(t, c, next.ID)
	if got.Repeat == nil || *got.Repeat != "month" || tm.follower(t, first.ID).ID != next.ID {
		t.Errorf("restored: %+v", got.TaskSummary)
	}
	c.patch(taskPath(next.ID), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	third := tm.follower(t, next.ID)
	if third.ID == 0 {
		t.Error("it does not go on")
	}
	// Taking the next one back is no deletion by somebody: it is not in the trash.
	c.patch(taskPath(next.ID), body{"status_id": tm.p.Ready}).ok(t, 200, nil)
	c.get(taskPath(third.ID)).fail(t, 404, "not_found")
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM trash`); n != 0 {
		t.Errorf("%d in the trash", n)
	}
	// Both in the trash, the later one restored first.
	c.patch(taskPath(next.ID), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	third = tm.follower(t, next.ID)
	c.delete(taskPath(next.ID)).ok(t, 204, nil)
	c.delete(taskPath(third.ID)).ok(t, 204, nil)
	restore(t, c, third.ID)
	restore(t, c, next.ID)
	if tm.follower(t, next.ID).ID != third.ID {
		t.Error("the two do not follow each other any more")
	}
}

// Who may do what, the files, and the end after 30 days by a clock of the test.
func TestTrashRightsFilesAndEnd(t *testing.T) {
	tm := newTeam(t)
	list := fmt.Sprintf("/projects/%d/trash", tm.p.ID)
	task := tm.newTask(t, body{"title": "Zaun"}).ID
	file := tm.picture(t, "zaun.png", task)
	inline := tm.picture(t, "tor.png", 0)
	tm.member.post(taskPath(task, "/comments"), body{"body": "![](" + inline.URL + ")"}).ok(t, 201, nil)
	tm.member.delete(taskPath(task)).ok(t, 204, nil)
	entry := fmt.Sprintf("/trash/%d", task)

	tm.viewer.get(list).fail(t, 403, "forbidden")
	tm.stranger.get(list).fail(t, 404, "not_found")
	tm.viewer.post(entry+"/restore", body{}).fail(t, 403, "forbidden")
	tm.stranger.post(entry+"/restore", body{}).fail(t, 404, "not_found")
	tm.member.delete(entry).fail(t, 403, "forbidden")
	tm.stranger.delete(entry).fail(t, 404, "not_found")
	tm.owner.delete("/trash/999").fail(t, 404, "not_found")
	tm.owner.post("/trash/999/restore", body{}).fail(t, 404, "not_found")

	// The cleanup of uploads leaves the files alone, however old they are: also the picture in the comment.
	old := time.Now().Add(-72 * time.Hour)
	for _, name := range tm.files(t) {
		if err := os.Chtimes(filepath.Join(tm.cfg.UploadDir(), name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	dbtest.Exec(t, tm.db, `UPDATE attachments SET created_at = '2026-01-01T00:00:00.000Z'`)
	if err := tm.api.cleanUploads(ctx()); err != nil || len(tm.files(t)) != 2 {
		t.Fatalf("%v, files %v", err, tm.files(t))
	}
	restore(t, tm.member, task)
	tm.viewer.get(file.URL).ok(t, 200, nil)
	tm.viewer.get(inline.URL).ok(t, 200, nil)

	// For good: the file goes at once.
	tm.member.delete(taskPath(task)).ok(t, 204, nil)
	tap := tm.viewer.listen()
	tm.owner.delete(entry).ok(t, 204, nil)
	wantEvents(t, tap, "trash.changed 0")
	tm.member.post(entry+"/restore", body{}).fail(t, 404, "not_found")
	if err := tm.api.cleanUploads(ctx()); err != nil || len(tm.files(t)) != 0 {
		t.Errorf("%v, files left: %v", err, tm.files(t))
	}

	// After 30 days, not earlier.
	first, second := tm.newTask(t, body{"title": "Erste"}).ID, tm.newTask(t, body{"title": "Zweite"}).ID
	tm.picture(t, "erste.png", first)
	tm.member.delete(taskPath(first)).ok(t, 204, nil)
	tm.member.delete(taskPath(second)).ok(t, 204, nil)
	now := time.Now()
	dbtest.Exec(t, tm.db, `UPDATE trash SET deleted_at = ? WHERE task_id = ?`, store.TimeOf(now), first)
	dbtest.Exec(t, tm.db, `UPDATE trash SET deleted_at = ? WHERE task_id = ?`, store.TimeOf(now.Add(time.Hour)), second)
	for _, step := range []struct {
		at   time.Duration
		left int
	}{{29 * 24 * time.Hour, 2}, {30*24*time.Hour - time.Second, 2}, {30 * 24 * time.Hour, 1}, {31 * 24 * time.Hour, 0}} {
		if err := tm.api.emptyTrash(ctx(), now.Add(step.at)); err != nil {
			t.Fatal(err)
		}
		if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM trash`); n != step.left {
			t.Errorf("after %v: %d in the trash, want %d", step.at, n, step.left)
		}
	}
	if len(tm.files(t)) != 0 {
		t.Errorf("files left: %v", tm.files(t))
	}
	found := false
	for _, j := range tm.api.jobs {
		found = found || j.name == "old trash" && j.every <= time.Hour
	}
	if !found {
		t.Error("nobody empties the trash")
	}

	// A project takes its trash with it.
	tm.member.delete(taskPath(tm.newTask(t, body{"title": "x"}).ID)).ok(t, 204, nil)
	tm.owner.delete(fmt.Sprintf("/projects/%d", tm.p.ID)).ok(t, 204, nil)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM trash`); n != 0 {
		t.Errorf("%d left of a deleted project", n)
	}
}

// A picture of a done task that the next one shows stays with that, and is the done one's again.
func TestTrashSharedPicture(t *testing.T) {
	tm := newTeam(t)
	task := tm.newTask(t, body{"title": "Hecke", "repeat": "year", "status_id": tm.p.Ready}).ID
	photo := tm.picture(t, "hecke.png", task)
	tm.member.patch(taskPath(task), body{"description": "![](" + photo.URL + ")"}).ok(t, 200, nil)
	tm.member.patch(taskPath(task), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	next := tm.follower(t, task).ID
	// Both in the trash: the picture is for the one that comes back.
	tm.member.delete(taskPath(next)).ok(t, 204, nil)
	tm.member.delete(taskPath(task)).ok(t, 204, nil)
	restore(t, tm.member, next)
	tm.member.get(photo.URL).ok(t, 200, nil)
	restore(t, tm.member, task)
	var got restoredTask
	tm.member.get(taskPath(task)).ok(t, 200, &got)
	if len(got.Attachments) != 1 {
		t.Errorf("attachments: %+v", got.Attachments)
	}
	// Deleted for good, the file stays for the other.
	tm.member.delete(taskPath(task)).ok(t, 204, nil)
	tm.owner.delete(fmt.Sprintf("/trash/%d", task)).ok(t, 204, nil)
	tm.member.get(photo.URL).ok(t, 200, nil)
}

// No mail tells of a task in the trash; what waited is sent after an undo, not after a restore.
func TestTrashAndMail(t *testing.T) {
	for _, how := range []string{"trash", "undo", "restore"} {
		tm := newMailTeam(t)
		var task tk
		tm.owner.post(tm.tasksPath(), body{"title": magic, "status_id": tm.p.Ready, "assignee_ids": []int64{tm.member.ID}, "due_date": day(0)}).ok(t, 201, &task)
		clock := tm.now().UTC().Add(time.Hour).Format("15:04")
		tm.member.patch("/me/settings", body{"timezone": "UTC", "digest": "daily", "digest_time": clock}).ok(t, 200, nil)
		tm.owner.delete(taskPath(task.ID)).ok(t, 204, nil)
		if how != "trash" {
			tm.owner.post(fmt.Sprintf("/trash/%d/restore", task.ID), body{"undo": how == "undo"}).ok(t, 200, nil)
		}
		bundle := tm.mails(t, 20*time.Minute)[maxMail]
		if (len(bundle) == 1) != (how == "undo") {
			t.Errorf("%s: %d mails", how, len(bundle))
		}
		digest := tm.mails(t, time.Hour)[maxMail]
		if (len(digest) == 1) != (how != "trash") {
			t.Errorf("%s: %d summaries", how, len(digest))
		}
	}
}

// Undoing what the assistant made leaves nothing in the trash.
func TestTrashAndTheAssistantsUndo(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	r.propose(t, h.olga, conv, "Planen", `{"op":"create_task","project":"BAD","title":"Silikon"}`)
	h.olga.proposalAction(t, conv, "p1", "apply", 200)
	if p := h.olga.proposalAction(t, conv, "p1", "undo", 200); p.State != assistant.Undone {
		t.Fatalf("%+v", p)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM trash`); n != 0 {
		t.Errorf("%d in the trash", n)
	}
}
