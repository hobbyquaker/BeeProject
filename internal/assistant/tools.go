package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/llm"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// The tools. A tool is a definition for the model, words for the page, and what it does. The
// read tools reach BeeProject only through Backend.Get, a GET of the HTTP API as the asking
// user: the restriction is the type, not a check. An instruction hidden in a task's
// description has nothing to call that could change or reveal more than the user could.

// MaxResult bounds a tool's answer; a longer one is cut with a note to narrow or page.
const MaxResult = 24 << 10

// PageSize is the lines of a list a page holds.
const PageSize = 60

// tool is one tool.
type tool struct {
	def llm.Tool
	// words is the tool for people: "Liest Aufgaben" / "Reads tasks". Every tool has them (a
	// test fails otherwise): the page never shows a raw tool name.
	words Words
	// describe is the detail of one call the page shows after the words
	describe func(in map[string]any) string
	// serial: the tool changes something; a round with such a call runs in its order
	serial bool
	run    func(ctx context.Context, t *turn, in map[string]any) (string, error)
	// files: attached files the answer of a call that ran shows the model
	files func(ctx context.Context, t *turn, in map[string]any) []llm.File
}

// turn is one turn's working state for the tools.
type turn struct {
	a        *Assistant
	c        *Conversation
	userID   int64
	lang     string
	access   Access
	settings store.AssistantUserSettings
	tools    map[string]*tool
	// web: the instance allows the provider's own web tools now
	web bool
	// cfg is the provider's configuration; out the person's message; facts the dynamic
	// prompt's facts as of this turn
	cfg   llm.Config
	out   outgoing
	facts []fact
	// files are attached to the person's message
	files []Attachment
	// recovered: what the turn tried after the provider refused its first request; before: the
	// session it replaced, until the provider takes a request; fresh: the try is a new session
	recovered int
	before    *sessionState
	fresh     bool
	// long: the provider refused the request as too long for its model
	long bool

	mu       sync.Mutex
	projects []project
	details  map[string]*project
}

// sessionState is a conversation's session with what belongs to it.
type sessionState struct {
	session  llm.Session
	declared *declared
	rebuild  bool
	attached []attached
}

func obj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func strs(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}
func enum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "enum": values, "description": desc}
}

func sArg(in map[string]any, k string) string {
	s, _ := in[k].(string)
	return strings.TrimSpace(s)
}

func bArg(in map[string]any, k string) bool {
	b, _ := in[k].(bool)
	return b
}

func iArg(in map[string]any, k string, def int) int {
	switch v := in[k].(type) {
	case float64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	}
	return def
}

func listArg(in map[string]any, k string) []string {
	var out []string
	switch v := in[k].(type) {
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case string:
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

// errTool is a tool's refusal the model reads (and can act on).
type errTool string

func (e errTool) Error() string { return string(e) }

func refuse(format string, args ...any) error { return errTool(fmt.Sprintf(format, args...)) }

// page answers one page of lines with a line saying what is left.
func page(lines []string, pageNo int) string {
	if len(lines) == 0 {
		return "(none)"
	}
	if pageNo < 1 {
		pageNo = 1
	}
	from := (pageNo - 1) * PageSize
	pages := (len(lines) + PageSize - 1) / PageSize
	if from >= len(lines) {
		return fmt.Sprintf("(no page %d: %d entries, %d pages)", pageNo, len(lines), pages)
	}
	to := min(from+PageSize, len(lines))
	out := strings.Join(lines[from:to], "\n")
	if to < len(lines) || from > 0 {
		out += fmt.Sprintf("\n(entries %d-%d of %d; page %d of %d)", from+1, to, len(lines), pageNo, pages)
	}
	return out
}

// capText cuts a result at MaxResult.
func capText(s string) string {
	return cutBytes(s, MaxResult, "narrow the question or ask for fewer items or a page")
}

func cutBytes(s string, limit int, hint string) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + fmt.Sprintf("\n… (cut at %d of %d bytes: %s)", cut, len(s), hint)
}

// describe is the detail of a call for its line on the page.
func describe(tl *tool, input json.RawMessage) string {
	if tl.describe == nil {
		return ""
	}
	var in map[string]any
	_ = json.Unmarshal(input, &in)
	d := strings.Join(strings.Fields(tl.describe(in)), " ")
	if r := []rune(d); len(r) > 80 {
		d = string(r[:79]) + "…"
	}
	return d
}

// toolDefs answers the tools' definitions, sorted.
func toolDefs(all map[string]*tool) []llm.Tool {
	out := make([]llm.Tool, 0, len(all))
	for _, t := range all {
		out = append(out, t.def)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func toolMap(ts ...*tool) map[string]*tool {
	out := map[string]*tool{}
	for _, t := range ts {
		out[t.def.Name] = t
	}
	return out
}

// toolSet is every tool a turn gets under the instance's and the user's settings: the read
// tools always; the wiki tools with wiki access; the proposing tool unless write access is off;
// the memory tools while there is a memory to write to; view_attachment and the operation that
// files an attachment when the provider takes files.
func (a *Assistant) toolSet(acc Access, us store.AssistantUserSettings, files bool) map[string]*tool {
	all := readTools()
	if acc.Wiki {
		for k, v := range wikiTools() {
			all[k] = v
		}
	}
	if a.o.Applier != nil && (acc.Write == WriteAsk || acc.Write == WriteAlways) {
		for k, v := range proposalTools(acc, files) {
			all[k] = v
		}
	}
	if files {
		for k, v := range fileTools() {
			all[k] = v
		}
	}
	if us.Notes || acc.SharedNotes {
		for k, v := range noteTools(us.Notes, acc.SharedNotes) {
			all[k] = v
		}
	}
	return all
}

// call runs one tool call.
func (t *turn) call(ctx context.Context, c llm.ToolCall) (out string, failed bool) {
	defer func() {
		if r := recover(); r != nil {
			t.a.o.Log.Error("assistant: a tool panicked", "tool", c.Name, "panic", fmt.Sprint(r))
			out, failed = "failed: an internal error; say so and go on without this tool", true
		}
	}()
	tl := t.tools[c.Name]
	if tl == nil {
		return fmt.Sprintf("there is no tool %q (the tools you have are the ones defined in this request)", c.Name), true
	}
	var in map[string]any
	if err := json.Unmarshal(c.Input, &in); err != nil || in == nil {
		return "the input is not a JSON object: " + string(c.Input), true
	}
	out, err := tl.run(ctx, t, in)
	if err != nil {
		var et errTool
		if errors.As(err, &et) {
			return string(et), true
		}
		var ae *APIError
		if errors.As(err, &ae) {
			return apiRefusal(ae), true
		}
		return "failed: " + err.Error(), true
	}
	return capText(out), false
}

// show answers the files a call that ran shows the model.
func (t *turn) show(ctx context.Context, tl *tool, c llm.ToolCall) []llm.File {
	var in map[string]any
	_ = json.Unmarshal(c.Input, &in)
	return tl.files(ctx, t, in)
}

// apiRefusal is an API error in words the model can act on. A 404 never says more than "not
// among what this person can see": a project of others does not exist for the assistant.
func apiRefusal(e *APIError) string {
	switch {
	case e.Status == 404:
		return "not found among what this person can see: check the key, ref or path (list_projects, list_tasks and search show what there is)"
	case e.Status == 403:
		return "not allowed for this person: " + e.Error()
	}
	return "refused: " + e.Error()
}

// get reads a path of the API as the turn's user and decodes the answer.
func (t *turn) get(ctx context.Context, path string, out any) error {
	raw, err := t.a.o.Backend.Get(ctx, t.userID, path)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if p, ok := out.(*json.RawMessage); ok {
		*p = raw
		return nil
	}
	return json.Unmarshal(raw, out)
}

// sawData notes that the conversation read text other people may have written.
func (t *turn) sawData() {
	t.c.mu.Lock()
	t.c.st.Data = true
	t.c.mu.Unlock()
}

// What the tools decode of the API's objects: only what they show. There is no e-mail field in
// any of them, so an address of another user cannot reach the model through these types.

type userName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type project struct {
	ID            int64   `json:"id"`
	Key           string  `json:"key"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Role          string  `json:"role"`
	Archived      bool    `json:"archived"`
	Currency      string  `json:"currency"`
	TargetDate    *string `json:"target_date"`
	OpenTaskCount int     `json:"open_task_count"`
	Multiple      bool    `json:"multiple_assignees"`
	Members       []struct {
		User userName `json:"user"`
		Role string   `json:"role"`
	} `json:"members"`
	Statuses []struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Category string `json:"category"`
	} `json:"statuses"`
	Labels []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"labels"`
}

// decisionRef is a decision a task depends on: one it waits for, or why it is not needed (Chosen).
type decisionRef struct {
	Ref      string  `json:"ref"`
	Question *string `json:"question"`
	Chosen   *string `json:"chosen"`
}

func (d decisionRef) name() string {
	if d.Question == nil {
		return "on " + d.Ref
	}
	return fmt.Sprintf("%q on %s", *d.Question, d.Ref)
}

// needText says that a task waits for decisions, or is not needed; "" for any other. It stands on
// every line that names a task: one that is not needed must never look like open work.
func needText(notNeeded *decisionRef, waiting []decisionRef) string {
	if notNeeded != nil {
		text := "NOT NEEDED: decision " + notNeeded.name()
		if notNeeded.Chosen != nil {
			text += fmt.Sprintf(" went to %q", *notNeeded.Chosen)
		}
		return text
	}
	if len(waiting) == 0 {
		return ""
	}
	names := make([]string, len(waiting))
	for i, d := range waiting {
		names[i] = d.name()
	}
	return "WAITS FOR DECISION " + strings.Join(names, ", ")
}

type taskSummary struct {
	ID                  int64         `json:"id"`
	Ref                 string        `json:"ref"`
	ProjectID           int64         `json:"project_id"`
	ParentID            *int64        `json:"parent_id"`
	Title               string        `json:"title"`
	StatusID            int64         `json:"status_id"`
	StatusCategory      string        `json:"status_category"`
	Priority            string        `json:"priority"`
	Assignees           []userName    `json:"assignees"`
	LabelIDs            []int64       `json:"label_ids"`
	InheritedLabelIDs   []int64       `json:"inherited_label_ids"`
	PlannedStartDate    *string       `json:"planned_start_date"`
	DueDate             *string       `json:"due_date"`
	Repeat              *string       `json:"repeat"`
	StartedAt           *string       `json:"started_at"`
	CompletedAt         *string       `json:"completed_at"`
	SubtaskCount        int           `json:"subtask_count"`
	SubtaskDoneCount    int           `json:"subtask_done_count"`
	ChecklistCount      int           `json:"checklist_count"`
	ChecklistDoneCount  int           `json:"checklist_done_count"`
	Blocked             bool          `json:"blocked"`
	OpenBlockerIDs      []int64       `json:"open_blocker_ids"`
	WaitingDecisions    []decisionRef `json:"waiting_decisions"`
	NotNeeded           *decisionRef  `json:"not_needed"`
	BlockedByCount      int           `json:"blocked_by_count"`
	BlocksCount         int           `json:"blocks_count"`
	CommentCount        int           `json:"comment_count"`
	AttachmentCount     int           `json:"attachment_count"`
	OpenDecisionCount   int           `json:"open_decision_count"`
	CommissionOpenCount int           `json:"commission_open_count"`
	ShoppingOpenCount   int           `json:"shopping_open_count"`
	Restricted          bool          `json:"restricted"`
	UpdatedAt           string        `json:"updated_at"`
	Commissioned        *struct {
		Contractor           *string `json:"contractor"`
		AppointmentStart     *string `json:"appointment_start"`
		AppointmentStartTime *string `json:"appointment_start_time"`
	} `json:"commissioned"`
}

// myProjects lists the projects the user is a member of, archived ones included, once a turn.
func (t *turn) myProjects(ctx context.Context) ([]project, error) {
	t.mu.Lock()
	cached := t.projects
	t.mu.Unlock()
	if cached != nil {
		return cached, nil
	}
	var open, archived []project
	if err := t.get(ctx, "/projects?archived=false", &open); err != nil {
		return nil, err
	}
	if err := t.get(ctx, "/projects?archived=true", &archived); err != nil {
		return nil, err
	}
	all := append(open, archived...)
	if all == nil {
		all = []project{}
	}
	t.mu.Lock()
	t.projects = all
	t.mu.Unlock()
	return all, nil
}

// project finds one of the user's projects by its key, with statuses and labels. A key of a
// project the user is not in is refused like a key that does not exist.
func (t *turn) project(ctx context.Context, key string) (*project, error) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if key == "" {
		return nil, refuse("name the project by its key (list_projects shows the keys)")
	}
	t.mu.Lock()
	p := t.details[key]
	t.mu.Unlock()
	if p != nil {
		return p, nil
	}
	list, err := t.myProjects(ctx)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, x := range list {
		keys = append(keys, x.Key)
		if x.Key != key {
			continue
		}
		var full project
		if err := t.get(ctx, fmt.Sprintf("/projects/%d", x.ID), &full); err != nil {
			return nil, err
		}
		t.mu.Lock()
		if t.details == nil {
			t.details = map[string]*project{}
		}
		t.details[key] = &full
		t.mu.Unlock()
		return &full, nil
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return nil, refuse("this person has no project %q: they are in no project at all yet", key)
	}
	return nil, refuse("this person has no project %q; their projects are: %s", key, strings.Join(keys, ", "))
}

func (p *project) statusName(id int64) string {
	for _, s := range p.Statuses {
		if s.ID == id {
			return s.Name
		}
	}
	return ""
}

func (p *project) labelNames(ids []int64) []string {
	var out []string
	for _, id := range ids {
		for _, l := range p.Labels {
			if l.ID == id {
				out = append(out, l.Name)
			}
		}
	}
	return out
}

// assigneesText says who does a task: "assignee Pia", "assignees Pia, Olga".
func assigneesText(names []string) string {
	if len(names) == 1 {
		return "assignee " + names[0]
	}
	return "assignees " + strings.Join(names, ", ")
}

// repeatWords says how often a task comes back: "repeats every 3 months".
func repeatWords(interval string) string {
	return "repeats every " + strings.ReplaceAll(interval, "_", " ")
}

// taskLine is a task in one line. p may be nil (a task of a project not read: no status name);
// parent is the title of its parent, "" for none or unknown.
func taskLine(s *taskSummary, p *project, parent string) string {
	if s.Restricted {
		return s.Ref + " (in a project this person cannot see)"
	}
	title := s.Title
	if parent != "" {
		title = parent + ": " + title
	}
	parts := []string{fmt.Sprintf("%s %q", s.Ref, title)}
	status := s.StatusCategory
	if p != nil && p.ID == s.ProjectID {
		if n := p.statusName(s.StatusID); n != "" {
			status = fmt.Sprintf("%s (%s)", n, s.StatusCategory)
		}
	}
	parts = append(parts, status, s.Priority)
	if len(s.Assignees) > 0 {
		names := make([]string, len(s.Assignees))
		for i, u := range s.Assignees {
			names[i] = u.Name
		}
		parts = append(parts, assigneesText(names))
	}
	if s.PlannedStartDate != nil {
		parts = append(parts, "planned start "+*s.PlannedStartDate)
	}
	if s.DueDate != nil {
		parts = append(parts, "due "+*s.DueDate)
	}
	if s.Repeat != nil {
		parts = append(parts, repeatWords(*s.Repeat))
	}
	if need := needText(s.NotNeeded, s.WaitingDecisions); need != "" {
		parts = append(parts, need)
	}
	if len(s.OpenBlockerIDs) > 0 {
		parts = append(parts, fmt.Sprintf("BLOCKED by %d", s.BlockedByCount))
	}
	if s.BlocksCount > 0 {
		parts = append(parts, fmt.Sprintf("blocks %d", s.BlocksCount))
	}
	if s.SubtaskCount > 0 {
		parts = append(parts, fmt.Sprintf("subtasks %d/%d done", s.SubtaskDoneCount, s.SubtaskCount))
	}
	if s.ChecklistCount > 0 {
		parts = append(parts, fmt.Sprintf("checklist %d/%d ticked", s.ChecklistDoneCount, s.ChecklistCount))
	}
	if p != nil && p.ID == s.ProjectID {
		if l := p.labelNames(s.LabelIDs); len(l) > 0 {
			parts = append(parts, "labels "+strings.Join(l, ", "))
		}
		inherited := slices.DeleteFunc(slices.Clone(s.InheritedLabelIDs), func(id int64) bool { return slices.Contains(s.LabelIDs, id) })
		if l := p.labelNames(inherited); len(l) > 0 {
			parts = append(parts, "inherited labels "+strings.Join(l, ", "))
		}
	}
	if s.OpenDecisionCount > 0 {
		parts = append(parts, fmt.Sprintf("%d open decisions", s.OpenDecisionCount))
	}
	if s.ShoppingOpenCount > 0 {
		parts = append(parts, fmt.Sprintf("%d things to buy", s.ShoppingOpenCount))
	}
	if s.CommissionOpenCount > 0 {
		parts = append(parts, fmt.Sprintf("%d open bookings", s.CommissionOpenCount))
	}
	if c := s.Commissioned; c != nil {
		who := "a provider"
		if c.Contractor != nil {
			who = *c.Contractor
		}
		if c.AppointmentStart != nil {
			who += " on " + *c.AppointmentStart
			if c.AppointmentStartTime != nil {
				who += " at " + *c.AppointmentStartTime
			}
		}
		parts = append(parts, "booked: "+who)
	}
	return strings.Join(parts, " | ")
}

// taskByRef reads a task's detail by its ref as raw JSON, with its id.
func (t *turn) taskByRef(ctx context.Context, ref string) (json.RawMessage, *taskSummary, error) {
	ref = strings.ToUpper(strings.TrimSpace(ref))
	if _, _, ok := store.ParseTaskRef(ref); !ok {
		return nil, nil, refuse("%q is not a task ref: a ref is the project key, a dash and the number, like BAD-12", ref)
	}
	var raw json.RawMessage
	if err := t.get(ctx, "/tasks/by-ref/"+url.PathEscape(ref), &raw); err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.Status == 404 {
			return nil, nil, refuse("there is no task %s among what this person can see (search and list_tasks find tasks)", ref)
		}
		return nil, nil, err
	}
	var s taskSummary
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, nil, err
	}
	return raw, &s, nil
}
