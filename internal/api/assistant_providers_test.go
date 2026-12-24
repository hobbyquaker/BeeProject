package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

func addressBook(t *testing.T, c *testClient) map[string]store.Contractor {
	t.Helper()
	var list []store.Contractor
	c.get("/contractors").ok(t, 200, &list)
	out := map[string]store.Contractor{}
	for _, p := range list {
		out[p.Name] = p
	}
	return out
}

// research scripts one answer that uses the web and proposes the operations.
func (r *assistantRig) research(t *testing.T, c *testClient, conv string, web []fakellm.Web, ops ...string) []assistant.Event {
	t.Helper()
	r.script(fakellm.Rule{When: "Such", Times: 1, Reply: fakellm.Reply{Web: web, Calls: []fakellm.Call{
		call("propose_changes", `{"summary":"Dienstleister","operations":[`+strings.Join(ops, ",")+`]}`)}}}, says("result:", "Siehe Karte."))
	return c.ask(t, conv, "Such und leg an", nil)
}

const maler = `{"op":"create_provider","name":"Maler Müller","trade":"Maler","phone":"0123 111111","website":"https://maler-mueller.example/","sources":{"phone":"https://maler-mueller.example/","website":"https://maler-mueller.example/"}}`

// Whatever the write mode says, a provider with details from the web is a card: nothing is in
// the address book before the person applies it. Without the web "always" applies at once.
func TestAssistantProviderFromWebAlwaysAsks(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	web := []fakellm.Web{found("Maler Müller Musterstadt", "https://maler-mueller.example/")}
	r.inst.set(func(i *testInstance) { i.web = true })
	for _, mode := range []string{assistant.WriteAsk, assistant.WriteAlways} {
		r.inst.set(func(i *testInstance) { i.acc.Write = mode })
		conv := h.olga.conversation(t)
		p := lastProposal(r.research(t, h.olga, conv, web, maler))
		if p.State != assistant.Proposed || p.Auto || (mode == assistant.WriteAlways && p.Ask != assistant.AskWeb) {
			t.Errorf("%s: %+v", mode, p)
		}
		if n := dbtest.Count(t, r.db, `SELECT count(*) FROM contractors`); n != 0 {
			t.Fatalf("%s: a provider was created without the card", mode)
		}
	}
	// off: nothing at all
	r.inst.set(func(i *testInstance) { i.acc.Write = assistant.WriteOff })
	if evs := r.research(t, h.olga, h.olga.conversation(t), web, maler); strings.Contains(eventKinds(evs), "proposal:") {
		t.Errorf("off: %s", eventKinds(evs))
	}
	r.inst.set(func(i *testInstance) { i.acc.Write, i.web = assistant.WriteAlways, false })
	p := lastProposal(r.propose(t, h.olga, h.olga.conversation(t), "Anlegen", `{"op":"create_provider","name":"Maler Müller","phone":"0123 1","sources":{"phone":"person"}}`))
	if p.State != assistant.Applied || !p.Auto || len(addressBook(t, h.olga)) != 1 {
		t.Errorf("always, from the person's words: %+v", p)
	}
}

// Apply writes what the card says, with the pages in the note; the pages seen survive a restart.
func TestAssistantProviderApplyAndUndo(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	h.olga.post("/contractors", map[string]any{"name": "Elektro Brandt", "email": "a@brandt.example", "phone": "1", "note": "Nett."}).ok(t, 201, nil)
	r.inst.set(func(i *testInstance) { i.web = true })
	conv := h.olga.conversation(t)
	r.script(fakellm.Rule{When: "Such", Times: 1, Reply: fakellm.Reply{Web: []fakellm.Web{found("Maler Musterstadt", "https://maler-mueller.example/", "https://elektro-brandt.example/")}, Text: "Gefunden."}})
	h.olga.ask(t, conv, "Such", nil)
	r.restart(t)
	// the booking stands on a task created before the provider: the undo has to take it first
	p := lastProposal(r.propose(t, h.olga, conv, "Anfragen",
		`{"op":"create_task","project":"BAD","as":"t1","title":"Streichen"}`, maler,
		`{"op":"add_booking","task":"t1","provider":"maler müller","state":"requested"}`,
		`{"op":"add_booking","task":"BAD-2","provider":"Maler Müller"}`,
		`{"op":"update_provider","provider":"Brandt","name":"Elektro Brandt GmbH","website":"https://elektro-brandt.example","phone":"2","sources":{"website":"https://elektro-brandt.example/","phone":"person"}}`))
	if len(p.Items) != 5 || !hasField(p.Items[2], "provider", nil, "Maler Müller") || p.Items[4].Target.Kind != "provider" || !hasField(p.Items[4], "phone", "1", "2") || !hasField(p.Items[4], "name", "Elektro Brandt", "Elektro Brandt GmbH") {
		t.Fatalf("card %+v", p)
	}
	p = h.olga.proposalAction(t, conv, p.ID, "apply", 200)
	if p.Items[1].Result == nil || p.Items[1].Result.Kind != "provider" || p.Items[1].Result.Title != "Maler Müller" {
		t.Errorf("result %+v", p.Items[1])
	}
	book := addressBook(t, h.olga)
	m, b := book["Maler Müller"], book["Elektro Brandt GmbH"]
	if m.Phone == nil || *m.Phone != "0123 111111" || m.Email != nil || m.Address != nil || m.Note == nil || !strings.HasPrefix(*m.Note, "Quelle (") || !strings.HasSuffix(*m.Note, "): https://maler-mueller.example/ (Telefon, Webseite)") {
		t.Errorf("Maler Müller %+v", m)
	}
	if b.Email == nil || *b.Email != "a@brandt.example" || *b.Phone != "2" || !strings.HasPrefix(*b.Note, "Nett.\n\nQuelle (") || strings.Contains(*b.Note, "Telefon") {
		t.Errorf("Brandt %+v", b)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM commissions WHERE contractor_id = ?`, m.ID); n != 2 {
		t.Errorf("%d bookings of the new provider", n)
	}
	p = h.olga.proposalAction(t, conv, p.ID, "undo", 200)
	if p.Error != "" {
		t.Errorf("undo: %s", p.Error)
	}
	book = addressBook(t, h.olga)
	if b = book["Elektro Brandt"]; len(book) != 1 || *b.Phone != "1" || b.Website != nil || *b.Note != "Nett." {
		t.Errorf("after undo %+v", book)
	}
	r.script(says("weiter", "Ok."))
	h.olga.ask(t, conv, "weiter", nil)
	if sent := r.sent(); !strings.Contains(sent, `the service provider "Maler Müller"`) || strings.Contains(sent, "@brandt.example") {
		t.Error("the model was not told what was made, or saw an e-mail address")
	}
}

// What others did with a provider meanwhile stays.
func TestAssistantProviderChangedByOthers(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	create := func(name string) string { return `{"op":"create_provider","name":"` + name + `"}` }
	propose := func(ops ...string) string { return lastProposal(r.propose(t, h.olga, conv, "Test", ops...)).ID }

	// created: changed since, or booked since
	id := propose(create("Anton"), create("Berta"), create("Caesar"))
	h.olga.proposalAction(t, conv, id, "apply", 200)
	book := addressBook(t, h.olga)
	h.pia.patch("/contractors/"+itoa(book["Anton"].ID), map[string]any{"phone": "1"}).ok(t, 200, nil)
	h.pia.post("/tasks/2/commissions", map[string]any{"contractor_id": book["Berta"].ID, "state": "planned"}).ok(t, 201, nil)
	p := h.olga.proposalAction(t, conv, id, "undo", 200)
	if p.Items[0].Note != "it was changed since" || p.Items[1].Note != "it is used by a booking" || p.Items[2].State != "undone" || len(addressBook(t, h.olga)) != 2 {
		t.Errorf("undo %+v", p)
	}

	// updated: one field changed again
	id = propose(`{"op":"update_provider","provider":"Anton","phone":"2","address":"Musterstadt","sources":{"phone":"person","address":"person"}}`)
	h.olga.proposalAction(t, conv, id, "apply", 200)
	h.pia.patch("/contractors/"+itoa(book["Anton"].ID), map[string]any{"phone": "3"}).ok(t, 200, nil)
	p = h.olga.proposalAction(t, conv, id, "undo", 200)
	a := addressBook(t, h.olga)["Anton"]
	if p.Items[0].State != "kept" || p.Items[0].Note != "changed again since: phone" || *a.Phone != "3" || a.Address != nil {
		t.Errorf("undo of an update %+v %+v", p, a)
	}

	// a card that is out of date is not written over somebody's change; a batch is taken back whole
	id = propose(create("Dora"), `{"op":"update_provider","provider":"Anton","phone":"4","sources":{"phone":"person"}}`)
	h.pia.patch("/contractors/"+itoa(a.ID), map[string]any{"phone": "5"}).ok(t, 200, nil)
	p = h.olga.proposalAction(t, conv, id, "apply", 422)
	if !strings.Contains(p.Error, "was changed since the proposal was made") || p.State != assistant.Proposed || len(addressBook(t, h.olga)) != 2 {
		t.Errorf("a stale card %+v", p)
	}
	id = propose(create("Emil"))
	h.pia.post("/contractors", map[string]any{"name": "EMIL"}).ok(t, 201, nil)
	if p = h.olga.proposalAction(t, conv, id, "apply", 422); !strings.Contains(p.Error, `there is a service provider "EMIL" by now`) {
		t.Errorf("a duplicate made meanwhile %+v", p)
	}
	// a later provider with the same row id is not the one the card means
	id = propose(`{"op":"add_booking","task":"BAD-2","provider":"EMIL"}`)
	emil := addressBook(t, h.olga)["EMIL"]
	h.pia.delete("/contractors/"+itoa(emil.ID)).ok(t, 204, nil)
	h.pia.post("/contractors", map[string]any{"name": "Fritz"}).ok(t, 201, nil)
	if p = h.olga.proposalAction(t, conv, id, "apply", 422); !strings.Contains(p.Error, "not there any more") {
		t.Errorf("a provider that is gone %+v", p)
	}
}

func TestAssistantProviderChecks(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	h.olga.post("/contractors", map[string]any{"name": "Fliesen Krause", "phone": "+49 721 5550001", "website": "https://krause.example/"}).ok(t, 201, nil)
	h.olga.post("/contractors", map[string]any{"name": "Fliesen Kurz"}).ok(t, 201, nil)
	r.inst.set(func(i *testInstance) { i.web = true })
	conv := h.olga.conversation(t)
	r.script(fakellm.Rule{When: "Such", Times: 1, Reply: fakellm.Reply{Web: []fakellm.Web{found("x", "https://a.example/kontakt"), {Fetch: "https://weg.example/", Error: "url_not_accessible"}}, Text: "ok"}})
	h.olga.ask(t, conv, "Such", nil)
	for _, c := range []struct{ op, want string }{
		{`{"op":"create_provider"}`, `name is missing`},
		{`{"op":"create_provider","name":"FLIESEN KRAUSE"}`, `there is a service provider "Fliesen Krause" already`},
		{`{"op":"create_provider","name":"davor"}`, `is created earlier in this batch already`},
		{`{"op":"create_provider","name":"A","address":"Weg 1"}`, `sources.address is missing`},
		{`{"op":"create_provider","name":"A","website":"www.a.example","sources":{"website":"person"}}`, `website must be a complete http or https address`},
		{`{"op":"create_provider","name":"A","website":"javascript:alert(1)","sources":{"website":"person"}}`, `website must be a complete http or https address`},
		{`{"op":"create_provider","name":"A","email":"keine","sources":{"email":"person"}}`, `email must be an e-mail address`},
		{`{"op":"create_provider","name":"A","phone":"1","sources":{"phone":"https://a.example/"}}`, `seen there: https://a.example/kontakt`},
		{`{"op":"create_provider","name":"A","phone":"1","sources":{"phone":"https://weg.example/"}}`, `is not a page this conversation searched or opened`},
		{`{"op":"create_provider","name":"A","phone":"1","sources":{"phone":"memory"}}`, `is not a page this conversation searched or opened`},
		{`{"op":"update_provider","phone":"1"}`, `provider is missing`},
		{`{"op":"update_provider","provider":"Unbekannt","phone":"1"}`, `there is no service provider "Unbekannt"`},
		{`{"op":"update_provider","provider":"Fliesen","phone":"1"}`, `did you mean one of: Fliesen Krause, Fliesen Kurz?`},
		{`{"op":"update_provider","provider":"5550001","phone":"1"}`, `there is no service provider "5550001"`},
		{`{"op":"update_provider","provider":"davor","trade":"Maler"}`, `is created in this batch`},
		{`{"op":"update_provider","provider":"Fliesen Kurz","name":"Fliesen Krause"}`, `there is a service provider "Fliesen Krause" already`},
		{`{"op":"update_provider","provider":"Fliesen Krause","phone":"+49 721 5550001"}`, `is like that already: nothing to change`},
		{`{"op":"delete_provider","provider":"Fliesen Krause"}`, `there is no operation "delete_provider". Nothing can be deleted`},
	} {
		evs := r.propose(t, h.olga, conv, "Test", `{"op":"create_provider","name":"davor"}`, c.op)
		if e := toolEvent(evs, "propose_changes"); !e.Failed || !strings.Contains(e.Error, "operation 2") || !strings.Contains(e.Error, c.want) {
			t.Errorf("%s:\n  got  %s\n  want %s", c.op, e.Error, c.want)
		}
	}
	// what may be the same business under another name is on the card, and the model hears it
	for _, op := range []string{
		`{"op":"create_provider","name":"Fliesen Krause GmbH"}`,
		`{"op":"create_provider","name":"Krause & Sohn","phone":"0123/555 0001","sources":{"phone":"person"}}`,
		`{"op":"create_provider","name":"Bäder Klein","website":"http://www.krause.example","sources":{"website":"person"}}`,
	} {
		if p := lastProposal(r.propose(t, h.olga, conv, "Test", op)); len(p.Items) != 1 || p.Items[0].Similar != "Fliesen Krause" {
			t.Errorf("%s: %+v", op, p)
		}
	}
	if !strings.Contains(r.sent(), `looks like "Fliesen Krause", which is in the address book already`) {
		t.Error("the model was not told about the similar one")
	}
	if p := lastProposal(r.propose(t, h.olga, conv, "Test", `{"op":"create_provider","name":"Bäder Klein"}`)); p.Items[0].Similar != "" {
		t.Errorf("not similar: %+v", p)
	}
	// taking a detail out needs no source
	if p := lastProposal(r.propose(t, h.olga, conv, "Test", `{"op":"update_provider","provider":"Fliesen Krause","phone":"none"}`)); !hasField(p.Items[0], "phone", "+49 721 5550001", nil) {
		t.Errorf("cleared: %+v", p)
	}
}

// What BeeProject itself puts next to the provider's web tools holds nothing of the household:
// the declaration carries limits and domains only, what our tools answer does not count as an
// address to open, and the query that runs is the model's own, shown in the chat as it is. What
// a real model writes into a query only a check with a real key can show; here the prompt's
// rule is there.
func TestAssistantProviderSearchPrivacy(t *testing.T) {
	r := newAssistantRig(t)
	people, _ := evalWorld(t, r)
	olga := people["olga"]
	olga.patch("/tasks/1", map[string]any{"description": "Schlüssel liegt unter dem Blumentopf, Gartenstraße 7. Budget 12.000 €."}).ok(t, 200, nil)
	r.inst.set(func(i *testInstance) { i.web = true })
	conv := olga.conversation(t)
	r.script(
		calls("Such", call("get_tasks", `{"refs":["BAD-1"],"comments":true}`), call("get_bookings", `{"project":"BAD"}`)),
		fakellm.Rule{When: "result:get_tasks", Times: 1, Reply: fakellm.Reply{Web: []fakellm.Web{found("Fliesenleger Musterstadt", "https://fliesen-a.example/")}, Text: "Gefunden."}},
	)
	evs := olga.ask(t, conv, "Such einen Fliesenleger in Musterstadt", map[string]any{"task": "BAD-1", "project": "BAD"})
	if e := toolEvent(evs, "web_search"); e.Desc != "Fliesenleger Musterstadt" {
		t.Errorf("the search shown: %+v", e)
	}
	if !strings.Contains(r.sent(), "Blumentopf") {
		t.Fatal("the private text is not in the conversation: the test proves nothing")
	}
	for _, raw := range r.fake.Requests() {
		var req struct {
			Tools []json.RawMessage `json:"tools"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, tool := range req.Tools {
			var def map[string]any
			_ = json.Unmarshal(tool, &def)
			kind, _ := def["type"].(string)
			if !strings.HasPrefix(kind, "web_") {
				continue
			}
			n++
			for k := range def {
				if !strings.Contains(" type name max_uses allowed_callers allowed_domains blocked_domains max_content_tokens citations url_sources ", " "+k+" ") {
					t.Errorf("%s carries %q", kind, k)
				}
			}
			for _, private := range []string{"Blumentopf", "Gartenstra", "Budget", "Olga", "Pia", "Bad", "Elektro"} {
				if strings.Contains(string(tool), private) {
					t.Errorf("%s carries %q", kind, private)
				}
			}
			if strings.HasPrefix(kind, "web_fetch") && !strings.Contains(string(tool), `"client_tool_results":{"type":"none"}`) {
				t.Errorf("our tools' answers count as addresses to open: %s", tool)
			}
		}
		if n != 2 {
			t.Errorf("%d web tools declared", n)
		}
	}
	if !strings.Contains(r.sent(), "its name, the kind of service and the place the person named, and nothing else") {
		t.Error("the prompt lacks the rule for queries")
	}
}
