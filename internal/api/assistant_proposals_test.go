package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

// propose scripts one proposal and asks for it.
func (r *assistantRig) propose(t *testing.T, c *testClient, conv, summary string, ops ...string) []assistant.Event {
	t.Helper()
	r.script(calls("Vorschlag", call("propose_changes", `{"summary":`+quote(summary)+`,"operations":[`+strings.Join(ops, ",")+`]}`)), says("result:", "Siehe Karte."))
	return c.ask(t, conv, "Vorschlag bitte", nil)
}

func (c *testClient) proposalAction(t *testing.T, conv, id, action string, status int) *assistant.Proposal {
	t.Helper()
	res := c.post("/assistant/conversations/"+conv+"/proposals/"+id+"/"+action, nil)
	if res.Code != status {
		t.Fatalf("%s %s: %d %s", action, id, res.Code, res.Body.String())
	}
	var p assistant.Proposal
	if status == 200 {
		res.ok(t, 200, &p)
	} else {
		var out struct {
			Proposal assistant.Proposal `json:"proposal"`
		}
		_ = json.Unmarshal(res.Body.Bytes(), &out)
		p = out.Proposal
	}
	return &p
}

const bathBatch = `{"op":"create_task","project":"BAD","as":"t1","title":"Dusche einbauen","description":"Bodengleich, mit Glaswand.","priority":"high","status":"Ready"},
	{"op":"create_task","parent":"t1","as":"t2","title":"Abdichten","assignee":"Pia","due_date":"2027-02-01"},
	{"op":"create_task","parent":"t1","as":"t3","title":"Glaswand montieren","assignees":["me","Pia"]},
	{"op":"add_dependency","task":"t3","blocked_by":"t2"},
	{"op":"add_shopping_item","task":"t2","name":"Dichtschlämme","quantity":2,"unit_price":24.9,"url":"https://example.org/dicht"},
	{"op":"add_decision","task":"t1","question":"Welche Duschrinne?","options":[{"title":"Edelstahl","price":189},{"title":"Befliesbar","description":"unsichtbar"}]},
	{"op":"add_booking","task":"BAD-2","provider":"Fliesen Krause","state":"requested","quote":1850,"appointment_start":"2027-01-18","appointment_start_time":"14:00","appointment_end_time":"16:00","note":"Angebot angefragt"},
	{"op":"add_comment","task":"BAD-2","body":"Der Fliesenleger kommt am 18."},
	{"op":"update_task","task":"BAD-3","priority":"high","due_date":"2027-01-25","description":"Nach dem Fliesen."}`

// A proposal is one card derived from what will be written; nothing is written before the
// person applies it; applying goes through the API as that person; undo takes all of it back.
func TestAssistantProposalApplyAndUndo(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	h.olga.post("/contractors", map[string]any{"name": "Fliesen Krause", "trade": "Fliesenleger"}).ok(t, 201, nil)
	conv := h.olga.conversation(t)
	counts := func() string {
		var parts []string
		for _, table := range []string{"tasks", "task_dependencies", "shopping_items", "decisions", "commissions", "comments", "activity", "notifications"} {
			parts = append(parts, table+"="+itoa(int64(dbtest.Count(t, r.db, `SELECT count(*) FROM `+table))))
		}
		return strings.Join(parts, " ")
	}
	before := counts()
	evs := r.propose(t, h.olga, conv, "Dusche planen", bathBatch)
	p := lastProposal(evs)
	if p.State != assistant.Proposed || p.ID != "p1" || p.Summary != "Dusche planen" || len(p.Items) != 9 {
		t.Fatalf("proposal %+v (%s)", p, toolEvent(evs, "propose_changes").Error)
	}
	if counts() != before {
		t.Fatalf("a proposal wrote something before it was applied: %s, was %s", counts(), before)
	}
	// the card says what will be written, in words
	it := p.Items
	if it[0].Op != "create_task" || it[0].Title != "Dusche einbauen" || it[0].Project != "BAD" || len(it[0].Texts) != 1 || it[0].Texts[0].New != "Bodengleich, mit Glaswand." {
		t.Errorf("item 1 %+v", it[0])
	}
	if it[1].Target == nil || it[1].Target.Title != "Dusche einbauen" || !hasField(it[1], "assignee", nil, []string{"Pia"}) || !hasField(it[1], "due_date", nil, "2027-02-01") {
		t.Errorf("item 2 %+v", it[1])
	}
	if !hasField(it[2], "assignee", nil, []string{"Olga", "Pia"}) || !hasField(it[4], "unit_price_cents", nil, float64(2490)) || !hasField(it[6], "provider", nil, "Fliesen Krause") ||
		!hasField(it[6], "appointment_start_time", nil, "14:00") || !hasField(it[6], "appointment_end_time", nil, "16:00") ||
		it[6].Target.Ref != "BAD-2" || it[6].Target.Title != "Bad renovieren: Fliesen legen" {
		t.Errorf("items %+v %+v %+v", it[2], it[4], it[6])
	}
	if !hasField(it[8], "priority", "medium", "high") || !hasField(it[8], "due_date", nil, "2027-01-25") || it[8].Texts[0].Old != "" || it[8].Texts[0].New != "Nach dem Fliesen." {
		t.Errorf("item 9 %+v", it[8])
	}
	if !strings.Contains(r.sent(), "It is NOT applied yet") {
		t.Error("the model was not told that the proposal waits")
	}

	tap := h.pia.listen()
	p = h.olga.proposalAction(t, conv, "p1", "apply", 200)
	if p.State != assistant.Applied || p.Auto || p.Items[0].Result == nil || p.Items[0].Result.Ref != "BAD-4" || p.Items[1].Result.Title != "Dusche einbauen: Abdichten" || p.Items[8].State != "applied" {
		t.Fatalf("applied %+v", p)
	}
	if got := counts(); got == before || !strings.Contains(got, "tasks=6 task_dependencies=2 shopping_items=1 decisions=1 commissions=1 comments=1") {
		t.Errorf("after apply: %s", got)
	}
	// as if Olga had done it: live events, a notification for the new assignee, the watch, and
	// the activity marked as proposed by the assistant
	types := strings.Join(tap.all(), " ")
	for _, want := range []string{"task.created", "task.updated", "task.detail_changed", "notification.created"} {
		if !strings.Contains(types, want) {
			t.Errorf("Pia got no %s: %s", want, types)
		}
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM notifications WHERE user_id = ? AND kind = 'assigned' AND actor_id = ?`, h.pia.ID, h.olga.ID); n != 2 {
		t.Errorf("%d assigned notifications for Pia", n)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM task_watches WHERE user_id = ? AND reason = 'assigned' AND task_id = 5`, h.pia.ID); n != 1 {
		t.Error("Pia does not watch the task she was assigned")
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM activity WHERE actor_id <> ? OR json_extract(data, '$.via') IS NOT 'assistant'`, h.olga.ID); n != 0 {
		t.Errorf("%d activity rows are not Olga's or not marked", n)
	}
	var acts []store.Activity
	h.olga.get("/tasks/3/activity").ok(t, 200, &acts)
	if len(acts) == 0 || !strings.Contains(string(acts[0].Data), `"via":"assistant"`) {
		t.Errorf("activity of BAD-3: %+v", acts)
	}
	// a second click does nothing
	h.olga.post("/assistant/conversations/"+conv+"/proposals/p1/apply", nil).fail(t, 409, "state")
	h.olga.post("/assistant/conversations/"+conv+"/proposals/p1/discard", nil).fail(t, 409, "state")

	// what Olga does by hand afterwards is not marked
	h.olga.patch("/tasks/1", map[string]any{"priority": "low"}).ok(t, 200, nil)
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM activity WHERE task_id = 1 AND json_extract(data, '$.via') IS NOT NULL`); n != 0 {
		t.Error("an ordinary change is marked as the assistant's")
	}

	p = h.olga.proposalAction(t, conv, "p1", "undo", 200)
	if p.State != assistant.Undone || p.Error != "" {
		t.Fatalf("undone %+v", p)
	}
	for i, item := range p.Items {
		if item.State != "undone" {
			t.Errorf("item %d: %s (%s)", i+1, item.State, item.Note)
		}
	}
	if got := counts(); !strings.Contains(got, "tasks=3 task_dependencies=1 shopping_items=0 decisions=0 commissions=0 comments=0") {
		t.Errorf("after undo: %s", got)
	}
	var task store.Task
	h.olga.get("/tasks/3").ok(t, 200, &task)
	if task.Priority.String() != "medium" || task.DueDate != nil || task.Description != "" {
		t.Errorf("BAD-3 after undo: %s %v %q", task.Priority, task.DueDate, task.Description)
	}
	h.olga.post("/assistant/conversations/"+conv+"/proposals/p1/undo", nil).fail(t, 409, "state")

	// the model hears what the person did, with the next message
	r.script(says("weiter", "Ok."))
	h.olga.ask(t, conv, "weiter", nil)
	if sent := r.sent(); !strings.Contains(sent, "the person applied proposal p1 (it made BAD-4, BAD-5, BAD-6)") || !strings.Contains(sent, "the person undid proposal p1: everything it changed is as it was before") {
		t.Error("the model was not told about apply and undo")
	}

	// the card and its state survive a restart
	r.api.assist.Close()
	r.api.assist = r.api.newAssistant()
	var detail conversationDetail
	h.olga.get("/assistant/conversations/"+conv).ok(t, 200, &detail)
	if len(detail.Proposals) != 1 || detail.Proposals[0].State != assistant.Undone || len(detail.Proposals[0].Items) != 9 {
		t.Errorf("after a restart: %+v", detail.Proposals)
	}
}

func hasField(it assistant.Item, field string, from, to any) bool {
	for _, f := range it.Fields {
		if f.Field == field && sameJSON(f.From, from) && sameJSON(f.To, to) {
			return true
		}
	}
	return false
}

// Undo restores what nobody changed since and says what it left.
func TestAssistantUndoKeepsWhatOthersChanged(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	r.propose(t, h.olga, conv, "Planen",
		`{"op":"create_task","project":"BAD","as":"a","title":"Silikon"}`,
		`{"op":"create_task","project":"BAD","as":"b","title":"Spiegel"}`,
		`{"op":"add_shopping_item","task":"BAD-2","name":"Kleber"}`,
		`{"op":"add_shopping_item","task":"BAD-2","name":"Kreuze"}`,
		`{"op":"add_comment","task":"BAD-2","body":"erst grundieren"}`,
		`{"op":"update_task","task":"BAD-3","priority":"high","title":"Fugen ziehen und abwischen"}`,
		`{"op":"add_dependency","task":"BAD-1","blocked_by":"a"}`)
	h.olga.proposalAction(t, conv, "p1", "apply", 200)

	// Pia works on some of it meanwhile
	h.pia.post("/tasks/4/comments", map[string]any{"body": "Welche Farbe?"}).ok(t, 201, nil) // on the new task Silikon
	h.pia.patch("/shopping-items/1", map[string]any{"state": "bought"}).ok(t, 200, nil)
	h.pia.patch("/tasks/3", map[string]any{"priority": "urgent"}).ok(t, 200, nil)

	p := h.olga.proposalAction(t, conv, "p1", "undo", 200)
	want := []string{"kept", "undone", "kept", "undone", "undone", "kept", "undone"}
	for i, item := range p.Items {
		if item.State != want[i] {
			t.Errorf("item %d (%s): %s, want %s (%s)", i+1, item.Op, item.State, want[i], item.Note)
		}
	}
	if p.State != assistant.Undone || !strings.Contains(p.Error, "not taken back: operation 1 (it was changed since)") || !strings.Contains(p.Error, "operation 6 (changed again since: priority)") {
		t.Errorf("proposal %+v", p)
	}
	var task store.Task
	h.olga.get("/tasks/4").ok(t, 200, &task) // Silikon stays, with Pia's comment
	h.olga.get("/tasks/5").fail(t, 404, "not_found")
	h.olga.get("/tasks/3").ok(t, 200, &task)
	if task.Title != "Fugen ziehen" || task.Priority.String() != "urgent" {
		t.Errorf("BAD-3: %q %s (the title goes back, Pia's priority stays)", task.Title, task.Priority)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM shopping_items`); n != 1 {
		t.Errorf("%d shopping items (the bought one stays)", n)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM comments WHERE body = 'erst grundieren'`); n != 0 {
		t.Error("the comment stayed")
	}
}

// A task that got subtasks since its status was changed by a proposal: undo leaves the status to them.
func TestAssistantUndoLeavesStatusToSubtasks(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	garden := dbtest.Task(t, r.db, dbtest.TaskSpec{ProjectID: h.p.ID, Title: "Garten", StatusID: h.p.Idea})
	conv := h.olga.conversation(t)
	r.propose(t, h.olga, conv, "Anfangen", `{"op":"update_task","task":"BAD-4","status":"Ready","title":"Hof"}`,
		`{"op":"create_task","project":"BAD","parent":"BAD-4","title":"Hecke"}`)
	h.olga.proposalAction(t, conv, "p1", "apply", 200)
	h.pia.post("/projects/1/tasks", map[string]any{"title": "Beet", "parent_id": garden, "status_id": h.p.Ready}).ok(t, 201, nil)
	p := h.olga.proposalAction(t, conv, "p1", "undo", 200)
	if it := p.Items[0]; it.State != "kept" || it.Note != "the status follows from the task's subtasks now" {
		t.Errorf("item: %+v", it)
	}
	var task store.Task
	h.olga.get(taskPath(garden)).ok(t, 200, &task)
	if task.Title != "Garten" || task.StatusID != h.p.Ready || len(task.Subtasks) != 1 {
		t.Errorf("task: %q %d", task.Title, task.StatusID)
	}
	// In one batch: once the task gets a subtask, its status is not to be set.
	h.olga.delete(taskPath(task.Subtasks[0].ID)).ok(t, 204, nil)
	evs := r.propose(t, h.olga, conv, "Test", `{"op":"create_task","project":"BAD","parent":"BAD-4","title":"Zaun"}`, `{"op":"update_task","task":"BAD-4","done":true}`)
	if e := toolEvent(evs, "propose_changes"); !e.Failed || !strings.Contains(e.Error, "BAD-4 has subtasks") {
		t.Errorf("status of a task that gets a subtask: %q", e.Error)
	}
}

// A repetition is set on an open task; with the task done in the same card, both can be undone (item 98).
func TestAssistantRepeat(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	filter := dbtest.Task(t, r.db, dbtest.TaskSpec{ProjectID: h.p.ID, Title: "Filter", StatusID: h.p.Ready})
	dbtest.Task(t, r.db, dbtest.TaskSpec{ProjectID: h.p.ID, Title: "Alt", StatusID: h.p.Done})
	conv := h.olga.conversation(t)
	for op, want := range map[string]string{
		`{"op":"update_task","task":"BAD-4","repeat":"month","done":true}`:                  "not in one operation with done",
		`{"op":"update_task","task":"BAD-5","repeat":"month"}`:                              "BAD-5 is done already",
		`{"op":"update_task","task":"BAD-2","repeat":"month"}`:                              "a subtask cannot repeat",
		`{"op":"create_task","project":"BAD","parent":"BAD-1","title":"x","repeat":"week"}`: "a subtask cannot repeat",
		`{"op":"create_task","project":"BAD","title":"x","repeat":"day"}`:                   "repeat",
		`{"op":"update_task","task":"BAD-4","repeat":"never"}`:                              "nothing to change",
	} {
		if e := toolEvent(r.propose(t, h.olga, conv, "Test", op), "propose_changes"); !e.Failed || !strings.Contains(e.Error, want) {
			t.Errorf("%s: %q", op, e.Error)
		}
	}
	r.propose(t, h.olga, conv, "Filter", `{"op":"update_task","task":"BAD-4","repeat":"3_months"}`, `{"op":"update_task","task":"BAD-4","done":true}`)
	h.olga.proposalAction(t, conv, "p1", "apply", 200)
	var task store.Task
	h.olga.get(taskPath(filter)).ok(t, 200, &task)
	if task.RepeatNext == nil || task.Repeat != nil {
		t.Fatalf("applied: %+v", task)
	}
	next := task.RepeatNext.ID
	p := h.olga.proposalAction(t, conv, "p1", "undo", 200)
	task = store.Task{}
	h.olga.get(taskPath(filter)).ok(t, 200, &task)
	if p.Items[0].State != "undone" || p.Items[1].State != "undone" || task.StatusID != h.p.Ready || task.Repeat != nil || task.RepeatNext != nil {
		t.Errorf("undone: %+v, %+v", p.Items, task)
	}
	h.olga.get(taskPath(next)).fail(t, 404, "not_found")
}

// When a request of a batch is refused, what was written before it is taken back and the card
// says why.
func TestAssistantApplyRollsBack(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	r.propose(t, h.olga, conv, "Planen",
		`{"op":"create_task","project":"BAD","as":"a","title":"Silikon"}`,
		`{"op":"add_shopping_item","task":"a","name":"Kartusche"}`,
		`{"op":"update_task","task":"BAD-3","priority":"high"}`,
		`{"op":"create_task","project":"BAD","title":"Spiegel"}`)
	h.pia.delete("/tasks/3").ok(t, 204, nil) // gone before Olga applies
	p := h.olga.proposalAction(t, conv, "p1", "apply", 422)
	if p.State != assistant.Proposed || !strings.Contains(p.Error, "operation 3 (update_task) was refused: it is not there any more") || p.Items[2].State != "failed" || p.Items[0].State != "" || p.Items[0].Result != nil {
		t.Errorf("proposal %+v", p)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM tasks`) + dbtest.Count(t, r.db, `SELECT count(*) FROM shopping_items`); n != 2 {
		t.Errorf("%d tasks and items left after the rollback", n)
	}
	h.olga.proposalAction(t, conv, "p1", "discard", 200)
}

// The three write modes.
func TestAssistantWriteModes(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	one := `{"op":"create_task","project":"BAD","title":"Silikon"}`

	// always: a checked batch is applied at once and shown once, as applied, with Undo
	r.inst.set(func(i *testInstance) { i.acc.Write = assistant.WriteAlways })
	conv := h.olga.conversation(t)
	evs := r.propose(t, h.olga, conv, "Silikon", one)
	p := lastProposal(evs)
	if p.State != assistant.Applied || !p.Auto || strings.Count(eventKinds(evs), "proposal:") != 1 || dbtest.Count(t, r.db, `SELECT count(*) FROM tasks WHERE title = 'Silikon'`) != 1 {
		t.Fatalf("always: %+v (%s)", p, eventKinds(evs))
	}
	if !strings.Contains(r.sent(), "was applied at once") {
		t.Error("the model was not told that it was applied")
	}
	if p = h.olga.proposalAction(t, conv, p.ID, "undo", 200); p.State != assistant.Undone || dbtest.Count(t, r.db, `SELECT count(*) FROM tasks WHERE title = 'Silikon'`) != 0 {
		t.Errorf("undo of an applied-at-once proposal: %+v", p)
	}
	// … but a large batch and a wiki page still ask
	var many []string
	for i := 0; i <= assistant.MaxAutoItems; i++ {
		many = append(many, `{"op":"create_task","project":"BAD","title":"Aufgabe `+itoa(int64(i))+`"}`)
	}
	if p = lastProposal(r.propose(t, h.olga, conv, "Viele", many...)); p.State != assistant.Proposed || p.Ask != assistant.AskLarge {
		t.Errorf("a large batch: %+v", p)
	}
	if p = lastProposal(r.propose(t, h.olga, conv, "Seite", `{"op":"create_wiki_page","title":"Bad","body":"Notizen"}`)); p.State != assistant.Proposed || p.Ask != assistant.AskWiki {
		t.Errorf("a wiki page: %+v", p)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM tasks`); n != 3 {
		t.Errorf("%d tasks: something that had to ask was applied", n)
	}
	// a batch the check refuses is no card in any mode
	if evs = r.propose(t, h.olga, conv, "Falsch", `{"op":"create_task","project":"BAD","title":""}`); strings.Contains(eventKinds(evs), "proposal") {
		t.Errorf("an invalid batch became a card: %s", eventKinds(evs))
	}

	// off: the model has no proposing tool, a call of it is refused, and an older card cannot
	// be applied; Undo still works
	r.inst.set(func(i *testInstance) { i.acc.Write = assistant.WriteAsk })
	conv = h.olga.conversation(t)
	p = lastProposal(r.propose(t, h.olga, conv, "Silikon", one))
	applied := h.olga.proposalAction(t, conv, lastProposal(r.propose(t, h.olga, conv, "Spiegel", `{"op":"create_task","project":"BAD","title":"Spiegel"}`)).ID, "apply", 200)
	r.inst.set(func(i *testInstance) { i.acc.Write = assistant.WriteOff })
	evs = r.propose(t, h.olga, conv, "Noch eins", one)
	if r.declared("propose_changes") {
		t.Error("propose_changes is declared although write access is off")
	}
	if e := toolEvent(evs, "propose_changes"); !e.Failed || !strings.Contains(e.Error, "there is no tool") || strings.Contains(eventKinds(evs), "proposal:") {
		t.Errorf("a proposal with write access off: %+v", e)
	}
	if !strings.Contains(r.sent(), "Write access is off") {
		t.Error("the prompt does not say that write access is off")
	}
	h.olga.post("/assistant/conversations/"+conv+"/proposals/"+p.ID+"/apply", nil).fail(t, 409, "off")
	if got := h.olga.proposalAction(t, conv, applied.ID, "undo", 200); got.State != assistant.Undone {
		t.Errorf("undo with write access off: %+v", got)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM tasks`); n != 3 {
		t.Errorf("%d tasks", n)
	}
}

// The check refuses what the API would refuse, and what a proposal may never do, in words the
// model can repair its batch from.
func TestAssistantProposalChecks(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	label := dbtest.Exec(t, r.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'Elektrik', '#f00')`, h.p.ID)
	h.olga.patch(taskPath(h.bad), map[string]any{"label_ids": []int64{label}}).ok(t, 200, nil)
	h.olga.post("/contractors", map[string]any{"name": "Fliesen Krause"}).ok(t, 201, nil)
	var page store.WikiPage
	h.olga.post("/wiki/pages", map[string]any{"parent_path": "", "title": "Bad", "body": "alt"}).ok(t, 201, &page)
	conv := h.olga.conversation(t)
	cases := []struct{ op, want string }{
		{`{"op":"delete_task","task":"BAD-2"}`, `there is no operation "delete_task". Nothing can be deleted`},
		{`{"op":"update_task","task":"BAD-2","status":"Fertig"}`, `BAD has no status "Fertig"; its statuses are: Idea, To be refined, Ready, In Progress, Done`},
		{`{"op":"update_task","task":"BAD-2","assignee":"Max"}`, `"Max" is not a member of BAD (or not one alone); its members are: Olga, Pia`},
		{`{"op":"update_task","task":"BAD-2","labels":["dringend"]}`, `BAD has no label "dringend" (a proposal cannot create labels)`},
		{`{"op":"update_task","task":"BAD-2","labels":["elektrik"]}`, `BAD-2 is like that already: nothing to change`}, // inherited
		{`{"op":"update_task","task":"BAD-2","priority":"sofort"}`, `priority must be urgent, high, medium or low`},
		{`{"op":"update_task","task":"BAD-2","due_date":"20.01.2027"}`, `due_date must be a date as YYYY-MM-DD`},
		{`{"op":"update_task","task":"BAD-2","planned_start_date":"2027-02-01"}`, `planned_start_date 2027-02-01 is after due_date 2027-01-20`},
		{`{"op":"update_task","task":"BAD-2","priority":"high"}`, `BAD-2 is like that already: nothing to change`},
		{`{"op":"update_task","task":"BAD-1","done":true}`, `BAD-1 has subtasks, so its status follows from theirs and cannot be set`},
		{`{"op":"update_task","task":"BAD-77","priority":"high"}`, `there is no task BAD-77 among what this person can see`},
		{`{"op":"create_task","project":"BAD","title":"` + strings.Repeat("x", 301) + `"}`, `title is too long`},
		{`{"op":"create_task","title":"ohne Projekt"}`, `project is missing`},
		{`{"op":"create_task","project":"BAD","parent":"BAD-2","title":"zu tief"}`, `BAD-2 is a subtask itself; subtasks are one level deep`},
		{`{"op":"add_dependency","task":"BAD-2","blocked_by":"BAD-3"}`, `this would be a cycle`},
		{`{"op":"add_dependency","task":"BAD-3","blocked_by":"BAD-2"}`, `BAD-3 waits for BAD-2 already`},
		{`{"op":"add_dependency","task":"BAD-2","blocked_by":"BAD-2"}`, `a task cannot wait for itself`},
		{`{"op":"remove_dependency","task":"BAD-2","blocked_by":"BAD-3"}`, `BAD-2 does not wait for BAD-3`},
		{`{"op":"add_shopping_item","task":"BAD-2","name":"Kleber","quantity":0}`, `quantity must be a whole number from 1 to`},
		{`{"op":"add_shopping_item","task":"BAD-2","name":"Kleber","url":"javascript:alert(1)"}`, `url must be a complete http or https address`},
		{`{"op":"add_shopping_item","task":"BAD-2","name":"Kleber","unit_price":-1}`, `unit_price must be between 0 and`},
		{`{"op":"add_decision","task":"BAD-2","question":""}`, `question is required`},
		{`{"op":"add_decision","task":"BAD-2","question":"Farbe?","options":[{"title":""}]}`, `option 1: title is required`},
		{`{"op":"add_booking","task":"BAD-2","provider":"Maler Unbekannt"}`, `there is no service provider "Maler Unbekannt"`},
		{`{"op":"add_booking","task":"BAD-2","state":"done"}`, `a proposed booking is planned, requested, quoted or commissioned`},
		{`{"op":"add_booking","task":"BAD-2","paid":true}`, `a proposal never records payments`},
		{`{"op":"add_booking","task":"BAD-2","appointment_end":"2027-01-05"}`, `appointment_start is required with an end`},
		{`{"op":"add_booking","task":"BAD-2","appointment_start_time":"14:00"}`, `appointment_start is required with a time`},
		{`{"op":"add_booking","task":"BAD-2","appointment_start":"2027-01-05","appointment_start_time":"14 Uhr"}`, `appointment_start_time must be a time of day (HH:MM)`},
		{`{"op":"add_comment","task":"BAD-2","body":"  "}`, `body is required`},
		{`{"op":"update_wiki_page","path":"bad","base_revision":"abc","body":"neu"}`, `the page changed since you read it (its revision is ` + page.Revision + ` now, not abc)`},
		{`{"op":"update_wiki_page","path":"bad","base_revision":"` + page.Revision + `","body":"alt"}`, `this is the page as it is`},
		{`{"op":"update_wiki_page","path":"nirgends","base_revision":"x","body":"neu"}`, `there is no wiki page "nirgends"`},
		{`{"op":"create_wiki_page","parent_path":"nirgends","title":"Neu"}`, `parent_path: there is no wiki page`},
	}
	for _, c := range cases {
		evs := r.propose(t, h.olga, conv, "Test", `{"op":"create_task","project":"BAD","title":"davor"}`, c.op)
		e := toolEvent(evs, "propose_changes")
		if !e.Failed || !strings.Contains(e.Error, "the check refused it, nothing was proposed - fix it and propose again: operation 2") || !strings.Contains(e.Error, c.want) {
			t.Errorf("%s:\n  got  %s\n  want %s", c.op, e.Error, c.want)
		}
		if strings.Contains(eventKinds(evs), "proposal:") {
			t.Errorf("%s became a card", c.op)
		}
	}
	// the batch as a whole
	for input, want := range map[string]string{
		`{"summary":"","operations":[{"op":"add_comment","task":"BAD-2","body":"x"}]}`: "summary is empty",
		`{"summary":"x","operations":[]}`:                                              "operations is empty",
	} {
		r.script(calls("Vorschlag", call("propose_changes", input)), says("result:", "ok"))
		if e := toolEvent(h.olga.ask(t, conv, "Vorschlag", nil), "propose_changes"); !e.Failed || !strings.Contains(e.Error, want) {
			t.Errorf("%s: %s", input, e.Error)
		}
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM tasks`) + dbtest.Count(t, r.db, `SELECT count(*) FROM assistant_proposals`); n != 3 {
		t.Errorf("%d tasks and proposals", n)
	}
}

// Wiki pages: created and changed through the wiki's API as the person, with the history
// saying who; undone as long as nobody saved the page since.
func TestAssistantWikiProposals(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	var page store.WikiPage
	h.olga.post("/wiki/pages", map[string]any{"parent_path": "", "title": "Heizung", "body": "Wartung im Oktober."}).ok(t, 201, &page)
	conv := h.olga.conversation(t)
	p := lastProposal(r.propose(t, h.olga, conv, "Wiki pflegen",
		`{"op":"update_wiki_page","path":"heizung","base_revision":"`+page.Revision+`","body":"Wartung im Oktober.\n\nFilter jährlich tauschen."}`,
		`{"op":"create_wiki_page","parent_path":"heizung","title":"Schornsteinfeger","body":"Kommt im März."}`))
	if p.State != assistant.Proposed || p.Items[0].Texts[0].Old != "Wartung im Oktober." || p.Items[0].Target.Path != "heizung" || p.Items[1].Target.Title != "Heizung" {
		t.Fatalf("proposal %+v", p)
	}
	p = h.olga.proposalAction(t, conv, p.ID, "apply", 200)
	if p.Items[1].Result == nil || p.Items[1].Result.Path != "heizung/schornsteinfeger" {
		t.Fatalf("applied %+v", p)
	}
	h.olga.get("/wiki/pages/heizung").ok(t, 200, &page)
	if !strings.Contains(page.Body, "Filter jährlich") || page.UpdatedBy == nil || page.UpdatedBy.ID != h.olga.ID {
		t.Errorf("page %+v", page)
	}
	// Pia edits the new page; the undo leaves it and takes the other change back
	var child store.WikiPage
	h.pia.get("/wiki/pages/heizung/schornsteinfeger").ok(t, 200, &child)
	h.pia.put("/wiki/pages/heizung/schornsteinfeger", map[string]any{"body": "Kommt im April.", "base_revision": child.Revision}).ok(t, 200, nil)
	p = h.olga.proposalAction(t, conv, p.ID, "undo", 200)
	if p.Items[0].State != "undone" || p.Items[1].State != "kept" || !strings.Contains(p.Error, "the page was changed since") {
		t.Errorf("undone %+v", p)
	}
	h.olga.get("/wiki/pages/heizung").ok(t, 200, &page)
	if strings.TrimSpace(page.Body) != "Wartung im Oktober." {
		t.Errorf("body after undo %q", page.Body)
	}
	h.olga.get("/wiki/pages/heizung/schornsteinfeger").ok(t, 200, nil)
}
