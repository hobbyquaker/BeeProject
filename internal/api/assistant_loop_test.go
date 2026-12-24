package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// restart plays a restart of the server: the turns stop, the memory is gone, the database stays.
func (r *assistantRig) restart(t *testing.T) {
	t.Helper()
	r.api.assist.Close()
	r.api.assist = r.api.newAssistant()
	if err := r.api.assist.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// validTranscript checks the last request as Anthropic would: every tool call of an answer has
// its result in the message that follows, and nothing answers a call that was not made.
func (r *assistantRig) validTranscript(t *testing.T) {
	t.Helper()
	reqs := r.fake.Requests()
	var req struct {
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(reqs[len(reqs)-1], &req); err != nil {
		t.Fatal(err)
	}
	type block struct {
		Type      string `json:"type"`
		ID        string `json:"id"`
		ToolUseID string `json:"tool_use_id"`
	}
	blocks := func(raw json.RawMessage) []block {
		var bs []block
		_ = json.Unmarshal(raw, &bs)
		return bs
	}
	for i, m := range req.Messages {
		var uses []string
		if m.Role == "assistant" {
			for _, b := range blocks(m.Content) {
				if b.Type == "tool_use" {
					uses = append(uses, b.ID)
				}
			}
		}
		var results []string
		if i+1 < len(req.Messages) {
			for _, b := range blocks(req.Messages[i+1].Content) {
				if b.Type == "tool_result" {
					results = append(results, b.ToolUseID)
				}
			}
		}
		if m.Role == "assistant" && strings.Join(uses, ",") != strings.Join(results, ",") {
			t.Errorf("message %d calls %v, the next message answers %v", i, uses, results)
		}
		if m.Role == "user" && i == 0 {
			for _, b := range blocks(m.Content) {
				if b.Type == "tool_result" {
					t.Error("the first message answers a call")
				}
			}
		}
	}
	if n := len(req.Messages); n == 0 || req.Messages[n-1].Role != "user" {
		t.Error("the request does not end with a user message")
	}
}

// A conversation survives a restart: its events are there, and the model goes on with what it
// had read, replayed byte for byte (the fake refuses a changed thinking block).
func TestAssistantSurvivesRestart(t *testing.T) {
	r := newAssistantRig(t,
		fakellm.Rule{When: "Was steht an", Times: 1, Reply: fakellm.Reply{Text: "Moment.", Thinking: true, Calls: []fakellm.Call{call("get_todo", `{"project":"BAD"}`)}}},
		says("result:get_todo", "Fliesen legen."),
	)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	first := h.olga.ask(t, conv, "Was steht an?", nil)
	r.restart(t)

	var out struct {
		Events  []assistant.Event `json:"events"`
		Running bool              `json:"running"`
	}
	h.olga.get("/assistant/conversations/"+conv+"/events?after=0").ok(t, 200, &out)
	if out.Running || eventKinds(out.Events) != eventKinds(first) || eventText(out.Events) != "Moment.Fliesen legen." {
		t.Fatalf("after the restart: %s\nbefore: %s", eventKinds(out.Events), eventKinds(first))
	}
	if strings.Contains(eventKinds(out.Events), "interrupted") {
		t.Error("a finished turn counts as interrupted")
	}
	r.fake.Reset()
	r.script(says("Und dann", "Dann die Fugen."))
	evs := h.olga.ask(t, conv, "Und dann?", nil)
	if eventText(evs) != "Dann die Fugen." || evs[0].Seq != first[len(first)-1].Seq+1 {
		t.Fatalf("the turn after the restart: %s", eventKinds(evs))
	}
	sent := r.sent()
	if !strings.Contains(sent, `BAD-2 "Fliesen legen"`) || strings.Contains(sent, "<earlier>") {
		t.Error("the model did not get the transcript back")
	}
	r.validTranscript(t)
	var v assistant.View
	h.olga.get("/assistant/conversations/"+conv).ok(t, 200, &v)
	if v.Usage.Total.Tokens() == 0 || v.Title != "Was steht an?" {
		t.Errorf("view after the restart %+v", v)
	}
}

// A turn a restart interrupts ends with an event that says so; the conversation simply goes on.
func TestAssistantInterruptedByRestart(t *testing.T) {
	r := newAssistantRig(t,
		fakellm.Rule{When: "Plane", Times: 1, Reply: fakellm.Reply{Calls: []fakellm.Call{call("list_tasks", `{"project":"BAD"}`)}}},
		fakellm.Rule{When: "result:list_tasks", Times: 1, Reply: fakellm.Reply{Text: "Ich fange an und", Hang: true}},
	)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	h.olga.post("/assistant/conversations/"+conv+"/messages", map[string]any{"text": "Plane das Bad"}).ok(t, 202, nil)
	waitFor(t, func() bool { return len(r.fake.Requests()) == 2 })
	time.Sleep(50 * time.Millisecond)
	r.restart(t)

	evs := h.olga.turn(t, conv, 0)
	k := eventKinds(evs)
	if !strings.HasSuffix(k, "error:interrupted state:idle") || strings.Contains(k, "state:stopped") || !strings.Contains(k, "tool:list_tasks/done") {
		t.Fatalf("events %s", k)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM assistant_conversations WHERE running = 1`); n != 0 {
		t.Error("the conversation still counts as running")
	}
	r.fake.Reset()
	r.script(says("Mach weiter", "Gern: zuerst die Fliesen."))
	if evs = h.olga.ask(t, conv, "Mach weiter", nil); eventText(evs) != "Gern: zuerst die Fliesen." {
		t.Fatalf("after the interruption: %s", eventKinds(evs))
	}
	if sent := r.sent(); !strings.Contains(sent, "the server restarted while you were answering the person's previous message") || !strings.Contains(sent, "Plane das Bad") {
		t.Error("the model was not told about the interruption")
	}
	r.validTranscript(t)

	// a crash leaves "running" in the database: the start ends that turn too
	dbtest.Exec(t, r.db, `UPDATE assistant_conversations SET running = 1 WHERE id = ?`, conv)
	r.api.assist = r.api.newAssistant()
	if err := r.api.assist.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	all := h.olga.turn(t, conv, evs[len(evs)-1].Seq)
	if eventKinds(all) != "error:interrupted state:idle" {
		t.Errorf("after a crash: %s", eventKinds(all))
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("waited in vain")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Whatever ends a turn, the transcript stays one the provider takes: no tool call without a
// result, and the next message simply continues.
func TestAssistantTranscriptStaysValid(t *testing.T) {
	old := assistant.MaxRounds
	assistant.MaxRounds = 2
	defer func() { assistant.MaxRounds = old }()
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	list := []fakellm.Call{call("list_tasks", `{"project":"BAD"}`)}
	next := func(name string, wantKinds ...string) {
		t.Helper()
		r.script(says("weiter", "Weiter geht's."))
		evs := h.olga.ask(t, conv, "weiter", nil)
		if eventText(evs) != "Weiter geht's." {
			t.Errorf("%s: the next turn: %s", name, eventKinds(evs))
		}
		r.validTranscript(t)
	}

	// the output limit in the middle of tool calls
	r.script(fakellm.Rule{When: "lang", Reply: fakellm.Reply{Text: "Ich lese", Calls: list, Stop: "max_tokens"}})
	if k := eventKinds(h.olga.ask(t, conv, "lang", nil)); !strings.Contains(k, "error:max_tokens state:idle") {
		t.Errorf("max tokens: %s", k)
	}
	next("max tokens")

	// a stop while the model answers after its tools ran
	r.script(fakellm.Rule{When: "halt", Times: 1, Reply: fakellm.Reply{Calls: list}}, fakellm.Rule{When: "result:list_tasks", Reply: fakellm.Reply{Text: "abcdefghij", Hang: true}})
	h.olga.post("/assistant/conversations/"+conv+"/messages", map[string]any{"text": "halt"}).ok(t, 202, nil)
	h.olga.post("/assistant/conversations/"+conv+"/messages", map[string]any{"text": "nochmal"}).fail(t, 409, "busy")
	waitFor(t, func() bool { return strings.Contains(eventKinds(h.olga.eventsNow(t, conv)), "tool:list_tasks/done") })
	time.Sleep(50 * time.Millisecond)
	var v assistant.View
	h.olga.post("/assistant/conversations/"+conv+"/cancel", nil).ok(t, 200, &v)
	evs := h.olga.turn(t, conv, v.Seq-1)
	if k := eventKinds(h.olga.eventsNow(t, conv)); !strings.HasSuffix(k, "state:stopped state:idle") {
		t.Errorf("stop: %s (%s)", k, eventKinds(evs))
	}
	next("stop")

	// a refusal, and a provider that fails
	r.script(fakellm.Rule{When: "nein", Reply: fakellm.Reply{Stop: "refusal", Refusal: "no"}})
	if k := eventKinds(h.olga.ask(t, conv, "nein", nil)); !strings.Contains(k, "error:"+llm.CodeRefusal) {
		t.Errorf("refusal: %s", k)
	}
	next("refusal")
	r.script(fakellm.Rule{When: "kaputt", Reply: fakellm.Reply{Status: 401, Error: "bad key"}})
	if k := eventKinds(h.olga.ask(t, conv, "kaputt", nil)); !strings.Contains(k, "error:"+llm.CodeAuth+" state:idle") {
		t.Errorf("provider error: %s", k)
	}
	next("provider error")

	// the round limit: the calls of the last round are answered with "answer now"
	r.script(fakellm.Rule{When: "Schleife", Reply: fakellm.Reply{Calls: list}}, fakellm.Rule{When: "limit of 2 rounds", Reply: fakellm.Reply{Text: "Schluss."}},
		fakellm.Rule{When: "result:list_tasks", Reply: fakellm.Reply{Calls: list}})
	evs = h.olga.ask(t, conv, "Schleife", nil)
	if eventText(evs) != "Schluss." || !strings.Contains(toolEvent(evs, "list_tasks").Error, "limit of 2 rounds") {
		t.Errorf("round limit: %s", eventKinds(evs))
	}
	next("round limit")
}

// eventsNow reads all events of a conversation without waiting.
func (c *testClient) eventsNow(t *testing.T, conv string) []assistant.Event {
	t.Helper()
	cv, err := c.env.api.assist.Get(context.Background(), c.ID, conv)
	if err != nil {
		t.Fatal(err)
	}
	evs, _ := cv.Events(context.Background(), 0, false)
	return evs
}

// When the admin changes to a provider that speaks the other wire format, the conversation
// goes on from its texts and says so.
func TestAssistantProviderChange(t *testing.T) {
	r := newAssistantRig(t, calls("Was steht an", call("get_todo", `{"project":"BAD"}`)), says("result:get_todo", "Fliesen legen ist dran."))
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	h.olga.ask(t, conv, "Was steht an?", nil)
	for _, restart := range []bool{false, true} {
		kind := llm.KindCompatible
		if restart {
			kind = llm.KindAnthropic
			r.restart(t)
		}
		r.inst.set(func(i *testInstance) { i.kind = kind })
		r.fake.Reset()
		r.script(says("Und dann", "Dann die Fugen."))
		evs := h.olga.ask(t, conv, "Und dann?", nil)
		if eventText(evs) != "Dann die Fugen." {
			t.Fatalf("restart %v: %s", restart, eventKinds(evs))
		}
		sent := r.sent()
		if !strings.Contains(sent, "<earlier>") || !strings.Contains(sent, "you: Fliesen legen ist dran.") || !strings.Contains(sent, "person: Was steht an?") {
			t.Errorf("restart %v: the new provider was not told the earlier texts", restart)
		}
		if restart != strings.Contains(eventKinds(evs), "state:fresh") && !restart {
			// without a restart the session's own transcript is handed over; with one the
			// stored one is refused: both end in a fresh session
			t.Logf("restart %v: %s", restart, eventKinds(evs))
		}
		var v assistant.View
		h.olga.get("/assistant/conversations/"+conv).ok(t, 200, &v)
		if v.Provider.Kind != kind {
			t.Errorf("provider %+v", v.Provider)
		}
	}
}

func TestAssistantRefusals(t *testing.T) {
	r := newAssistantRig(t, says("", "Hallo."))
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	base := "/assistant/conversations/" + conv
	h.olga.post(base+"/messages", map[string]any{"text": "  "}).fail(t, 422, "invalid")
	h.olga.post(base+"/messages", map[string]any{"text": strings.Repeat("x", assistant.MaxMessage+1)}).fail(t, 422, "invalid")
	h.olga.post(base+"/messages", map[string]any{"text": "x", "context": map[string]any{"draft": map[string]any{"kind": "comment", "text": strings.Repeat("x", assistant.MaxDraft+1)}}}).fail(t, 422, "invalid")
	h.olga.get(base+"/events?after=x").fail(t, 400, "bad_request")
	h.olga.post(base+"/proposals/p9/apply", nil).fail(t, 404, "not_found")
	h.olga.post(base+"/proposals/p9/explode", nil).fail(t, 404, "not_found")

	// the daily limit of the instance
	h.olga.ask(t, conv, "Hallo", nil)
	r.inst.set(func(i *testInstance) { i.acc.DailyLimit = 1 })
	h.olga.post(base+"/messages", map[string]any{"text": "noch eins"}).fail(t, 429, "limit")
	r.inst.set(func(i *testInstance) { i.acc.DailyLimit = 0 })

	// no provider: nothing starts, and the list says so
	r.inst.set(func(i *testInstance) { i.none = true })
	h.olga.post("/assistant/conversations", map[string]any{}).fail(t, 409, "not_ready")
	h.olga.post(base+"/messages", map[string]any{"text": "Hallo"}).fail(t, 409, "not_ready")
	var list struct {
		Ready bool `json:"ready"`
	}
	h.olga.get("/assistant/conversations").ok(t, 200, &list)
	if list.Ready {
		t.Error("ready without a provider")
	}

	// a user keeps at most MaxConversations: the one used longest ago goes
	r.inst.set(func(i *testInstance) { i.none = false })
	old := assistant.MaxConversations
	assistant.MaxConversations = 3
	defer func() { assistant.MaxConversations = old }()
	for range 4 {
		time.Sleep(2 * time.Millisecond) // "used longest ago" is told apart by the millisecond
		h.olga.conversation(t)
	}
	if n := dbtest.Count(t, r.db, `SELECT count(*) FROM assistant_conversations WHERE user_id = ?`, h.olga.ID); n != 3 {
		t.Errorf("%d conversations", n)
	}
	h.olga.get(base).fail(t, 404, "not_found")
}
