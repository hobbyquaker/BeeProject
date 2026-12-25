package assistant

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// Send starts a turn: the person's message, with the files they attached (by id) and what they are
// looking at. A message may be files only. The turn runs in
// the background; its steps are the conversation's events.
func (a *Assistant) Send(ctx context.Context, c *Conversation, text string, files []string, cx Context) error {
	text = strings.TrimSpace(text)
	if (text == "" && len(files) == 0) || len([]rune(text)) > MaxMessage {
		return &Error{CodeInvalid, fmt.Sprintf("the message is empty or longer than %d characters", MaxMessage)}
	}
	if cx.Draft != nil && len(cx.Draft.Text) > MaxDraft {
		return &Error{CodeInvalid, fmt.Sprintf("the unsaved text sent along is longer than %d bytes", MaxDraft)}
	}
	if a.overLimit() {
		return &Error{CodeLimit, "the daily limit of tokens is reached; the assistant answers again tomorrow"}
	}
	if a.isClosing() {
		return &Error{CodeBusy, "the server is stopping"}
	}
	c.mu.Lock()
	providerID, running := c.provider.ID, c.running
	c.mu.Unlock()
	if running {
		return &Error{CodeBusy, "the assistant is still answering"}
	}
	info, cfg, ok := a.o.Instance.Provider(providerID)
	if !ok {
		return &Error{CodeNotReady, "no provider is set up: an admin does that in the settings"}
	}
	us, err := a.o.Store.AssistantUserSettings(ctx, a.o.Store.DB(), c.UserID)
	if err != nil {
		return err
	}
	acc := a.o.Instance.Access()
	sent, err := a.take(ctx, c, files, cfg)
	if err != nil {
		return err
	}
	cfg.Load = a.load(c)

	c.mu.Lock()
	switch {
	case c.gone:
		c.mu.Unlock()
		return &Error{CodeNotFound, "no such conversation"}
	case c.running:
		c.mu.Unlock()
		return &Error{CodeBusy, "the assistant is still answering"}
	}
	if cx.Lang == "de" || cx.Lang == "en" {
		c.lang = cx.Lang
	}
	if c.title == "" {
		c.title = title(cmp.Or(text, fileNames(sent)))
	}
	tctx, cancel := context.WithTimeout(context.Background(), MaxTurn)
	now := a.o.Now()
	c.running, c.cancel, c.last = true, cancel, now
	c.st.Turn, c.st.TurnCost = llm.Usage{}, 0
	ev := Event{Type: "user", Text: text, Attachments: viewFiles(sent)}
	if !acc.Wiki {
		cx.WikiPage = "" // not accepted as context while the wiki may not be read
		if cx.Draft != nil && cx.Draft.Kind == "wiki_page" {
			cx.Draft = nil
		}
	}
	if cx.Path != "" || cx.Project != "" || cx.Task != "" || cx.WikiPage != "" || cx.Draft != nil {
		shown := cx
		shown.Lang = ""
		if cx.Draft != nil {
			shown.Draft = &Draft{Kind: cx.Draft.Kind}
		}
		ev.Context = &shown
	}
	c.emitLocked(ev, now)
	t := &turn{a: a, c: c, userID: c.UserID, lang: c.lang, access: acc, settings: us, files: sent}
	c.mu.Unlock()

	// from here on the turn is running: what fails is an event of it, not an error of the request
	a.flush(c)
	go func() {
		defer cancel()
		if err := a.prepare(tctx, t, info, cfg); err != nil {
			code := llm.CodeOf(err)
			var ae *Error
			if errors.As(err, &ae) {
				code = ae.Code
			}
			a.o.Log.Error("assistant: the turn could not start", "code", code, "err", err)
			a.emit(c, Event{Type: "error", Code: code, Text: err.Error()})
			a.finish(c, false)
			return
		}
		t.out = a.compose(tctx, t, text, cx)
		t.tell()
		a.run(tctx, t)
	}()
	return nil
}

// title is a conversation's title: the start of the first message.
func title(text string) string {
	t := strings.Join(strings.Fields(text), " ")
	if r := []rune(t); len(r) > 60 {
		t = string(r[:57]) + "…"
	}
	return t
}

// How a turn's session comes about.
const (
	sessionKept      = iota // the conversation's own, or its stored transcript with its own prefix
	sessionRedeclare        // a new prefix, the transcript's messages without the earlier reasoning
	sessionFresh            // a new session, told the earlier texts
)

// prepare gives the turn its tools and the conversation its session. The rule (declared.go): a
// transcript goes on with the system prompt and the tools it was made with, whatever they are
// by now. Only when what the instance allows has changed is the session declared anew - with
// the transcript's messages when something was added, from the conversation's texts when
// something was taken away or the transcript cannot be used. Only the turn's goroutine touches
// c.session, and only one turn runs at a time.
func (a *Assistant) prepare(ctx context.Context, t *turn, info ProviderInfo, cfg llm.Config) error {
	c := t.c
	// what may run is always what is allowed now, whatever a session was declared with
	t.tools = a.toolSet(t.access, t.settings, len(FilesTaken(cfg)) > 0)
	t.web = cfg.Web != nil
	t.cfg = cfg
	want := a.declare(ctx, t, cfg)
	conn := connOf(info, cfg)

	c.mu.Lock()
	session, have, transcript, rebuild, oldConn := c.session, c.declared.clone(), c.transcript, c.rebuild, c.conn
	size := len(transcript)
	if session != nil {
		size = session.Size()
	}
	over := c.rollsLocked(a.o.Now(), size)
	if over == "" && !c.roomLocked(t.files) {
		over = RolledLength
	}
	// a session from the texts that was never answered (its first request failed): the next
	// message starts it again, so the earlier texts are told once and not once per try
	again := session != nil && rebuild
	if c.provider != info {
		c.provider, c.providerDirty = info, true
	}
	c.mu.Unlock()

	how, why, rolled := sessionKept, "", ""
	switch {
	case again, session == nil && (len(transcript) == 0 || rebuild):
		how = sessionFresh
	case over != "":
		// the record has grown long: the conversation goes on from its texts (rollover.go)
		how, why, rolled = sessionFresh, "its record at the provider has grown long ("+over+")", over
	case have == nil:
		// a transcript stored before its prefix was kept with it
		how, why = sessionRedeclare, "it was stored without its system prompt and tools"
	case have.withdrawn(want):
		how, why = sessionFresh, "the settings no longer allow what this conversation was given"
	case !have.offers(want):
		how, why = sessionRedeclare, "the settings allow more than this conversation was given"
	case len(t.files) > 0 && !have.Files:
		// begun before files could be attached: it needs the tools for them now, not before
		how, why = sessionRedeclare, "files were attached for the first time"
	}
	if how == sessionKept && session != nil && oldConn == conn {
		return nil
	}
	prov, err := a.o.NewProvider(cfg)
	if err != nil {
		return err
	}
	if session != nil && !again {
		// the conversation as it is in memory: the same, made anew
		if tr, err := session.Transcript(); err == nil {
			transcript = tr
		}
	}
	history := (len(transcript) > 0 && !again) || rolled != ""
	var s llm.Session
	if how == sessionKept {
		if s, err = prov.Resume(transcript); err != nil {
			how, why = sessionRedeclare, err.Error()
		}
	}
	var sys llm.System
	var defs []llm.Tool
	if how != sessionKept {
		sys, defs = a.system(ctx, t), a.defs(t)
		a.told(ctx, t, want)
	}
	if how == sessionRedeclare {
		if s, err = prov.Redeclare(sys, defs, transcript); err != nil {
			how, why = sessionFresh, err.Error()
		} else {
			a.o.Log.Info("assistant: a conversation is declared anew with its transcript, without the model's earlier reasoning", "conversation", c.ID, "why", why)
		}
	}
	if how == sessionFresh {
		s = prov.NewSession(sys, defs)
		if history {
			a.o.Log.Info("assistant: a conversation goes on in a new session, from its texts", "conversation", c.ID, "why", why)
		}
	}
	c.mu.Lock()
	c.session, c.conn = s, conn
	switch how {
	case sessionRedeclare:
		c.declared, c.rebuild = want, false
		// the stored transcript and the record of its prefix change together
		if tr, err := s.Transcript(); err == nil {
			c.transcript, c.transDirty, c.st.Declared = tr, true, want.clone()
		}
	case sessionFresh:
		c.declared, c.rebuild, c.attached = want, true, nil
		if history {
			c.transcript, c.transDirty, c.st.Declared, c.st.Attached = nil, true, nil, nil
			if rolled != "" {
				c.rolledLocked(rolled, a.o.Now())
			} else {
				c.emitLocked(Event{Type: "state", State: "fresh", Text: "the assistant goes on from the texts of this conversation, without what it had read: " + why}, a.o.Now())
			}
		}
	}
	c.mu.Unlock()
	return nil
}

// recover is the safety net under prepare: the provider refused the turn's first request (a
// 400) although the conversation has a history. A stored conversation the provider no longer
// takes must never be the person's problem ("start a new conversation"), so the turn tries what
// the server can do itself, each once: when the provider names the thinking blocks, the same
// conversation without the model's earlier reasoning (the provider's documented remedy;
// everything read stays); then a new session from the conversation's texts. A try that is
// refused too changes nothing: the conversation keeps the session it had. It says whether the
// request should be sent again.
func (a *Assistant) recover(ctx context.Context, t *turn, refused error) bool {
	c := t.c
	if t.recovered >= sessionFresh {
		return false
	}
	c.mu.Lock()
	asked := 0
	for _, e := range c.events {
		if e.Type == "user" {
			asked++
		}
	}
	c.mu.Unlock()
	long := llm.TooLong(refused)
	if asked < 2 && !long {
		return false // a first message: there is nothing of ours to repair
	}
	prov, err := a.o.NewProvider(t.cfg)
	if err != nil {
		return false
	}
	if t.before == nil {
		c.mu.Lock()
		t.before = &sessionState{c.session, c.declared.clone(), c.rebuild, slices.Clone(c.attached)}
		c.mu.Unlock()
	}
	if t.recovered < sessionRedeclare && llm.ThinkingRefused(refused) {
		t.recovered = sessionRedeclare
		if tr, err := t.before.session.Transcript(); err == nil {
			if stripped, n, err := llm.StripThinking(tr); err == nil && n > 0 {
				if s, err := prov.Resume(stripped); err == nil {
					a.o.Log.Warn("assistant: the provider refused the conversation's thinking blocks; it goes on without the model's earlier reasoning", "conversation", c.ID, "blocks", n, "err", refused)
					c.mu.Lock()
					c.session = s
					c.mu.Unlock()
					return true
				}
			}
		}
	}
	t.recovered = sessionFresh
	want := a.declare(ctx, t, t.cfg)
	a.told(ctx, t, want)
	s := prov.NewSession(a.system(ctx, t), a.defs(t))
	c.mu.Lock()
	c.session, c.declared, c.rebuild, c.attached = s, want, true, nil
	c.mu.Unlock()
	t.tell()
	t.fresh, t.long = true, long
	a.o.Log.Warn("assistant: the provider refused the stored conversation; it goes on in a new session, from its texts", "conversation", c.ID, "err", refused)
	return true
}

// unrecovered puts back the session a failed recovery replaced.
func (a *Assistant) unrecovered(t *turn) {
	if t.before == nil {
		return
	}
	c := t.c
	c.mu.Lock()
	c.session, c.declared, c.rebuild, c.attached = t.before.session, t.before.declared, t.before.rebuild, t.before.attached
	c.mu.Unlock()
	t.before, t.fresh, t.long = nil, false, false
}

// snapshot keeps the session's transcript for the next write: only between steps, when every
// tool call has its result (llm.Session.Transcript).
func (a *Assistant) snapshot(c *Conversation) {
	tr, err := c.session.Transcript()
	if err != nil {
		a.o.Log.Error("assistant: the transcript could not be taken", "conversation", c.ID, "err", err)
		return
	}
	c.mu.Lock()
	c.transcript, c.transDirty, c.rebuild = tr, true, false
	// the record of the prefix is written with the transcript it describes
	c.st.Declared = c.declared.clone()
	c.st.Attached = slices.Clone(c.attached)
	c.st.Lost, c.st.LostFiles = "", ""
	c.mu.Unlock()
}

// finish ends a turn: the idle event, everything written, and only then "not running" - so
// whoever sees the turn over finds it over in the database too.
func (a *Assistant) finish(c *Conversation, interrupted bool) {
	c.mu.Lock()
	if interrupted {
		a.interruptedLocked(c)
	} else {
		c.emitLocked(Event{Type: "state", State: "idle"}, a.o.Now())
	}
	c.ending = true
	c.mu.Unlock()
	a.flush(c)
	c.mu.Lock()
	c.running, c.cancel, c.ending = false, nil, false
	close(c.wake)
	c.wake = make(chan struct{})
	c.mu.Unlock()
}

// run is the loop of one turn: ask the model, run the tools it asks for, until it answers.
func (a *Assistant) run(ctx context.Context, t *turn) {
	c := t.c
	// write the events while the turn runs, so a reload in another process state (and a crash)
	// finds them
	stopFlush := make(chan struct{})
	var flushed sync.WaitGroup
	flushed.Add(1)
	go func() {
		defer flushed.Done()
		tick := time.NewTicker(FlushEvery)
		defer tick.Stop()
		for {
			select {
			case <-stopFlush:
				return
			case <-tick.C:
				a.flush(c)
			}
		}
	}()
	interrupted := false
	defer func() {
		close(stopFlush)
		flushed.Wait()
		a.finish(c, interrupted)
	}()
	// stopped ends the turn after a stop: by the person, or by the server going down
	stopped := func() {
		if a.isClosing() {
			interrupted = true
			return
		}
		a.emit(c, Event{Type: "state", State: "stopped"})
	}

	answered := false // the provider took a request of this turn
	for round := 0; ; round++ {
		if a.overLimit() {
			a.emit(c, Event{Type: "error", Code: CodeLimit, Text: "the daily limit of tokens is reached"})
			return
		}
		a.emit(c, Event{Type: "state", State: "thinking"})
		var text textBuffer
		step, err := c.session.Step(ctx, func(d llm.Delta) {
			switch {
			case d.Text != "":
				if piece := text.add(d.Text); piece != "" {
					a.emit(c, Event{Type: "text", Text: piece})
				}
			case d.Tool != "":
				if piece := text.rest(); piece != "" {
					a.emit(c, Event{Type: "text", Text: piece})
				}
				a.emit(c, Event{Type: "state", State: "calling", Text: d.Tool})
			case d.Web != nil:
				if piece := text.rest(); piece != "" {
					a.emit(c, Event{Type: "text", Text: piece})
				}
				a.webCall(c, *d.Web)
			}
		})
		if piece := text.rest(); piece != "" {
			a.emit(c, Event{Type: "text", Text: piece})
		}
		a.account(c, step.Usage)
		if len(step.Web) > 0 || len(step.Sources) > 0 {
			a.usedWeb(c, step.Sources)
		}
		if err != nil {
			// nothing was appended to the transcript: it ends with the person's message or
			// with tool results, both of which a next message may follow
			code := llm.CodeOf(err)
			if ctx.Err() == context.Canceled {
				stopped()
				return
			}
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				code, err = llm.CodeTimeout, errors.New("the turn took longer than allowed")
			}
			var le *llm.Error
			if (!answered || llm.TooLong(err)) && code == llm.CodeRequest && !(errors.As(err, &le) && le.Streamed) && a.recover(ctx, t, err) {
				round--
				continue
			}
			a.unrecovered(t)
			if llm.TooLong(err) && len(t.files) > 0 {
				code = CodeFilesLong // not the conversation, which was set aside already: the files
			}
			a.o.Log.Error("assistant: the provider failed", "code", code, "err", err)
			a.emit(c, Event{Type: "error", Code: code, Text: err.Error()})
			return
		}
		answered = true
		if t.before != nil {
			// the recovery held: the next snapshot stores it in place of what it replaced
			if t.fresh && t.long {
				c.mu.Lock()
				c.rolledLocked(RolledModel, a.o.Now())
				c.mu.Unlock()
			} else if t.fresh {
				a.emit(c, Event{Type: "state", State: "fresh", Text: "the provider did not take the stored conversation: the assistant goes on from its texts, without what it had read"})
			}
			t.before = nil
		}
		// whatever ends the turn below, no tool call stays without a result: the provider
		// would refuse the conversation from then on
		unanswered := func(why string) {
			if len(step.Calls) == 0 {
				return
			}
			rs := make([]llm.ToolResult, len(step.Calls))
			for i, call := range step.Calls {
				rs[i] = llm.ToolResult{ID: call.ID, Content: why, IsError: true}
			}
			c.session.Results(rs)
		}
		switch step.Stop {
		case llm.StopPause:
			// the provider paused a long turn of its own tools: the same request goes on,
			// with nothing appended
			continue
		case llm.StopRefusal:
			unanswered("not run: the answer ended as a refusal")
			a.snapshot(c)
			msg := "the model declined to answer"
			if step.Refusal != "" {
				msg += ": " + step.Refusal
			}
			a.emit(c, Event{Type: "error", Code: llm.CodeRefusal, Text: msg})
			return
		case llm.StopMaxTokens:
			unanswered("not run: the answer was cut off at its length limit before this call was complete")
			a.snapshot(c)
			a.emit(c, Event{Type: "error", Code: CodeMaxTokens, Text: "the answer was cut off at its length limit"})
			return
		case llm.StopTools:
			refuse := ""
			switch {
			case round >= MaxRounds:
				refuse = fmt.Sprintf("the limit of %d rounds of tool calls in one turn is reached: answer now with what you have, and say what is still open", MaxRounds)
			case c.session.Size() > MaxTranscript || c.contextTokens() > hardAt(t.cfg.Kind, t.cfg.Model):
				refuse = "this turn has read as much as one turn can hold: answer now with what you have, and say what is still open"
			}
			results := a.runTools(ctx, t, step.Calls, refuse)
			// the results go in also when the turn was stopped meanwhile (see above)
			c.session.Results(results)
			a.snapshot(c)
			if ctx.Err() != nil {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					a.emit(c, Event{Type: "error", Code: llm.CodeTimeout, Text: "the turn took longer than allowed"})
					return
				}
				stopped()
				return
			}
			continue
		}
		unanswered("not run: the answer ended")
		a.snapshot(c)
		a.emit(c, Event{Type: "state", State: "done"})
		return
	}
}

// textBuffer collects the pieces of an answer so that at most one event per TextEvery leaves.
type textBuffer struct {
	b    strings.Builder
	last time.Time
}

func (t *textBuffer) add(s string) string {
	t.b.WriteString(s)
	if time.Since(t.last) < TextEvery {
		return ""
	}
	return t.rest()
}

func (t *textBuffer) rest() string {
	s := t.b.String()
	t.b.Reset()
	if s != "" {
		t.last = time.Now()
	}
	return s
}

func (c *Conversation) contextTokens() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.st.Context
}

// account adds an answer's usage.
func (a *Assistant) account(c *Conversation, u llm.Usage) {
	if u.Tokens() == 0 {
		return
	}
	c.mu.Lock()
	kind, model := c.provider.Kind, c.provider.Model
	c.mu.Unlock()
	cost, approx := llm.Cost(kind, model, u)
	a.o.Instance.Spend(c.UserID, u, cost)
	acc, today := a.o.Instance.Access(), a.o.Instance.Today()
	c.mu.Lock()
	c.st.Usage = c.st.Usage.Add(u)
	c.st.Searches += u.WebSearches
	c.st.Context = u.Input + u.CacheRead + u.CacheWrite + u.Output
	c.st.Turn = c.st.Turn.Add(u)
	c.st.Turn.Cost = nil
	c.st.Asked = a.o.Now()
	if cost != nil {
		c.st.TurnCost += *cost
		c.st.Cost += *cost
		c.st.CostKnown = true
		c.st.Approx = c.st.Approx || approx
	}
	ev := usageOf(&c.st, u, today, acc.DailyLimit, kind, model)
	c.emitLocked(Event{Type: "usage", Usage: &ev}, a.o.Now())
	c.mu.Unlock()
}

// runTools runs a round's calls concurrently; refuse, when set, is what every call is answered
// with instead (the round limit or the turn's size is reached: "answer now"). Every call gets a
// result, also after a stop.
func (a *Assistant) runTools(ctx context.Context, t *turn, calls []llm.ToolCall, refuse string) []llm.ToolResult {
	results := make([]llm.ToolResult, len(calls))
	var wg sync.WaitGroup
	// reads run side by side; a round that proposes or changes the memory runs in its order,
	// so "create, then refer to it" and the ids of notes do not depend on chance
	serial := false
	for _, call := range calls {
		if tl := t.tools[call.Name]; tl != nil && tl.serial {
			serial = true
		}
	}
	for i, call := range calls {
		ev := ToolEvent{ID: call.ID, Name: call.Name, Label: Words{De: call.Name, En: call.Name}}
		if tl := t.tools[call.Name]; tl != nil {
			ev.Label, ev.Desc = tl.words, describe(tl, call.Input)
		}
		start := ev
		a.emit(t.c, Event{Type: "tool", Tool: &start})
		refused := refuse
		switch {
		case refused != "":
		case ctx.Err() != nil:
			refused = "not run: the person stopped the turn"
		}
		if refused != "" {
			results[i] = llm.ToolResult{ID: call.ID, Content: refused, IsError: true}
			ev.Done, ev.Failed, ev.Error = true, true, toolError(refused)
			done := ev
			a.emit(t.c, Event{Type: "tool", Tool: &done})
			continue
		}
		wg.Add(1)
		run := func(i int, call llm.ToolCall, ev ToolEvent) {
			defer wg.Done()
			began := time.Now()
			out, failed := t.call(ctx, call)
			results[i] = llm.ToolResult{ID: call.ID, Content: out, IsError: failed}
			if tl := t.tools[call.Name]; !failed && tl.files != nil {
				results[i].Files = t.show(ctx, tl, call)
			}
			ev.Done, ev.Failed, ev.MS = true, failed, int(time.Since(began).Milliseconds())
			if failed {
				ev.Error = toolError(out)
				a.o.Log.Warn("assistant: a tool call failed", "tool", call.Name, "error", ev.Error)
			}
			a.emit(t.c, Event{Type: "tool", Tool: &ev})
		}
		if serial {
			run(i, call, ev)
		} else {
			go run(i, call, ev)
		}
	}
	wg.Wait()
	return results
}

// The provider's own web tools (D-32) in words. They are not tools of ours: the provider runs
// them inside its answer and only tells what it searched and read.
var webWords = map[string]Words{
	"search": {"Sucht im Web", "Searches the web"},
	"fetch":  {"Liest im Web", "Reads on the web"},
}

// webCall shows a web search or page read of the provider as a tool line: once when it starts,
// once when its result is there. From its first sign the conversation counts as one that has
// used the web: every change asks from then on, and a note needs the person (D-32).
func (a *Assistant) webCall(c *Conversation, w llm.WebCall) {
	ev := ToolEvent{ID: w.ID, Name: "web_" + w.Kind, Label: webWords[w.Kind], Done: w.Done}
	if ev.Label.De == "" {
		ev.Label = Words{De: "Nutzt das Web", En: "Uses the web"}
	}
	ev.Desc = oneLine(w.Query, 80)
	if w.URL != "" {
		ev.Desc = shortURL(w.URL)
	}
	if w.Done && w.Error != "" {
		ev.Failed, ev.Error = true, w.Error
	}
	c.mu.Lock()
	// the result may come without the query or address it answers: the line keeps them
	if c.webDesc == nil {
		c.webDesc = map[string]string{}
	}
	if ev.Desc != "" {
		c.webDesc[w.ID] = ev.Desc
	} else {
		ev.Desc = c.webDesc[w.ID]
	}
	if w.Done {
		delete(c.webDesc, w.ID)
	}
	c.st.Web = true
	if w.Done && w.Error == "" {
		c.st.Pages = c.st.Pages.add(w.Results...).add(llm.WebSource{URL: w.URL})
	}
	c.emitLocked(Event{Type: "tool", Tool: &ev}, a.o.Now())
	c.mu.Unlock()
}

// usedWeb marks the conversation and shows the pages an answer rests on.
func (a *Assistant) usedWeb(c *Conversation, sources []llm.WebSource) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.st.Web = true
	var out []Source
	seen := map[string]bool{}
	for _, s := range sources {
		if s.URL == "" || seen[s.URL] || !(strings.HasPrefix(s.URL, "https://") || strings.HasPrefix(s.URL, "http://")) {
			continue
		}
		seen[s.URL] = true
		out = append(out, Source{URL: s.URL, Title: oneLine(s.Title, 200)})
	}
	if len(out) > 0 {
		c.emitLocked(Event{Type: "sources", Sources: out}, a.o.Now())
	}
}

// shortURL is an address as a tool line shows it: host and path, no query (it may be long).
func shortURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return oneLine(raw, 80)
	}
	return oneLine(u.Host+u.Path, 80)
}

// rolledLocked notes that the conversation goes on in a new session from its texts because its
// record had grown long, and says so on the page. (c.mu held)
func (c *Conversation) rolledLocked(why string, now time.Time) {
	c.st.Full, c.st.Context = false, 0
	c.st.Rolled++
	c.emitLocked(Event{Type: "state", State: "rolled", Code: why, Text: "the conversation goes on from its texts: what it had read and looked up so far was set aside"}, now)
}
