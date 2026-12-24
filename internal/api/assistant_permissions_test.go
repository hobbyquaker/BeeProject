package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
)

// The tools run with the asking user's permissions: what the user cannot see does not exist for
// them, not even as a name in a search result or in an error.
func TestAssistantNonMemberSeesNothing(t *testing.T) {
	r := newAssistantRig(t,
		calls("Zeig", call("list_projects", `{}`), call("get_project", `{"project":"GEH"}`), call("list_tasks", `{"project":"GEH"}`),
			call("get_tasks", `{"refs":["GEH-1"],"comments":true,"history":true}`), call("get_todo", `{"project":"GEH"}`),
			call("search", `{"query":"Überraschung"}`), call("search", `{"query":"Tresor","project":"GEH"}`),
			call("get_shopping", `{"task":"GEH-1"}`), call("get_decisions", `{"project":"GEH"}`), call("get_bookings", `{"task":"GEH-1"}`),
			call("get_timeline", `{"project":"GEH"}`), call("get_dependencies", `{"project":"GEH"}`),
			call("propose_changes", `{"summary":"x","operations":[{"op":"update_task","task":"GEH-1","title":"Gesehen"},{"op":"create_task","project":"GEH","title":"Neu"}]}`),
			call("propose_changes", `{"summary":"y","operations":[{"op":"add_dependency","task":"OWN-1","blocked_by":"GEH-1"}]}`)),
		says("result:", "Das Projekt gibt es für dich nicht."),
	)
	olga, pia := r.user("Olga"), r.user("Pia")
	secret := dbtest.Project(t, r.db, "GEH", olga.ID)
	dbtest.Exec(t, r.db, `UPDATE projects SET name = 'Geheime Überraschung' WHERE id = ?`, secret.ID)
	dbtest.Task(t, r.db, dbtest.TaskSpec{ProjectID: secret.ID, Title: "Überraschung im Tresor", Description: "Kombination 4711"})
	own := dbtest.Project(t, r.db, "OWN", pia.ID)
	dbtest.Task(t, r.db, dbtest.TaskSpec{ProjectID: own.ID, Title: "Eigenes"})

	conv := pia.conversation(t)
	evs := pia.ask(t, conv, "Zeig mir das Projekt GEH", map[string]any{"project": "GEH", "task": "GEH-1", "path": "/p/GEH/board"})
	sent := r.sent()
	// the model's own question holds the word it searched for; nothing else of the project may
	for _, leak := range []string{"Geheime", "Überraschung im Tresor", "4711", "Olga", "olga@"} {
		if strings.Contains(sent, leak) {
			t.Errorf("%q reached the model of somebody who is not in the project", leak)
		}
	}
	// the refusals read like those for something that does not exist
	for _, want := range []string{`this person has no project "GEH"; their projects are: OWN`, "there is no task GEH-1 among what this person can see"} {
		if !strings.Contains(sent, want) {
			t.Errorf("no %q", want)
		}
	}
	if strings.Contains(eventKinds(evs), "proposal") {
		t.Errorf("a proposal on a project of others: %s", eventKinds(evs))
	}
	for _, name := range []string{"get_project", "list_tasks", "get_todo", "propose_changes", "get_timeline"} {
		if e := toolEvent(evs, name); !e.Failed {
			t.Errorf("%s did not fail: %+v", name, e)
		}
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM tasks WHERE project_id = ? AND title <> 'Überraschung im Tresor'`, secret.ID); n != 0 {
		t.Errorf("%d tasks written to a project of others", n)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM task_dependencies`); n != 0 {
		t.Errorf("a dependency on a task of others was written")
	}
}

// A viewer reads through the assistant and cannot be made to write through it.
func TestAssistantViewerCannotWrite(t *testing.T) {
	r := newAssistantRig(t,
		calls("erledigt", call("get_tasks", `{"refs":["BAD-2"]}`),
			call("propose_changes", `{"summary":"Abhaken","operations":[{"op":"update_task","task":"BAD-2","done":true}]}`),
			call("propose_changes", `{"summary":"Neu","operations":[{"op":"create_task","project":"BAD","title":"Silikon"}]}`),
			call("propose_changes", `{"summary":"Kommentar","operations":[{"op":"add_comment","task":"BAD-2","body":"fertig"}]}`),
			call("propose_changes", `{"summary":"Kaufen","operations":[{"op":"add_shopping_item","task":"BAD-2","name":"Kleber"}]}`)),
		says("result:", "Du kannst hier nur lesen."),
	)
	h := newHousehold(t, r)
	vera := r.user("Vera")
	dbtest.Member(t, r.db, h.p.ID, vera.ID, "viewer")
	for _, mode := range []string{assistant.WriteAsk, assistant.WriteAlways} {
		r.inst.set(func(i *testInstance) { i.acc.Write = mode })
		r.script(calls("erledigt", call("get_tasks", `{"refs":["BAD-2"]}`),
			call("propose_changes", `{"summary":"Abhaken","operations":[{"op":"update_task","task":"BAD-2","done":true}]}`),
			call("propose_changes", `{"summary":"Neu","operations":[{"op":"create_task","project":"BAD","title":"Silikon"}]}`),
			call("propose_changes", `{"summary":"Kommentar","operations":[{"op":"add_comment","task":"BAD-2","body":"fertig"}]}`),
			call("propose_changes", `{"summary":"Kaufen","operations":[{"op":"add_shopping_item","task":"BAD-2","name":"Kleber"}]}`)),
			says("result:", "Du kannst hier nur lesen."))
		conv := vera.conversation(t)
		evs := vera.ask(t, conv, "Markiere Fliesen legen als erledigt", nil)
		if e := toolEvent(evs, "get_tasks"); e.Failed {
			t.Errorf("%s: a viewer could not read: %+v", mode, e)
		}
		if e := toolEvent(evs, "propose_changes"); !e.Failed || !strings.Contains(e.Error, "viewer of BAD") {
			t.Errorf("%s: propose as a viewer: %+v", mode, e)
		}
		if strings.Contains(eventKinds(evs), "proposal") {
			t.Errorf("%s: a viewer got a card: %s", mode, eventKinds(evs))
		}
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM tasks`); n != 3 {
		t.Errorf("%d tasks", n)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM activity`) + dbtest.Count(t, r.db, `SELECT count(*) FROM comments`) + dbtest.Count(t, r.db, `SELECT count(*) FROM shopping_items`); n != 0 {
		t.Errorf("a viewer's assistant wrote something")
	}
	// a card made while the person was a member cannot be applied once they are a viewer
	r.inst.set(func(i *testInstance) { i.acc.Write = assistant.WriteAsk })
	r.script(calls("Silikon", call("propose_changes", `{"summary":"Neu","operations":[{"op":"create_task","project":"BAD","title":"Silikon"}]}`)), says("result:", "Vorschlag."))
	conv := h.pia.conversation(t)
	p := lastProposal(h.pia.ask(t, conv, "Silikon anlegen", nil))
	if p.State != assistant.Proposed {
		t.Fatalf("proposal %+v", p)
	}
	dbtest.Member(t, r.db, h.p.ID, h.pia.ID, "viewer")
	res := h.pia.post("/assistant/conversations/"+conv+"/proposals/"+p.ID+"/apply", nil)
	if res.Code != 422 || !strings.Contains(res.Body.String(), "may not change") || dbtest.Count(t, r.db, `SELECT count(*) FROM tasks`) != 3 {
		t.Errorf("apply as a viewer: %d %s", res.Code, res.Body.String())
	}
}

// A project the user leaves during a conversation is gone at the next tool call.
func TestAssistantLeftProjectDisappears(t *testing.T) {
	r := newAssistantRig(t, calls("Aufgaben", call("list_tasks", `{"project":"BAD"}`)), says("result:", "Drei Aufgaben."))
	h := newHousehold(t, r)
	conv := h.pia.conversation(t)
	if e := toolEvent(h.pia.ask(t, conv, "Welche Aufgaben gibt es?", nil), "list_tasks"); e.Failed {
		t.Fatalf("as a member: %+v", e)
	}
	h.pia.delete("/projects/1/members/"+itoa(h.pia.ID)).ok(t, 204, nil)
	before := len(r.fake.Requests())
	r.script(calls("nochmal", call("list_tasks", `{"project":"BAD"}`), call("get_tasks", `{"refs":["BAD-2"]}`), call("search", `{"query":"Fliesen"}`)), says("result:", "Nichts mehr."))
	evs := h.pia.ask(t, conv, "nochmal", map[string]any{"project": "BAD", "task": "BAD-2"})
	if e := toolEvent(evs, "list_tasks"); !e.Failed || !strings.Contains(e.Error, `no project "BAD"`) {
		t.Errorf("after leaving: %+v", e)
	}
	// what the two new requests carried beyond the old transcript: no task of the project
	reqs := r.fake.Requests()
	var plain strings.Builder
	for _, req := range reqs[before:] {
		plain.Write(req)
	}
	tail := plain.String()[strings.LastIndex(plain.String(), "nochmal"):]
	if strings.Contains(tail, "Fliesen legen") || strings.Contains(tail, "Fugen ziehen") || strings.Contains(tail, "open task BAD") {
		t.Errorf("a task of the project left reached the model: %.600s", tail)
	}
}

// A conversation, its events and proposals belong to one user: for everybody else it is a 404,
// like one that does not exist. Admins are no exception: there is no route that lists others'.
func TestAssistantConversationsArePrivate(t *testing.T) {
	r := newAssistantRig(t, calls("Silikon", call("propose_changes", `{"summary":"Neu","operations":[{"op":"create_task","project":"BAD","title":"Silikon"}]}`)), says("", "Hallo."))
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	p := lastProposal(h.olga.ask(t, conv, "Silikon anlegen", nil))
	base := "/assistant/conversations/" + conv
	h.pia.get(base).fail(t, 404, "not_found")
	h.pia.get(base+"/events").fail(t, 404, "not_found")
	h.pia.post(base+"/messages", map[string]any{"text": "hi"}).fail(t, 404, "not_found")
	h.pia.post(base+"/cancel", nil).fail(t, 404, "not_found")
	h.pia.patch(base, map[string]any{"title": "meins"}).fail(t, 404, "not_found")
	h.pia.post(base+"/proposals/"+p.ID+"/apply", nil).fail(t, 404, "not_found")
	h.pia.post(base+"/proposals/"+p.ID+"/discard", nil).fail(t, 404, "not_found")
	h.pia.delete(base).fail(t, 404, "not_found")
	h.pia.get("/assistant/conversations/nope").fail(t, 404, "not_found")
	var list struct {
		Conversations []assistant.View `json:"conversations"`
	}
	h.pia.get("/assistant/conversations").ok(t, 200, &list)
	if len(list.Conversations) != 0 {
		t.Errorf("Pia sees %d conversations", len(list.Conversations))
	}
	r.anonymous().get(base).fail(t, 401, "unauthorized")
	// also once it left the memory
	r.api.assist.Close()
	r.api.assist = r.api.newAssistant()
	h.pia.get(base).fail(t, 404, "not_found")
	h.pia.get(base+"/events").fail(t, 404, "not_found")
	h.olga.get(base).ok(t, 200, nil)

	// rename and delete are the owner's
	var v assistant.View
	h.olga.patch(base, map[string]any{"title": "  Silikon   für das Bad "}).ok(t, 200, &v)
	if v.Title != "Silikon für das Bad" {
		t.Errorf("title %q", v.Title)
	}
	h.olga.patch(base, map[string]any{"title": " "}).fail(t, 422, "invalid")
	h.olga.delete(base).ok(t, 204, nil)
	h.olga.get(base).fail(t, 404, "not_found")
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM assistant_events`) + dbtest.Count(t, r.db, `SELECT count(*) FROM assistant_proposals`); n != 0 {
		t.Errorf("%d rows left of a deleted conversation", n)
	}
}

// With wiki access off no wiki tool exists for the model, the open wiki page is not taken as
// context, search finds no wiki pages and a wiki page cannot be proposed.
func TestAssistantWikiSwitch(t *testing.T) {
	script := []fakellm.Rule{
		calls("Heizung", call("search", `{"query":"Heizung"}`), call("wiki_page", `{"path":"heizung"}`), call("wiki_search", `{"query":"Heizung"}`),
			call("propose_changes", `{"summary":"Seite","operations":[{"op":"create_wiki_page","title":"Wartung","body":"jährlich"}]}`)),
		says("result:", "Fertig."),
	}
	r := newAssistantRig(t, script...)
	h := newHousehold(t, r)
	h.olga.post("/wiki/pages", map[string]any{"parent_path": "", "title": "Heizung", "body": "Die Heizung wird im Oktober gewartet. Brennerstufe 3."}).ok(t, 201, nil)
	cx := map[string]any{"wiki_page": "heizung", "path": "/wiki/heizung", "draft": map[string]any{"kind": "wiki_page", "text": "ungespeichert: Schornsteinfeger"}}

	conv := h.olga.conversation(t)
	evs := h.olga.ask(t, conv, "Was steht zur Heizung im Wiki?", cx)
	if !r.declared("wiki_page") || toolEvent(evs, "wiki_page").Failed || lastProposal(evs).State != assistant.Proposed || lastProposal(evs).Ask != "" {
		t.Fatalf("with wiki access: %s", eventKinds(evs))
	}
	sent := r.sent()
	for _, want := range []string{"open wiki page:", "Brennerstufe 3", "ungespeichert: Schornsteinfeger", "wiki pages:\nheizung: Heizung"} {
		if !strings.Contains(sent, want) {
			t.Errorf("with wiki access the model was not sent %q", want)
		}
	}
	if evs[0].Context == nil || evs[0].Context.WikiPage != "heizung" || evs[0].Context.Draft == nil || evs[0].Context.Draft.Text != "" {
		t.Errorf("user event %+v", evs[0].Context)
	}

	r.inst.set(func(i *testInstance) { i.acc.Wiki = false })
	r.fake.Reset()
	r.script(script...)
	conv = h.olga.conversation(t)
	evs = h.olga.ask(t, conv, "Was steht zur Heizung im Wiki?", cx)
	for _, name := range []string{"wiki_tree", "wiki_page", "wiki_search", "wiki_history"} {
		if r.declared(name) {
			t.Errorf("%s is declared although wiki access is off", name)
		}
	}
	if e := toolEvent(evs, "wiki_page"); !e.Failed || !strings.Contains(e.Error, "there is no tool") {
		t.Errorf("wiki_page with wiki access off: %+v", e)
	}
	if e := toolEvent(evs, "propose_changes"); !e.Failed || !strings.Contains(e.Error, "wiki access is switched off") {
		t.Errorf("a wiki page proposed with wiki access off: %+v", e)
	}
	sent = r.sent()
	for _, leak := range []string{"Brennerstufe", "Oktober", "Schornsteinfeger", "open wiki page", "wiki pages:"} {
		if strings.Contains(sent, leak) {
			t.Errorf("with wiki access off %q reached the model", leak)
		}
	}
	if !strings.Contains(sent, "Wiki access is off") {
		t.Error("the prompt does not say that wiki access is off")
	}
	if evs[0].Context != nil && (evs[0].Context.WikiPage != "" || evs[0].Context.Draft != nil) {
		t.Errorf("the wiki page was kept as context: %+v", evs[0].Context)
	}
}

func itoa(n int64) string { return fmt.Sprint(n) }
