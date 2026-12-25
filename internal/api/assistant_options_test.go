package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Item 90: the assistant plans alternatives as a decision with its follow-up tasks on the options.

const floorBatch = `{"op":"add_decision","task":"BAD-1","as":"d1","question":"Fliesen oder Vinyl?","options":[{"title":"Fliesen","price":1800},{"title":"Vinyl"},{"title":"Kork"}]},
	{"op":"create_task","parent":"BAD-1","as":"t1","title":"Fliesenleger beauftragen"},
	{"op":"create_task","parent":"BAD-1","as":"t2","title":"Trittschall verlegen"},
	{"op":"add_option_dependency","task":"t1","decision":"d1","option":"fliesen"},
	{"op":"add_option_dependency","task":"t2","decision":"d1","option":"Vinyl"},
	{"op":"add_option_dependency","task":"t2","decision":"d1","option":"Kork"}`

func TestAssistantPlansAlternatives(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	count := func(table string) int { return dbtest.Count(t, r.db, `SELECT count(*) FROM `+table) }
	evs := r.propose(t, h.olga, conv, "Boden planen", floorBatch)
	p := lastProposal(evs)
	if p == nil || p.State != assistant.Proposed || len(p.Items) != 6 {
		t.Fatalf("proposal: %+v (%s)", p, toolEvent(evs, "propose_changes").Error)
	}
	if it := p.Items[3]; it.Target.Title != "Fliesenleger beauftragen" || !hasField(it, "question", nil, "Fliesen oder Vinyl?") || !hasField(it, "option", nil, "Fliesen") {
		t.Errorf("card: %+v", it)
	}
	if count("decisions")+count("task_option_dependencies") != 0 {
		t.Fatal("the card wrote something")
	}
	h.olga.proposalAction(t, conv, p.ID, "apply", 200)
	if count("decisions") != 1 || count("task_option_dependencies") != 3 {
		t.Fatalf("applied: %d decisions, %d dependencies", count("decisions"), count("task_option_dependencies"))
	}
	var tiler optionTask
	h.olga.get("/tasks/by-ref/BAD-4").ok(t, 200, &tiler)
	if !tiler.Blocked || len(tiler.Options) != 1 || *tiler.Options[0].Option != "Fliesen" {
		t.Errorf("the tiler: %+v", tiler)
	}
	if log := activityOf(t, h.olga, tiler.ID); !strings.Contains(log[len(log)-1], `"via":"assistant"`) {
		t.Errorf("log: %q", log)
	}
	// Undo takes all of it back.
	if u := h.olga.proposalAction(t, conv, p.ID, "undo", 200); u.State != assistant.Undone {
		t.Errorf("undo: %+v", u)
	}
	if count("decisions")+count("task_option_dependencies") != 0 || count("tasks") != 3 {
		t.Errorf("after undo: %d decisions, %d dependencies, %d tasks", count("decisions"), count("task_option_dependencies"), count("tasks"))
	}
}

func TestAssistantOptionDependencies(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	floor := addDecision(t, h.olga, h.bad, "Boden?", "Fliesen", "Vinyl")
	addDecision(t, h.olga, h.bad, "Wand?", "Fliesen", "Putz")
	conv := h.olga.conversation(t)

	// Refusals the model can repair.
	for op, want := range map[string]string{
		`{"op":"add_option_dependency","task":"BAD-2","decision":"BAD-1","option":"Fliesen"}`:                                                    "several decisions of BAD-1",
		`{"op":"add_option_dependency","task":"BAD-2","decision":"BAD-1","option":"Kork"}`:                                                       `"Boden?" (Fliesen, Vinyl)`,
		`{"op":"add_option_dependency","task":"BAD-2","decision":"BAD-3","option":"Kork"}`:                                                       "BAD-3 has no decision",
		`{"op":"add_option_dependency","task":"BAD-1","decision":"BAD-1","option":"Vinyl"}`:                                                      "its own decision",
		`{"op":"add_option_dependency","task":"BAD-2","option":"Vinyl"}`:                                                                         "decision is missing",
		`{"op":"add_option_dependency","task":"BAD-2","decision":"BAD-1"}`:                                                                       "option is missing",
		`{"op":"remove_option_dependency","task":"BAD-2","option":"Vinyl"}`:                                                                      "it depends on: no option",
		`{"op":"add_decision","task":"BAD-1","as":"BAD-9","question":"x"}`:                                                                       "looks like a task ref",
		`{"op":"add_decision","task":"BAD-1","as":"d","question":"x"},{"op":"create_task","project":"BAD","as":"d","title":"y"}`:                 "names an earlier task or decision",
		`{"op":"add_decision","task":"BAD-2","as":"d","question":"x"},{"op":"add_option_dependency","task":"BAD-2","decision":"d","option":"y"}`: "its own decision",
	} {
		evs := r.propose(t, h.olga, conv, "x", op)
		if e := toolEvent(evs, "propose_changes"); !e.Failed || !strings.Contains(e.Error, want) {
			t.Errorf("%s\n got  %q\n want %q", op, e.Error, want)
		}
	}

	apply := func(ops string) *assistant.Proposal {
		t.Helper()
		evs := r.propose(t, h.olga, conv, "x", ops)
		p := lastProposal(evs)
		if e := toolEvent(evs, "propose_changes"); e.Failed {
			t.Fatalf("%s: %s", ops, e.Error)
		}
		return h.olga.proposalAction(t, conv, p.ID, "apply", 200)
	}
	depends := func() int {
		var got optionTask
		h.olga.get(taskPath(h.fliesen)).ok(t, 200, &got)
		return len(got.Options)
	}
	apply(`{"op":"add_option_dependency","task":"BAD-2","decision":"BAD-1","question":"Boden?","option":"Fliesen"}`)
	if depends() != 1 {
		t.Fatal("not added")
	}
	p := apply(`{"op":"remove_option_dependency","task":"BAD-2","option":"Fliesen"}`)
	if depends() != 0 {
		t.Fatal("not removed")
	}
	h.olga.proposalAction(t, conv, p.ID, "undo", 200)
	if depends() != 1 {
		t.Fatal("the undo did not bring it back")
	}

	// What the tools say: waiting, then not needed, and never as open work.
	read := func(tool, args string) string {
		t.Helper()
		r.script(calls("Lies", call(tool, args)), says("result:", "ok"))
		h.olga.ask(t, h.olga.conversation(t), "Lies", nil)
		return r.sent()
	}
	expect := func(what, text string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %q:\n%s", what, w, text[max(0, len(text)-2500):])
			}
		}
	}
	expect("list_tasks", read("list_tasks", `{"project":"BAD"}`), `WAITS FOR DECISION "Boden?" on BAD-1`)
	expect("get_todo", read("get_todo", `{"project":"BAD"}`), "decisions:", "question: Boden?", "waiting_count: 1")
	decideFor(t, h.olga, floor, 1)
	expect("list_tasks", read("list_tasks", `{"project":"BAD"}`), `NOT NEEDED: decision "Boden?" on BAD-1 went to "Vinyl"`)
	expect("get_tasks", read("get_tasks", `{"refs":["BAD-2"]}`), "depends_on_options:", "state: not_chosen", "NOT NEEDED")
	expect("get_dependencies", read("get_dependencies", `{"project":"BAD"}`), `"Boden?" on BAD-1 (decided)`, `"Fliesen" -> BAD-2`, `"Vinyl" (chosen) -> no task`)
	expect("get_decisions", read("get_decisions", `{"task":"BAD-1"}`), "tasks:", `BAD-2 "Fliesen legen"`)
	if todo := read("get_todo", `{"project":"BAD","assignee":"Pia"}`); strings.Contains(todo[strings.LastIndex(todo, "result"):], "Fliesen legen") {
		t.Error("the todo view lists what is not needed")
	}
}

// A decision people built on since stays when the card is taken back.
func TestAssistantUndoKeepsADecisionInUse(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	evs := r.propose(t, h.olga, conv, "Boden", `{"op":"add_decision","task":"BAD-1","question":"Boden?","options":[{"title":"Fliesen"}]}`)
	p := h.olga.proposalAction(t, conv, lastProposal(evs).ID, "apply", 200)
	var list []store.Decision
	h.olga.get(taskPath(h.bad, "/decisions")).ok(t, 200, &list)
	dependOn(t, h.pia, h.fliesen, list[0], 0)
	if u := h.olga.proposalAction(t, conv, p.ID, "undo", 200); u.Items[0].State != "kept" {
		t.Errorf("undo: %+v", u.Items[0])
	}
}

// Waiting for a decision whatever is chosen: planned in one card, narrowed, taken back, read.
func TestAssistantDecisionDependency(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	run := func(ops, action string) *assistant.Proposal {
		t.Helper()
		evs := r.propose(t, h.olga, conv, "x", ops)
		if e := toolEvent(evs, "propose_changes"); e.Failed {
			t.Fatalf("%s: %s", ops, e.Error)
		}
		return h.olga.proposalAction(t, conv, lastProposal(evs).ID, action, 200)
	}
	form := func(id int64) string {
		t.Helper()
		var got wholeTask
		h.olga.get(taskPath(id)).ok(t, 200, &got)
		return fmt.Sprintf("%d whole, %d options", len(got.Whole), len(got.Options))
	}

	// "First decide how", on the task itself, and a task that needs the answer whatever it is.
	p := run(`{"op":"add_decision","task":"BAD-1","as":"d1","question":"Boden?","options":[{"title":"Fliesen"},{"title":"Vinyl"}]},
		{"op":"add_decision_dependency","task":"BAD-1","decision":"d1"},
		{"op":"add_decision_dependency","task":"BAD-2","decision":"d1"}`, "apply")
	if a, b := form(h.bad), form(h.fliesen); a != "1 whole, 0 options" || b != a {
		t.Fatalf("applied: %s, %s", a, b)
	}
	if f := p.Items[1].Fields; len(f) != 1 || f[0].Field != "question" || f[0].To != "Boden?" {
		t.Errorf("the card says %+v", f)
	}
	h.olga.proposalAction(t, conv, p.ID, "undo", 200)
	var list []store.Decision
	h.olga.get(taskPath(h.bad, "/decisions")).ok(t, 200, &list)
	if len(list) != 0 || form(h.fliesen) != "0 whole, 0 options" {
		t.Errorf("after undo: %d decisions, %s", len(list), form(h.fliesen))
	}

	d := addDecision(t, h.olga, h.bad, "Boden?", "Fliesen", "Vinyl")
	run(`{"op":"add_decision_dependency","task":"BAD-2","decision":"BAD-1"}`, "apply")
	for op, want := range map[string]string{
		`{"op":"add_decision_dependency","task":"BAD-2","decision":"BAD-1"}`:                    "already",
		`{"op":"add_decision_dependency","task":"BAD-2"}`:                                       "decision is missing",
		`{"op":"add_decision_dependency","task":"BAD-2","decision":"BAD-1","option":"Vinyl"}`:   "use add_option_dependency",
		`{"op":"add_decision_dependency","task":"BAD-2","decision":"BAD-1","question":"Wand?"}`: `its decisions are: "Boden?"`,
		`{"op":"add_decision_dependency","task":"BAD-2","decision":"BAD-3"}`:                    "BAD-3 has no decision",
		`{"op":"remove_decision_dependency","task":"BAD-1"}`:                                    "it waits for: no decision",
		`{"op":"add_option_dependency","task":"BAD-1","decision":"BAD-1","option":"Vinyl"}`:     "use add_decision_dependency",
		`{"op":"add_option_dependency","task":"BAD-2","decision":"BAD-1"}`:                      "add_decision_dependency",
	} {
		if e := toolEvent(r.propose(t, h.olga, conv, "x", op), "propose_changes"); !e.Failed || !strings.Contains(e.Error, want) {
			t.Errorf("%s\n got  %q\n want %q", op, e.Error, want)
		}
	}

	// Narrowed to an option, and back with the undo.
	p = run(`{"op":"add_option_dependency","task":"BAD-2","decision":"BAD-1","option":"Vinyl"}`, "apply")
	if got := form(h.fliesen); got != "0 whole, 1 options" {
		t.Errorf("narrowed: %s", got)
	}
	h.olga.proposalAction(t, conv, p.ID, "undo", 200)
	if got := form(h.fliesen); got != "1 whole, 0 options" {
		t.Errorf("narrowing undone: %s", got)
	}

	read := func(tool, args string, want ...string) {
		t.Helper()
		r.script(calls("Lies", call(tool, args)), says("result:", "ok"))
		h.olga.ask(t, h.olga.conversation(t), "Lies", nil)
		text := r.sent()
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %q:\n%s", tool, w, text[max(0, len(text)-2000):])
			}
		}
	}
	read("get_dependencies", `{"project":"BAD"}`, "whatever is chosen -> BAD-2")
	read("get_tasks", `{"refs":["BAD-2"]}`, "depends_on_decisions:", `WAITS FOR DECISION "Boden?" on BAD-1`)
	decideFor(t, h.olga, d, 0)
	read("get_tasks", `{"refs":["BAD-2"]}`, "state: decided", "chosen: Fliesen")

	p = run(`{"op":"remove_decision_dependency","task":"BAD-2"}`, "apply")
	if got := form(h.fliesen); got != "0 whole, 0 options" {
		t.Errorf("removed: %s", got)
	}
	h.olga.proposalAction(t, conv, p.ID, "undo", 200)
	if got := form(h.fliesen); got != "1 whole, 0 options" {
		t.Errorf("removal undone: %s", got)
	}
}

func TestAssistantPromptKnowsAlternatives(t *testing.T) {
	prompt := strings.Join(strings.Fields(assistant.Static()), " ")
	for _, want := range []string{
		"Plan alternatives with a decision", "add_option_dependency", "remove_option_dependency", `Never write "only if …"`,
		"A task that is not needed is no open work", "You do not decide", "add_decision_dependency", "whatever is chosen", "first decide how, then start", "WAITS FOR DECISION", "NOT NEEDED",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
}
