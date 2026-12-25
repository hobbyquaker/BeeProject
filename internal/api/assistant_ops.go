package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// assistantApplier checks, applies and undoes the assistant's proposals (assistant.Applier).
//
// A proposal is a batch of typed operations. Checking turns each operation into the request of
// this API that will carry it out (method, path, body), resolves every name in it as the user
// (a project the user is not in does not exist, a viewer cannot write), and runs the body
// through the validators of the handler that will receive it. The card is derived from those
// requests, not from the model's words. Applying sends the requests through the router as the
// user (inProcess), so permissions, activity, notifications, watching, live updates and e-mails
// are the handlers' own; nothing here writes to the store. What only the write itself can know
// (somebody changed the thing meanwhile) fails the apply, which then takes back what it wrote.
type assistantApplier struct{ a *API }

// opPlan is what applying and undoing a proposal need, stored with it.
type opPlan struct {
	Ops []*plannedOp `json:"ops"`
}

// plannedOp is one operation as a request. Path and the body's values may hold "{t1}" for the
// id of a task an earlier operation of the batch creates (As).
type plannedOp struct {
	Op     string         `json:"op"`
	Method string         `json:"method"`
	Path   string         `json:"path"`
	Body   map[string]any `json:"body,omitempty"`
	As     string         `json:"as,omitempty"`
	// Task is the task the operation is on ("{t1}" or an id as text), for the undo.
	Task string `json:"task,omitempty"`
	// Refs are the existing tasks the operation names, id (as text) → ref. Ids are reused once
	// a task is deleted, so before anything is written each id must still be that task.
	Refs map[string]string `json:"refs,omitempty"`
	// Providers are the existing service providers it names, id → when it was created, for the
	// same reason.
	Providers map[string]string `json:"providers,omitempty"`
	// What applying wrote, for the undo.
	Done      bool           `json:"done,omitempty"`
	ID        int64          `json:"id,omitempty"`       // the thing created; for dependencies the blocker
	TaskID    int64          `json:"task_id,omitempty"`  // the task it is on
	Stamp     string         `json:"stamp,omitempty"`    // updated_at, a fingerprint or a wiki revision as written
	Before    map[string]any `json:"before,omitempty"`   // update_task, update_wiki_page, update_provider: what was there
	After     map[string]any `json:"after,omitempty"`    // update_task, update_provider: what was written
	Existed   bool           `json:"existed,omitempty"`  // add_dependency: it was there already
	Replaced  int64          `json:"replaced,omitempty"` // add_option_dependency: the decision the task waited for as a whole
	WikiPath  string         `json:"wiki_path,omitempty"`
	WikiTitle string         `json:"wiki_title,omitempty"`
}

// opTask is a task an operation names: an existing one, or one the batch creates.
type opTask struct {
	pending string // the as-name, "" for an existing task
	state   *opTaskState
	project *opProject
	title   string
	parent  bool // it is (or will be) a subtask
}

func (t *opTask) idText() string {
	if t.pending != "" {
		return "{" + t.pending + "}"
	}
	return fmt.Sprint(t.state.ID)
}

func (t *opTask) target() *assistant.Target {
	if t.pending != "" {
		return &assistant.Target{Kind: "task", Title: t.title}
	}
	return &assistant.Target{Kind: "task", Ref: t.state.Ref, Title: t.state.displayTitle()}
}

// opTaskState is a task as the API sends it, as far as proposals look at it.
type opTaskState struct {
	ID          int64  `json:"id"`
	Ref         string `json:"ref"`
	ProjectID   int64  `json:"project_id"`
	ParentID    *int64 `json:"parent_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	StatusID    int64  `json:"status_id"`
	Priority    string `json:"priority"`
	Assignees   []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"assignees"`
	LabelIDs         []int64 `json:"label_ids"`
	InheritedLabels  []int64 `json:"inherited_label_ids"`
	PlannedStartDate *string `json:"planned_start_date"`
	DueDate          *string `json:"due_date"`
	Repeat           *string `json:"repeat"`
	UpdatedAt        string  `json:"updated_at"`
	SubtaskCount     int     `json:"subtask_count"`
	SubtaskDoneCount int     `json:"subtask_done_count"`
	CommentCount     int     `json:"comment_count"`
	AttachmentCount  int     `json:"attachment_count"`
	DecisionCount    int     `json:"open_decision_count"`
	CommissionCount  int     `json:"commission_open_count"`
	ShoppingCount    int     `json:"shopping_open_count"`
	BlockedByCount   int     `json:"blocked_by_count"`
	BlocksCount      int     `json:"blocks_count"`
	Parent           *struct {
		Title string `json:"title"`
	} `json:"parent"`
	BlockedBy []struct {
		ID int64 `json:"id"`
	} `json:"blocked_by"`
	Options []struct {
		OptionID int64   `json:"option_id"`
		Option   *string `json:"option"` // nil where the person cannot see the decision, like the question
		Question *string `json:"question"`
	} `json:"depends_on_options"`
	Decisions []waitedDecision `json:"depends_on_decisions"`
}

// waitedDecision is a decision a task depends on as a whole.
type waitedDecision struct {
	DecisionID int64   `json:"decision_id"`
	Question   *string `json:"question"` // nil where the person cannot see it
}

// dependent is a task that depends on a decision, of which only the id matters here.
type dependent struct {
	ID int64 `json:"id"`
}

func (s *opTaskState) assigneeNames() []string {
	names := make([]string, len(s.Assignees))
	for i, u := range s.Assignees {
		names[i] = u.Name
	}
	return names
}

// assignedTo is false for a task that does not exist yet (nil).
func (s *opTaskState) assignedTo(userID int64) bool {
	if s != nil {
		for _, u := range s.Assignees {
			if u.ID == userID {
				return true
			}
		}
	}
	return false
}

func (s *opTaskState) displayTitle() string {
	if s.Parent != nil && s.Parent.Title != "" {
		return s.Parent.Title + ": " + s.Title
	}
	return s.Title
}

// field is a task's value of a PATCH field, in the form the PATCH takes.
func (s *opTaskState) field(name string) any {
	switch name {
	case "title":
		return s.Title
	case "description":
		return s.Description
	case "status_id":
		return s.StatusID
	case "priority":
		return s.Priority
	case "assignee_ids":
		ids := make([]int64, len(s.Assignees))
		for i, u := range s.Assignees {
			ids[i] = u.ID
		}
		return ids
	case "assignee_id": // in the plans of proposals from before a task could have several
		switch len(s.Assignees) {
		case 0:
			return nil
		case 1:
			return s.Assignees[0].ID
		}
		return s.field("assignee_ids")
	case "planned_start_date":
		return ptrValue(s.PlannedStartDate)
	case "due_date":
		return ptrValue(s.DueDate)
	case "repeat":
		return ptrValue(s.Repeat)
	case "label_ids":
		ids := slices.Clone(s.LabelIDs)
		slices.Sort(ids)
		if ids == nil {
			ids = []int64{}
		}
		return ids
	}
	return nil
}

// fingerprint says whether anything on a task the batch created changed since.
func (s *opTaskState) fingerprint() string {
	print := fmt.Sprint(s.UpdatedAt, s.StatusID, s.SubtaskCount, s.SubtaskDoneCount, s.CommentCount, s.AttachmentCount,
		s.DecisionCount, s.CommissionCount, s.ShoppingCount, s.BlockedByCount, s.BlocksCount)
	if len(s.Options) > 0 { // not for the others: fingerprints from before there were such dependencies stay good
		print += fmt.Sprint(" options ", len(s.Options))
	}
	if len(s.Decisions) > 0 {
		print += fmt.Sprint(" decisions ", len(s.Decisions))
	}
	return print
}

func ptrValue(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// opProject is a project as the API sends it to the user.
type opProject struct {
	ID       int64  `json:"id"`
	Key      string `json:"key"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Archived bool   `json:"archived"`
	Multiple bool   `json:"multiple_assignees"`
	Members  []struct {
		User struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"user"`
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

func (p *opProject) statusName(id int64) string {
	for _, s := range p.Statuses {
		if s.ID == id {
			return s.Name
		}
	}
	return ""
}

func (p *opProject) memberName(id any) any {
	for _, m := range p.Members {
		if sameJSON(m.User.ID, id) {
			return m.User.Name
		}
	}
	return nil
}

func (p *opProject) labelNames(ids []int64) []string {
	out := []string{}
	for _, l := range p.Labels {
		if slices.Contains(ids, l.ID) {
			out = append(out, l.Name)
		}
	}
	return out
}

// opCheck is the state of checking one batch.
type opCheck struct {
	x        *assistantApplier
	ctx      context.Context
	userID   int64
	in       assistant.CheckInput
	projects map[int64]*opProject
	keys     map[string]int64
	pending  map[string]*opTask
	asked    map[string]*newDecision
	edges    [][2]string       // dependencies the batch adds: waiting → blocker, by idText
	refs     map[string]string // the existing tasks the operation being checked names
	wiki     bool
	hints    []string // for the model only

	book             []store.Contractor // the address book, once it was read
	providers        map[string]string  // the existing providers the operation being checked names
	gained           map[int64]bool     // existing tasks that get a subtask in this batch
	newProviders     []newProvider
	changedProviders []int64
}

// newDecision is a decision the batch creates, by its as-name.
type newDecision struct {
	on       *opTask
	question string
	options  []string
}

// newProvider is a service provider the batch creates.
type newProvider struct{ name, as string }

func (c *opCheck) get(path string, out any) error {
	_, body, err := c.x.a.inProcess(c.ctx, c.userID, http.MethodGet, path, nil, false)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// refusal is what is wrong with an operation, for the model.
func refusal(format string, args ...any) error { return fmt.Errorf(format, args...) }

func (c *opCheck) projectByID(id int64) (*opProject, error) {
	if p := c.projects[id]; p != nil {
		return p, nil
	}
	var p opProject
	if err := c.get(fmt.Sprintf("/projects/%d", id), &p); err != nil {
		return nil, err
	}
	c.projects[id] = &p
	return &p, nil
}

// projectByKey finds one of the user's projects. A project the user is not in is refused in
// the words of one that does not exist.
func (c *opCheck) projectByKey(key string) (*opProject, error) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if c.keys == nil {
		c.keys = map[string]int64{}
		for _, archived := range []string{"false", "true"} {
			var list []opProject
			if err := c.get("/projects?archived="+archived, &list); err != nil {
				return nil, err
			}
			for _, p := range list {
				c.keys[p.Key] = p.ID
			}
		}
	}
	id, ok := c.keys[key]
	if !ok {
		keys := make([]string, 0, len(c.keys))
		for k := range c.keys {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return nil, refusal("this person has no project %q; their projects are: %s", key, strings.Join(keys, ", "))
	}
	return c.projectByID(id)
}

// writable refuses a project the user may only read.
func writable(p *opProject) error {
	if !store.Role(p.Role).AtLeast(store.RoleMember) {
		return refusal("this person is a viewer of %s and can only read there: nothing can be changed in it. Say so; a member of the project has to do it", p.Key)
	}
	return nil
}

// task finds the task an operation names: an as-name of this batch, or a ref.
func (c *opCheck) task(name, field string) (*opTask, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, refusal("%s is missing: name the task by its ref (BAD-12)", field)
	}
	if t := c.pending[name]; t != nil {
		return t, nil
	}
	ref := strings.ToUpper(name)
	if _, _, ok := store.ParseTaskRef(ref); !ok {
		return nil, refusal("%s %q is neither a task ref like BAD-12 nor the as-name of a task created earlier in this batch", field, name)
	}
	var s opTaskState
	if err := c.get("/tasks/by-ref/"+url.PathEscape(ref), &s); err != nil {
		var ae *assistant.APIError
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return nil, refusal("%s: there is no task %s among what this person can see", field, ref)
		}
		return nil, err
	}
	p, err := c.projectByID(s.ProjectID)
	if err != nil {
		return nil, err
	}
	if c.refs == nil {
		c.refs = map[string]string{}
	}
	c.refs[fmt.Sprint(s.ID)] = s.Ref
	return &opTask{state: &s, project: p, title: s.Title, parent: s.ParentID != nil}, nil
}

// args reads an operation's arguments.
type opArgs map[string]any

func (o opArgs) str(k string) string {
	s, _ := o[k].(string)
	return strings.TrimSpace(s)
}

func (o opArgs) has(k string) bool { _, ok := o[k]; return ok }

// cents reads an amount in the main unit as cents.
func (o opArgs) cents(k string) (int64, bool, error) {
	v, ok := o[k]
	if !ok || v == nil {
		return 0, false, nil
	}
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false, refusal("%s must be a number like 7.99", k)
	}
	if f < 0 || f > maxCents/100 {
		return 0, false, refusal("%s must be between 0 and %d", k, maxCents/100)
	}
	return int64(math.Round(f * 100)), true, nil
}

// date reads a date argument: a date, or "none"/null to clear (nil).
func (o opArgs) date(k string) (any, error) {
	v, _ := o[k].(string)
	v = strings.TrimSpace(v)
	if v == "" || strings.EqualFold(v, "none") {
		return nil, nil
	}
	if !store.ValidDate(v) {
		return nil, refusal("%s must be a date as YYYY-MM-DD, or \"none\"", k)
	}
	return v, nil
}

// validate runs a body through a handler's input type: the same decoding and the same checks.
func validate[T any](body map[string]any, check func(*T) error) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	var in T
	if err := json.Unmarshal(raw, &in); err != nil {
		return refusal("the values do not fit: %v", err)
	}
	return apiProblem(check(&in))
}

// apiProblem is a handler's validation error in words.
func apiProblem(err error) error {
	var he *httpx.Error
	if !errors.As(err, &he) {
		return err
	}
	if len(he.Fields) == 0 {
		return errors.New(he.Message)
	}
	var parts []string
	for k, v := range he.Fields {
		parts = append(parts, k+" "+v)
	}
	sort.Strings(parts)
	return errors.New(strings.Join(parts, "; "))
}

// Check implements assistant.Applier.
func (x *assistantApplier) Check(ctx context.Context, userID int64, ops []json.RawMessage, in assistant.CheckInput) (*assistant.Checked, error) {
	c := &opCheck{x: x, ctx: ctx, userID: userID, in: in, projects: map[int64]*opProject{}, pending: map[string]*opTask{}}
	out := &assistant.Checked{}
	plan := opPlan{}
	for i, raw := range ops {
		var args opArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, refusal("operation %d is not an object", i+1)
		}
		item, op, err := c.one(args)
		if err != nil {
			what := args.str("op")
			if n := args.str("task") + args.str("path"); n == "" && strings.HasSuffix(what, "_provider") {
				what += fmt.Sprintf(" %q", cmp.Or(args.str("provider"), args.str("name")))
			} else if n != "" {
				what += " " + n
			}
			return nil, fmt.Errorf("operation %d (%s): %w", i+1, what, err)
		}
		op.Refs, op.Providers = c.refs, c.providers
		c.refs, c.providers = nil, nil
		out.Items = append(out.Items, *item)
		plan.Ops = append(plan.Ops, op)
	}
	out.Wiki, out.Hints = c.wiki, c.hints
	out.Plan, _ = json.Marshal(plan)
	return out, nil
}

func (c *opCheck) one(args opArgs) (*assistant.Item, *plannedOp, error) {
	op := args.str("op")
	switch op {
	case "create_task":
		return c.createTask(args)
	case "update_task":
		return c.updateTask(args)
	case "add_dependency", "remove_dependency":
		return c.dependency(op, args)
	case "add_option_dependency", "remove_option_dependency":
		return c.optionDependency(op, args)
	case "add_decision_dependency", "remove_decision_dependency":
		return c.decisionDependency(op, args)
	case "add_shopping_item":
		return c.shoppingItem(args)
	case "add_decision":
		return c.decision(args)
	case "add_booking":
		return c.booking(args)
	case "add_comment":
		return c.comment(args)
	case "add_attachment":
		return c.attachment(args)
	case "create_provider":
		return c.createProvider(args)
	case "update_provider":
		return c.updateProvider(args)
	case "create_wiki_page", "update_wiki_page":
		if !c.in.Access.Wiki {
			return nil, nil, refusal("wiki access is switched off in the settings: wiki pages cannot be proposed")
		}
		c.wiki = true
		if op == "create_wiki_page" {
			return c.createWikiPage(args)
		}
		return c.updateWikiPage(args)
	case "":
		return nil, nil, refusal("op is missing")
	}
	return nil, nil, refusal("there is no operation %q. Nothing can be deleted, no payment recorded and no project setting or member changed by a proposal", op)
}

// taskFields reads the task fields of an operation into a request body and the card's lines.
// cur is the task as it is (nil for a new one): only what differs is written.
func (c *opCheck) taskFields(args opArgs, p *opProject, cur *opTaskState) (map[string]any, []assistant.FieldChange, []assistant.TextChange, error) {
	body := map[string]any{}
	var fields []assistant.FieldChange
	var texts []assistant.TextChange
	set := func(field, label string, value, from, to any) {
		if cur != nil && sameJSON(cur.field(field), value) {
			return
		}
		body[field] = value
		fc := assistant.FieldChange{Field: label, To: to}
		if cur != nil {
			fc.From = from
		}
		fields = append(fields, fc)
	}
	if args.has("title") {
		from := ""
		if cur != nil {
			from = cur.Title
		}
		set("title", "title", args.str("title"), from, args.str("title"))
	}
	if args.has("description") {
		d, _ := args["description"].(string)
		if cur == nil || cur.Description != d {
			body["description"] = d
			old := ""
			if cur != nil {
				old = cur.Description
			}
			texts = append(texts, assistant.TextChange{Field: "description", Old: old, New: d})
		}
	}
	status := args.str("status")
	if done, _ := args["done"].(bool); done && status == "" {
		for _, s := range p.Statuses {
			if s.Category == store.CategoryDone {
				status = s.Name
				break
			}
		}
	}
	if status != "" {
		var id int64
		var names []string
		for _, s := range p.Statuses {
			names = append(names, s.Name)
			if strings.EqualFold(s.Name, status) {
				id, status = s.ID, s.Name
			}
		}
		if id == 0 {
			return nil, nil, nil, refusal("status: %s has no status %q; its statuses are: %s", p.Key, status, strings.Join(names, ", "))
		}
		var from any
		if cur != nil {
			from = p.statusName(cur.StatusID)
		}
		if cur != nil && id != cur.StatusID && (cur.SubtaskCount > 0 || c.gained[cur.ID]) {
			return nil, nil, nil, refusal("status: %s has subtasks, so its status follows from theirs and cannot be set. Leave it out; change the status of the subtasks if that is what is meant", cur.Ref)
		}
		set("status_id", "status", id, from, status)
	}
	if args.has("priority") {
		var from any
		if cur != nil {
			from = cur.Priority
		}
		set("priority", "priority", args.str("priority"), from, args.str("priority"))
	}
	if args.has("assignees") || args.has("assignee") {
		ids, names, err := c.assignees(args, p)
		if err != nil {
			return nil, nil, nil, err
		}
		if !p.Multiple && len(ids) > 1 && slices.ContainsFunc(ids, func(id int64) bool { return !cur.assignedTo(id) }) {
			return nil, nil, nil, refusal("assignees: %s allows one person per task (a setting of the project)", p.Key)
		}
		var from any
		if cur != nil {
			from = cur.assigneeNames()
		}
		if cur != nil || len(ids) > 0 {
			set("assignee_ids", "assignee", ids, from, names)
		}
	}
	for _, f := range []string{"planned_start_date", "due_date"} {
		if !args.has(f) {
			continue
		}
		d, err := args.date(f)
		if err != nil {
			return nil, nil, nil, err
		}
		if cur == nil && d == nil {
			continue
		}
		var from any
		if cur != nil {
			from = cur.field(f)
		}
		set(f, f, d, from, d)
	}
	if args.has("repeat") {
		if err := c.repeats(args, p, cur, body["status_id"]); err != nil {
			return nil, nil, nil, err
		}
		var from, to any
		if cur != nil {
			from = cur.field("repeat")
		}
		if v := args.str("repeat"); v != "never" {
			to = v
		}
		if cur != nil || to != nil {
			set("repeat", "repeat", to, from, to)
		}
	}
	if args.has("labels") {
		var ids []int64
		var names []string
		list, _ := args["labels"].([]any)
		for _, l := range list {
			name, _ := l.(string)
			found := false
			var all []string
			for _, pl := range p.Labels {
				all = append(all, pl.Name)
				if strings.EqualFold(pl.Name, strings.TrimSpace(name)) {
					found = true
					// What a subtask inherits holds anyway: naming it does not make it one of its own.
					if cur != nil && slices.Contains(cur.InheritedLabels, pl.ID) && !slices.Contains(cur.LabelIDs, pl.ID) {
						continue
					}
					ids, names = append(ids, pl.ID), append(names, pl.Name)
				}
			}
			if !found {
				return nil, nil, nil, refusal("labels: %s has no label %q (a proposal cannot create labels); its labels are: %s", p.Key, name, strings.Join(all, ", "))
			}
		}
		slices.Sort(ids)
		if ids == nil {
			ids = []int64{}
		}
		if names == nil {
			names = []string{}
		}
		var from any
		if cur != nil {
			from = p.labelNames(cur.LabelIDs)
		}
		if cur != nil || len(ids) > 0 {
			set("label_ids", "labels", ids, from, names)
		}
	}
	// the store's rule, asked here so the card is never one that cannot be applied
	start, due := body["planned_start_date"], body["due_date"]
	if cur != nil {
		if _, ok := body["planned_start_date"]; !ok {
			start = cur.field("planned_start_date")
		}
		if _, ok := body["due_date"]; !ok {
			due = cur.field("due_date")
		}
	}
	if s, ok := start.(string); ok {
		if d, ok := due.(string); ok && s > d {
			return nil, nil, nil, refusal("planned_start_date %s is after due_date %s", s, d)
		}
	}
	return body, fields, texts, nil
}

// repeats checks that a repetition is set on an open task of its own. A done task passes its repetition
// on to the next one, so in one operation with "done" there would be nothing an undo could restore.
func (c *opCheck) repeats(args opArgs, p *opProject, cur *opTaskState, status any) error {
	v := args.str("repeat")
	if v != "never" && !store.ValidRepeat(v) {
		return refusal("repeat: %q is not one of week, 2_weeks, month, 3_months, 6_months, year, never", v)
	}
	if v == "never" {
		return nil
	}
	if args.str("parent") != "" || (cur != nil && cur.ParentID != nil) {
		return refusal("repeat: a subtask cannot repeat. Set it on the task it belongs to: that comes back with all its subtasks")
	}
	done := func(id any) bool {
		for _, s := range p.Statuses {
			if any(s.ID) == id {
				return s.Category == store.CategoryDone
			}
		}
		return false
	}
	switch {
	case cur != nil && done(cur.StatusID):
		return refusal("repeat: %s is done already. Create the next one as a new task with repeat and its due_date", cur.Ref)
	case done(status):
		return refusal("repeat: not in one operation with done. Use two for the task, first the one with repeat, then the one with done: the next task is then planned by itself")
	}
	return nil
}

// assignees reads who shall do a task: "assignees", a list of names, or "assignee", the single
// name the operation took before a task could have several.
func (c *opCheck) assignees(args opArgs, p *opProject) (ids []int64, names []string, err error) {
	list, _ := args["assignees"].([]any)
	if !args.has("assignees") {
		list = []any{args.str("assignee")}
	}
	ids, names = []int64{}, []string{}
	for _, v := range list {
		who, _ := v.(string)
		who = strings.TrimSpace(who)
		var id int64
		var name string
		switch strings.ToLower(who) {
		case "", "none", "unassigned":
			continue
		case "me":
			id = c.userID
			if name, _ = p.memberName(id).(string); name == "" {
				return nil, nil, refusal("assignees: this person is not a member of %s", p.Key)
			}
		default:
			var all []string
			var hits []int
			for i, m := range p.Members {
				all = append(all, m.User.Name)
				if strings.EqualFold(m.User.Name, who) {
					hits = []int{i}
					break
				}
				if strings.HasPrefix(strings.ToLower(m.User.Name), strings.ToLower(who)) {
					hits = append(hits, i)
				}
			}
			if len(hits) != 1 {
				return nil, nil, refusal("assignees: %q is not a member of %s (or not one alone); its members are: %s", who, p.Key, strings.Join(all, ", "))
			}
			id, name = p.Members[hits[0]].User.ID, p.Members[hits[0]].User.Name
		}
		if !slices.Contains(ids, id) {
			ids, names = append(ids, id), append(names, name)
		}
	}
	return ids, names, nil
}

func (c *opCheck) createTask(args opArgs) (*assistant.Item, *plannedOp, error) {
	var p *opProject
	var parent *opTask
	var err error
	if name := args.str("parent"); name != "" {
		if parent, err = c.task(name, "parent"); err != nil {
			return nil, nil, err
		}
		if parent.parent {
			return nil, nil, refusal("parent: %s is a subtask itself; subtasks are one level deep", name)
		}
		p = parent.project
		if key := args.str("project"); key != "" && !strings.EqualFold(key, p.Key) {
			return nil, nil, refusal("project %s is not the parent's project %s: a subtask lives in its parent's project", key, p.Key)
		}
	} else if p, err = c.projectByKey(args.str("project")); err != nil {
		if args.str("project") == "" {
			return nil, nil, refusal("project is missing: name the project's key")
		}
		return nil, nil, err
	}
	if err := writable(p); err != nil {
		return nil, nil, err
	}
	if p.Archived {
		return nil, nil, refusal("%s is archived", p.Key)
	}
	body, fields, texts, err := c.taskFields(args, p, nil)
	if err != nil {
		return nil, nil, err
	}
	if err := validate(body, func(in *taskBody) error { _, err := in.fields(true); return err }); err != nil {
		return nil, nil, err
	}
	title := strings.TrimSpace(args.str("title"))
	item := &assistant.Item{Op: "create_task", Project: p.Key, Title: title, Texts: texts}
	for _, f := range fields {
		if f.Field != "title" {
			item.Fields = append(item.Fields, f)
		}
	}
	op := &plannedOp{Op: "create_task", Method: http.MethodPost, Path: fmt.Sprintf("/projects/%d/tasks", p.ID), Body: body}
	if parent != nil {
		body["parent_id"] = parentValue(parent)
		if parent.state != nil {
			if c.gained == nil {
				c.gained = map[int64]bool{}
			}
			c.gained[parent.state.ID] = true
		}
		item.Target = parent.target()
	}
	if as := args.str("as"); as != "" {
		if err := c.newName(as); err != nil {
			return nil, nil, err
		}
		c.pending[as] = &opTask{pending: as, project: p, title: title, parent: parent != nil}
		op.As = as
	}
	return item, op, nil
}

// newName checks the as-name of something the batch creates.
func (c *opCheck) newName(as string) error {
	if c.pending[as] != nil || c.asked[as] != nil {
		return refusal("as: %q names an earlier task or decision of this batch already", as)
	}
	if _, _, isRef := store.ParseTaskRef(strings.ToUpper(as)); isRef {
		return refusal("as: %q looks like a task ref; use a name like t1", as)
	}
	if strings.ContainsAny(as, "{}#") {
		return refusal("as: use a plain name like t1")
	}
	return nil
}

// parentValue is a task's id for a body: a number, or the placeholder of a task of the batch.
func parentValue(t *opTask) any {
	if t.pending != "" {
		return t.idText()
	}
	return t.state.ID
}

func (c *opCheck) updateTask(args opArgs) (*assistant.Item, *plannedOp, error) {
	t, err := c.task(args.str("task"), "task")
	if err != nil {
		return nil, nil, err
	}
	if t.pending != "" {
		return nil, nil, refusal("task %s is created in this batch: set its fields in its create_task", t.pending)
	}
	if err := writable(t.project); err != nil {
		return nil, nil, err
	}
	body, fields, texts, err := c.taskFields(args, t.project, t.state)
	if err != nil {
		return nil, nil, err
	}
	if len(body) == 0 {
		return nil, nil, refusal("%s is like that already: nothing to change", t.state.Ref)
	}
	if err := validate(body, func(in *taskBody) error { _, err := in.fields(false); return err }); err != nil {
		return nil, nil, err
	}
	item := &assistant.Item{Op: "update_task", Project: t.project.Key, Target: t.target(), Fields: fields, Texts: texts}
	return item, &plannedOp{Op: "update_task", Method: http.MethodPatch, Path: fmt.Sprintf("/tasks/%d", t.state.ID), Body: body, Task: t.idText()}, nil
}

func (c *opCheck) dependency(op string, args opArgs) (*assistant.Item, *plannedOp, error) {
	t, err := c.task(args.str("task"), "task")
	if err != nil {
		return nil, nil, err
	}
	b, err := c.task(args.str("blocked_by"), "blocked_by")
	if err != nil {
		return nil, nil, err
	}
	if err := writable(t.project); err != nil {
		return nil, nil, err
	}
	item := &assistant.Item{Op: op, Project: t.project.Key, Target: t.target(),
		Fields: []assistant.FieldChange{{Field: "blocked_by", To: b.target().Ref + " " + b.target().Title}}}
	item.Fields[0].To = strings.TrimSpace(fmt.Sprint(item.Fields[0].To))
	if op == "remove_dependency" {
		if t.pending != "" || b.pending != "" {
			return nil, nil, refusal("a task created in this batch has no dependency to remove")
		}
		has := false
		for _, x := range t.state.BlockedBy {
			has = has || x.ID == b.state.ID
		}
		if !has {
			return nil, nil, refusal("%s does not wait for %s", t.state.Ref, b.state.Ref)
		}
		item.Fields[0].From, item.Fields[0].To = item.Fields[0].To, nil
		return item, &plannedOp{Op: op, Method: http.MethodDelete, Path: fmt.Sprintf("/tasks/%d/dependencies/%d", t.state.ID, b.state.ID), Task: t.idText(), ID: b.state.ID, TaskID: t.state.ID}, nil
	}
	if t.idText() == b.idText() {
		return nil, nil, refusal("a task cannot wait for itself")
	}
	if t.pending == "" && b.pending == "" {
		exists, err := c.x.a.store.DependencyProblem(c.ctx, c.x.a.store.DB(), t.state.ID, b.state.ID)
		if errors.Is(err, store.ErrTaskDependencyCycle) {
			return nil, nil, refusal("%s already waits for %s, directly or through others: this would be a cycle", b.state.Ref, t.state.Ref)
		}
		if err != nil {
			return nil, nil, err
		}
		if exists {
			return nil, nil, refusal("%s waits for %s already", t.state.Ref, b.state.Ref)
		}
	}
	// a cycle among the dependencies this batch adds
	seen := map[string]bool{}
	var reach func(from string) bool
	reach = func(from string) bool {
		if from == t.idText() {
			return true
		}
		if seen[from] {
			return false
		}
		seen[from] = true
		for _, e := range c.edges {
			if e[0] == from && reach(e[1]) {
				return true
			}
		}
		return false
	}
	if reach(b.idText()) {
		return nil, nil, refusal("with the dependencies added earlier in this batch this would be a cycle")
	}
	c.edges = append(c.edges, [2]string{t.idText(), b.idText()})
	return item, &plannedOp{Op: op, Method: http.MethodPost, Path: "/tasks/" + t.idText() + "/dependencies",
		Body: map[string]any{"blocked_by_id": parentValue(b)}, Task: t.idText()}, nil
}

// onTask reads the task an add_… operation goes to.
func (c *opCheck) onTask(args opArgs) (*opTask, error) {
	t, err := c.task(args.str("task"), "task")
	if err != nil {
		return nil, err
	}
	return t, writable(t.project)
}

func (c *opCheck) shoppingItem(args opArgs) (*assistant.Item, *plannedOp, error) {
	t, err := c.onTask(args)
	if err != nil {
		return nil, nil, err
	}
	body := map[string]any{"name": args.str("name")}
	item := &assistant.Item{Op: "add_shopping_item", Project: t.project.Key, Target: t.target(), Title: args.str("name")}
	if q, ok := args["quantity"].(float64); ok {
		if q != math.Trunc(q) {
			return nil, nil, refusal("quantity must be a whole number")
		}
		body["quantity"] = int64(q)
		item.Fields = append(item.Fields, assistant.FieldChange{Field: "quantity", To: int64(q)})
	}
	if cents, ok, err := args.cents("unit_price"); err != nil {
		return nil, nil, err
	} else if ok {
		body["unit_price_cents"] = cents
		item.Fields = append(item.Fields, assistant.FieldChange{Field: "unit_price_cents", To: cents})
	}
	if u := args.str("url"); u != "" {
		body["url"] = u
		item.Fields = append(item.Fields, assistant.FieldChange{Field: "url", To: u})
	}
	if n := args.str("note"); n != "" {
		body["note"] = n
		item.Texts = append(item.Texts, assistant.TextChange{Field: "note", New: n})
	}
	if err := validate(body, func(in *shoppingInput) error {
		return in.apply(&store.ShoppingFields{Quantity: 1, State: store.ShoppingOpen})
	}); err != nil {
		return nil, nil, err
	}
	return item, &plannedOp{Op: item.Op, Method: http.MethodPost, Path: "/tasks/" + t.idText() + "/shopping-items", Body: body, Task: t.idText()}, nil
}

func (c *opCheck) decision(args opArgs) (*assistant.Item, *plannedOp, error) {
	t, err := c.onTask(args)
	if err != nil {
		return nil, nil, err
	}
	body := map[string]any{"question": args.str("question")}
	item := &assistant.Item{Op: "add_decision", Project: t.project.Key, Target: t.target(), Title: args.str("question")}
	if cx := args.str("context"); cx != "" {
		body["context"] = cx
		item.Texts = append(item.Texts, assistant.TextChange{Field: "context", New: cx})
	}
	options := []map[string]any{}
	list, _ := args["options"].([]any)
	if len(list) > store.MaxDecisionOptions {
		return nil, nil, refusal("options: at most %d", store.MaxDecisionOptions)
	}
	for i, o := range list {
		oa, _ := o.(map[string]any)
		in := opArgs(oa)
		opt := map[string]any{"title": in.str("title")}
		line := in.str("title")
		if d := in.str("description"); d != "" {
			opt["description"] = d
		}
		if cents, ok, err := in.cents("price"); err != nil {
			return nil, nil, fmt.Errorf("option %d: %w", i+1, err)
		} else if ok {
			opt["price_cents"] = cents
		}
		if err := validate(opt, func(in *decisionOptionInput) error { return in.apply(&store.DecisionOptionFields{}) }); err != nil {
			return nil, nil, fmt.Errorf("option %d: %w", i+1, err)
		}
		options = append(options, opt)
		fc := assistant.FieldChange{Field: "option", To: line}
		item.Fields = append(item.Fields, fc)
		if p, ok := opt["price_cents"]; ok {
			item.Fields = append(item.Fields, assistant.FieldChange{Field: "option_price_cents", To: p})
		}
		if d, ok := opt["description"].(string); ok {
			item.Texts = append(item.Texts, assistant.TextChange{Field: "option: " + line, New: d})
		}
	}
	body["options"] = options
	if err := validate(body, func(in *decisionInput) error { return in.apply(&store.DecisionFields{}) }); err != nil {
		return nil, nil, err
	}
	op := &plannedOp{Op: item.Op, Method: http.MethodPost, Path: "/tasks/" + t.idText() + "/decisions", Body: body, Task: t.idText()}
	if as := args.str("as"); as != "" {
		if err := c.newName(as); err != nil {
			return nil, nil, err
		}
		d := &newDecision{on: t, question: args.str("question")}
		for _, o := range options {
			d.options = append(d.options, o["title"].(string))
		}
		if c.asked == nil {
			c.asked = map[string]*newDecision{}
		}
		c.asked[as], op.As = d, as
	}
	return item, op, nil
}

// decisionPlaceholder stands for the id of a decision the batch creates.
func decisionPlaceholder(as string) string { return as + "#" }

// optionPlaceholder stands for the id of an option of a decision the batch creates.
func optionPlaceholder(as string, index int) string { return fmt.Sprintf("%s#%d", as, index) }

// optionDependency is "the task is only needed if this option of a decision is chosen". The
// decision is one of this batch, by its as-name, or one there is, by the task it is on.
func (c *opCheck) optionDependency(op string, args opArgs) (*assistant.Item, *plannedOp, error) {
	t, err := c.onTask(args)
	if err != nil {
		return nil, nil, err
	}
	want := args.str("option")
	if want == "" {
		return nil, nil, refusal("option is missing: name the option of the decision by its title (for a task that waits for the decision whatever is chosen there is add_decision_dependency)")
	}
	item := &assistant.Item{Op: op, Project: t.project.Key, Target: t.target()}
	card := func(question, option string) {
		item.Fields = []assistant.FieldChange{{Field: "question", To: question}, {Field: "option", To: option}}
	}
	if op == "remove_option_dependency" {
		if t.pending != "" {
			return nil, nil, refusal("a task created in this batch has no dependency to remove")
		}
		var has []string
		for _, o := range t.state.Options {
			if o.Option == nil || o.Question == nil {
				continue
			}
			if q := args.str("question"); strings.EqualFold(*o.Option, want) && (q == "" || strings.EqualFold(*o.Question, q)) {
				card(*o.Question, *o.Option)
				return item, &plannedOp{Op: op, Method: http.MethodDelete, Path: fmt.Sprintf("/tasks/%d/option-dependencies/%d", t.state.ID, o.OptionID),
					Task: t.idText(), ID: o.OptionID, TaskID: t.state.ID}, nil
			}
			has = append(has, fmt.Sprintf("%q of %q", *o.Option, *o.Question))
		}
		return nil, nil, refusal("%s does not depend on an option %q; it depends on: %s", t.state.Ref, want, cmp.Or(strings.Join(has, ", "), "no option"))
	}

	name := args.str("decision")
	if name == "" {
		return nil, nil, refusal("decision is missing: the as-name of a decision added earlier in this batch, or the ref of the task the decision is on")
	}
	plan := &plannedOp{Op: op, Method: http.MethodPost, Path: "/tasks/" + t.idText() + "/option-dependencies", Task: t.idText()}
	if d := c.asked[name]; d != nil {
		if d.on.idText() == t.idText() {
			return nil, nil, refusal("the decision %q is on that very task: a task cannot wait for its own decision. Put the decision on the task it is about and hang the follow-up tasks on its options; to say that the task itself waits until it is decided, use add_decision_dependency", d.question)
		}
		i := slices.IndexFunc(d.options, func(o string) bool { return strings.EqualFold(o, want) })
		if i < 0 {
			return nil, nil, refusal("the decision %q has no option %q; its options are: %s", d.question, want, strings.Join(d.options, ", "))
		}
		plan.Body = map[string]any{"option_id": "{" + optionPlaceholder(name, i) + "}"}
		card(d.question, d.options[i])
		return item, plan, nil
	}
	on, err := c.task(name, "decision")
	if err != nil {
		return nil, nil, err
	}
	if on.pending != "" {
		return nil, nil, refusal("decision: %q is a task of this batch; give the add_decision an as-name and use that", name)
	}
	if on.idText() == t.idText() {
		return nil, nil, refusal("the decision is on that very task: a task cannot depend on an option of its own decision. To say that it waits until it is decided, use add_decision_dependency")
	}
	var list []store.Decision
	if err := c.get(fmt.Sprintf("/tasks/%d/decisions", on.state.ID), &list); err != nil {
		return nil, nil, err
	}
	type hit struct {
		id               int64
		question, option string
	}
	var hits []hit
	var all []string
	for _, d := range list {
		var titles []string
		for _, o := range d.Options {
			titles = append(titles, o.Title)
			if q := args.str("question"); strings.EqualFold(o.Title, want) && (q == "" || strings.EqualFold(d.Question, q)) {
				hits = append(hits, hit{o.ID, d.Question, o.Title})
			}
		}
		all = append(all, fmt.Sprintf("%q (%s)", d.Question, strings.Join(titles, ", ")))
	}
	switch {
	case len(list) == 0:
		return nil, nil, refusal("%s has no decision; add one with add_decision", on.state.Ref)
	case len(hits) == 0:
		return nil, nil, refusal("%s has no decision with the option %q; its decisions and their options are: %s", on.state.Ref, want, strings.Join(all, "; "))
	case len(hits) > 1:
		return nil, nil, refusal("several decisions of %s have the option %q: name the question too. They are: %s", on.state.Ref, want, strings.Join(all, "; "))
	}
	if t.state != nil {
		for _, o := range t.state.Options {
			if o.OptionID == hits[0].id {
				return nil, nil, refusal("%s depends on %q already", t.state.Ref, hits[0].option)
			}
		}
	}
	plan.Body = map[string]any{"option_id": hits[0].id}
	card(hits[0].question, hits[0].option)
	return item, plan, nil
}

// decisionDependency is "the task waits until the decision is taken, whatever is chosen". The decision
// is named as in optionDependency, but may be on the task itself.
func (c *opCheck) decisionDependency(op string, args opArgs) (*assistant.Item, *plannedOp, error) {
	t, err := c.onTask(args)
	if err != nil {
		return nil, nil, err
	}
	if args.str("option") != "" {
		return nil, nil, refusal("%s is about the decision as a whole and takes no option: for a task that is only needed if one option is chosen use %s",
			op, strings.Replace(op, "decision", "option", 1))
	}
	item := &assistant.Item{Op: op, Project: t.project.Key, Target: t.target()}
	card := func(question string) {
		item.Fields = []assistant.FieldChange{{Field: "question", To: question}}
	}
	question := args.str("question")
	if op == "remove_decision_dependency" {
		if t.pending != "" {
			return nil, nil, refusal("a task created in this batch has no dependency to remove")
		}
		var has []string
		found := -1
		for i, d := range t.state.Decisions {
			if d.Question == nil {
				continue
			}
			if question == "" || strings.EqualFold(*d.Question, question) {
				found = i
			}
			has = append(has, strconv.Quote(*d.Question))
		}
		switch {
		case found < 0:
			return nil, nil, refusal("%s does not wait for the decision %q as a whole; it waits for: %s", t.state.Ref, question, cmp.Or(strings.Join(has, ", "), "no decision"))
		case question == "" && len(has) > 1:
			return nil, nil, refusal("%s waits for several decisions: name the question. They are: %s", t.state.Ref, strings.Join(has, ", "))
		}
		d := t.state.Decisions[found]
		card(*d.Question)
		return item, &plannedOp{Op: op, Method: http.MethodDelete, Path: fmt.Sprintf("/tasks/%d/decision-dependencies/%d", t.state.ID, d.DecisionID),
			Task: t.idText(), ID: d.DecisionID, TaskID: t.state.ID}, nil
	}

	name := args.str("decision")
	if name == "" {
		return nil, nil, refusal("decision is missing: the as-name of a decision added earlier in this batch, or the ref of the task the decision is on (the task itself is fine)")
	}
	plan := &plannedOp{Op: op, Method: http.MethodPost, Path: "/tasks/" + t.idText() + "/decision-dependencies", Task: t.idText()}
	if d := c.asked[name]; d != nil {
		plan.Body = map[string]any{"decision_id": "{" + decisionPlaceholder(name) + "}"}
		card(d.question)
		return item, plan, nil
	}
	on, err := c.task(name, "decision")
	if err != nil {
		return nil, nil, err
	}
	if on.pending != "" {
		return nil, nil, refusal("decision: %q is a task of this batch; give the add_decision an as-name and use that", name)
	}
	var list []store.Decision
	if err := c.get(fmt.Sprintf("/tasks/%d/decisions", on.state.ID), &list); err != nil {
		return nil, nil, err
	}
	var hits []store.Decision
	var all []string
	for _, d := range list {
		if question == "" || strings.EqualFold(d.Question, question) {
			hits = append(hits, d)
		}
		all = append(all, strconv.Quote(d.Question))
	}
	switch {
	case len(list) == 0:
		return nil, nil, refusal("%s has no decision; add one with add_decision", on.state.Ref)
	case len(hits) == 0:
		return nil, nil, refusal("%s has no decision %q; its decisions are: %s", on.state.Ref, question, strings.Join(all, ", "))
	case len(hits) > 1:
		return nil, nil, refusal("%s has several decisions: name the question too. They are: %s", on.state.Ref, strings.Join(all, ", "))
	}
	d := hits[0]
	if t.state != nil {
		for _, w := range t.state.Decisions {
			if w.DecisionID == d.ID {
				return nil, nil, refusal("%s waits for %q already", t.state.Ref, d.Question)
			}
		}
		for _, o := range t.state.Options {
			if slices.ContainsFunc(d.Options, func(x store.DecisionOption) bool { return x.ID == o.OptionID }) {
				return nil, nil, refusal("%s depends on an option of %q already, and that includes waiting for the decision", t.state.Ref, d.Question)
			}
		}
	}
	plan.Body = map[string]any{"decision_id": d.ID}
	card(d.Question)
	return item, plan, nil
}

func (c *opCheck) booking(args opArgs) (*assistant.Item, *plannedOp, error) {
	t, err := c.onTask(args)
	if err != nil {
		return nil, nil, err
	}
	for _, never := range []string{"paid", "payment", "final", "final_cents"} {
		if args.has(never) {
			return nil, nil, refusal("%s: a proposal never records payments or invoices; the person does that on the booking", never)
		}
	}
	body := map[string]any{}
	item := &assistant.Item{Op: "add_booking", Project: t.project.Key, Target: t.target(), Title: args.str("title")}
	if title := args.str("title"); title != "" {
		body["title"] = title
	}
	var provider any // the id, or the placeholder of one this batch creates
	if name := args.str("provider"); name != "" {
		made, p, err := c.provider(name, false)
		if err != nil {
			return nil, nil, err
		}
		if p != nil {
			name, provider = p.Name, p.ID
		} else {
			name, provider = made.name, "{"+made.as+"}"
		}
		item.Fields = append(item.Fields, assistant.FieldChange{Field: "provider", To: name})
	}
	state := args.str("state")
	if state == "" {
		state = store.CommissionPlanned
	}
	if !slices.Contains([]string{"planned", "requested", "quoted", "commissioned"}, state) {
		return nil, nil, refusal("state: a proposed booking is planned, requested, quoted or commissioned; done and rejected are the person's to set")
	}
	body["state"] = state
	item.Fields = append(item.Fields, assistant.FieldChange{Field: "state", To: state})
	if cents, ok, err := args.cents("quote"); err != nil {
		return nil, nil, err
	} else if ok {
		body["quote_cents"] = cents
		item.Fields = append(item.Fields, assistant.FieldChange{Field: "quote_cents", To: cents})
	}
	for _, f := range []string{"appointment_start", "appointment_end"} {
		if d, err := args.date(f); err != nil {
			return nil, nil, err
		} else if d != nil {
			body[f] = d
			item.Fields = append(item.Fields, assistant.FieldChange{Field: f, To: d})
		}
	}
	for _, f := range []string{"appointment_start_time", "appointment_end_time"} {
		if at := args.str(f); at != "" && !strings.EqualFold(at, "none") {
			body[f] = at
			item.Fields = append(item.Fields, assistant.FieldChange{Field: f, To: at})
		}
	}
	if n := args.str("note"); n != "" {
		body["note"] = n
		item.Texts = append(item.Texts, assistant.TextChange{Field: "note", New: n})
	}
	if err := validate(body, func(in *commissionInput) error {
		return in.apply(&store.CommissionFields{State: store.CommissionPlanned})
	}); err != nil {
		return nil, nil, err
	}
	if provider != nil {
		body["contractor_id"] = provider
	}
	return item, &plannedOp{Op: item.Op, Method: http.MethodPost, Path: "/tasks/" + t.idText() + "/commissions", Body: body, Task: t.idText()}, nil
}

func (c *opCheck) comment(args opArgs) (*assistant.Item, *plannedOp, error) {
	t, err := c.onTask(args)
	if err != nil {
		return nil, nil, err
	}
	text, _ := args["body"].(string)
	text = strings.TrimRight(text, " \t\r\n")
	// the checks of decodeCommentBody
	if strings.TrimSpace(text) == "" {
		return nil, nil, refusal("body is required")
	}
	if utf8.RuneCountInString(text) > maxCommentLength {
		return nil, nil, refusal("body is too long")
	}
	item := &assistant.Item{Op: "add_comment", Project: t.project.Key, Target: t.target(), Texts: []assistant.TextChange{{Field: "comment", New: text}}}
	return item, &plannedOp{Op: item.Op, Method: http.MethodPost, Path: "/tasks/" + t.idText() + "/comments", Body: map[string]any{"body": text}, Task: t.idText()}, nil
}

// opWikiPage is a wiki page as the API sends it.
type opWikiPage struct {
	Path     string `json:"path"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Revision string `json:"revision"`
}

func wikiAPIPath(p string) string {
	if strings.Contains(p, "..") {
		return "/wiki/pages/-" // no page has such a path
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(strings.TrimSpace(p), "/wiki/"), "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return "/wiki/pages/" + strings.Join(parts, "/")
}

func (c *opCheck) wikiPage(path string) (*opWikiPage, error) {
	var page opWikiPage
	if err := c.get(wikiAPIPath(path), &page); err != nil {
		var ae *assistant.APIError
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return nil, refusal("there is no wiki page %q (wiki_tree lists the pages)", path)
		}
		return nil, err
	}
	return &page, nil
}

func (c *opCheck) createWikiPage(args opArgs) (*assistant.Item, *plannedOp, error) {
	title := args.str("title")
	if title == "" {
		return nil, nil, refusal("title is required")
	}
	text, _ := args["body"].(string)
	item := &assistant.Item{Op: "create_wiki_page", Title: title, Texts: []assistant.TextChange{{Field: "body", New: text}}}
	parent := strings.Trim(args.str("parent_path"), "/")
	if parent != "" {
		page, err := c.wikiPage(parent)
		if err != nil {
			return nil, nil, fmt.Errorf("parent_path: %w", err)
		}
		parent = page.Path
		item.Target = &assistant.Target{Kind: "wiki_page", Path: page.Path, Title: page.Title}
	}
	return item, &plannedOp{Op: item.Op, Method: http.MethodPost, Path: "/wiki/pages", Body: map[string]any{"parent_path": parent, "title": title, "body": text}}, nil
}

func (c *opCheck) updateWikiPage(args opArgs) (*assistant.Item, *plannedOp, error) {
	if args.str("path") == "" {
		return nil, nil, refusal("path is missing")
	}
	page, err := c.wikiPage(args.str("path"))
	if err != nil {
		return nil, nil, err
	}
	base := args.str("base_revision")
	if base == "" {
		return nil, nil, refusal("base_revision is missing: read the page with wiki_page and pass the revision it shows")
	}
	if base != page.Revision {
		return nil, nil, refusal("the page changed since you read it (its revision is %s now, not %s): read it again and propose against that", page.Revision, base)
	}
	body := map[string]any{"base_revision": page.Revision, "message": "Changed with the assistant"}
	item := &assistant.Item{Op: "update_wiki_page", Target: &assistant.Target{Kind: "wiki_page", Path: page.Path, Title: page.Title}}
	if t := args.str("title"); t != "" && t != page.Title {
		body["title"] = t
		item.Fields = append(item.Fields, assistant.FieldChange{Field: "title", From: page.Title, To: t})
	}
	if args.has("body") {
		text, _ := args["body"].(string)
		if strings.TrimSpace(text) != strings.TrimSpace(page.Body) {
			body["body"] = text
			item.Texts = append(item.Texts, assistant.TextChange{Field: "body", Old: page.Body, New: text})
		}
	}
	if len(body) == 2 {
		return nil, nil, refusal("this is the page as it is: nothing to change")
	}
	return item, &plannedOp{Op: item.Op, Method: http.MethodPut, Path: wikiAPIPath(page.Path), Body: body, WikiPath: page.Path}, nil
}

// run is the state of applying or undoing one batch.
type opRun struct {
	x      *assistantApplier
	ctx    context.Context
	userID int64
	ids    map[string]int64 // as-name → the id of the task created
}

// do sends a request as the user, marked as proposed by the assistant.
func (r *opRun) do(method, path string, body any, out any) error {
	_, raw, err := r.x.a.inProcess(r.ctx, r.userID, method, path, body, true)
	if err != nil {
		return err
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// fill replaces the placeholders of tasks created earlier in the batch.
func (r *opRun) fill(s string) string {
	for as, id := range r.ids {
		s = strings.ReplaceAll(s, "{"+as+"}", fmt.Sprint(id))
	}
	return s
}

func (r *opRun) fillBody(body map[string]any) map[string]any {
	if body == nil {
		return nil
	}
	out := make(map[string]any, len(body))
	for k, v := range body {
		if s, ok := v.(string); ok && strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			if id, ok := r.ids[s[1:len(s)-1]]; ok {
				out[k] = id
				continue
			}
		}
		out[k] = v
	}
	return out
}

// asInt64 reads an id from a body: a number as JSON decoded it, or one filled in.
func asInt64(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int64:
		return x
	case int:
		return int64(x)
	}
	return 0
}

func (r *opRun) taskID(op *plannedOp) int64 {
	var id int64
	fmt.Sscan(r.fill(op.Task), &id) //nolint:errcheck // 0 when there is none
	return id
}

func (r *opRun) taskState(id int64) (*opTaskState, error) {
	var s opTaskState
	err := r.do(http.MethodGet, fmt.Sprintf("/tasks/%d", id), nil, &s)
	return &s, err
}

// Apply implements assistant.Applier.
func (x *assistantApplier) Apply(ctx context.Context, userID int64, items []assistant.Item, rawPlan json.RawMessage) ([]assistant.Item, json.RawMessage, bool, error) {
	var plan opPlan
	if err := json.Unmarshal(rawPlan, &plan); err != nil || len(plan.Ops) != len(items) {
		return nil, nil, false, errors.New("the proposal cannot be read any more")
	}
	r := &opRun{x: x, ctx: ctx, userID: userID, ids: map[string]int64{}}
	for i, op := range plan.Ops {
		if err := r.apply(op, &items[i]); err != nil {
			failure := fmt.Errorf("operation %d (%s) was refused: %w", i+1, op.Op, apiWords(err))
			// take back what was written, newest first
			left := r.undoAll(plan.Ops[:i], items[:i], true)
			for j := range items {
				items[j].State, items[j].Result, items[j].Note = "", nil, ""
			}
			items[i].State, items[i].Note = "failed", apiWords(err).Error()
			if left > 0 {
				for j := range plan.Ops[:i] {
					if plan.Ops[j].Done {
						items[j].State = "applied"
					}
				}
				out, _ := json.Marshal(plan)
				return items, out, true, fmt.Errorf("%w; %d operation(s) before it could not be taken back", failure, left)
			}
			out, _ := json.Marshal(plan)
			return items, out, false, failure
		}
		items[i].State = "applied"
	}
	// what the tasks the batch created look like now, to know later whether anybody touched them
	for _, op := range plan.Ops {
		if op.Op == "create_task" && op.Done {
			if s, err := r.taskState(op.ID); err == nil {
				op.Stamp = s.fingerprint()
			}
		}
	}
	out, _ := json.Marshal(plan)
	return items, out, true, nil
}

// apiWords is an API error as a sentence.
func apiWords(err error) error {
	var ae *assistant.APIError
	if errors.As(err, &ae) {
		switch ae.Status {
		case http.StatusNotFound:
			return errors.New("it is not there any more (or this person cannot see it any more)")
		case http.StatusForbidden:
			return errors.New("this person may not change this: " + ae.Message)
		}
		return errors.New(ae.Error())
	}
	return err
}

func (r *opRun) apply(op *plannedOp, item *assistant.Item) error {
	path, body := r.fill(op.Path), r.fillBody(op.Body)
	for id, ref := range op.Refs {
		var s opTaskState
		if err := r.do(http.MethodGet, "/tasks/"+id, nil, &s); err != nil {
			return err
		}
		if s.Ref != ref {
			return fmt.Errorf("%s is not there any more", ref)
		}
	}
	if err := r.sameProviders(op); err != nil {
		return err
	}
	switch op.Op {
	case "create_provider", "update_provider":
		return r.applyProvider(op, item, path, body)
	case "create_task":
		var s opTaskState
		if err := r.do(op.Method, path, body, &s); err != nil {
			return err
		}
		op.Done, op.ID = true, s.ID
		if op.As != "" {
			r.ids[op.As] = s.ID
		}
		item.Result = &assistant.Target{Kind: "task", Ref: s.Ref, Title: s.displayTitle()}
	case "update_task":
		id := r.taskID(op)
		before, err := r.taskState(id)
		if err != nil {
			return err
		}
		var after opTaskState
		if err := r.do(op.Method, path, body, &after); err != nil {
			return err
		}
		op.Done, op.TaskID, op.Before, op.After = true, id, map[string]any{}, map[string]any{}
		for f := range body {
			op.Before[f], op.After[f] = before.field(f), after.field(f)
		}
	case "add_dependency":
		id := r.taskID(op)
		before, err := r.taskState(id)
		if err != nil {
			return err
		}
		blocker := asInt64(body["blocked_by_id"])
		for _, b := range before.BlockedBy {
			op.Existed = op.Existed || b.ID == blocker
		}
		if err := r.do(op.Method, path, body, nil); err != nil {
			return err
		}
		op.Done, op.TaskID, op.ID = true, id, blocker
	case "remove_dependency":
		if err := r.do(op.Method, path, nil, nil); err != nil {
			return err
		}
		op.Done = true
	case "add_option_dependency":
		id := r.taskID(op)
		before, err := r.taskState(id)
		if err != nil {
			return err
		}
		option := asInt64(body["option_id"])
		for _, o := range before.Options {
			op.Existed = op.Existed || o.OptionID == option
		}
		var after opTaskState
		if err := r.do(op.Method, path, body, &after); err != nil {
			return err
		}
		// Where the task waited for the decision as a whole, that is replaced: an undo brings it back.
		for _, d := range before.Decisions {
			if !slices.ContainsFunc(after.Decisions, func(x waitedDecision) bool { return x.DecisionID == d.DecisionID }) {
				op.Replaced = d.DecisionID
			}
		}
		op.Done, op.TaskID, op.ID = true, id, option
	case "add_decision_dependency":
		id := r.taskID(op)
		before, err := r.taskState(id)
		if err != nil {
			return err
		}
		decision := asInt64(body["decision_id"])
		op.Existed = slices.ContainsFunc(before.Decisions, func(x waitedDecision) bool { return x.DecisionID == decision })
		if err := r.do(op.Method, path, body, nil); err != nil {
			return err
		}
		op.Done, op.TaskID, op.ID = true, id, decision
	case "remove_option_dependency", "remove_decision_dependency":
		if err := r.do(op.Method, path, nil, nil); err != nil {
			return err
		}
		op.Done = true
	case "add_shopping_item", "add_decision", "add_booking", "add_comment":
		var made struct {
			ID        int64  `json:"id"`
			UpdatedAt string `json:"updated_at"`
			Options   []struct {
				ID int64 `json:"id"`
			} `json:"options"`
		}
		if err := r.do(op.Method, path, body, &made); err != nil {
			return err
		}
		op.Done, op.ID, op.TaskID, op.Stamp = true, made.ID, r.taskID(op), made.UpdatedAt
		if op.As != "" {
			r.ids[decisionPlaceholder(op.As)] = made.ID
			for i, o := range made.Options {
				r.ids[optionPlaceholder(op.As, i)] = o.ID
			}
		}
	case "add_attachment":
		return r.applyAttachment(op, path)
	case "create_wiki_page":
		var page opWikiPage
		if err := r.do(op.Method, path, body, &page); err != nil {
			return err
		}
		op.Done, op.WikiPath, op.Stamp = true, page.Path, page.Revision
		item.Result = &assistant.Target{Kind: "wiki_page", Path: page.Path, Title: page.Title}
	case "update_wiki_page":
		var before, after opWikiPage
		if err := r.do(http.MethodGet, path, nil, &before); err != nil {
			return err
		}
		if before.Revision != fmt.Sprint(body["base_revision"]) {
			return errors.New("the page was changed since the proposal was made; ask for a new proposal")
		}
		if err := r.do(op.Method, path, body, &after); err != nil {
			return err
		}
		op.Done, op.WikiPath, op.Stamp = true, after.Path, after.Revision
		op.Before = map[string]any{"title": before.Title, "body": before.Body}
		item.Result = &assistant.Target{Kind: "wiki_page", Path: after.Path, Title: after.Title}
	default:
		return fmt.Errorf("unknown operation %q", op.Op)
	}
	return nil
}

// Undo implements assistant.Applier.
func (x *assistantApplier) Undo(ctx context.Context, userID int64, items []assistant.Item, rawPlan json.RawMessage) ([]assistant.Item, json.RawMessage, error) {
	var plan opPlan
	if err := json.Unmarshal(rawPlan, &plan); err != nil || len(plan.Ops) != len(items) {
		return nil, nil, errors.New("the proposal cannot be read any more")
	}
	r := &opRun{x: x, ctx: ctx, userID: userID, ids: map[string]int64{}}
	for _, op := range plan.Ops {
		if op.Op == "create_task" && op.As != "" && op.Done {
			r.ids[op.As] = op.ID
		}
	}
	r.undoAll(plan.Ops, items, false)
	out, _ := json.Marshal(plan)
	return items, out, nil
}

// undoAll takes operations back, newest first, and answers how many stayed. Each item gets the
// state undone or kept, with a note saying why it was kept. fresh: the batch was written just
// now (a failed apply), so nothing is asked about changes by others.
func (r *opRun) undoAll(ops []*plannedOp, items []assistant.Item, fresh bool) (left int) {
	// tasks the batch created that go: what is on them goes with them. A task stays when it,
	// or a subtask of it that the batch created, was changed since.
	deleting := map[int64]bool{}
	keepWhy := map[int64]string{}
	parentOf := map[int64]int64{}
	for _, op := range ops {
		if op.Op != "create_task" || !op.Done {
			continue
		}
		s, err := r.taskState(op.ID)
		switch {
		case err != nil:
			var ae *assistant.APIError
			if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
				continue // gone already
			}
			keepWhy[op.ID] = apiWords(err).Error()
		case !fresh && s.fingerprint() != op.Stamp:
			keepWhy[op.ID] = "it was changed since"
		default:
			deleting[op.ID] = true
		}
		if s != nil && s.ParentID != nil {
			parentOf[op.ID] = *s.ParentID
		}
	}
	for child, parent := range parentOf {
		if !deleting[child] && deleting[parent] {
			delete(deleting, parent)
			keepWhy[parent] = "a subtask of it was changed since"
		}
	}
	// newest first, but new service providers last: a booking of one goes before it, also when it
	// goes with a task the batch created earlier
	order := make([]int, 0, len(ops))
	for _, providers := range []bool{false, true} {
		for i := len(ops) - 1; i >= 0; i-- {
			if ops[i].Done && (ops[i].Op == "create_provider") == providers {
				order = append(order, i)
			}
		}
	}
	for _, i := range order {
		op := ops[i]
		note, err := r.undoOne(op, deleting, keepWhy, fresh)
		switch {
		case err != nil:
			items[i].State, items[i].Note = "kept", apiWords(err).Error()
			left++
		case note != "":
			items[i].State, items[i].Note = "kept", note
			left++
		default:
			items[i].State, items[i].Note = "undone", ""
			op.Done = false
		}
	}
	return left
}

// gone says a request failed because the thing is not there any more.
func gone(err error) bool {
	var ae *assistant.APIError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// takeBack compares the fields an update wrote with what they are now: back are the ones to
// restore, changed names the ones somebody changed again ("" for none).
func takeBack(op *plannedOp, now func(field string) any) (back map[string]any, changed string) {
	back = map[string]any{}
	var again []string
	for f, after := range op.After {
		switch {
		case sameJSON(now(f), op.Before[f]):
		case sameJSON(now(f), after):
			back[f] = op.Before[f]
		default:
			again = append(again, strings.TrimSuffix(strings.TrimSuffix(f, "_id"), "_ids"))
		}
	}
	if len(again) > 0 {
		sort.Strings(again)
		changed = "changed again since: " + strings.Join(again, ", ")
	}
	return back, changed
}

// undoOne takes one operation back. note says why it stayed ("" when it is undone).
func (r *opRun) undoOne(op *plannedOp, deleting map[int64]bool, keepWhy map[int64]string, fresh bool) (note string, err error) {
	// what is on a task that goes, goes with it
	onDeleted := deleting[op.TaskID] || (op.Op == "add_dependency" && deleting[op.ID])
	switch op.Op {
	case "create_task":
		if why := keepWhy[op.ID]; why != "" {
			return why, nil
		}
		if !deleting[op.ID] {
			return "", nil
		}
		if err := r.do(http.MethodDelete, fmt.Sprintf("/tasks/%d", op.ID), nil, nil); err != nil && !gone(err) {
			return "", err
		}
		return "", nil
	case "update_task":
		cur, err := r.taskState(op.TaskID)
		if gone(err) || (err == nil && cur.Ref != op.Refs[fmt.Sprint(op.TaskID)]) {
			return "the task is gone", nil
		}
		if err != nil {
			return "", err
		}
		back, changed := takeBack(op, cur.field)
		if _, ok := back["status_id"]; ok && cur.SubtaskCount > 0 {
			delete(back, "status_id")
			changed = strings.TrimPrefix(changed+"; the status follows from the task's subtasks now", "; ")
		}
		if len(back) > 0 {
			if err := r.do(http.MethodPatch, fmt.Sprintf("/tasks/%d", op.TaskID), back, nil); err != nil {
				return "", err
			}
		}
		return changed, nil
	case "create_provider", "update_provider":
		return r.undoProvider(op, fresh)
	case "add_dependency":
		if op.Existed || onDeleted {
			return "", nil
		}
		if err := r.do(http.MethodDelete, fmt.Sprintf("/tasks/%d/dependencies/%d", op.TaskID, op.ID), nil, nil); err != nil && !gone(err) {
			return "", err
		}
		return "", nil
	case "remove_dependency":
		if err := r.do(http.MethodPost, fmt.Sprintf("/tasks/%d/dependencies", op.TaskID), map[string]any{"blocked_by_id": op.ID}, nil); err != nil {
			return "", err
		}
		return "", nil
	case "add_option_dependency":
		if op.Existed || onDeleted {
			return "", nil
		}
		if err := r.do(http.MethodDelete, fmt.Sprintf("/tasks/%d/option-dependencies/%d", op.TaskID, op.ID), nil, nil); err != nil && !gone(err) {
			return "", err
		}
		if op.Replaced != 0 {
			if err := r.do(http.MethodPost, fmt.Sprintf("/tasks/%d/decision-dependencies", op.TaskID), map[string]any{"decision_id": op.Replaced}, nil); err != nil && !gone(err) {
				return "", err
			}
		}
		return "", nil
	case "add_decision_dependency":
		if op.Existed || onDeleted {
			return "", nil
		}
		if err := r.do(http.MethodDelete, fmt.Sprintf("/tasks/%d/decision-dependencies/%d", op.TaskID, op.ID), nil, nil); err != nil && !gone(err) {
			return "", err
		}
		return "", nil
	case "remove_decision_dependency":
		if err := r.do(http.MethodPost, fmt.Sprintf("/tasks/%d/decision-dependencies", op.TaskID), map[string]any{"decision_id": op.ID}, nil); err != nil {
			return "", err
		}
		return "", nil
	case "remove_option_dependency":
		if err := r.do(http.MethodPost, fmt.Sprintf("/tasks/%d/option-dependencies", op.TaskID), map[string]any{"option_id": op.ID}, nil); err != nil {
			return "", err
		}
		return "", nil
	case "add_shopping_item", "add_decision", "add_booking", "add_comment":
		if onDeleted {
			return "", nil
		}
		paths := map[string][2]string{
			"add_shopping_item": {"shopping-items", "/shopping-items/%d"}, "add_decision": {"decisions", "/decisions/%d"},
			"add_booking": {"commissions", "/commissions/%d"}, "add_comment": {"comments", "/comments/%d"},
		}[op.Op]
		list, del := paths[0], paths[1]
		var rows []struct {
			ID        int64             `json:"id"`
			UpdatedAt string            `json:"updated_at"`
			State     string            `json:"state"`
			Edited    bool              `json:"edited"`
			Payments  []json.RawMessage `json:"payments"`
			Tasks     []dependent       `json:"tasks"` // of a decision
			Options   []struct {
				Tasks []dependent `json:"tasks"`
			} `json:"options"`
		}
		if err := r.do(http.MethodGet, fmt.Sprintf("/tasks/%d/%s", op.TaskID, list), nil, &rows); err != nil {
			if gone(err) {
				return "", nil
			}
			return "", err
		}
		for _, row := range rows {
			if row.ID != op.ID {
				continue
			}
			if !fresh && (row.UpdatedAt != op.Stamp || row.Edited || len(row.Payments) > 0 || (op.Op == "add_decision" && row.State != "open")) {
				return "it was changed since", nil
			}
			// The batch's own dependencies on it are gone by now, or go with their task.
			waiting := row.Tasks
			for _, o := range row.Options {
				waiting = append(waiting, o.Tasks...)
			}
			for _, t := range waiting {
				if !fresh && !deleting[t.ID] {
					return "it was changed since", nil
				}
			}
			if err := r.do(http.MethodDelete, fmt.Sprintf(del, op.ID), nil, nil); err != nil && !gone(err) {
				return "", err
			}
			return "", nil
		}
		return "", nil // gone already
	case "add_attachment":
		// a file is what it was: there is nothing on it that could have changed
		if onDeleted {
			return "", nil
		}
		if err := r.do(http.MethodDelete, fmt.Sprintf("/attachments/%d", op.ID), nil, nil); err != nil && !gone(err) {
			return "", err
		}
		return "", nil
	case "create_wiki_page", "update_wiki_page":
		var cur opWikiPage
		if err := r.do(http.MethodGet, wikiAPIPath(op.WikiPath), nil, &cur); err != nil {
			if gone(err) {
				if op.Op == "create_wiki_page" {
					return "", nil
				}
				return "the page is gone", nil
			}
			return "", err
		}
		if cur.Revision != op.Stamp {
			return "the page was changed since", nil
		}
		if op.Op == "update_wiki_page" {
			return "", r.do(http.MethodPut, wikiAPIPath(cur.Path), map[string]any{
				"title": op.Before["title"], "body": op.Before["body"], "base_revision": cur.Revision, "message": "Undone: a change made with the assistant",
			}, nil)
		}
		var tree []wikiTreeNode
		if err := r.do(http.MethodGet, "/wiki/tree", nil, &tree); err != nil {
			return "", err
		}
		if n := findWikiNode(tree, cur.Path); n != nil && len(n.Children) > 0 {
			return "pages were added below it", nil
		}
		return "", r.do(http.MethodDelete, wikiAPIPath(cur.Path), nil, nil)
	}
	return "", nil
}

type wikiTreeNode struct {
	Path     string         `json:"path"`
	Children []wikiTreeNode `json:"children"`
}

func findWikiNode(nodes []wikiTreeNode, path string) *wikiTreeNode {
	for i := range nodes {
		if nodes[i].Path == path {
			return &nodes[i]
		}
		if n := findWikiNode(nodes[i].Children, path); n != nil {
			return n
		}
	}
	return nil
}
