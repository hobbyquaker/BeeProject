package api

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

type decisionBody = map[string]any

func decisionPath(id int64) string       { return fmt.Sprintf("/decisions/%d", id) }
func decisionOptionPath(id int64) string { return fmt.Sprintf("/decision-options/%d", id) }

// addDecision creates a decision with options of the given titles.
func addDecision(t *testing.T, c *testClient, taskID int64, question string, options ...string) store.Decision {
	t.Helper()
	list := []decisionBody{}
	for _, title := range options {
		list = append(list, decisionBody{"title": title})
	}
	var d store.Decision
	c.post(fmt.Sprintf("/tasks/%d/decisions", taskID), decisionBody{"question": question, "options": list}).ok(t, 201, &d)
	return d
}

func decideFor(t *testing.T, c *testClient, d store.Decision, option int) store.Decision {
	t.Helper()
	var got store.Decision
	c.post(decisionPath(d.ID)+"/decide", decisionBody{"option_id": d.Options[option].ID}).ok(t, 200, &got)
	return got
}

func optionTitles(d store.Decision) string {
	var titles []string
	for _, o := range d.Options {
		titles = append(titles, o.Title)
	}
	return strings.Join(titles, ",")
}

func TestDecisionLifecycle(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	list := fmt.Sprintf("/tasks/%d/decisions", task)

	if got := strings.TrimSpace(olga.get(list).ok(t, 200, nil).Body.String()); got != "[]" {
		t.Errorf("empty list: %s", got)
	}

	// Minimal: no options yet, every key of the contract present.
	var raw decisionBody
	olga.post(list, decisionBody{"question": "  Tiles or vinyl? "}).ok(t, 201, &raw)
	for key, want := range (decisionBody{"question": "Tiles or vinyl?", "context": nil, "state": "open", "chosen_option_id": nil,
		"rationale": nil, "decided_by": nil, "decided_at": nil, "task_id": float64(task)}) {
		if got, ok := raw[key]; !ok || got != want {
			t.Errorf("%s = %v (present %v), want %v", key, got, ok, want)
		}
	}
	if options, ok := raw["options"].([]any); !ok || len(options) != 0 {
		t.Errorf("options: %v", raw["options"])
	}
	if raw["created_by"].(decisionBody)["name"] != "Olga" || raw["created_at"] == nil || raw["updated_at"] == nil {
		t.Errorf("created: %v", raw)
	}
	first := decisionPath(int64(raw["id"].(float64)))

	var d store.Decision
	olga.post(list, decisionBody{"question": "Venue?", "context": " *near* the lake ", "options": []decisionBody{
		{"title": " Barn ", "description": "cheap"}, {"title": "Castle"}}}).ok(t, 201, &d)
	if *d.Context != "*near* the lake" || optionTitles(d) != "Barn,Castle" || *d.Options[0].Description != "cheap" ||
		d.Options[1].Description != nil || d.Options[0].Position != 1024 || d.Options[1].Position != 2048 {
		t.Errorf("full decision: %+v", d)
	}

	// Editing is partial, null clears.
	olga.patch(first, decisionBody{"context": "bathroom"}).ok(t, 200, &d)
	if d.Question != "Tiles or vinyl?" || *d.Context != "bathroom" {
		t.Errorf("patched: %+v", d)
	}
	olga.patch(first, decisionBody{"question": "Floor?", "context": nil}).ok(t, 200, &d)
	if d.Question != "Floor?" || d.Context != nil {
		t.Errorf("patched: %+v", d)
	}

	// Options.
	for _, title := range []string{"Tiles", "Vinyl", "Cork"} {
		d = store.Decision{}
		olga.post(first+"/options", decisionBody{"title": title, "description": "x"}).ok(t, 200, &d)
	}
	tiles, vinyl, cork := d.Options[0].ID, d.Options[1].ID, d.Options[2].ID
	d = store.Decision{}
	olga.put(first+"/options/order", decisionBody{"ids": []int64{cork, tiles, vinyl}}).ok(t, 200, &d)
	if optionTitles(d) != "Cork,Tiles,Vinyl" {
		t.Errorf("order: %s", optionTitles(d))
	}
	d = store.Decision{}
	olga.patch(decisionOptionPath(vinyl), decisionBody{"title": "Click vinyl"}).ok(t, 200, &d)
	if optionTitles(d) != "Cork,Tiles,Click vinyl" || *d.Options[2].Description != "x" {
		t.Errorf("option patched: %+v", d.Options)
	}
	d = store.Decision{}
	olga.delete(decisionOptionPath(tiles)).ok(t, 200, &d)
	if optionTitles(d) != "Cork,Click vinyl" {
		t.Errorf("option deleted: %s", optionTitles(d))
	}
	olga.delete(decisionOptionPath(tiles)).fail(t, 404, "not_found")
	olga.patch(decisionOptionPath(tiles), decisionBody{"title": "x"}).fail(t, 404, "not_found")

	// Open ones first in the task's list, then by creation.
	olga.post(first+"/decide", decisionBody{"option_id": cork}).ok(t, 200, nil)
	addDecision(t, olga, task, "Music?")
	var all []store.Decision
	olga.get(list).ok(t, 200, &all)
	if len(all) != 3 || all[0].Question != "Venue?" || all[1].Question != "Music?" || all[2].Question != "Floor?" {
		t.Errorf("list: %+v", all)
	}

	// A decided decision can be deleted with its options.
	olga.delete(first).ok(t, 204, nil)
	olga.delete(first).fail(t, 404, "not_found")
	olga.post(first+"/reopen", nil).fail(t, 404, "not_found")
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM decision_options`); n != 2 {
		t.Errorf("%d options left, want the 2 of the venue", n)
	}
}

// An option's price: optional, kept by edits of other fields, cleared with null, 0 is a price.
func TestDecisionOptionPrice(t *testing.T) {
	env := newTestEnv(t)
	olga, max := env.user("Olga"), env.user("Max")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	dbtest.Member(t, env.db, p.ID, max.ID, "member")
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})

	var raw decisionBody
	olga.post(fmt.Sprintf("/tasks/%d/decisions", task), decisionBody{"question": "Caterer?", "options": []decisionBody{
		{"title": "Rebental", "price_cents": 240000}, {"title": "Mama"}, {"title": "Friends", "price_cents": 0}}}).ok(t, 201, &raw)
	options := raw["options"].([]any)
	for i, want := range []any{float64(240000), nil, float64(0)} {
		if got, ok := options[i].(decisionBody)["price_cents"]; !ok || got != want {
			t.Errorf("option %d: price_cents = %v (present %v), want %v", i, got, ok, want)
		}
	}
	path := decisionPath(int64(raw["id"].(float64)))
	prices := func(d store.Decision) string {
		var list []string
		for _, o := range d.Options {
			if o.PriceCents == nil {
				list = append(list, "-")
			} else {
				list = append(list, fmt.Sprint(*o.PriceCents))
			}
		}
		return strings.Join(list, ",")
	}

	var d store.Decision
	olga.post(path+"/options", decisionBody{"title": "Lakeside", "price_cents": maxCents}).ok(t, 200, &d)
	if got := prices(d); got != "240000,-,0,100000000000" {
		t.Errorf("prices = %s", got)
	}
	first, second := d.Options[0].ID, d.Options[1].ID

	// Another field leaves the price alone; the price alone leaves the rest.
	d = store.Decision{}
	olga.patch(decisionOptionPath(first), decisionBody{"title": "Weingut Rebental"}).ok(t, 200, &d)
	if prices(d) != "240000,-,0,100000000000" || d.Options[0].Title != "Weingut Rebental" {
		t.Errorf("after a title edit: %+v", d.Options)
	}
	d = store.Decision{}
	max.patch(decisionOptionPath(second), decisionBody{"price_cents": 185050}).ok(t, 200, &d)
	if prices(d) != "240000,185050,0,100000000000" || d.Options[1].Title != "Mama" {
		t.Errorf("after a price edit: %+v", d.Options)
	}
	d = store.Decision{}
	olga.patch(decisionOptionPath(first), decisionBody{"price_cents": nil}).ok(t, 200, &d)
	if prices(d) != "-,185050,0,100000000000" {
		t.Errorf("after clearing: %s", prices(d))
	}

	// The same price again changes nothing: no event, updated_at stays.
	before := d.UpdatedAt
	events := max.listen()
	d = store.Decision{}
	olga.patch(decisionOptionPath(second), decisionBody{"price_cents": 185050}).ok(t, 200, &d)
	if d.UpdatedAt != before {
		t.Errorf("updated_at moved without a change")
	}
	events.none(t)
	// A changed price reaches the others, and is not logged.
	olga.patch(decisionOptionPath(second), decisionBody{"price_cents": 190000}).ok(t, 200, nil)
	events.expect(t, "task.detail_changed")
	events.expect(t, "task.updated")
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM activity WHERE kind <> 'decision_added'`); n != 0 {
		t.Errorf("%d activity rows for price edits, want none", n)
	}

	// The price survives deciding and reopening, and comes with the project's list.
	olga.post(path+"/decide", decisionBody{"option_id": second}).ok(t, 200, nil)
	var list []store.ProjectDecision
	olga.get(fmt.Sprintf("/projects/%d/decisions?state=decided", p.ID)).ok(t, 200, &list)
	if len(list) != 1 || prices(list[0].Decision) != "-,190000,0,100000000000" {
		t.Errorf("project list: %+v", list)
	}
}

func TestDecide(t *testing.T) {
	env := newTestEnv(t)
	olga, max := env.user("Olga"), env.user("Max")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	dbtest.Member(t, env.db, p.ID, max.ID, "member")
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, StatusID: p.Ready})
	d := addDecision(t, olga, task, "Floor?", "Tiles", "Vinyl")
	other := addDecision(t, olga, task, "Colour?", "White")
	path, tiles, vinyl := decisionPath(d.ID), d.Options[0].ID, d.Options[1].ID
	call := func(c *testClient, action string, in any) (got store.Decision) {
		t.Helper()
		c.post(path+action, in).ok(t, 200, &got)
		return got
	}

	// Not blocked by an open decision (D-16, D-21).
	summary, err := env.store.TaskSummary(ctx(), env.db, task)
	if err != nil || summary.Blocked || summary.OpenDecisionCount != 2 {
		t.Errorf("summary: %+v, %v", summary, err)
	}

	// Only with an own option; a failed attempt changes nothing.
	for _, id := range []any{other.Options[0].ID, 99999, 0, -1, nil} {
		if e := olga.post(path+"/decide", decisionBody{"option_id": id}).fail(t, 422, "validation"); e.Fields["option_id"] == "" {
			t.Errorf("option %v: fields %v", id, e.Fields)
		}
	}
	olga.post(path+"/decide", decisionBody{}).fail(t, 422, "validation")
	olga.post(path+"/decide", decisionBody{"option_id": tiles, "rationale": strings.Repeat("x", 20001)}).fail(t, 422, "validation")
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM decisions WHERE state = 'decided'`); n != 0 {
		t.Fatal("decided by a failed request")
	}

	first := call(olga, "/decide", decisionBody{"option_id": tiles, "rationale": " lasts longer "})
	if first.State != "decided" || *first.ChosenOptionID != tiles || *first.Rationale != "lasts longer" ||
		first.DecidedBy == nil || first.DecidedBy.Name != "Olga" || first.DecidedAt == nil {
		t.Errorf("decided: %+v", first)
	}

	// The chosen option stays, the others can go or change.
	olga.delete(decisionOptionPath(tiles)).fail(t, 409, "conflict")
	olga.patch(decisionOptionPath(tiles), decisionBody{"title": "Big tiles"}).ok(t, 200, nil)

	// Correcting the rationale does not change who decided.
	if got := call(max, "/decide", decisionBody{"option_id": tiles, "rationale": "easy to clean"}); *got.Rationale != "easy to clean" ||
		got.DecidedBy.Name != "Olga" || !got.DecidedAt.Equal(first.DecidedAt.Time) {
		t.Errorf("rationale corrected: %+v", got)
	}
	// Changing the choice does; the rationale stays unless given.
	changed := call(max, "/decide", decisionBody{"option_id": vinyl})
	if *changed.ChosenOptionID != vinyl || changed.DecidedBy.Name != "Max" || *changed.Rationale != "easy to clean" {
		t.Errorf("changed: %+v", changed)
	}
	olga.delete(decisionOptionPath(vinyl)).fail(t, 409, "conflict")

	// Reopening keeps the rationale, also through the next choice without one.
	for range 2 { // the second time it is open already
		got := call(olga, "/reopen", nil)
		if got.State != "open" || got.ChosenOptionID != nil || got.DecidedBy != nil || got.DecidedAt != nil || *got.Rationale != "easy to clean" {
			t.Errorf("reopened: %+v", got)
		}
	}
	if got := call(olga, "/decide", decisionBody{"option_id": tiles}); *got.Rationale != "easy to clean" {
		t.Errorf("decided again: %+v", got)
	}
	if got := call(olga, "/decide", decisionBody{"option_id": tiles, "rationale": nil}); got.Rationale != nil || got.State != "decided" {
		t.Errorf("rationale cleared: %+v", got)
	}

	// Once reopened, the formerly chosen option can be deleted.
	call(olga, "/reopen", nil)
	olga.delete(decisionOptionPath(tiles)).ok(t, 200, nil)
}

func TestDecisionValidation(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	list := fmt.Sprintf("/tasks/%d/decisions", task)
	d := addDecision(t, olga, task, "Q?", "a", "b")
	other := addDecision(t, olga, task, "R?", "z")
	path, a, b := decisionPath(d.ID), d.Options[0].ID, d.Options[1].ID
	long, tooMany := strings.Repeat("ä", 301), make([]decisionBody, store.MaxDecisionOptions+1)
	for i := range tooMany {
		tooMany[i] = decisionBody{"title": "x"}
	}

	for _, c := range []struct {
		method, path string
		in           decisionBody
		field        string
	}{
		{"POST", list, decisionBody{}, "question"},
		{"POST", list, decisionBody{"question": " "}, "question"},
		{"POST", list, decisionBody{"question": long}, "question"},
		{"POST", list, decisionBody{"question": "x", "context": strings.Repeat("x", 20001)}, "context"},
		{"POST", list, decisionBody{"question": "x", "options": []decisionBody{{"title": "a"}, {"title": ""}}}, "options"},
		{"POST", list, decisionBody{"question": "x", "options": tooMany}, "options"},
		{"PATCH", path, decisionBody{"question": nil}, "question"},
		{"PATCH", path, decisionBody{"question": ""}, "question"},
		{"POST", path + "/options", decisionBody{"description": "x"}, "title"},
		{"POST", path + "/options", decisionBody{"title": long}, "title"},
		{"PATCH", decisionOptionPath(a), decisionBody{"title": nil}, "title"},
		{"PATCH", decisionOptionPath(a), decisionBody{"description": strings.Repeat("x", 20001)}, "description"},
		{"PATCH", decisionOptionPath(a), decisionBody{"price_cents": -1}, "price_cents"},
		{"PATCH", decisionOptionPath(a), decisionBody{"price_cents": maxCents + 1}, "price_cents"},
		{"POST", path + "/options", decisionBody{"title": "x", "price_cents": -5}, "price_cents"},
		{"POST", list, decisionBody{"question": "x", "options": []decisionBody{{"title": "a", "price_cents": -1}}}, "options"},
		{"PUT", path + "/options/order", decisionBody{}, "ids"},
		{"PUT", path + "/options/order", decisionBody{"ids": []int64{}}, "ids"},
		{"PUT", path + "/options/order", decisionBody{"ids": []int64{b}}, "ids"},
		{"PUT", path + "/options/order", decisionBody{"ids": []int64{b, b}}, "ids"},
		{"PUT", path + "/options/order", decisionBody{"ids": []int64{b, a, a}}, "ids"},
		{"PUT", path + "/options/order", decisionBody{"ids": []int64{b, other.Options[0].ID}}, "ids"},
	} {
		if e := olga.request(c.method, c.path, c.in, nil).fail(t, 422, "validation"); e.Fields[c.field] == "" || len(e.Fields) != 1 {
			t.Errorf("%s %s: fields %v, want %s", c.method, c.path, e.Fields, c.field)
		}
	}
	olga.post(list, `{"question":"x","options":"a"}`).fail(t, 400, "bad_request")
	olga.post(path+"/decide", `{"option_id":"1"}`).fail(t, 400, "bad_request")
	olga.patch(decisionOptionPath(a), `{"price_cents":"12"}`).fail(t, 400, "bad_request")
	olga.patch(decisionOptionPath(a), `{"price_cents":12.5}`).fail(t, 400, "bad_request")
	olga.get(fmt.Sprintf("/projects/%d/decisions?state=lost", p.ID)).fail(t, 400, "bad_request")
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM decisions`); n != 2 {
		t.Errorf("%d decisions stored, want 2", n)
	}

	for range store.MaxDecisionOptions - 2 {
		olga.post(path+"/options", decisionBody{"title": "x"}).ok(t, 200, nil)
	}
	olga.post(path+"/options", decisionBody{"title": "x"}).fail(t, 409, "conflict")
}

func TestDecisionPermissions(t *testing.T) {
	env := newTestEnv(t)
	owner, member, viewer, stranger := env.user("Olga"), env.user("Max"), env.user("Vera"), env.user("Sam")
	p := dbtest.Project(t, env.db, "BEE", owner.ID)
	dbtest.Member(t, env.db, p.ID, member.ID, "member")
	dbtest.Member(t, env.db, p.ID, viewer.ID, "viewer")
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	taskPath, projectPath := fmt.Sprintf("/tasks/%d/decisions", task), fmt.Sprintf("/projects/%d/decisions", p.ID)

	for _, m := range []struct {
		who         *testClient
		read, write bool
		code        string
		status      int
	}{
		{owner, true, true, "", 0},
		{member, true, true, "", 0},
		{viewer, true, false, "forbidden", 403},
		{stranger, false, false, "not_found", 404},
		{env.anonymous(), false, false, "unauthorized", 401},
	} {
		d := addDecision(t, owner, task, "Q?", "a", "b")
		path, a, b := decisionPath(d.ID), d.Options[0].ID, d.Options[1].ID
		check := func(allowed bool, status int, resp *testResponse) {
			t.Helper()
			if allowed {
				resp.ok(t, status, nil)
				return
			}
			e := resp.fail(t, m.status, m.code)
			if m.status != 404 {
				return
			}
			for _, prefix := range []string{"/decisions/", "/decision-options/"} {
				if strings.HasPrefix(resp.path, Prefix+prefix) &&
					e.Message != m.who.patch(prefix+"99999", decisionBody{}).fail(t, 404, "not_found").Message {
					t.Errorf("%s: the message gives away that it exists: %s", resp.path, e.Message)
				}
			}
		}
		check(m.read, 200, m.who.get(taskPath))
		check(m.read, 200, m.who.get(projectPath))
		check(m.write, 201, m.who.post(taskPath, decisionBody{"question": "y"}))
		check(m.write, 200, m.who.patch(path, decisionBody{"question": "y"}))
		check(m.write, 200, m.who.post(path+"/options", decisionBody{"title": "c"}))
		check(m.write, 200, m.who.patch(decisionOptionPath(a), decisionBody{"title": "d"}))
		check(m.write, 200, m.who.delete(decisionOptionPath(b)))
		check(m.write, 200, m.who.post(path+"/decide", decisionBody{"option_id": a}))
		check(m.write, 200, m.who.post(path+"/reopen", nil))
		if !m.write {
			check(false, 0, m.who.put(path+"/options/order", decisionBody{"ids": []int64{b, a}}))
		}
		check(m.write, 204, m.who.delete(path))
	}
	owner.get("/tasks/999/decisions").fail(t, 404, "not_found")
	owner.get("/projects/999/decisions").fail(t, 404, "not_found")
}

func TestDecisionActivityAndEvents(t *testing.T) {
	env := newTestEnv(t)
	olga, vera, sam := env.user("Olga"), env.user("Vera"), env.user("Sam")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	dbtest.Member(t, env.db, p.ID, vera.ID, "viewer")
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	tap, outside := vera.listen(), sam.listen()
	expect := func(open int) {
		t.Helper()
		if d := tap.expect(t, "task.detail_changed"); d["task_id"] != float64(task) || d["actor_id"] != float64(olga.ID) {
			t.Errorf("detail_changed: %v", d)
		}
		if got := tap.expect(t, "task.updated")["task"].(decisionBody)["open_decision_count"]; got != float64(open) {
			t.Errorf("open_decision_count %v, want %d", got, open)
		}
		tap.none(t)
	}

	d := addDecision(t, olga, task, "Floor?", "Tiles", "Vinyl")
	expect(1)
	path, tiles, vinyl := decisionPath(d.ID), d.Options[0].ID, d.Options[1].ID
	do := func(open int, method, path string, in any) {
		t.Helper()
		olga.request(method, path, in, nil).ok(t, 200, nil)
		expect(open)
	}
	do(1, "PATCH", path, decisionBody{"context": "x"})
	do(1, "PATCH", decisionOptionPath(tiles), decisionBody{"description": "x"})
	do(1, "PUT", path+"/options/order", decisionBody{"ids": []int64{vinyl, tiles}})
	do(0, "POST", path+"/decide", decisionBody{"option_id": tiles})
	do(0, "POST", path+"/decide", decisionBody{"option_id": tiles, "rationale": "y"}) // not logged
	do(0, "POST", path+"/decide", decisionBody{"option_id": vinyl})
	do(1, "POST", path+"/reopen", nil)
	do(1, "POST", path+"/options", decisionBody{"title": "Cork"})

	// Nothing changed or nothing allowed: no event, no activity, updated_at stays.
	var before, after store.Decision
	olga.patch(path, decisionBody{}).ok(t, 200, &before)
	olga.patch(path, decisionBody{"question": " Floor? ", "context": "x"}).ok(t, 200, nil)
	olga.patch(decisionOptionPath(tiles), decisionBody{"title": "Tiles"}).ok(t, 200, nil)
	olga.put(path+"/options/order", decisionBody{"ids": []int64{vinyl, tiles, before.Options[2].ID}}).ok(t, 200, nil)
	olga.post(path+"/reopen", nil).ok(t, 200, &after)
	if !before.UpdatedAt.Equal(after.UpdatedAt.Time) {
		t.Error("updated_at moved without a change")
	}
	olga.post(path+"/decide", decisionBody{"option_id": 999}).fail(t, 422, "validation")
	vera.delete(path).fail(t, 403, "forbidden")
	tap.none(t)

	olga.delete(path).ok(t, 204, nil)
	expect(0)
	outside.none(t)

	rows, err := env.db.Query(`SELECT kind, data FROM activity WHERE task_id = ? AND actor_id = ? ORDER BY id`, task, olga.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var kind, data string
		if err := rows.Scan(&kind, &data); err != nil {
			t.Fatal(err)
		}
		got = append(got, kind+" "+data)
	}
	want := []string{
		`decision_added {"question":"Floor?"}`,
		`decision_decided {"from":null,"question":"Floor?","to":"Tiles"}`,
		`decision_decided {"from":"Tiles","question":"Floor?","to":"Vinyl"}`,
		`decision_reopened {"from":"Vinyl","question":"Floor?","to":null}`,
		`decision_removed {"question":"Floor?"}`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("activity:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestProjectDecisions(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	q := dbtest.Project(t, env.db, "OTH", olga.ID)
	path := fmt.Sprintf("/projects/%d/decisions", p.ID)
	if got := strings.TrimSpace(olga.get(path).ok(t, 200, nil).Body.String()); got != "[]" {
		t.Errorf("empty: %s", got)
	}

	task := func(status int64, prio int, parent int64) int64 {
		return dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, StatusID: status, Priority: dbtest.Prio(prio), ParentID: parent})
	}
	// Created in an order that is not the todo order.
	done := task(p.Done, 3, 0)
	backlog := task(p.Idea, 3, 0)
	blocked := task(p.Ready, 3, 0)
	medium := task(p.Ready, 1, 0)
	parent := task(p.InProgress, 2, 0)
	child := task(p.Ready, 0, parent) // inherits high
	blocker := task(p.Idea, 0, 0)     // inherits urgent, and surfaces from the backlog
	dbtest.Dependency(t, env.db, blocked, blocker)

	addDecision(t, olga, done, "done")
	addDecision(t, olga, backlog, "backlog")
	addDecision(t, olga, blocked, "blocked")
	addDecision(t, olga, medium, "medium 1")
	addDecision(t, olga, child, "child")
	addDecision(t, olga, blocker, "blocker")
	addDecision(t, olga, medium, "medium 2")
	old := addDecision(t, olga, blocker, "decided first", "x")
	recent := addDecision(t, olga, backlog, "decided last", "x")
	addDecision(t, olga, dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: q.ID}), "elsewhere")
	decideFor(t, olga, recent, 0)
	decideFor(t, olga, old, 0)
	// Decided at clearly different times, against the order of creation.
	dbtest.Exec(t, env.db, `UPDATE decisions SET decided_at = '2027-01-01T00:00:00.000Z' WHERE id = ?`, old.ID)
	dbtest.Exec(t, env.db, `UPDATE decisions SET decided_at = '2027-01-02T00:00:00.000Z' WHERE id = ?`, recent.ID)

	open := []string{"blocker urgent", "child high", "medium 1 medium", "medium 2 medium", "blocked urgent", "backlog urgent", "done urgent"}
	decided := []string{"decided last urgent", "decided first urgent"}
	for query, want := range map[string][]string{
		"": open, "?state=open": open, "?state=decided": decided, "?state=all": append(append([]string{}, open...), decided...),
	} {
		var list []struct {
			Decision store.Decision
			Task     struct {
				ID    int64
				Count int `json:"open_decision_count"`
			}
			EffectivePriority string `json:"effective_priority"`
		}
		olga.get(path+query).ok(t, 200, &list)
		var got []string
		for _, e := range list {
			got = append(got, e.Decision.Question+" "+e.EffectivePriority)
			if e.Task.ID != e.Decision.TaskID || e.Task.Count == 0 || e.Decision.State == "decided" && len(e.Decision.Options) != 1 {
				t.Errorf("entry: %+v", e)
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q:\n%s\nwant:\n%s", query, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
