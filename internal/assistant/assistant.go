// Package assistant is BeeProject's AI assistant (D-30, docs/assistant.md): conversations with a
// language model that reads the household's projects through tools, explains and plans, and
// proposes changes a person applies. What sets it apart from a single-user assistant is
// people, permissions and persistence:
//
//   - A conversation belongs to one user and is stored in SQLite (events, proposals, the
//     provider's transcript), so it survives a reload and a restart.
//   - The tools have no access of their own: every read is a GET of the HTTP API as the asking
//     user (Backend), every change a batch of requests to the same API as that user (Applier).
//     What the user may not see does not exist for the tools.
//   - The loop runs here in the server, not in the browser: the key never reaches a page and a
//     turn is a background job.
//
// Locks, in the order they may be taken (two orders would be a deadlock):
// Assistant.mu → Conversation.flushMu → Conversation.mu. Nothing calls the database, the
// backend, the instance settings or a provider while it holds Assistant.mu or a Conversation.mu.
package assistant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/llm"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Bounds.
var (
	// MaxConversations are kept per user; a new one drops the one used longest ago.
	MaxConversations = 50
	// MaxRounds of tool calls in one turn; then the model is asked for its answer.
	MaxRounds = 12
	// MaxTurn is how long one turn may take.
	MaxTurn = 10 * time.Minute
	// IdleDrop is when a conversation nobody used leaves the memory (it stays in the database).
	IdleDrop = time.Hour
	// A conversation has no end. What grows is the provider's record of it (the transcript:
	// everything read through tools, every page from the web), which every request sends again
	// and the household pays for. When that record is long, the conversation goes on in a new
	// session that knows the questions, the answers and their sources as texts (rollover.go).
	//
	// RollContext is the context, in tokens of the last request, from which the next message
	// starts such a session. Reading 300,000 tokens from the provider's cache costs about 6 cents
	// a request with Claude Opus 5.6; a turn makes one request per round of tools.
	RollContext = 300_000
	// ColdContext is the same bound for a conversation that rested longer than CacheLife: the
	// provider's cache has run out, and the whole record would be written again at 1.25 times
	// the input price (100,000 tokens: about 50 cents with Claude Opus 5.6) for one question.
	ColdContext = 100_000
	// CacheLife is how long the provider keeps a conversation's prefix cached after a request.
	CacheLife = 5 * time.Minute
	// HardContext is the context within one turn from which tool calls are answered "answer
	// now": far below the window of 1,000,000 tokens of the current models.
	HardContext = 600_000
	// MaxTranscript bounds the stored transcript in bytes, whatever the tokens say: a safety net
	// for the database. It rolls over like RollContext.
	MaxTranscript = 12 << 20
	// MaxMessage bounds a message of the person.
	MaxMessage = 8000
	// MaxDraft bounds the unsaved editor text sent along with a message, in bytes.
	MaxDraft = 24 << 10
	// MaxEvents bounds a conversation's event list in memory.
	MaxEvents = 50000
	// MaxTitle bounds a conversation's title.
	MaxTitle = 120
	// TextEvery is how often at most a piece of the answer becomes an event while it streams.
	TextEvery = 60 * time.Millisecond
	// FlushEvery is how often a running turn's events are written to the database.
	FlushEvery = 300 * time.Millisecond
)

// Access is what the instance allows the assistant (the admins' settings, item 71).
type Access struct {
	// Write: off (no proposing tool exists), ask (proposal cards), always (a checked batch is
	// applied at once; proposals.go says what still asks).
	Write string
	// Wiki: the wiki tools exist, the open wiki page is context, search finds wiki pages.
	Wiki bool
	// SharedNotes: the shared notes are read and may be written.
	SharedNotes bool
	// SharedInstructions is the household's text for every conversation.
	SharedInstructions string
	// DailyLimit of tokens for the whole instance (0: none).
	DailyLimit int
}

// ProviderInfo is the provider a conversation talks to.
type ProviderInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Model string `json:"model"`
}

// Instance is the assistant's view of the instance settings (item 71).
type Instance interface {
	// Provider answers the provider with an id; the default for "" and for an id that is gone.
	// ok is false when no provider is set up.
	Provider(id string) (info ProviderInfo, cfg llm.Config, ok bool)
	Access() Access
	// Spend counts an answer's usage against the day; Today answers the tokens used today.
	Spend(userID int64, u llm.Usage, cost *float64)
	Today() int
}

// Backend is how the tools read: a GET of the HTTP API below /api/v1 as the user would get it,
// with the user's permissions and the API's own errors. It has no method that changes anything.
type Backend interface {
	Get(ctx context.Context, userID int64, path string) (json.RawMessage, error)
}

// APIError is an error answer of the HTTP API.
type APIError struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
}

func (e *APIError) Error() string {
	msg := e.Message
	if len(e.Fields) > 0 {
		var parts []string
		for k, v := range e.Fields {
			parts = append(parts, k+": "+v)
		}
		sort.Strings(parts)
		msg += " (" + strings.Join(parts, "; ") + ")"
	}
	return msg
}

// Setup is what the assistant is made of.
type Setup struct {
	Instance Instance
	Store    *store.Store
	Backend  Backend
	// Applier checks and applies proposals (nil: proposals are off whatever the settings say).
	Applier Applier
	// Files is where uploaded files are kept.
	Files Files
	// Now is the time (time.Now when nil).
	Now func() time.Time
	// NewProvider makes a provider (llm.New when nil).
	NewProvider func(llm.Config) (llm.Provider, error)
	Log         *slog.Logger
}

// Assistant holds the conversations that are in memory.
type Assistant struct {
	o         Setup
	mu        sync.Mutex
	convs     map[string]*Conversation
	closing   bool
	closeOnce sync.Once
	// mark: SetBuildMark
	mark atomic.Pointer[string]
}

// New makes the assistant.
func New(o Setup) *Assistant {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.NewProvider == nil {
		o.NewProvider = llm.New
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	return &Assistant{o: o, convs: map[string]*Conversation{}}
}

// Error is a refusal with a code for the page.
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

// The codes.
const (
	CodeNotReady = "not_ready" // no provider is set up
	CodeNotFound = "not_found" // no such conversation, proposal or note (or somebody else's)
	CodeBusy     = "busy"      // a turn is running
	CodeInvalid  = "invalid"   // the message is empty or too long
	// CodeFull is no longer given out: a conversation that grows long goes on by itself. Events
	// stored before that still carry it.
	CodeFull        = "full"
	CodeLimit       = "limit"       // the daily limit is reached
	CodeState       = "state"       // a proposal is not in the state the action needs
	CodeOff         = "off"         // switched off in the settings
	CodeInterrupted = "interrupted" // the turn ended with a restart of the server
	CodeMaxTokens   = "max_tokens"  // the answer was cut off at its length limit
)

// Event is one step of a conversation as the page reads it, numbered.
type Event struct {
	Seq  int       `json:"seq"`
	Type string    `json:"type"`
	Time time.Time `json:"time"`
	// Text: the person's message (user), a piece of the answer (text), a state's detail, an
	// error's words.
	Text string `json:"text,omitempty"`
	// State: thinking, calling, done, stopped, idle (state).
	State string `json:"state,omitempty"`
	// Tool: a call (tool): its id, name, words, what it asked, ok, how long.
	Tool *ToolEvent `json:"tool,omitempty"`
	// Attachments are the files the person sent along (user).
	Attachments []FileView `json:"attachments,omitempty"`
	// Usage after an answer (usage).
	Usage *UsageEvent `json:"usage,omitempty"`
	// Code of an error (error): llm's codes and the assistant's.
	Code string `json:"code,omitempty"`
	// Context is what the person was looking at (user).
	Context *Context `json:"context,omitempty"`
	// Proposal is a proposal as it is now (proposal).
	Proposal *Proposal `json:"proposal,omitempty"`
	// Note is a memory note written, forgotten or waiting for the person (note).
	Note *NoteEvent `json:"note,omitempty"`
	// Sources are the web pages an answer rests on (sources).
	Sources []Source `json:"sources,omitempty"`
}

// Source is a web page an answer rests on.
type Source struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// ToolEvent is a tool call.
type ToolEvent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Label is the tool in words, in both languages; Desc what this call asks for.
	Label Words  `json:"label"`
	Desc  string `json:"desc,omitempty"`
	// Done: the call is answered; Failed: with an error.
	Done   bool `json:"done"`
	Failed bool `json:"failed,omitempty"`
	MS     int  `json:"ms,omitempty"`
	// Error is what a failed call answered the model (cut at MaxToolError): the page shows why.
	Error string `json:"error,omitempty"`
}

// Words are a tool's name for people, in German and English.
type Words struct {
	De string `json:"de"`
	En string `json:"en"`
}

// MaxToolError bounds a failed call's answer in a tool event.
const MaxToolError = 600

// toolError is a failed call's answer for its event.
func toolError(out string) string {
	out = strings.TrimSpace(out)
	if r := []rune(out); len(r) > MaxToolError {
		out = string(r[:MaxToolError-1]) + "…"
	}
	return out
}

// UsageEvent is the usage of one answer and of the conversation so far.
type UsageEvent struct {
	Step  llm.Usage `json:"step"`
	Total llm.Usage `json:"total"`
	// Cost of the conversation so far in US dollars (nil: unknown); Approx: from the price table.
	Cost   *float64 `json:"cost,omitempty"`
	Approx bool     `json:"approx,omitempty"`
	// Turn is the usage of the answer under way or given last (every request since the person's
	// last message, web searches and pages read included); TurnCost what it cost.
	Turn     llm.Usage `json:"turn"`
	TurnCost *float64  `json:"turn_cost,omitempty"`
	// Context is the context the last request carried, in tokens; Budget the context from which
	// the conversation's older details are set aside (no end: it goes on).
	Context int `json:"context"`
	Budget  int `json:"budget"`
	// Today is the tokens the instance used today; Limit the daily limit (0: none).
	Today int `json:"today"`
	Limit int `json:"limit,omitempty"`
	// Searches is the web searches the provider ran in this conversation: billed by the
	// provider on top of the tokens.
	Searches int `json:"searches,omitempty"`
}

// Context is what the person is looking at when they write. The page sends it with a message;
// the server reads the open task and wiki page itself, as the person.
type Context struct {
	// Path is the page's address (/p/BAD/board).
	Path string `json:"path,omitempty"`
	// Project is the key of the open project; View the view of it (board, todo, graph,
	// timeline, shopping, decisions, contractors, settings).
	Project string `json:"project,omitempty"`
	View    string `json:"view,omitempty"`
	// Task is the ref of the open task (BAD-12).
	Task string `json:"task,omitempty"`
	// WikiPage is the path of the open wiki page (ignored while wiki access is off).
	WikiPage string `json:"wiki_page,omitempty"`
	// Draft is unsaved text in an editor: Kind says where it belongs (task_description,
	// comment, wiki_page), Text is the text. In a user event only Kind is kept.
	Draft *Draft `json:"draft,omitempty"`
	// Lang is the page's language.
	Lang string `json:"lang,omitempty"`
}

// Draft is unsaved editor text.
type Draft struct {
	Kind string `json:"kind"`
	Text string `json:"text,omitempty"`
}

// convState is what a conversation keeps besides its events, stored as JSON.
type convState struct {
	Usage     llm.Usage `json:"usage"`
	Cost      float64   `json:"cost,omitempty"`
	CostKnown bool      `json:"cost_known,omitempty"`
	Approx    bool      `json:"approx,omitempty"`
	Context   int       `json:"context,omitempty"`
	// Full was set by builds that ended a conversation at a limit: such a conversation rolls
	// over with its next message.
	Full bool `json:"full,omitempty"`
	// Turn and TurnCost: the usage of the answer under way or given last. Asked: when the
	// provider last answered a request (its cache lives CacheLife from then). Rolled counts the
	// rollovers.
	Turn     llm.Usage `json:"turn,omitzero"`
	TurnCost float64   `json:"turn_cost,omitempty"`
	Asked    time.Time `json:"asked,omitzero"`
	Rolled   int       `json:"rolled,omitempty"`
	// Carried are the texts of the conversation this one continues (Create with from).
	Carried []Earlier `json:"carried,omitempty"`
	// Notices are what the person did with proposals and notes since the last message.
	Notices []string `json:"notices,omitempty"`
	// Data: the conversation read text other people may have written.
	Data bool `json:"data,omitempty"`
	// Web: it used a web tool (D-32): from then on every change asks, and a note needs the
	// person. Searches counts the searches the provider ran.
	Web          bool `json:"web,omitempty"`
	Searches     int  `json:"searches,omitempty"`
	NextProposal int  `json:"next_proposal,omitempty"`
	// Pages are the web pages it has seen: what a proposal may name as a source.
	Pages WebPages `json:"pages,omitempty"`
	// Pending are notes that wait for the person's word.
	Pending     []*PendingNote `json:"pending,omitempty"`
	NextPending int            `json:"next_pending,omitempty"`
	// Declared describes the prefix of the stored transcript (declared.go): written with it,
	// absent for a transcript stored before B-18.
	Declared *declared `json:"declared,omitempty"`
	// Lost is the person's message of a turn the model's transcript may not hold (a restart
	// interrupted it): it goes along with the next one.
	Lost string `json:"lost,omitempty"`
	// LostFiles names what was attached to it.
	LostFiles string `json:"lost_files,omitempty"`
	// Attached are the files the stored transcript holds: written with it.
	Attached []attached `json:"attached,omitempty"`
}

// Conversation is one conversation, in memory.
type Conversation struct {
	ID      string
	UserID  int64
	Created time.Time

	a *Assistant
	// flushMu serialises the writes to the database.
	flushMu sync.Mutex

	mu       sync.Mutex
	title    string
	lang     string
	provider ProviderInfo
	session  llm.Session
	// conn names the provider the session was made with; declared describes the session's
	// prefix (st.Declared: that of the stored transcript)
	conn     string
	declared *declared
	// attached are the files the session's record holds (st.Attached: the stored transcript's)
	attached []attached
	// transcript is the stored transcript the session can be resumed from; rebuild says the
	// session must be told the earlier texts instead (no transcript, or none that fits)
	transcript []byte
	transDirty bool
	rebuild    bool
	events     []Event
	seq        int
	wake       chan struct{}
	running    bool
	cancel     context.CancelFunc
	last       time.Time
	used       time.Time // when a request last asked for it (memory only)
	st         convState
	proposals  []*proposalRecord
	// what is not written yet
	pending       []Event
	dirtyProp     map[string]bool
	providerDirty bool
	gone          bool
	// ending: the turn is over and being written; it counts as running until that is done
	ending bool
	// webDesc: what the provider's running web steps ask for, by their id
	webDesc map[string]string
}

// View is a conversation as the page lists it.
type View struct {
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	Provider ProviderInfo `json:"provider"`
	Created  time.Time    `json:"created"`
	Last     time.Time    `json:"last"`
	Running  bool         `json:"running"`
	Seq      int          `json:"seq"`
	Usage    UsageEvent   `json:"usage"`
	// Web: the conversation used a web tool; every change asks from now on. Searches: how many
	// searches the provider ran (billed on top of the tokens).
	Web      bool `json:"web"`
	Searches int  `json:"searches"`
}

// NewFileID names an attachment.
func NewFileID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func langOf(l string) string {
	if l == "de" {
		return "de"
	}
	return "en"
}

// Ready says a provider is set up.
func (a *Assistant) Ready() bool {
	_, _, ok := a.o.Instance.Provider("")
	return ok
}

// Create starts a conversation of a user with the default provider. from names a conversation
// of the same user it continues ("" for none): the new one is told that one's questions, answers
// and sources as texts with its first message, and keeps what follows from them (it counts as
// one that used the web when the other did). Nothing else comes along: no cards, no usage.
func (a *Assistant) Create(ctx context.Context, userID int64, language, from string) (*Conversation, error) {
	info, _, ok := a.o.Instance.Provider("")
	if !ok {
		return nil, &Error{CodeNotReady, "no provider is set up: an admin does that in the settings"}
	}
	now := a.o.Now()
	c := &Conversation{ID: newID(), UserID: userID, Created: now, a: a, lang: langOf(language), provider: info, wake: make(chan struct{}), last: now, dirtyProp: map[string]bool{}}
	if from != "" {
		src, err := a.Get(ctx, userID, from)
		if err != nil {
			return nil, err
		}
		src.mu.Lock()
		running := src.running
		c.st.Carried, _ = trimEarlier(src.textsLocked(false))
		c.st.Web, c.st.Data, c.st.Pages = src.st.Web, src.st.Data, append(WebPages(nil), src.st.Pages...)
		c.title = src.title
		src.mu.Unlock()
		if running {
			return nil, &Error{CodeBusy, "the assistant is still answering in that conversation"}
		}
		c.rebuild = len(c.st.Carried) > 0
	}
	dropped, files, err := a.o.Store.CreateAssistantConversation(ctx, &store.AssistantConversation{
		ID: c.ID, UserID: userID, Lang: c.lang, ProviderID: info.ID, ProviderLabel: info.Label, ProviderKind: info.Kind, Model: info.Model,
		CreatedAt: store.TimeOf(now), UpdatedAt: store.TimeOf(now),
	}, MaxConversations)
	if err != nil {
		return nil, err
	}
	a.removeFiles(files)
	if from != "" {
		// the files come along too: they can be looked at again and filed on a task
		if err := a.o.Store.CopyAssistantAttachments(ctx, from, c.ID, NewFileID); err != nil {
			return nil, err
		}
	}
	var old []*Conversation
	a.mu.Lock()
	for _, id := range dropped {
		if o := a.convs[id]; o != nil {
			delete(a.convs, id)
			old = append(old, o)
		}
	}
	a.convs[c.ID] = c
	a.mu.Unlock()
	for _, o := range old {
		o.drop()
	}
	if from != "" {
		// the line the page shows where the conversation begins, and the texts it carries
		c.mu.Lock()
		c.emitLocked(Event{Type: "state", State: "carried", Text: c.title}, now)
		c.mu.Unlock()
		a.flush(c)
	}
	return c, nil
}

func (a *Assistant) removeFiles(names []string) {
	if a.o.Files != nil && len(names) > 0 {
		a.o.Files.Remove(names)
	}
}

// drop marks a conversation as gone from the memory and stops its turn.
func (c *Conversation) drop() {
	c.mu.Lock()
	c.gone = true
	cancel := c.cancel
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Get answers a user's conversation, from the memory or the database. A conversation of
// somebody else is "not found", like one that does not exist.
func (a *Assistant) Get(ctx context.Context, userID int64, id string) (*Conversation, error) {
	notFound := &Error{CodeNotFound, "no such conversation"}
	a.mu.Lock()
	c := a.convs[id]
	a.mu.Unlock()
	if c != nil {
		if c.UserID != userID {
			return nil, notFound
		}
		c.touch(a.o.Now())
		return c, nil
	}
	row, err := a.o.Store.AssistantConversation(ctx, a.o.Store.DB(), userID, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	evs, err := a.o.Store.AssistantEvents(ctx, a.o.Store.DB(), id, 0)
	if err != nil {
		return nil, err
	}
	props, err := a.o.Store.AssistantProposals(ctx, a.o.Store.DB(), id)
	if err != nil {
		return nil, err
	}
	c = &Conversation{ID: row.ID, UserID: row.UserID, Created: row.CreatedAt.Time, a: a, title: row.Title, lang: langOf(row.Lang),
		provider:   ProviderInfo{ID: row.ProviderID, Label: row.ProviderLabel, Kind: row.ProviderKind, Model: row.Model},
		transcript: row.Transcript, rebuild: len(row.Transcript) == 0 && row.Seq > 0,
		seq: row.Seq, wake: make(chan struct{}), last: row.UpdatedAt.Time, dirtyProp: map[string]bool{}}
	_ = json.Unmarshal(row.State, &c.st)
	c.declared, c.attached = c.st.Declared.clone(), slices.Clone(c.st.Attached)
	for _, e := range evs {
		var ev Event
		_ = json.Unmarshal(e.Data, &ev)
		ev.Seq, ev.Type, ev.Time = e.Seq, e.Type, e.CreatedAt.Time
		c.events = append(c.events, ev)
	}
	for _, p := range props {
		r := &proposalRecord{Plan: p.Plan}
		if json.Unmarshal(p.Data, &r.View) != nil {
			continue
		}
		c.proposals = append(c.proposals, r)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if other := a.convs[id]; other != nil {
		return other, nil
	}
	a.evictLocked()
	c.used = a.o.Now()
	a.convs[id] = c
	return c, nil
}

// touch notes that a request holds the conversation: it stays in the memory for IdleDrop from
// now, so nobody works on a copy that was dropped meanwhile.
func (c *Conversation) touch(now time.Time) {
	c.mu.Lock()
	c.used = now
	c.mu.Unlock()
}

// evictLocked drops conversations nobody used for IdleDrop from the memory. (a.mu held)
func (a *Assistant) evictLocked() {
	now := a.o.Now()
	for id, c := range a.convs {
		c.mu.Lock()
		idle := !c.running && len(c.pending) == 0 && now.Sub(c.last) > IdleDrop && now.Sub(c.used) > IdleDrop
		if idle {
			c.gone = true
		}
		c.mu.Unlock()
		if idle {
			delete(a.convs, id)
		}
	}
}

// Forget drops every conversation that is not answering from the memory, as a restart does:
// the next message finds it in the database, with its stored transcript. For tests.
func (a *Assistant) Forget() {
	a.mu.Lock()
	cs := make([]*Conversation, 0, len(a.convs))
	for _, c := range a.convs {
		cs = append(cs, c)
	}
	a.mu.Unlock()
	for _, c := range cs {
		a.flush(c)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, c := range a.convs {
		c.mu.Lock()
		idle := !c.running && len(c.pending) == 0
		if idle {
			c.gone = true
		}
		c.mu.Unlock()
		if idle {
			delete(a.convs, id)
		}
	}
}

// List answers a user's conversations, the one used last first.
func (a *Assistant) List(ctx context.Context, userID int64) ([]View, error) {
	rows, err := a.o.Store.AssistantConversations(ctx, a.o.Store.DB(), userID)
	if err != nil {
		return nil, err
	}
	acc, today := a.o.Instance.Access(), a.o.Instance.Today()
	out := make([]View, 0, len(rows))
	for _, row := range rows {
		a.mu.Lock()
		c := a.convs[row.ID]
		a.mu.Unlock()
		if c != nil {
			out = append(out, a.View(c))
			continue
		}
		var st convState
		_ = json.Unmarshal(row.State, &st)
		out = append(out, View{ID: row.ID, Title: row.Title, Provider: ProviderInfo{ID: row.ProviderID, Label: row.ProviderLabel, Kind: row.ProviderKind, Model: row.Model},
			Created: row.CreatedAt.Time, Last: row.UpdatedAt.Time, Seq: row.Seq, Web: st.Web, Searches: st.Searches,
			Usage: usageOf(&st, llm.Usage{}, today, acc.DailyLimit, row.ProviderKind, row.Model)})
	}
	return out, nil
}

// Rename gives a conversation another title.
func (a *Assistant) Rename(ctx context.Context, c *Conversation, title string) error {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" || len([]rune(title)) > MaxTitle {
		return &Error{CodeInvalid, fmt.Sprintf("a title has 1 to %d characters", MaxTitle)}
	}
	c.mu.Lock()
	c.title = title
	c.mu.Unlock()
	err := a.o.Store.RenameAssistantConversation(ctx, c.UserID, c.ID, title)
	if errors.Is(err, store.ErrNotFound) {
		return &Error{CodeNotFound, "no such conversation"}
	}
	return err
}

// Delete stops and removes a user's conversation.
func (a *Assistant) Delete(ctx context.Context, userID int64, id string) error {
	a.mu.Lock()
	c := a.convs[id]
	if c != nil && c.UserID == userID {
		delete(a.convs, id)
	} else {
		c = nil
	}
	a.mu.Unlock()
	if c != nil {
		c.drop()
		// a write that is under way ends before the row goes, so it cannot come back
		c.flushMu.Lock()
		defer c.flushMu.Unlock()
	}
	files, err := a.o.Store.DeleteAssistantConversation(ctx, userID, id)
	a.removeFiles(files)
	if errors.Is(err, store.ErrNotFound) {
		return &Error{CodeNotFound, "no such conversation"}
	}
	return err
}

// Start ends what a restart interrupted: a conversation whose turn was running when the server
// stopped gets an error event that says so, and is ready for the next message.
func (a *Assistant) Start(ctx context.Context) error {
	rows, err := a.o.Store.InterruptedAssistantConversations(ctx, a.o.Store.DB())
	if err != nil {
		return err
	}
	for _, row := range rows {
		c, err := a.Get(ctx, row.UserID, row.ID)
		if err != nil {
			a.o.Log.Error("assistant: an interrupted conversation could not be read", "conversation", row.ID, "err", err)
			continue
		}
		c.mu.Lock()
		a.interruptedLocked(c)
		c.mu.Unlock()
		a.flush(c)
	}
	return nil
}

// interruptedLocked ends a turn the server's stop cut off. (c.mu held)
func (a *Assistant) interruptedLocked(c *Conversation) {
	now := a.o.Now()
	// the model never answered the person's last message; the stored transcript may not hold
	// that message either, so it goes along with the next one
	for i := len(c.events) - 1; i >= 0; i-- {
		if c.events[i].Type == "user" {
			c.st.Lost, c.st.LostFiles = c.events[i].Text, describeFiles(c.events[i].Attachments)
			break
		}
	}
	c.emitLocked(Event{Type: "error", Code: CodeInterrupted, Text: "the server restarted while the assistant was answering; send the message again or simply go on"}, now)
	c.emitLocked(Event{Type: "state", State: "idle"}, now)
}

// Close stops every turn (the server stops) and writes what is not written yet. A turn it cuts
// off ends as interrupted, as it would after a crash. It returns when that is done, whoever
// called it first.
func (a *Assistant) Close() {
	a.closeOnce.Do(func() {
		a.mu.Lock()
		a.closing = true
		cs := make([]*Conversation, 0, len(a.convs))
		for _, c := range a.convs {
			cs = append(cs, c)
		}
		a.mu.Unlock()
		for _, c := range cs {
			c.Stop()
		}
		deadline := time.Now().Add(5 * time.Second)
		for _, c := range cs {
			for c.Running() && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			a.flush(c)
		}
	})
}

func (a *Assistant) isClosing() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.closing
}

// Running says a turn is under way.
func (c *Conversation) Running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

// View answers a conversation's state.
func (a *Assistant) View(c *Conversation) View {
	acc, today := a.o.Instance.Access(), a.o.Instance.Today()
	c.mu.Lock()
	defer c.mu.Unlock()
	return View{ID: c.ID, Title: c.title, Provider: c.provider, Created: c.Created, Last: c.last, Running: c.running,
		Seq: c.seq, Usage: usageOf(&c.st, llm.Usage{}, today, acc.DailyLimit, c.provider.Kind, c.provider.Model), Web: c.st.Web, Searches: c.st.Searches}
}

// emitLocked appends an event. (c.mu held)
func (c *Conversation) emitLocked(e Event, now time.Time) {
	c.seq++
	e.Seq = c.seq
	e.Time = now.UTC().Truncate(time.Millisecond)
	if len(c.events) >= MaxEvents {
		c.events = c.events[1:]
	}
	c.events = append(c.events, e)
	c.pending = append(c.pending, e)
	c.last = now
	close(c.wake)
	c.wake = make(chan struct{})
}

func (a *Assistant) emit(c *Conversation, e Event) {
	c.mu.Lock()
	c.emitLocked(e, a.o.Now())
	c.mu.Unlock()
}

// Events answers the events after seq; wait blocks until there is one, the turn is over or ctx
// ends. running says a turn is under way.
func (c *Conversation) Events(ctx context.Context, after int, wait bool) (evs []Event, running bool) {
	for {
		c.mu.Lock()
		// the events are in order: look from the end for where to start
		i := len(c.events)
		for i > 0 && c.events[i-1].Seq > after {
			i--
		}
		evs = append(evs, c.events[i:]...)
		running = c.running
		wake := c.wake
		c.mu.Unlock()
		if len(evs) > 0 || !wait || !running {
			return evs, running
		}
		select {
		case <-ctx.Done():
			return nil, running
		case <-wake:
		}
	}
}

// Stop stops the running turn, at the provider too (the request is cancelled).
func (c *Conversation) Stop() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel == nil {
		return false
	}
	c.cancel()
	return true
}

// flush writes what a conversation has not written yet: its new events, changed proposals, its
// state and, when it changed, the transcript.
func (a *Assistant) flush(c *Conversation) {
	c.flushMu.Lock()
	defer c.flushMu.Unlock()
	c.mu.Lock()
	if c.gone && len(c.pending) == 0 {
		c.mu.Unlock()
		return
	}
	in := &store.AssistantSave{ID: c.ID, Title: c.title, Lang: c.lang, Seq: c.seq, Running: c.running && !c.ending, UpdatedAt: store.TimeOf(c.last)}
	in.State, _ = json.Marshal(c.st)
	for _, e := range c.pending {
		raw, _ := json.Marshal(eventData{e.Text, e.State, e.Tool, e.Usage, e.Code, e.Context, e.Proposal, e.Note, e.Sources, e.Attachments})
		in.Events = append(in.Events, store.AssistantEvent{Seq: e.Seq, Type: e.Type, Data: raw, CreatedAt: store.TimeOf(e.Time)})
	}
	for _, r := range c.proposals {
		if c.dirtyProp[r.View.ID] {
			data, _ := json.Marshal(r.View)
			in.Proposals = append(in.Proposals, store.AssistantProposal{ID: r.View.ID, State: r.View.State, Data: data, Plan: r.Plan})
		}
	}
	if c.transDirty {
		in.Transcript = c.transcript
		if in.Transcript == nil {
			in.Transcript = []byte{}
		}
	}
	if c.providerDirty {
		in.ProviderID, in.ProviderLabel, in.ProviderKind, in.Model = c.provider.ID, c.provider.Label, c.provider.Kind, c.provider.Model
	}
	c.pending, c.dirtyProp, c.transDirty, c.providerDirty = nil, map[string]bool{}, false, false
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.o.Store.SaveAssistantConversation(ctx, in); err != nil && !errors.Is(err, store.ErrNotFound) {
		a.o.Log.Error("assistant: a conversation could not be written", "conversation", c.ID, "err", err)
	}
}

// eventData is an event without the columns it has in its table.
type eventData struct {
	Text     string      `json:"text,omitempty"`
	State    string      `json:"state,omitempty"`
	Tool     *ToolEvent  `json:"tool,omitempty"`
	Usage    *UsageEvent `json:"usage,omitempty"`
	Code     string      `json:"code,omitempty"`
	Context  *Context    `json:"context,omitempty"`
	Proposal *Proposal   `json:"proposal,omitempty"`
	Note     *NoteEvent  `json:"note,omitempty"`
	Sources  []Source    `json:"sources,omitempty"`
	// Attachments of the person's message
	Attachments []FileView `json:"attachments,omitempty"`
}

// usageOf is the usage event of a conversation's state.
func usageOf(st *convState, step llm.Usage, today, limit int, kind, model string) UsageEvent {
	u := UsageEvent{Step: step, Total: st.Usage, Turn: st.Turn, Context: st.Context, Budget: rollAt(kind, model), Today: today, Limit: limit, Searches: st.Searches}
	if st.CostKnown {
		cost, turn := st.Cost, st.TurnCost
		u.Cost, u.Approx, u.TurnCost = &cost, st.Approx, &turn
	}
	return u
}

// overLimit says the daily limit is reached.
func (a *Assistant) overLimit() bool {
	limit := a.o.Instance.Access().DailyLimit
	return limit > 0 && a.o.Instance.Today() >= limit
}
