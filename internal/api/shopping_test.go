package api

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

type shoppingBody = map[string]any

func shoppingItemPath(id int64) string { return fmt.Sprintf("/shopping-items/%d", id) }

func addShoppingItem(t *testing.T, c *testClient, taskID int64, in shoppingBody) store.ShoppingItem {
	t.Helper()
	var item store.ShoppingItem
	c.post(fmt.Sprintf("/tasks/%d/shopping-items", taskID), in).ok(t, 201, &item)
	return item
}

func TestShoppingItemLifecycle(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	list := fmt.Sprintf("/tasks/%d/shopping-items", task)

	if got := strings.TrimSpace(olga.get(list).ok(t, 200, nil).Body.String()); got != "[]" {
		t.Errorf("empty list: %s", got)
	}

	// Minimal: the defaults, every key of the contract present.
	var raw shoppingBody
	olga.post(list, shoppingBody{"name": "  Screws ", "quantity": nil, "state": nil}).ok(t, 201, &raw)
	for key, want := range (shoppingBody{"name": "Screws", "url": nil, "vendor": nil, "quantity": 1.0, "unit_price_cents": nil,
		"total_cents": nil, "state": "open", "note": nil, "position": 1024.0, "bought_at": nil, "task_id": float64(task)}) {
		if got, ok := raw[key]; !ok || got != want {
			t.Errorf("%s = %v (present %v), want %v", key, got, ok, want)
		}
	}
	if raw["created_by"].(shoppingBody)["name"] != "Olga" || raw["created_at"] == nil || raw["updated_at"] == nil {
		t.Errorf("created: %v", raw)
	}

	// Full, with the vendor from the URL and the sum.
	item := addShoppingItem(t, olga, task, shoppingBody{"name": "Drill", "url": " https://www.amazon.de/dp/1 ", "quantity": 2,
		"unit_price_cents": 799, "note": "the *blue* one"})
	if *item.Vendor != "amazon.de" || *item.URL != "https://www.amazon.de/dp/1" || *item.TotalCents != 1598 || item.Position != 2048 {
		t.Errorf("item: %+v", item)
	}
	path := shoppingItemPath(item.ID)
	patch := func(in shoppingBody) store.ShoppingItem {
		t.Helper()
		var got store.ShoppingItem
		olga.patch(path, in).ok(t, 200, &got)
		return got
	}

	// The vendor follows the URL until it is set explicitly, and again after null.
	if got := patch(shoppingBody{"url": "https://obi.de/x"}); *got.Vendor != "obi.de" || got.Name != "Drill" || got.Quantity != 2 {
		t.Errorf("url changed: %+v", got)
	}
	patch(shoppingBody{"vendor": "OBI Beispielstadt"})
	if got := patch(shoppingBody{"url": "https://www.hornbach.de/x"}); *got.Vendor != "OBI Beispielstadt" {
		t.Errorf("explicit vendor lost: %v", *got.Vendor)
	}
	if got := patch(shoppingBody{"vendor": nil}); *got.Vendor != "hornbach.de" {
		t.Errorf("vendor after null: %v", *got.Vendor)
	}
	patch(shoppingBody{"vendor": "Hornbach.de"}) // same as derived: keeps following
	if got := patch(shoppingBody{"url": nil}); got.Vendor != nil || got.URL != nil {
		t.Errorf("no url: %+v", got)
	}

	// States and bought_at.
	bought := patch(shoppingBody{"state": "bought"})
	if bought.BoughtAt == nil {
		t.Fatal("bought_at not set")
	}
	if again := patch(shoppingBody{"state": "bought", "quantity": 3}); !again.BoughtAt.Equal(bought.BoughtAt.Time) || *again.TotalCents != 2397 {
		t.Errorf("bought again: %+v", again)
	}
	if got := patch(shoppingBody{"state": "open", "unit_price_cents": nil, "note": ""}); got.BoughtAt != nil || got.TotalCents != nil || got.Note != nil {
		t.Errorf("reopened: %+v", got)
	}
	if got := addShoppingItem(t, olga, task, shoppingBody{"name": "Glue", "state": "bought"}); got.BoughtAt == nil {
		t.Error("created as bought without bought_at")
	}

	olga.delete(path).ok(t, 204, nil)
	olga.delete(path).fail(t, 404, "not_found")
	olga.patch(path, shoppingBody{"name": "x"}).fail(t, 404, "not_found")
	var items []store.ShoppingItem
	olga.get(list).ok(t, 200, &items)
	if len(items) != 2 {
		t.Errorf("items: %+v", items)
	}
}

func TestShoppingItemValidation(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	list := fmt.Sprintf("/tasks/%d/shopping-items", task)
	item := addShoppingItem(t, olga, task, shoppingBody{"name": "Tiles", "quantity": 10, "unit_price_cents": 100})

	for _, c := range []struct {
		field string
		value any
	}{
		{"name", ""}, {"name", "   "}, {"name", nil}, {"name", strings.Repeat("ä", 301)},
		{"url", "javascript:alert(1)"}, {"url", "ftp://example.org/x"}, {"url", "www.amazon.de/dp/1"}, {"url", "https://"},
		{"url", "//amazon.de/x"}, {"url", "data:text/html,x"}, {"url", "https://a.de/" + strings.Repeat("x", 4096)},
		{"vendor", strings.Repeat("x", 101)}, {"note", strings.Repeat("x", 20001)},
		{"quantity", 0}, {"quantity", -1}, {"quantity", 1_000_001}, {"quantity", int64(1) << 62},
		{"unit_price_cents", -1}, {"unit_price_cents", int64(math.MaxInt64)}, {"unit_price_cents", int64(100_000_000_001)},
		{"state", "sold"}, {"state", ""},
	} {
		in := shoppingBody{"name": "x", c.field: c.value}
		if e := olga.post(list, in).fail(t, 422, "validation"); e.Fields[c.field] == "" || len(e.Fields) != 1 {
			t.Errorf("create %s=%v: fields %v", c.field, c.value, e.Fields)
		}
		if e := olga.patch(shoppingItemPath(item.ID), shoppingBody{c.field: c.value}).fail(t, 422, "validation"); e.Fields[c.field] == "" {
			t.Errorf("patch %s=%v: fields %v", c.field, c.value, e.Fields)
		}
	}
	for _, field := range []string{"quantity", "state"} { // null has no meaning on an existing item
		olga.patch(shoppingItemPath(item.ID), shoppingBody{field: nil}).fail(t, 422, "validation")
	}
	for _, raw := range []string{`{"name":"x","quantity":1.5}`, `{"name":"x","unit_price_cents":7.99}`,
		`{"name":"x","unit_price_cents":99999999999999999999}`, `{"name":"x","quantity":"2"}`, ``, `[`} {
		olga.post(list, raw).fail(t, 400, "bad_request")
	}

	// The limit is on the line total, also when only one factor changes.
	olga.patch(shoppingItemPath(item.ID), shoppingBody{"unit_price_cents": int64(10_000_000_000)}).ok(t, 200, nil)
	olga.patch(shoppingItemPath(item.ID), shoppingBody{"quantity": 11}).fail(t, 422, "validation")
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM shopping_items`); n != 1 {
		t.Errorf("%d items stored, want 1", n)
	}
}

func TestShoppingMove(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	other := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	a := addShoppingItem(t, olga, task, shoppingBody{"name": "a"}).ID
	b := addShoppingItem(t, olga, task, shoppingBody{"name": "b"}).ID
	c := addShoppingItem(t, olga, task, shoppingBody{"name": "c"}).ID
	foreign := addShoppingItem(t, olga, other, shoppingBody{"name": "z"}).ID

	order := func() string {
		var items []store.ShoppingItem
		olga.get(fmt.Sprintf("/tasks/%d/shopping-items", task)).ok(t, 200, &items)
		var names string
		for i, item := range items {
			names += item.Name
			if i > 0 && item.Position <= items[i-1].Position {
				t.Errorf("positions not ascending: %+v", items)
			}
		}
		return names
	}
	for _, step := range []struct {
		id     int64
		before any
		want   string
	}{{c, a, "cab"}, {c, nil, "abc"}, {a, c, "bac"}, {a, a, "bac"}, {a, nil, "bca"}, {a, nil, "bca"}, {a, b, "abc"}} {
		var moved store.ShoppingItem
		olga.post(shoppingItemPath(step.id)+"/move", shoppingBody{"before_id": step.before}).ok(t, 200, &moved)
		if got := order(); got != step.want || moved.ID != step.id {
			t.Errorf("move %d before %v: %s, want %s", step.id, step.before, got, step.want)
		}
	}
	for _, in := range []shoppingBody{{"before_id": foreign}, {"before_id": 999}, {}} {
		if e := olga.post(shoppingItemPath(a)+"/move", in).fail(t, 422, "validation"); e.Fields["before_id"] == "" {
			t.Errorf("fields: %v", e.Fields)
		}
	}
	if got := order(); got != "abc" {
		t.Errorf("after failed moves: %s", got)
	}
}

func TestShoppingPermissions(t *testing.T) {
	env := newTestEnv(t)
	owner, member, viewer, stranger := env.user("Olga"), env.user("Max"), env.user("Vera"), env.user("Sam")
	p := dbtest.Project(t, env.db, "BEE", owner.ID)
	dbtest.Member(t, env.db, p.ID, member.ID, "member")
	dbtest.Member(t, env.db, p.ID, viewer.ID, "viewer")
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	taskPath, projectPath := fmt.Sprintf("/tasks/%d/shopping-items", task), fmt.Sprintf("/projects/%d/shopping", p.ID)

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
		item := addShoppingItem(t, owner, task, shoppingBody{"name": "x"})
		path := shoppingItemPath(item.ID)
		check := func(allowed bool, status int, resp *testResponse) {
			t.Helper()
			if allowed {
				resp.ok(t, status, nil)
				return
			}
			e := resp.fail(t, m.status, m.code)
			if m.status == 404 && strings.HasPrefix(resp.path, Prefix+"/shopping-items/") &&
				e.Message != m.who.patch("/shopping-items/99999", shoppingBody{}).fail(t, 404, "not_found").Message {
				t.Errorf("%s: the message gives away that the item exists: %s", m.who.Name, e.Message)
			}
		}
		check(m.read, 200, m.who.get(taskPath))
		check(m.read, 200, m.who.get(projectPath))
		check(m.write, 201, m.who.post(taskPath, shoppingBody{"name": "y"}))
		check(m.write, 200, m.who.patch(path, shoppingBody{"name": "y"}))
		check(m.write, 200, m.who.post(path+"/move", shoppingBody{"before_id": nil}))
		check(m.write, 204, m.who.delete(path))
	}
	owner.get("/tasks/999/shopping-items").fail(t, 404, "not_found")
	owner.get("/projects/999/shopping").fail(t, 404, "not_found")
}

func TestShoppingActivityAndEvents(t *testing.T) {
	env := newTestEnv(t)
	olga, vera, sam := env.user("Olga"), env.user("Vera"), env.user("Sam")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	dbtest.Member(t, env.db, p.ID, vera.ID, "viewer")
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	tap, outside := vera.listen(), sam.listen()

	expect := func(count int, cents float64) {
		t.Helper()
		if d := tap.expect(t, "task.detail_changed"); d["task_id"] != float64(task) || d["actor_id"] != float64(olga.ID) {
			t.Errorf("detail_changed: %v", d)
		}
		summary := tap.expect(t, "task.updated")["task"].(shoppingBody)
		if summary["shopping_open_count"] != float64(count) || summary["shopping_open_cents"] != cents {
			t.Errorf("summary: count %v cents %v, want %d %v", summary["shopping_open_count"], summary["shopping_open_cents"], count, cents)
		}
		tap.none(t)
	}
	item := addShoppingItem(t, olga, task, shoppingBody{"name": "Paint", "url": "https://www.obi.de/1", "quantity": 2, "unit_price_cents": 1500})
	path := shoppingItemPath(item.ID)
	expect(1, 3000)
	olga.patch(path, shoppingBody{"state": "ordered", "unit_price_cents": 1400}).ok(t, 200, nil)
	expect(0, 0) // ordered no longer counts as open
	olga.patch(path, shoppingBody{"state": "open", "note": "matt", "vendor": "OBI"}).ok(t, 200, nil)
	expect(1, 2800)
	olga.post(path+"/move", shoppingBody{"before_id": nil}).ok(t, 200, nil)
	expect(1, 2800)

	// Nothing changed or nothing allowed: no event, no activity, updated_at stays.
	var before, after store.ShoppingItem
	olga.patch(path, shoppingBody{}).ok(t, 200, &before)
	olga.patch(path, shoppingBody{"name": "Paint", "quantity": 2, "vendor": "OBI"}).ok(t, 200, &after)
	if !before.UpdatedAt.Equal(after.UpdatedAt.Time) {
		t.Error("updated_at moved without a change")
	}
	olga.patch(path, shoppingBody{"quantity": 0}).fail(t, 422, "validation")
	vera.delete(path).fail(t, 403, "forbidden")
	tap.none(t)

	olga.delete(path).ok(t, 204, nil)
	expect(0, 0)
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
		`shopping_item_added {"name":"Paint"}`,
		`shopping_item_changed {"changes":[{"field":"state","from":"open","to":"ordered"},{"field":"unit_price_cents","from":1500,"to":1400}],"name":"Paint"}`,
		`shopping_item_changed {"changes":[{"field":"state","from":"ordered","to":"open"},{"field":"vendor","from":"obi.de","to":"OBI"},{"field":"note","from":null,"to":null}],"name":"Paint"}`,
		`shopping_item_removed {"name":"Paint"}`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("activity:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestShoppingOverview(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	q := dbtest.Project(t, env.db, "OTH", olga.ID)
	dbtest.Exec(t, env.db, `UPDATE projects SET currency = 'CHF' WHERE id = ?`, p.ID)
	path := fmt.Sprintf("/projects/%d/shopping", p.ID)

	if got := strings.TrimSpace(olga.get(path).ok(t, 200, nil).Body.String()); got != `{"currency":"CHF","totals":{"open_cents":0,"ordered_cents":0,"bought_cents":0,"open_unpriced_count":0,"next_cents":0},"groups":[]}` {
		t.Errorf("empty overview: %s", got)
	}

	task := func(title string, status int64, prio int, parent int64) int64 {
		return dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: title, StatusID: status, Priority: dbtest.Prio(prio), ParentID: parent})
	}
	buy := func(taskID int64, state string, quantity int, cents any) {
		addShoppingItem(t, olga, taskID, shoppingBody{"name": state, "state": state, "quantity": quantity, "unit_price_cents": cents})
	}
	done := task("done", p.Done, 3, 0)
	backlog := task("backlog", p.Idea, 3, 0)
	blocked := task("blocked", p.Ready, 3, 0)
	blocker := task("blocker", p.Ready, 0, 0)
	dbtest.Dependency(t, env.db, blocked, blocker)
	childOfBlocked := task("child of blocked", p.Ready, 2, blocked)
	parent := task("parent", p.InProgress, 1, 0)
	child := task("child", p.Ready, 2, parent)
	childOfBacklog := task("child of backlog", p.Ready, 2, backlog)
	first := task("first", p.InProgress, 2, 0)
	task("without items", p.Ready, 3, 0)

	buy(done, "open", 1, 10)
	buy(done, "bought", 2, 500)
	buy(backlog, "open", 1, 100)
	buy(blocked, "open", 1, 1000)
	buy(childOfBlocked, "ordered", 3, 70)
	buy(blocker, "open", 2, 10000)
	buy(blocker, "open", 5, nil)
	buy(blocker, "ordered", 1, 4000)
	buy(child, "open", 1, 5)
	buy(childOfBacklog, "bought", 1, nil)
	buy(first, "bought", 1, 30)
	elsewhere := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: q.ID, StatusID: q.Ready})
	buy(elsewhere, "open", 1, 77777)

	type overview struct {
		Currency string
		Totals   map[string]int64
		Groups   []struct {
			Task, Parent      *struct{ ID int64 }
			EffectivePriority string `json:"effective_priority"`
			Next              bool
			Items             []store.ShoppingItem
			OpenCents         int64 `json:"open_cents"`
		}
	}
	describe := func(o overview) (out []string) {
		for _, g := range o.Groups {
			var parentID int64
			if g.Parent != nil {
				parentID = g.Parent.ID
			}
			states := ""
			for _, i := range g.Items {
				states += i.State[:2]
			}
			out = append(out, fmt.Sprintf("%d<%d %s next=%v %s %d", g.Task.ID, parentID, g.EffectivePriority, g.Next, states, g.OpenCents))
		}
		return out
	}
	line := func(id, parentID int64, prio string, next bool, states string, cents int) string {
		return fmt.Sprintf("%d<%d %s next=%v %s %d", id, parentID, prio, next, states, cents)
	}
	totals := map[string]int64{"open_cents": 21115, "ordered_cents": 4210, "bought_cents": 1030, "open_unpriced_count": 1, "next_cents": 20005}
	check := func(query string, want []string) {
		t.Helper()
		var got overview
		olga.get(path+query).ok(t, 200, &got)
		if lines := describe(got); !reflect.DeepEqual(lines, want) {
			t.Errorf("groups%s:\n%s\nwant:\n%s", query, strings.Join(lines, "\n"), strings.Join(want, "\n"))
		}
		if !reflect.DeepEqual(got.Totals, totals) { // the filter does not touch the sums
			t.Errorf("totals%s: %v, want %v", query, got.Totals, totals)
		}
	}
	check("", []string{
		line(blocker, 0, "urgent", true, "opopor", 20000), // inherited from the blocked task
		line(first, 0, "high", true, "bo", 0),
		line(child, parent, "high", true, "op", 5),
		line(blocked, 0, "urgent", false, "op", 1000),
		line(childOfBlocked, blocked, "urgent", false, "or", 0),
		line(childOfBacklog, backlog, "urgent", false, "bo", 0),
		line(backlog, 0, "urgent", false, "op", 100),
		line(done, 0, "urgent", false, "opbo", 10),
	})
	check("?state=ordered", []string{
		line(blocker, 0, "urgent", true, "or", 20000),
		line(childOfBlocked, blocked, "urgent", false, "or", 0),
	})
	check("?state=open,ordered", []string{
		line(blocker, 0, "urgent", true, "opopor", 20000),
		line(child, parent, "high", true, "op", 5),
		line(blocked, 0, "urgent", false, "op", 1000),
		line(childOfBlocked, blocked, "urgent", false, "or", 0),
		line(backlog, 0, "urgent", false, "op", 100),
		line(done, 0, "urgent", false, "op", 10),
	})
	olga.get(path+"?state=open,lost").fail(t, 400, "bad_request")

	// The full objects are in there.
	var raw struct{ Groups []map[string]json.RawMessage }
	olga.get(path).ok(t, 200, &raw)
	if s := string(raw.Groups[2]["task"]); !strings.Contains(s, `"shopping_open_cents":5`) || !strings.Contains(s, `"ref":"BEE-7"`) {
		t.Errorf("task: %s", s)
	}
}

// The groups follow the todo view of the same project, and next_cents follows the groups.
func TestShoppingOverviewFollowsTodo(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)

	names := map[int64]string{}
	cents := int64(1)
	task := func(title string, status int64, prio int, parent int64) int64 {
		id := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: title, StatusID: status, Priority: dbtest.Prio(prio), ParentID: parent})
		names[id] = title
		addShoppingItem(t, olga, id, shoppingBody{"name": title, "unit_price_cents": cents})
		cents *= 10 // so a sum tells which tasks are in it
		return id
	}
	task("plain", p.Ready, 1, 0)                   // 1
	party := task("party", p.Ready, 3, 0)          // 10
	prep := task("prep", p.Ready, 0, 0)            // 100: inherits urgent
	wall := task("wall", p.Ready, 2, 0)            // 1000
	permit := task("permit", p.Idea, 0, 0)         // 10000: a backlog task that surfaces
	task("someday", p.Idea, 3, 0)                  // 100000: stays in the backlog
	kitchen := task("kitchen", p.InProgress, 2, 0) // 1000000: replaced by its subtask in the todo view
	task("tiles", p.Ready, 0, kitchen)             // 10000000
	dbtest.Dependency(t, env.db, party, prep)
	dbtest.Dependency(t, env.db, wall, permit)

	type entry struct {
		Task              struct{ ID int64 }
		EffectivePriority string `json:"effective_priority"`
		Next              bool
	}
	line := func(e entry, next bool) string {
		return fmt.Sprintf("%s %s next=%v", names[e.Task.ID], e.EffectivePriority, next)
	}
	check := func(nextCents int64, want ...string) {
		t.Helper()
		var view struct{ Next, Blocked []entry }
		olga.get(fmt.Sprintf("/projects/%d/todo", p.ID)).ok(t, 200, &view)
		var inTodo []string
		listed := map[int64]bool{}
		for _, e := range view.Next {
			inTodo = append(inTodo, line(e, true))
			listed[e.Task.ID] = true
		}
		for _, e := range view.Blocked {
			inTodo = append(inTodo, line(e, false))
			listed[e.Task.ID] = true
		}

		var shopping struct {
			Totals struct {
				NextCents int64 `json:"next_cents"`
			}
			Groups []entry
		}
		olga.get(fmt.Sprintf("/projects/%d/shopping", p.ID)).ok(t, 200, &shopping)
		var all, both []string
		for _, g := range shopping.Groups {
			all = append(all, line(g, g.Next))
			if listed[g.Task.ID] {
				both = append(both, line(g, g.Next))
			}
		}
		if !reflect.DeepEqual(both, inTodo) {
			t.Errorf("shopping order:\n%s\ntodo order:\n%s", strings.Join(both, "\n"), strings.Join(inTodo, "\n"))
		}
		if !reflect.DeepEqual(all, want) {
			t.Errorf("groups:\n%s\nwant:\n%s", strings.Join(all, "\n"), strings.Join(want, "\n"))
		}
		if shopping.Totals.NextCents != nextCents {
			t.Errorf("next_cents = %d, want %d", shopping.Totals.NextCents, nextCents)
		}
	}

	check(11010101,
		"prep urgent next=true",
		"kitchen high next=true", // not in the todo view, but at its own place
		"tiles high next=true",
		"permit high next=true",
		"plain medium next=true",
		"party urgent next=false",
		"wall high next=false",
		"someday urgent next=false")

	// With the blocker done, the blocked task is next and its items count.
	dbtest.Exec(t, env.db, `UPDATE tasks SET status_id = ?, completed_at = created_at WHERE id = ?`, p.Done, prep)
	check(11010011,
		"party urgent next=true",
		"kitchen high next=true",
		"tiles high next=true",
		"permit high next=true",
		"plain medium next=true",
		"wall high next=false",
		"someday urgent next=false",
		"prep low next=false")
}
