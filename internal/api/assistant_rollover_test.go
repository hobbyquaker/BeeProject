package api

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// B-20: a conversation has no end. Its record at the provider has a size - every page read on
// the web stays in it and is sent again with every request - and when that is long, the next
// message goes on in a new session from the conversation's texts. Nobody is told to start over.
// The fake counts tokens by the size of each request here, cuts pages as the provider's tool
// does, and still refuses a thinking block that comes back under another prefix (B-18).

// bounds sets the rollover's bounds for a test.
func bounds(t *testing.T, roll, cold, hard int, life time.Duration) {
	t.Helper()
	r, c, h, l := assistant.RollContext, assistant.ColdContext, assistant.HardContext, assistant.CacheLife
	assistant.RollContext, assistant.ColdContext, assistant.HardContext, assistant.CacheLife = roll, cold, hard, life
	t.Cleanup(func() {
		assistant.RollContext, assistant.ColdContext, assistant.HardContext, assistant.CacheLife = r, c, h, l
	})
}

// research is an answer that searches and reads pages far longer than a page may be.
func research(n, pages int) fakellm.Reply {
	rep := fakellm.Reply{Thinking: true, Cite: true, Text: fmt.Sprintf("Antwort %d: Modell M%d ist das leiseste.", n, n)}
	var results []fakellm.WebResult
	for p := range pages {
		results = append(results, fakellm.WebResult{URL: fmt.Sprintf("https://laden.example/geraet-%d-%d", n, p), Title: fmt.Sprintf("Gerät %d/%d", n, p)})
	}
	rep.Web = append(rep.Web, fakellm.Web{Search: fmt.Sprintf("Geschirrspüler leise %d", n), Results: results})
	for p := range pages {
		rep.Web = append(rep.Web, fakellm.Web{Fetch: results[p].URL, Title: results[p].Title, Text: strings.Repeat(fmt.Sprintf("Seitentext-%d-%d ", n, p), 20000)})
	}
	return rep
}

func rolled(evs []assistant.Event) string {
	for _, e := range evs {
		if e.Type == "state" && e.State == "rolled" {
			return e.Code
		}
	}
	return ""
}

func lastUsage(evs []assistant.Event) *assistant.UsageEvent {
	var u *assistant.UsageEvent
	for _, e := range evs {
		if e.Usage != nil {
			u = e.Usage
		}
	}
	return u
}

// Dozens of questions with web research, a restart and changed settings in between: every one is
// answered, the record rolls over several times, each request of a session carries the bytes of
// the one before (one request per question: the provider never refused one), and what the model
// is told after a rollover are the texts and the pages, not what the pages said.
func TestAssistantLongConversationRollsOver(t *testing.T) {
	bounds(t, 60_000, 1_000_000, 1_000_000, time.Hour)
	r := newAssistantRig(t)
	r.meter = true
	h := newHousehold(t, r)
	r.inst.set(func(i *testInstance) { i.web = true })
	conv := h.olga.conversation(t)
	rolls, peak := 0, 0
	for n := 1; n <= 36; n++ {
		switch n {
		case 9, 23:
			r.restart(t)
		case 14:
			r.inst.set(func(i *testInstance) { i.acc.SharedInstructions = "Immer in Euro rechnen." })
		case 19:
			// other web settings: the tools change, the session is declared anew with what it read
			r.inst.set(func(i *testInstance) { i.pageTokens = 4000 })
		case 27:
			r.inst.set(func(i *testInstance) { i.acc.Write = assistant.WriteAlways })
		}
		r.script(fakellm.Rule{When: fmt.Sprintf("Frage %d?", n), Reply: research(n, 3)})
		r.fake.Reset()
		evs := h.olga.ask(t, conv, fmt.Sprintf("Frage %d?", n), nil)
		noError(t, fmt.Sprintf("question %d", n), evs)
		if got := len(r.fake.Requests()); got != 1 {
			t.Fatalf("question %d took %d requests: the provider refused one", n, got)
		}
		if strings.Contains(eventKinds(evs), "state:fresh") {
			t.Fatalf("question %d: %s", n, eventKinds(evs))
		}
		r.validTranscript(t)
		u := lastUsage(evs)
		if u == nil || u.Turn.WebSearches != 1 || u.Turn.WebFetches != 3 || u.TurnCost == nil || *u.TurnCost <= 0 || u.Budget != 60_000 {
			t.Fatalf("question %d: usage %+v", n, u)
		}
		peak = max(peak, u.Context)
		sent := r.last()
		if why := rolled(evs); why != "" {
			rolls++
			if why != assistant.RolledLength {
				t.Errorf("question %d rolled over for %q", n, why)
			}
			for _, want := range []string{"<earlier>", fmt.Sprintf("person: Frage %d?", n-1), fmt.Sprintf("you: Antwort %d: Modell M%d", n-1, n-1), fmt.Sprintf("https://laden.example/geraet-%d-0", n-1), "person: Frage 1?"} {
				if !strings.Contains(sent, want) {
					t.Errorf("question %d: the new session was not told %q", n, want)
				}
			}
			if strings.Contains(sent, "Seitentext-") || strings.Contains(sent, `"type":"thinking"`) || strings.Contains(sent, "web_fetch_tool_result") {
				t.Errorf("question %d: the new session carries what the old one read", n)
			}
			if u.Context > 3*8_000+12_000 {
				t.Errorf("question %d: %d tokens right after a rollover", n, u.Context)
			}
		} else if n > 1 && !strings.Contains(sent, fmt.Sprintf("Seitentext-%d-2", n-1)) && n != 19 {
			t.Errorf("question %d: the session lost the page of the question before", n)
		}
		// a page is cut at the bound the instance had when it was read: 8,000 tokens, 4,000 from question 19 on
		limit := 8000 * 4
		if n-1 >= 19 {
			limit = 4000 * 4
		}
		unit := fmt.Sprintf("Seitentext-%d-0 ", n-1)
		if strings.Count(string(r.fake.Requests()[0]), unit) > limit/len(unit)+1 {
			t.Errorf("question %d: a page of the question before is longer than its bound", n)
		}
	}
	if rolls < 4 {
		t.Errorf("%d rollovers in 36 questions", rolls)
	}
	if peak > 60_000+3*8_000+10_000 {
		t.Errorf("the context reached %d tokens", peak)
	}
	var v assistant.View
	h.olga.get("/assistant/conversations/"+conv).ok(t, 200, &v)
	if v.Usage.Total.WebSearches != 36 || v.Searches != 36 || !v.Web {
		t.Errorf("the conversation: %+v", v)
	}
}

// A conversation that an earlier build ended at its limit ("full", a transcript of 600 KiB)
// simply goes on with the next message.
func TestAssistantConversationAtTheOldLimitGoesOn(t *testing.T) {
	r := newAssistantRig(t)
	r.meter = true
	h := newHousehold(t, r)
	r.inst.set(func(i *testInstance) { i.web, i.pageTokens = true, 20000 })
	conv := h.olga.conversation(t)
	for n := 1; n <= 2; n++ {
		r.script(fakellm.Rule{When: fmt.Sprintf("Frage %d?", n), Reply: research(n, 4)})
		noError(t, "research", h.olga.ask(t, conv, fmt.Sprintf("Frage %d?", n), nil))
	}
	r.api.assist.Forget()
	var size int
	if err := r.db.QueryRow(`SELECT length(transcript) FROM assistant_conversations WHERE id = ?`, conv).Scan(&size); err != nil || size < 600<<10 {
		t.Fatalf("the stored transcript has %d bytes (%v)", size, err)
	}
	// as the build before left it: full, at 247,000 tokens, with the error on the page
	if _, err := r.db.Exec(`UPDATE assistant_conversations SET state = json_set(state, '$.full', json('true'), '$.context', 247000) WHERE id = ?`, conv); err != nil {
		t.Fatal(err)
	}
	r.inst.set(func(i *testInstance) { i.pageTokens = 0 })
	r.restart(t)
	r.script(fakellm.Rule{When: "Mach bitte weiter", Reply: fakellm.Reply{Text: "Gern: M2 ist leiser.", Thinking: true}}, thinks("", "Ja."))
	r.fake.Reset()
	evs := h.olga.ask(t, conv, "Mach bitte weiter.", nil)
	noError(t, "the message after the limit", evs)
	if rolled(evs) != assistant.RolledLength || eventText(evs) != "Gern: M2 ist leiser." || len(r.fake.Requests()) != 1 {
		t.Fatalf("the turn: %s, %d requests", eventKinds(evs), len(r.fake.Requests()))
	}
	sent := r.last()
	if !strings.Contains(sent, "person: Frage 2?") || !strings.Contains(sent, "https://laden.example/geraet-2-0") || strings.Contains(sent, "Seitentext-") || len(sent) > 400<<10 {
		t.Errorf("the new session: %d bytes", len(sent))
	}
	noError(t, "the next message", h.olga.ask(t, conv, "Sicher?", nil))
	r.api.assist.Forget()
	var full any
	if err := r.db.QueryRow(`SELECT json_extract(state, '$.full') FROM assistant_conversations WHERE id = ?`, conv).Scan(&full); err != nil || full != nil {
		t.Errorf("the conversation still counts as full: %v (%v)", full, err)
	}
}

// The first request after a rollover fails (the provider is down): the message sent again starts
// the new session once more, so the earlier texts are told once, and the conversation goes on.
func TestAssistantRolloverSurvivesAFailedRequest(t *testing.T) {
	bounds(t, 10_000, 1_000_000, 1_000_000, time.Hour)
	r := newAssistantRig(t)
	r.meter = true
	h := newHousehold(t, r)
	r.inst.set(func(i *testInstance) { i.web = true })
	conv := h.olga.conversation(t)
	r.script(fakellm.Rule{When: "Frage 1?", Reply: research(1, 3)})
	noError(t, "the first", h.olga.ask(t, conv, "Frage 1?", nil))
	r.script(fakellm.Rule{When: "Frage 2?", Times: 2, Reply: fakellm.Reply{Status: 500, Error: "down"}}, fakellm.Rule{When: "Frage 2?", Reply: fakellm.Reply{Text: "M1.", Thinking: true}})
	evs := h.olga.ask(t, conv, "Frage 2?", nil)
	if k := eventKinds(evs); rolled(evs) != assistant.RolledLength || !strings.Contains(k, "error") {
		t.Fatalf("the failed turn: %s", k)
	}
	for _, restart := range []bool{false, true} {
		if restart {
			r.restart(t)
		}
		if !restart {
			// twice: the adapter tries a failed request once more by itself
			r.script(fakellm.Rule{When: "Frage 2?", Times: 2, Reply: fakellm.Reply{Status: 500, Error: "down"}})
			if evs := h.olga.ask(t, conv, "Frage 2?", nil); rolled(evs) != "" || !strings.Contains(eventKinds(evs), "error") {
				t.Fatalf("the second failed turn: %s", eventKinds(evs))
			}
		}
	}
	r.script(fakellm.Rule{When: "Frage 2?", Reply: fakellm.Reply{Text: "M1.", Thinking: true}})
	r.fake.Reset()
	evs = h.olga.ask(t, conv, "Frage 2?", nil)
	noError(t, "sent again", evs)
	sent := string(r.fake.Requests()[0])
	if rolled(evs) != "" || strings.Contains(eventKinds(evs), "fresh") || strings.Count(sent, `\u003cearlier\u003e`) != 1 || strings.Count(sent, `"role":"user"`) != 1 || strings.Contains(sent, "Seitentext-") {
		t.Errorf("the turn after the failures: %s; %d earlier blocks, %d user messages", eventKinds(evs), strings.Count(sent, `\u003cearlier\u003e`), strings.Count(sent, `"role":"user"`))
	}
	if !strings.Contains(r.last(), "person: Frage 1?") {
		t.Error("the texts were not told")
	}
	r.validTranscript(t)
}

// After a rest longer than the provider keeps its cache, a long record would be paid in full
// again for one question: the conversation rolls over at a lower bound. While the cache is warm
// it does not.
func TestAssistantRollsOverWhenTheCacheIsCold(t *testing.T) {
	bounds(t, 1_000_000, 20_000, 1_000_000, time.Hour)
	r := newAssistantRig(t)
	r.meter = true
	h := newHousehold(t, r)
	r.inst.set(func(i *testInstance) { i.web = true })
	conv := h.olga.conversation(t)
	for n := 1; n <= 3; n++ {
		r.script(fakellm.Rule{When: fmt.Sprintf("Frage %d?", n), Reply: research(n, 3)})
		evs := h.olga.ask(t, conv, fmt.Sprintf("Frage %d?", n), nil)
		noError(t, "warm", evs)
		if rolled(evs) != "" {
			t.Fatalf("question %d rolled over although the cache is warm", n)
		}
	}
	assistant.CacheLife = time.Millisecond
	time.Sleep(5 * time.Millisecond)
	r.restart(t)
	r.script(fakellm.Rule{When: "Frage 4?", Reply: research(4, 1)})
	evs := h.olga.ask(t, conv, "Frage 4?", nil)
	noError(t, "cold", evs)
	if rolled(evs) != assistant.RolledCold {
		t.Fatalf("after a rest: %s", eventKinds(evs))
	}
	// a short conversation does not roll over however long it rested
	short := h.olga.conversation(t)
	r.script(says("", "Hallo."))
	noError(t, "short", h.olga.ask(t, short, "Hallo?", nil))
	time.Sleep(5 * time.Millisecond)
	r.fake.Reset()
	if evs := h.olga.ask(t, short, "Noch da?", nil); rolled(evs) != "" || strings.Contains(r.last(), "<earlier>") {
		t.Errorf("a short conversation rolled over: %s", eventKinds(evs))
	}
}

// Within one turn nothing can be set aside: when a turn has read as much as one turn may, its
// tool calls are answered "answer now", and the model answers. No error.
func TestAssistantTurnThatReadsTooMuchAnswers(t *testing.T) {
	bounds(t, 1_000_000, 1_000_000, 3_000, time.Hour)
	r := newAssistantRig(t)
	r.meter = true
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	r.script(
		fakellm.Rule{When: "Was steht an", Times: 1, Reply: fakellm.Reply{Thinking: true, Calls: []fakellm.Call{call("get_todo", `{"project":"BAD"}`)}}},
		fakellm.Rule{When: "answer now", Times: 1, Reply: fakellm.Reply{Text: "So weit bin ich gekommen.", Thinking: true}},
		thinks("", "Weiter."),
	)
	evs := h.olga.ask(t, conv, "Was steht an?", nil)
	noError(t, "the turn", evs)
	if e := toolEvent(evs, "get_todo"); e == nil || !e.Failed || !strings.Contains(e.Error, "answer now") || eventText(evs) != "So weit bin ich gekommen." {
		t.Fatalf("the turn: %s", eventKinds(evs))
	}
	r.validTranscript(t)
}

// A model with a small window: the provider refuses a request as too long. The turn goes on in a
// new session from the texts, at its start and in its middle, and the page gets the quiet line.
func TestAssistantProviderSaysTooLong(t *testing.T) {
	r := newAssistantRig(t)
	r.meter = true
	h := newHousehold(t, r)
	r.inst.set(func(i *testInstance) { i.web = true })
	conv := h.olga.conversation(t)
	r.script(fakellm.Rule{When: "Frage 1?", Reply: research(1, 3)})
	noError(t, "the first", h.olga.ask(t, conv, "Frage 1?", nil))
	size := len(r.fake.Requests()[len(r.fake.Requests())-1]) / 4
	// the window holds the first request, not the record with three pages in it
	r.window = size + 4000
	r.script(fakellm.Rule{When: "Frage 2?", Reply: fakellm.Reply{Text: "M1 bleibt das leiseste.", Thinking: true}})
	r.fake.Reset()
	evs := h.olga.ask(t, conv, "Frage 2?", nil)
	noError(t, "too long at the start", evs)
	if rolled(evs) != assistant.RolledModel || len(r.fake.Requests()) != 2 || eventText(evs) != "M1 bleibt das leiseste." {
		t.Fatalf("the turn: %s, %d requests", eventKinds(evs), len(r.fake.Requests()))
	}
	if sent := r.last(); !strings.Contains(sent, "person: Frage 1?") || !strings.Contains(sent, "Frage 2?") || strings.Contains(sent, "Seitentext-") {
		t.Error("the new session was not told the texts")
	}
	// in the middle of a turn: a page read fills the window, the request after the tool round is
	// refused
	r.script(
		fakellm.Rule{When: "Frage 3?", Times: 1, Reply: func() fakellm.Reply {
			rep := research(3, 3)
			rep.Text, rep.Calls = "Ich sehe nach.", []fakellm.Call{call("get_todo", `{"project":"BAD"}`)}
			return rep
		}()},
		fakellm.Rule{When: "Frage 3?", Reply: fakellm.Reply{Text: "M3, und Fliesen legen ist dran.", Thinking: true}},
	)
	r.fake.Reset()
	evs = h.olga.ask(t, conv, "Frage 3?", nil)
	noError(t, "too long in the middle", evs)
	if rolled(evs) != assistant.RolledModel || !strings.HasSuffix(eventText(evs), "M3, und Fliesen legen ist dran.") {
		t.Fatalf("the turn: %s %q", eventKinds(evs), eventText(evs))
	}
	r.validTranscript(t)
	noError(t, "afterwards", h.olga.ask(t, conv, "Frage 3? Sicher?", nil))
}

// "Continue in a new conversation": the new one knows the other's texts and pages with its first
// message, and stays one that has used the web. Somebody else's conversation cannot be continued.
func TestAssistantContinuesInANewConversation(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	r.inst.set(func(i *testInstance) { i.web = true })
	conv := h.olga.conversation(t)
	r.script(fakellm.Rule{When: "Frage 1?", Reply: research(1, 1)})
	noError(t, "the first", h.olga.ask(t, conv, "Frage 1?", nil))
	h.pia.post("/assistant/conversations", map[string]any{"lang": "de", "from": conv}).fail(t, 404, "not_found")
	var v assistant.View
	h.olga.post("/assistant/conversations", map[string]any{"lang": "de", "from": conv}).ok(t, 201, &v)
	if v.ID == conv || !v.Web || v.Title != "Frage 1?" || v.Seq != 1 {
		t.Fatalf("the new conversation: %+v", v)
	}
	var out struct {
		Events []assistant.Event `json:"events"`
	}
	h.olga.get("/assistant/conversations/"+v.ID+"/events?after=0").ok(t, 200, &out)
	if len(out.Events) != 1 || out.Events[0].State != "carried" || out.Events[0].Text != "Frage 1?" {
		t.Fatalf("its events: %+v", out.Events)
	}
	r.restart(t)
	r.script(thinks("", "M1, wie gesagt."))
	r.fake.Reset()
	evs := h.olga.ask(t, v.ID, "Welches war es?", nil)
	noError(t, "the first message of the new conversation", evs)
	sent := r.last()
	for _, want := range []string{"<earlier>", "person: Frage 1?", "you: Antwort 1: Modell M1", "https://laden.example/geraet-1-0", "Welches war es?"} {
		if !strings.Contains(sent, want) {
			t.Errorf("the new conversation was not told %q", want)
		}
	}
	if strings.Contains(sent, "Seitentext-") || rolled(evs) != "" || strings.Contains(eventKinds(evs), "fresh") {
		t.Errorf("the new conversation: %s", eventKinds(evs))
	}
	// the second message is an ordinary one
	r.fake.Reset()
	noError(t, "the second", h.olga.ask(t, v.ID, "Danke.", nil))
	if strings.Count(string(r.fake.Requests()[0]), `\u003cearlier\u003e`) != 1 {
		t.Error("the earlier texts were told twice")
	}
	// after the web, a change asks - in the continuation too
	r.inst.set(func(i *testInstance) { i.acc.Write = assistant.WriteAlways })
	if p := lastProposal(r.propose(t, h.olga, v.ID, "Kleber", `{"op":"add_shopping_item","task":"BAD-2","name":"Flexkleber"}`)); p == nil || p.State != assistant.Proposed || p.Ask != assistant.AskWeb {
		t.Errorf("a change in the continuation of a conversation that used the web: %+v", p)
	}
}

// Haiku 5.5 costs five times as much above 100,000 tokens of prompt: its conversations roll over
// below that.
func TestAssistantModelLowersTheBound(t *testing.T) {
	if llm.ContextCap(llm.KindAnthropic, "claude-haiku-5-5") >= 100_000 || llm.ContextCap(llm.KindAnthropic, "claude-opus-5-6") != 0 || llm.ContextCap(llm.KindOpenAI, "claude-haiku-5-5") != 0 {
		t.Fatal("the caps")
	}
	r := newAssistantRig(t, says("", "Hallo."))
	h := newHousehold(t, r)
	r.inst.set(func(i *testInstance) { i.model = "claude-haiku-5-5" })
	conv := h.olga.conversation(t)
	if u := lastUsage(h.olga.ask(t, conv, "Hallo?", nil)); u == nil || u.Budget != 90_000 {
		t.Errorf("usage %+v", u)
	}
}
