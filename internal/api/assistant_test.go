package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// The assistant's tests run the real router, the real tools and the real provider adapter
// against internal/fakellm, a scripted model. No test reaches a real provider.

const testKey = "sk-ant-test-1"

// testInstance plays the instance settings (item 71), so a test changes them in one line.
type testInstance struct {
	mu    sync.Mutex
	url   string
	kind  string
	none  bool
	web   bool
	model string
	// pageTokens: the length a page from the web is cut at (0: the default)
	pageTokens int
	// pictures: the model of a compatible server can look at pictures
	pictures bool
	acc      assistant.Access
	tokens   int
}

func (i *testInstance) Provider(string) (assistant.ProviderInfo, llm.Config, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.none {
		return assistant.ProviderInfo{}, llm.Config{}, false
	}
	base, model := i.url+"/anthropic", "claude-opus-5-6"
	if i.kind != llm.KindAnthropic {
		base, model = i.url+"/openai/v1", "some-model"
	}
	if i.model != "" {
		model = i.model
	}
	cfg := llm.Config{Kind: i.kind, BaseURL: base, Key: testKey, Model: model, Pictures: i.pictures}
	if i.web && i.kind == llm.KindAnthropic {
		cfg.Web = &llm.WebTools{MaxUses: 5, MaxFetches: 5, MaxContentTokens: i.pageTokens}
	}
	return assistant.ProviderInfo{ID: "p-" + i.kind, Label: "Test", Kind: i.kind, Model: model}, cfg, true
}

func (i *testInstance) Access() assistant.Access {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.acc
}

func (i *testInstance) Spend(_ int64, u llm.Usage, _ *float64) {
	i.mu.Lock()
	i.tokens += u.Tokens()
	i.mu.Unlock()
}

func (i *testInstance) Today() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.tokens
}

func (i *testInstance) set(f func(*testInstance)) {
	i.mu.Lock()
	defer i.mu.Unlock()
	f(i)
}

// assistantRig is an API with the assistant set up against a scripted model.
type assistantRig struct {
	*testEnv
	fake *fakellm.Server
	inst *testInstance
	// meter: the fake counts tokens by the size of each request; window: its model's context
	meter  bool
	window int
}

func newAssistantRig(t *testing.T, rules ...fakellm.Rule) *assistantRig {
	t.Helper()
	env := newTestEnv(t)
	fake := fakellm.New(fakellm.Script{Key: testKey, Rules: rules})
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)
	inst := &testInstance{url: ts.URL, kind: llm.KindAnthropic, acc: assistant.Access{Write: assistant.WriteAsk, Wiki: true, SharedNotes: true}}
	env.api.instance = inst
	t.Cleanup(func() { env.api.assist.Close() })
	return &assistantRig{testEnv: env, fake: fake, inst: inst}
}

func (r *assistantRig) script(rules ...fakellm.Rule) {
	r.fake.SetScript(fakellm.Script{Key: testKey, Rules: rules, Meter: r.meter, Window: r.window})
}

func call(name, input string) fakellm.Call {
	return fakellm.Call{Name: name, Input: json.RawMessage(input)}
}

func says(when, text string) fakellm.Rule {
	return fakellm.Rule{When: when, Reply: fakellm.Reply{Text: text}}
}

func calls(when string, cs ...fakellm.Call) fakellm.Rule {
	return fakellm.Rule{When: when, Times: 1, Reply: fakellm.Reply{Calls: cs}}
}

// conversation starts a conversation of the client.
func (c *testClient) conversation(t *testing.T) string {
	t.Helper()
	var v assistant.View
	c.post("/assistant/conversations", map[string]any{"lang": "de"}).ok(t, 201, &v)
	return v.ID
}

// ask sends a message, with uploaded files, and collects the turn's events through the long poll.
func (c *testClient) ask(t *testing.T, conv, text string, cx map[string]any, files ...string) []assistant.Event {
	t.Helper()
	var v assistant.View
	c.get("/assistant/conversations/"+conv).ok(t, 200, &v)
	c.post("/assistant/conversations/"+conv+"/messages", map[string]any{"text": text, "context": cx, "attachments": files}).ok(t, 202, nil)
	return c.turn(t, conv, v.Seq)
}

// turn reads a conversation's events after seq until its turn is over.
func (c *testClient) turn(t *testing.T, conv string, after int) []assistant.Event {
	t.Helper()
	var all []assistant.Event
	deadline := time.Now().Add(15 * time.Second)
	for {
		var out struct {
			Events  []assistant.Event `json:"events"`
			Running bool              `json:"running"`
		}
		c.get(fmt.Sprintf("/assistant/conversations/%s/events?after=%d", conv, after)).ok(t, 200, &out)
		all = append(all, out.Events...)
		if n := len(out.Events); n > 0 {
			after = out.Events[n-1].Seq
		}
		if !out.Running && len(out.Events) == 0 {
			return all
		}
		if time.Now().After(deadline) {
			t.Fatalf("the turn did not end: %s", eventKinds(all))
		}
	}
}

func eventKinds(evs []assistant.Event) string {
	var out []string
	for _, e := range evs {
		k := e.Type
		if e.State != "" {
			k += ":" + e.State
		}
		if e.Tool != nil {
			k += ":" + e.Tool.Name
			if e.Tool.Done {
				k += "/done"
			}
			if e.Tool.Failed {
				k += "/failed"
			}
		}
		if e.Proposal != nil {
			k += ":" + e.Proposal.State
		}
		if e.Note != nil {
			k += ":" + e.Note.Action
		}
		if e.Code != "" {
			k += ":" + e.Code
		}
		out = append(out, k)
	}
	return strings.Join(out, " ")
}

func eventText(evs []assistant.Event) string {
	var b strings.Builder
	for _, e := range evs {
		if e.Type == "text" {
			b.WriteString(e.Text)
		}
	}
	return b.String()
}

// toolEvent is the finished event of a tool call.
func toolEvent(evs []assistant.Event, name string) *assistant.ToolEvent {
	last := &assistant.ToolEvent{}
	for _, e := range evs {
		if e.Tool != nil && e.Tool.Name == name && e.Tool.Done {
			last = e.Tool
		}
	}
	return last
}

func lastProposal(evs []assistant.Event) *assistant.Proposal {
	last := &assistant.Proposal{}
	for _, e := range evs {
		if e.Proposal != nil {
			last = e.Proposal
		}
	}
	return last
}

// sent is everything the model was sent so far: every string of every request, one per line
// (so JSON escapes do not hide what a test looks for).
func (r *assistantRig) sent() string {
	var plain strings.Builder
	for _, req := range r.fake.Requests() {
		var v any
		if json.Unmarshal(req, &v) == nil {
			flatten(&plain, v)
		}
	}
	return plain.String()
}

func flatten(b *strings.Builder, v any) {
	switch x := v.(type) {
	case string:
		b.WriteString(x + "\n")
	case []any:
		for _, e := range x {
			flatten(b, e)
		}
	case map[string]any:
		for _, e := range x {
			flatten(b, e)
		}
	}
}

// declared says whether the last request declared a tool to the model.
func (r *assistantRig) declared(tool string) bool {
	reqs := r.fake.Requests()
	if len(reqs) == 0 {
		return false
	}
	var req struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	_ = json.Unmarshal(reqs[len(reqs)-1], &req)
	for _, t := range req.Tools {
		if t.Name == tool {
			return true
		}
	}
	return false
}

// household is a project with tasks: BAD, owned by Olga, with Pia as a member.
type household struct {
	p                   dbtest.ProjectFixture
	bad, fliesen, fugen int64
	olga, pia           *testClient
}

func newHousehold(t *testing.T, r *assistantRig) *household {
	t.Helper()
	h := &household{olga: r.user("Olga"), pia: r.user("Pia")}
	h.p = dbtest.Project(t, r.db, "BAD", h.olga.ID)
	dbtest.Member(t, r.db, h.p.ID, h.pia.ID, "member")
	h.bad = dbtest.Task(t, r.db, dbtest.TaskSpec{ProjectID: h.p.ID, Title: "Bad renovieren", StatusID: h.p.Ready, Description: "Das kleine Bad im OG."})
	h.fliesen = dbtest.Task(t, r.db, dbtest.TaskSpec{ProjectID: h.p.ID, Title: "Fliesen legen", ParentID: h.bad, StatusID: h.p.Ready, AssigneeID: h.pia.ID, DueDate: "2027-01-20", Priority: dbtest.Prio(2)})
	h.fugen = dbtest.Task(t, r.db, dbtest.TaskSpec{ProjectID: h.p.ID, Title: "Fugen ziehen", ParentID: h.bad, StatusID: h.p.Ready})
	dbtest.Dependency(t, r.db, h.fugen, h.fliesen)
	return h
}

func TestAssistantTurnWithTools(t *testing.T) {
	r := newAssistantRig(t,
		fakellm.Rule{When: "Was steht an", Times: 1, Reply: fakellm.Reply{Text: "Ich schaue nach.", Thinking: true, Calls: []fakellm.Call{
			call("get_todo", `{"project":"BAD"}`),
			call("get_tasks", `{"refs":["BAD-3","BAD-99"],"comments":true,"history":true}`),
			call("no_such_tool", `{}`),
		}}},
		says("result:get_todo", "Als Nächstes: **Fliesen legen** (BAD-2)."),
	)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	evs := h.olga.ask(t, conv, "Was steht an?", map[string]any{"path": "/p/BAD/todo", "project": "BAD", "view": "todo", "task": "BAD-1", "lang": "de"})
	k := eventKinds(evs)
	for _, want := range []string{"user", "state:thinking", "tool:get_todo", "tool:get_todo/done", "tool:get_tasks/done", "tool:no_such_tool/done/failed", "usage", "state:done", "state:idle"} {
		if !strings.Contains(k, want) {
			t.Errorf("no %s in %s", want, k)
		}
	}
	if got := eventText(evs); got != "Ich schaue nach.Als Nächstes: **Fliesen legen** (BAD-2)." {
		t.Errorf("text %q", got)
	}
	// a tool's line has words in both languages and what it asked for; a failed one says why
	if e := toolEvent(evs, "get_todo"); e.Label.De != "Liest „Als Nächstes“" || e.Label.En == "" || e.Desc != "BAD" || e.Failed {
		t.Errorf("get_todo %+v", e)
	}
	if e := toolEvent(evs, "no_such_tool"); !e.Failed || !strings.Contains(e.Error, "there is no tool") {
		t.Errorf("unknown tool %+v", e)
	}
	if evs[0].Context == nil || evs[0].Context.Task != "BAD-1" || evs[0].Context.Project != "BAD" {
		t.Errorf("user event %+v", evs[0].Context)
	}
	if n := len(r.fake.Requests()); n != 2 {
		t.Fatalf("%d requests", n)
	}
	sent := r.sent()
	for _, want := range []string{
		"You talk to Olga.", `BAD "Project BAD", owner`, // the dynamic prompt
		"page language: German", "open project: BAD", "open task BAD-1", "Das kleine Bad im OG.", // the context block
		`BAD-2 "Fliesen legen"`, "waiting_for", // the todo view
		"there is no task BAD-99 among what this person can see", "there is no tool", // refusals the model can act on
		"## BAD-3", "Fugen ziehen",
	} {
		if !strings.Contains(sent, want) {
			t.Errorf("the model was not sent %q", want)
		}
	}
	// e-mail addresses of users never reach the model
	if strings.Contains(sent, "@example.test") {
		t.Error("an e-mail address reached the model")
	}

	// the conversation is the user's, has a title and its usage, and goes on (the fake checks
	// that the thinking block comes back unchanged)
	var list struct {
		Conversations []assistant.View `json:"conversations"`
		Ready         bool             `json:"ready"`
	}
	h.olga.get("/assistant/conversations").ok(t, 200, &list)
	if len(list.Conversations) != 1 || !list.Ready || list.Conversations[0].Title != "Was steht an?" || list.Conversations[0].Usage.Total.Tokens() == 0 ||
		list.Conversations[0].Usage.Cost == nil || list.Conversations[0].Usage.Today == 0 || list.Conversations[0].Running {
		t.Errorf("list %+v", list)
	}
	r.script(says("Danke", "Gern."))
	if evs := h.olga.ask(t, conv, "Danke", nil); eventText(evs) != "Gern." {
		t.Errorf("second turn: %s", eventKinds(evs))
	}

	// the same events as a stream, with ids, ended by "end"
	res := h.olga.request("GET", "/assistant/conversations/"+conv+"/events?after=2", nil, map[string]string{"Accept": "text/event-stream"})
	if res.Code != 200 || !strings.HasPrefix(res.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream: %d %s", res.Code, res.Header())
	}
	var ids []string
	sc := bufio.NewScanner(strings.NewReader(res.Body.String()))
	for sc.Scan() {
		if id, ok := strings.CutPrefix(sc.Text(), "id: "); ok {
			ids = append(ids, id)
		}
	}
	if len(ids) < 5 || ids[0] != "3" {
		t.Errorf("stream ids %v", ids)
	}
	res = h.olga.request("GET", "/assistant/conversations/"+conv+"/events", nil, map[string]string{"Accept": "text/event-stream", "Last-Event-ID": "4"})
	if !strings.Contains(res.Body.String(), "id: 5\n") || strings.Contains(res.Body.String(), "id: 4\n") || !strings.HasSuffix(res.Body.String(), "event: end\ndata: {}\n\n") {
		t.Errorf("stream after Last-Event-ID: %.300s", res.Body.String())
	}
}

// The same through the instance's real settings (item 71): the admin sets a provider up, the
// conversations use it, its switches and its usage count, and web access declares the
// provider's web tools.
func TestAssistantWithTheInstanceSettings(t *testing.T) {
	env := newTestEnv(t)
	fake := fakellm.New(fakellm.Script{Key: testKey, Rules: []fakellm.Rule{
		calls("Leg", call("propose_changes", `{"summary":"Silikon","operations":[{"op":"create_task","project":"BAD","title":"Silikon"}]}`)),
		says("", "Erledigt."),
	}})
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)
	t.Cleanup(func() { env.api.assist.Close() })
	r := &assistantRig{testEnv: env, fake: fake}
	h := newHousehold(t, r)
	env.cfg.Admins = []string{"olga@example.test"}

	h.pia.post("/assistant/conversations", map[string]any{}).fail(t, 409, "not_ready")
	h.olga.put("/assistant/config", map[string]any{
		"providers":    []map[string]any{{"label": "Claude", "kind": "anthropic", "base_url": ts.URL + "/anthropic", "key": testKey}},
		"write_access": "always", "wiki_access": false, "daily_limit": 1000000, "web": map[string]any{"access": true},
	}).ok(t, 200, nil)

	conv := h.pia.conversation(t)
	evs := h.pia.ask(t, conv, "Leg Silikon an", nil)
	if p := lastProposal(evs); p.State != assistant.Applied || !p.Auto {
		t.Fatalf("with write access always: %s", eventKinds(evs))
	}
	if r.declared("wiki_page") || !strings.Contains(r.sent(), "Web research is on") {
		t.Error("the switches of the settings did not reach the conversation")
	}
	var v assistant.View
	h.pia.get("/assistant/conversations/"+conv).ok(t, 200, &v)
	if v.Provider.Label != "Claude" || v.Provider.Kind != llm.KindAnthropic || v.Provider.Model == "" || v.Usage.Today == 0 || v.Usage.Limit != 1000000 {
		t.Errorf("view %+v", v)
	}
	if u := env.api.assistantSettings.Usage(); u.Tokens != v.Usage.Today || u.Tokens == 0 {
		t.Errorf("the day's usage %+v, the conversation says %d", u, v.Usage.Today)
	}
	// the limit of the instance stops the next turn
	h.olga.put("/assistant/config", map[string]any{"providers": []map[string]any{{"id": "p1", "label": "Claude", "kind": "anthropic", "base_url": ts.URL + "/anthropic"}}, "daily_limit": 10}).ok(t, 200, nil)
	h.pia.post("/assistant/conversations/"+conv+"/messages", map[string]any{"text": "noch eins"}).fail(t, 429, "limit")
}

// The labels of a task hold for its subtasks: the tools show them there and find them by them (item 108).
func TestAssistantInheritedLabels(t *testing.T) {
	r := newAssistantRig(t,
		fakellm.Rule{When: "Elektrik", Times: 1, Reply: fakellm.Reply{Calls: []fakellm.Call{call("list_tasks", `{"project":"BAD","label":"elektrik"}`)}}},
		says("result:list_tasks", "Drei."),
	)
	h := newHousehold(t, r)
	label := dbtest.Exec(t, r.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'Elektrik', '#f00')`, h.p.ID)
	own := dbtest.Exec(t, r.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'Laut', '#0f0')`, h.p.ID)
	dbtest.Exec(t, r.db, `INSERT INTO task_labels (task_id, label_id) VALUES (?, ?), (?, ?)`, h.bad, label, h.fliesen, own)
	dbtest.Task(t, r.db, dbtest.TaskSpec{ProjectID: h.p.ID, Title: "Garten", StatusID: h.p.Ready})
	h.olga.ask(t, h.olga.conversation(t), "Was ist Elektrik?", nil)
	sent := r.sent()
	for _, want := range []string{"BAD-1 ", "labels Laut | inherited labels Elektrik", "Fugen ziehen"} {
		if !strings.Contains(sent, want) {
			t.Errorf("no %q in what the model got", want)
		}
	}
	if strings.Contains(sent, "Garten") {
		t.Error("a task without the label is listed")
	}
}
