package api

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// B-18: a conversation's prefix is append-only. The scripted model thinks in every answer here,
// and the fake refuses - as Anthropic does - a request that sends a thinking block back under
// another system prompt, other tools or other earlier messages. So every test below fails with
// the error `request` when the prefix of a running conversation moves.

// thinks is an answer with a thinking block.
func thinks(when, text string) fakellm.Rule {
	return fakellm.Rule{When: when, Reply: fakellm.Reply{Text: text, Thinking: true}}
}

// prefix answers the system prompt and the tools of the newest request, as sent.
func (r *assistantRig) prefix(t *testing.T) string {
	t.Helper()
	reqs := r.fake.Requests()
	if len(reqs) == 0 {
		t.Fatal("no request")
	}
	var req struct {
		System json.RawMessage `json:"system"`
		Tools  json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(reqs[len(reqs)-1], &req); err != nil {
		t.Fatal(err)
	}
	return string(req.System) + "\n" + string(req.Tools)
}

// last answers the newest request as plain text.
func (r *assistantRig) last() string {
	reqs := r.fake.Requests()
	if len(reqs) == 0 {
		return ""
	}
	var v any
	var b strings.Builder
	if json.Unmarshal(reqs[len(reqs)-1], &v) == nil {
		flatten(&b, v)
	}
	return b.String() + "\n" + string(reqs[len(reqs)-1])
}

func noError(t *testing.T, what string, evs []assistant.Event) {
	t.Helper()
	if k := eventKinds(evs); strings.Contains(k, "error") || !strings.Contains(k, "state:done") {
		for _, e := range evs {
			if e.Type == "error" {
				t.Logf("error %s: %s", e.Code, e.Text)
			}
		}
		t.Fatalf("%s: %s", what, k)
	}
}

// begin starts a conversation whose model has thought and read with a tool.
func begin(t *testing.T, r *assistantRig, h *household) (conv, prefix string) {
	t.Helper()
	r.script(
		fakellm.Rule{When: "Was steht an", Times: 1, Reply: fakellm.Reply{Text: "Moment.", Thinking: true, Calls: []fakellm.Call{call("get_todo", `{"project":"BAD"}`)}}},
		fakellm.Rule{When: "result:get_todo", Times: 1, Reply: fakellm.Reply{Text: "Fliesen legen ist dran.", Thinking: true}},
		thinks("", "Gut."),
	)
	conv = h.olga.conversation(t)
	noError(t, "the first turn", h.olga.ask(t, conv, "Was steht an?", nil))
	return conv, r.prefix(t)
}

// Whatever changes around a running conversation, its system prompt and tools stay the bytes it
// began with; what the model has to know reaches it with the next message.
func TestAssistantPrefixStaysWhenThingsChange(t *testing.T) {
	type env struct {
		r *assistantRig
		h *household
	}
	cases := []struct {
		name   string
		change func(t *testing.T, e env)
		// told is what the next message's context says ("" for nothing); untold what it must
		// not say
		told string
	}{
		{name: "nothing", change: func(*testing.T, env) {}},
		{name: "a new build with another prompt and other tool descriptions", change: func(t *testing.T, e env) {
			e.r.api.assist.SetBuildMark("\n\nReworded in the next release.")
		}},
		{name: "write access from ask to always", told: `Write access is "always"`, change: func(t *testing.T, e env) {
			e.r.inst.set(func(i *testInstance) { i.acc.Write = assistant.WriteAlways })
		}},
		{name: "the household's instructions", told: "Bitte immer duzen.", change: func(t *testing.T, e env) {
			e.r.inst.set(func(i *testInstance) { i.acc.SharedInstructions = "Bitte immer duzen." })
		}},
		{name: "the person's own instructions", told: "Antworte in Stichpunkten.", change: func(t *testing.T, e env) {
			e.h.olga.put("/assistant/instructions", map[string]any{"instructions": "Antworte in Stichpunkten."}).ok(t, 200, nil)
		}},
		{name: "a new memory note", change: func(t *testing.T, e env) {
			e.h.olga.post("/assistant/notes", map[string]any{"scope": "personal", "text": "Olga plant gern am Sonntag"}).ok(t, 201, nil)
			e.h.pia.post("/assistant/notes", map[string]any{"scope": "shared", "text": "Die Heizung wird im Oktober gewartet"}).ok(t, 201, nil)
		}},
		{name: "another project", told: `GAR "Project GAR", owner`, change: func(t *testing.T, e env) {
			dbtest.Project(t, e.r.db, "GAR", e.h.olga.ID)
		}},
		{name: "the model", change: func(t *testing.T, e env) {
			e.r.inst.set(func(i *testInstance) { i.model = "claude-fable-5-2" })
		}},
	}
	for _, tc := range cases {
		for _, restart := range []bool{false, true} {
			name := tc.name
			if restart {
				name += ", and a restart"
			}
			t.Run(name, func(t *testing.T) {
				r := newAssistantRig(t)
				h := newHousehold(t, r)
				e := env{r, h}
				conv, before := begin(t, r, h)
				tc.change(t, e)
				if restart {
					mark := ""
					if strings.Contains(tc.name, "build") {
						mark = "\n\nReworded in the next release."
					}
					r.restart(t)
					r.api.assist.SetBuildMark(mark)
				}
				r.fake.Reset()
				evs := h.olga.ask(t, conv, "Und dann?", map[string]any{"lang": "en"})
				noError(t, "the turn after the change", evs)
				if strings.Contains(eventKinds(evs), "state:fresh") {
					t.Errorf("the conversation started over: %s", eventKinds(evs))
				}
				if after := r.prefix(t); after != before {
					t.Errorf("the prefix changed under the conversation:\n%s\n\n%s", before, after)
				}
				sent := r.last()
				if !strings.Contains(sent, `"type":"thinking"`) || !strings.Contains(sent, "Fugen ziehen") {
					t.Error("the request does not carry the earlier reasoning and tool result")
				}
				if tc.told != "" && (!strings.Contains(sent, "changed since this conversation began") || !strings.Contains(sent, tc.told)) {
					t.Errorf("the model was not told %q", tc.told)
				}
				if tc.told == "" && strings.Contains(sent, "changed since this conversation began") {
					t.Error("the model was told of a change although nothing it must know changed")
				}
				// told once: the next message does not repeat it, and still fits
				r.fake.Reset()
				noError(t, "the turn after that", h.olga.ask(t, conv, "Und danach?", nil))
				if strings.Count(r.last(), "changed since this conversation began") > strings.Count(sent, "changed since this conversation began") {
					t.Error("the change was told twice")
				}
				if after := r.prefix(t); after != before {
					t.Error("the prefix changed with the second message")
				}
				r.validTranscript(t)

				// a conversation begun now gets the build's and the settings' prompt of now
				other := h.olga.conversation(t)
				r.fake.Reset()
				noError(t, "a new conversation", h.olga.ask(t, other, "Hallo", nil))
				fresh := r.prefix(t)
				changes := tc.name != "nothing" && tc.name != "the model"
				if changes == (fresh == before) {
					t.Errorf("a new conversation's prefix: changed %v, want %v", fresh != before, changes)
				}
			})
		}
	}
}

// When the instance allows more than a conversation was given, the session is declared anew:
// the new tools are there, everything read stays, only the model's earlier reasoning goes
// (it belongs to the old tools). No error and no starting over.
func TestAssistantPrefixGrowsWithTheSettings(t *testing.T) {
	cases := map[string]struct {
		start, grant func(i *testInstance)
		tool         string
	}{
		"web research switched on": {func(*testInstance) {}, func(i *testInstance) { i.web = true }, `"name":"web_search"`},
		"the wiki switched on":     {func(i *testInstance) { i.acc.Wiki = false }, func(i *testInstance) { i.acc.Wiki = true }, `"name":"wiki_page"`},
		"write access switched on": {func(i *testInstance) { i.acc.Write = assistant.WriteOff }, func(i *testInstance) { i.acc.Write = assistant.WriteAsk }, `"name":"propose_changes"`},
		"shared notes switched on": {func(i *testInstance) { i.acc.SharedNotes = false }, func(i *testInstance) { i.acc.SharedNotes = true }, `"personal","shared"]`},
	}
	for name, tc := range cases {
		for _, restart := range []bool{false, true} {
			name := name
			if restart {
				name += ", and a restart"
			}
			t.Run(name, func(t *testing.T) {
				r := newAssistantRig(t)
				h := newHousehold(t, r)
				r.inst.set(tc.start)
				conv, before := begin(t, r, h)
				if strings.Contains(before, tc.tool) {
					t.Fatalf("%s is declared before it is allowed", tc.tool)
				}
				r.inst.set(tc.grant)
				if restart {
					r.restart(t)
				}
				r.fake.Reset()
				evs := h.olga.ask(t, conv, "Und dann?", nil)
				noError(t, "the turn after the switch", evs)
				if strings.Contains(eventKinds(evs), "state:fresh") {
					t.Errorf("the conversation started over: %s", eventKinds(evs))
				}
				sent := r.last()
				if !strings.Contains(r.prefix(t), tc.tool) {
					t.Errorf("%s is not declared after the switch", tc.tool)
				}
				if !strings.Contains(sent, "Fugen ziehen") || strings.Contains(sent, "<earlier>") {
					t.Error("the conversation lost what it had read")
				}
				if strings.Contains(sent, `"type":"thinking"`) {
					t.Error("reasoning made under the old tools was sent under the new ones")
				}
				// from here on it is an ordinary conversation again, across a restart
				after := r.prefix(t)
				r.restart(t)
				r.fake.Reset()
				noError(t, "the turn after that", h.olga.ask(t, conv, "Und danach?", nil))
				if r.prefix(t) != after || !strings.Contains(r.last(), `"type":"thinking"`) {
					t.Error("the new prefix did not stay, or the new reasoning was not sent back")
				}
				r.validTranscript(t)
			})
		}
	}
}

// When something is taken away, the conversation must not keep it: neither the tool nor what
// the tool returned. It goes on in a new session that is told the earlier texts - silently.
func TestAssistantPrefixShrinksWithTheSettings(t *testing.T) {
	cases := map[string]struct {
		start, withdraw func(i *testInstance)
		tool            string
	}{
		"web research switched off": {func(i *testInstance) { i.web = true }, func(i *testInstance) { i.web = false }, `"name":"web_search"`},
		"the wiki switched off":     {func(*testInstance) {}, func(i *testInstance) { i.acc.Wiki = false }, `"name":"wiki_page"`},
		"write access switched off": {func(*testInstance) {}, func(i *testInstance) { i.acc.Write = assistant.WriteOff }, `"name":"propose_changes"`},
		"shared notes switched off": {func(*testInstance) {}, func(i *testInstance) { i.acc.SharedNotes = false }, `"personal","shared"]`},
	}
	for name, tc := range cases {
		for _, restart := range []bool{false, true} {
			name := name
			if restart {
				name += ", and a restart"
			}
			t.Run(name, func(t *testing.T) {
				r := newAssistantRig(t)
				h := newHousehold(t, r)
				r.inst.set(tc.start)
				conv, before := begin(t, r, h)
				if !strings.Contains(before, tc.tool) {
					t.Fatalf("%s is not declared while it is allowed", tc.tool)
				}
				r.inst.set(tc.withdraw)
				if restart {
					r.restart(t)
				}
				r.fake.Reset()
				evs := h.olga.ask(t, conv, "Und dann?", nil)
				noError(t, "the turn after the switch", evs)
				sent := r.last()
				if strings.Contains(r.prefix(t), tc.tool) {
					t.Errorf("%s is still offered after it was taken away", tc.tool)
				}
				if !strings.Contains(sent, "<earlier>") || !strings.Contains(sent, "you: Moment.Fliesen legen ist dran.") || strings.Contains(sent, "tool_result") {
					t.Error("the new session was not told the earlier texts, or got the old tool results")
				}
				if len(r.fake.Requests()) != 1 {
					t.Errorf("%d requests: the provider was asked with the old conversation first", len(r.fake.Requests()))
				}
				after := r.prefix(t)
				r.restart(t)
				r.fake.Reset()
				noError(t, "the turn after that", h.olga.ask(t, conv, "Und danach?", nil))
				if r.prefix(t) != after || strings.Count(r.last(), "<earlier>") != 1 || !strings.Contains(r.last(), `"type":"thinking"`) {
					t.Error("the new session did not go on as an ordinary conversation")
				}
				r.validTranscript(t)
			})
		}
	}
}

// insertStored puts a conversation into the database as a build stored it.
func insertStored(t *testing.T, r *assistantRig, userID int64, file, id string, edit func(transcript string) string) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Title, Lang, ProviderID, ProviderLabel, ProviderKind, Model string
		Seq                                                         int
		State, Transcript                                           string
		Created, Updated                                            string
		Events                                                      []struct {
			Seq     int             `json:"seq"`
			Type    string          `json:"type"`
			Data    json.RawMessage `json:"data"`
			Created string          `json:"created_at"`
		}
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		c.Transcript = edit(c.Transcript)
	}
	if _, err := r.db.Exec(`INSERT INTO assistant_conversations (id, user_id, title, lang, provider_id, provider_label, provider_kind, model, seq, running, state, transcript, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?)`, id, userID, c.Title, c.Lang, c.ProviderID, c.ProviderLabel, c.ProviderKind, c.Model, c.Seq, c.State, []byte(c.Transcript), c.Created, c.Updated); err != nil {
		t.Fatal(err)
	}
	for _, e := range c.Events {
		if _, err := r.db.Exec(`INSERT INTO assistant_events (conversation_id, seq, type, data, created_at) VALUES (?, ?, ?, ?, ?)`, id, e.Seq, e.Type, string(e.Data), e.Created); err != nil {
			t.Fatal(err)
		}
	}
}

// Conversations of an instance that ran before B-18 were stored by a build without the prefix: their
// transcripts carry thinking blocks and no prefix, and today's prompt is not the one they were
// made with. testdata/assistant_conversation_before_b18.json is such a row, written by that
// build (commit ca37607) from a conversation with a tool call and a web search. It simply goes
// on: with everything it read, without the reasoning nobody can send back any more.
func TestAssistantConversationStoredBeforeB18GoesOn(t *testing.T) {
	r := newAssistantRig(t, thinks("", "Dann die Fugen."))
	r.inst.set(func(i *testInstance) { i.web = true })
	h := newHousehold(t, r)
	insertStored(t, r, h.olga.ID, "testdata/assistant_conversation_before_b18.json", "legacy1", nil)
	r.fake.Trust("enc-3-0-0") // the search result that build's provider gave out

	var list struct {
		Conversations []assistant.View `json:"conversations"`
	}
	h.olga.get("/assistant/conversations").ok(t, 200, &list)
	if len(list.Conversations) != 1 || list.Conversations[0].Title != "Was steht an?" || !list.Conversations[0].Web {
		t.Fatalf("the stored conversation: %+v", list)
	}
	evs := h.olga.ask(t, "legacy1", "Und dann?", nil)
	noError(t, "the first turn after the deploy", evs)
	if k := eventKinds(evs); strings.Contains(k, "state:fresh") {
		t.Errorf("it started over: %s", k)
	}
	if n := len(r.fake.Requests()); n != 1 {
		t.Errorf("%d requests: a refused one came first", n)
	}
	sent := r.last()
	for _, want := range []string{"Fugen ziehen", "web_search_tool_result", "Fliesenkleber flexibel Preis", "Was kostet Fliesenkleber?", "Und dann?"} {
		if !strings.Contains(sent, want) {
			t.Errorf("the request lacks %q", want)
		}
	}
	if strings.Contains(sent, `"type":"thinking"`) || strings.Contains(sent, "<earlier>") {
		t.Error("the old reasoning was sent, or the conversation was reduced to its texts")
	}
	r.validTranscript(t)
	// and from now on it is a conversation like any other: its reasoning is kept and sent back
	// under the prefix it got, across a restart and a new build
	before := r.prefix(t)
	r.restart(t)
	r.api.assist.SetBuildMark("\n\nAnother release.")
	r.fake.Reset()
	noError(t, "the second turn", h.olga.ask(t, "legacy1", "Und danach?", nil))
	if r.prefix(t) != before || !strings.Contains(r.last(), `"type":"thinking"`) {
		t.Error("the conversation's new prefix did not stay")
	}
	var v assistant.View
	h.olga.get("/assistant/conversations/legacy1").ok(t, 200, &v)
	if v.Usage.Total.Tokens() <= 21733 || !v.Web || v.Searches != 1 {
		t.Errorf("the stored usage and web mark: %+v", v)
	}
}

// The same row under a provider of the other wire format, and one whose transcript is damaged:
// both go on from their texts.
func TestAssistantConversationStoredBeforeB18OtherProvider(t *testing.T) {
	for name, edit := range map[string]func(string) string{
		"other format": nil,
		"damaged":      func(s string) string { return s[:len(s)/2] },
	} {
		t.Run(name, func(t *testing.T) {
			r := newAssistantRig(t, says("", "Dann die Fugen."))
			if edit == nil {
				r.inst.set(func(i *testInstance) { i.kind = llm.KindCompatible })
			}
			h := newHousehold(t, r)
			insertStored(t, r, h.olga.ID, "testdata/assistant_conversation_before_b18.json", "legacy2", edit)
			evs := h.olga.ask(t, "legacy2", "Und dann?", nil)
			noError(t, "the turn", evs)
			if sent := r.last(); !strings.Contains(sent, "<earlier>") || !strings.Contains(sent, "you: Moment.Fliesen legen ist dran.") {
				t.Error("the session was not told the earlier texts")
			}
		})
	}
}

// The safety net. If a provider still refuses a stored conversation - its thinking blocks, or
// for a reason nobody foresaw - the person never has to start a new conversation: the server
// retries without the reasoning, then from the texts, and only then shows an error.
func TestAssistantProviderRefusesStoredConversation(t *testing.T) {
	// the stored prefix of a conversation is damaged: the thinking blocks no longer fit it
	spoil := func(t *testing.T, r *assistantRig, conv string) {
		t.Helper()
		r.api.assist.Forget()
		var tr []byte
		if err := r.db.QueryRow(`SELECT transcript FROM assistant_conversations WHERE id = ?`, conv).Scan(&tr); err != nil {
			t.Fatal(err)
		}
		edited := strings.Replace(string(tr), "# This conversation", "# This conversation (edited)", 1)
		if edited == string(tr) {
			t.Fatal("the stored transcript carries no system prompt")
		}
		if _, err := r.db.Exec(`UPDATE assistant_conversations SET transcript = ? WHERE id = ?`, []byte(edited), conv); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("thinking blocks refused", func(t *testing.T) {
		r := newAssistantRig(t)
		h := newHousehold(t, r)
		conv, _ := begin(t, r, h)
		spoil(t, r, conv)
		r.fake.Reset()
		evs := h.olga.ask(t, conv, "Und dann?", nil)
		noError(t, "the turn", evs)
		reqs := r.fake.Requests()
		if len(reqs) != 2 || !strings.Contains(string(reqs[0]), `"type":"thinking"`) || strings.Contains(string(reqs[1]), `"type":"thinking"`) {
			t.Fatalf("%d requests; the second must be the first without its thinking blocks", len(reqs))
		}
		if sent := r.last(); !strings.Contains(sent, "Fugen ziehen") || strings.Contains(sent, "<earlier>") || strings.Contains(eventKinds(evs), "fresh") {
			t.Error("the conversation lost what it had read")
		}
		// the repair is stored: the next turn, after a restart, is accepted at once
		r.restart(t)
		r.fake.Reset()
		noError(t, "the next turn", h.olga.ask(t, conv, "Und danach?", nil))
		if n := len(r.fake.Requests()); n != 1 {
			t.Errorf("%d requests for the next turn", n)
		}
		r.validTranscript(t)
	})
	t.Run("refused for another reason", func(t *testing.T) {
		r := newAssistantRig(t)
		h := newHousehold(t, r)
		conv, _ := begin(t, r, h)
		r.script(fakellm.Rule{When: "Und dann", Times: 1, Reply: fakellm.Reply{Status: 400, Error: "messages.3: something this build does not know about"}}, thinks("", "Dann die Fugen."))
		r.fake.Reset()
		evs := h.olga.ask(t, conv, "Und dann?", nil)
		noError(t, "the turn", evs)
		if !strings.Contains(eventKinds(evs), "state:fresh") || eventText(evs) != "Dann die Fugen." {
			t.Errorf("the turn: %s", eventKinds(evs))
		}
		if sent := r.last(); !strings.Contains(sent, "<earlier>") || !strings.Contains(sent, "person: Was steht an?") || !strings.Contains(sent, "Und dann?") {
			t.Error("the new session was not told the earlier texts and the question")
		}
		r.restart(t)
		r.fake.Reset()
		noError(t, "the next turn", h.olga.ask(t, conv, "Und danach?", nil))
		if n := len(r.fake.Requests()); n != 1 || strings.Contains(r.last(), "Fugen ziehen") {
			t.Errorf("%d requests for the next turn, or the refused transcript came back", n)
		}
	})
	t.Run("refused whatever is sent", func(t *testing.T) {
		r := newAssistantRig(t)
		h := newHousehold(t, r)
		conv, before := begin(t, r, h)
		r.script(fakellm.Rule{When: "Und dann", Reply: fakellm.Reply{Status: 400, Error: "Your credit balance is too low to access the API."}}, thinks("", "Jetzt geht es."))
		r.fake.Reset()
		evs := h.olga.ask(t, conv, "Und dann?", nil)
		k := eventKinds(evs)
		if !strings.Contains(k, "error:request") || strings.Contains(k, "fresh") || !strings.Contains(k, "state:idle") {
			t.Fatalf("the turn: %s", k)
		}
		for _, e := range evs {
			if e.Type == "error" && !strings.Contains(e.Text, "credit balance") {
				t.Errorf("the error does not carry the provider's words: %q", e.Text)
			}
		}
		if n := len(r.fake.Requests()); n != 2 {
			t.Errorf("%d requests: the conversation as it is, then once from its texts", n)
		}
		// nothing was lost by trying: the conversation still has its transcript and prefix
		for _, restart := range []bool{false, true} {
			if restart {
				r.restart(t)
			}
			r.fake.Reset()
			noError(t, "the turn after the provider recovered", h.olga.ask(t, conv, "Geht es wieder?", nil))
			if sent := r.last(); r.prefix(t) != before || !strings.Contains(sent, "Fugen ziehen") || !strings.Contains(sent, `"type":"thinking"`) || strings.Contains(sent, "<earlier>") {
				t.Errorf("restart %v: the conversation did not keep its transcript", restart)
			}
		}
	})
	t.Run("a first message is not retried", func(t *testing.T) {
		r := newAssistantRig(t, fakellm.Rule{When: "", Reply: fakellm.Reply{Status: 400, Error: "no"}})
		h := newHousehold(t, r)
		evs := h.olga.ask(t, h.olga.conversation(t), "Hallo", nil)
		if n := len(r.fake.Requests()); n != 1 || !strings.Contains(eventKinds(evs), "error:request") {
			t.Errorf("%d requests, %s", n, eventKinds(evs))
		}
	})
}

// A stop, a restart in the middle of a turn and an answer cut off leave a conversation that the
// provider takes: the fake checks, as the API does, that every tool call is answered in the next
// turn and that thinking blocks come back under what they were made in.
func TestAssistantThinkingSurvivesStopAndRestart(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv, before := begin(t, r, h)
	// an answer cut off in the middle of a tool call
	r.script(fakellm.Rule{When: "Lang", Times: 1, Reply: fakellm.Reply{Text: "Also", Thinking: true, Stop: "max_tokens", Calls: []fakellm.Call{call("get_todo", `{"project":"BAD"}`)}}}, thinks("", "Weiter."))
	if k := eventKinds(h.olga.ask(t, conv, "Lang bitte", nil)); !strings.Contains(k, "error:max_tokens") {
		t.Fatalf("cut off: %s", k)
	}
	noError(t, "after the cut", h.olga.ask(t, conv, "Und?", nil))
	// a turn that hangs and is cut by a restart; the next message follows a user message
	r.script(fakellm.Rule{When: "Warte", Times: 1, Reply: fakellm.Reply{Text: "Ich", Thinking: true, Hang: true}}, thinks("", "Weiter."))
	var v assistant.View
	h.olga.get("/assistant/conversations/"+conv).ok(t, 200, &v)
	h.olga.post("/assistant/conversations/"+conv+"/messages", map[string]any{"text": "Warte mal"}).ok(t, 202, nil)
	waitFor(t, func() bool { return strings.Contains(r.last(), "Warte mal") })
	r.restart(t)
	r.fake.Reset()
	noError(t, "after the restart", h.olga.ask(t, conv, "Bist du da?", nil))
	if sent := r.last(); !strings.Contains(sent, "Warte mal") || r.prefix(t) != before {
		t.Error("the lost message was not told, or the prefix changed")
	}
	// a stop while it hangs, without a restart: the stopped message stays in the session, the
	// next one follows it directly (two user messages in a row)
	r.script(fakellm.Rule{When: "Halt", Times: 1, Reply: fakellm.Reply{Text: "Ich", Thinking: true, Hang: true}}, thinks("", "Weiter."))
	h.olga.post("/assistant/conversations/"+conv+"/messages", map[string]any{"text": "Halt gleich"}).ok(t, 202, nil)
	waitFor(t, func() bool { return strings.Contains(r.last(), "Halt gleich") })
	h.olga.post("/assistant/conversations/"+conv+"/cancel", nil).ok(t, 200, nil)
	h.olga.turn(t, conv, v.Seq)
	r.fake.Reset()
	noError(t, "after the stop", h.olga.ask(t, conv, "Noch da?", nil))
	if sent := r.last(); !strings.Contains(sent, "Halt gleich") || !strings.Contains(sent, `"type":"thinking"`) {
		t.Error("the stopped message or the reasoning is missing")
	}
}
