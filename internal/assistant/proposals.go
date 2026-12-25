package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// Proposals: the model proposes a small batch of typed operations on BeeProject's objects
// (create and change tasks, dependencies, shopping items, decisions, bookings, service
// providers, comments, attached files on tasks, wiki pages; never a delete, a project's settings or members, or a payment). The Applier checks the
// batch with the API's own validators as the asking user - a failed check is the tool's error,
// so the model repairs its own batch and the person never sees an invalid card - and derives
// the card from the requests that will really be sent (a card must not claim
// what is not written). The person applies or discards the card; applying sends the requests
// through the API as that person, so activity, notifications, watching, live updates and
// e-mails happen as if they had done it by hand, marked "proposed by the assistant". Undo
// takes the batch back as far as nobody changed those things since, and says what stayed.
//
// With write access "always" a checked batch is applied at once, except: more than
// MaxAutoItems operations, any wiki page, and any batch in a conversation that has used the web
// (D-32). Those still wait as cards.

var (
	// MaxProposals is how many proposals one conversation keeps.
	MaxProposals = 100
	// MaxOps is how many operations one proposal may hold.
	MaxOps = 30
	// MaxAutoItems is the largest batch write access "always" applies without asking.
	MaxAutoItems = 10
)

// The states of a proposal.
const (
	Proposed  = "proposed"
	Applied   = "applied"
	Discarded = "discarded"
	Undone    = "undone"
)

// Why a proposal waits for the person although write access is "always".
const (
	AskLarge = "large" // more than MaxAutoItems operations
	AskWiki  = "wiki"  // it creates or changes a wiki page
	AskWeb   = "web"   // the conversation has used the web
)

// Proposal is a proposal as the page shows it: the card.
type Proposal struct {
	ID string `json:"id"`
	// Summary is the model's one line about it.
	Summary string `json:"summary"`
	// State: proposed, applied, discarded, undone; Auto: applied without asking.
	State string `json:"state"`
	Auto  bool   `json:"auto,omitempty"`
	// Ask says why it waits for the person although write access is "always": large, wiki, web.
	Ask   string `json:"ask,omitempty"`
	Items []Item `json:"items"`
	// Warnings are about the batch as a whole.
	Warnings []string `json:"warnings,omitempty"`
	// Error is why the last apply or undo failed, or what an undo could not take back.
	Error string `json:"error,omitempty"`
}

// Item is one operation of a proposal, as it will be written.
type Item struct {
	// Op: create_task, update_task, add_dependency, remove_dependency, add_shopping_item,
	// add_decision, add_option_dependency, remove_option_dependency, add_decision_dependency, remove_decision_dependency,
	// add_booking, add_comment, add_attachment, create_provider, update_provider, create_wiki_page, update_wiki_page.
	Op string `json:"op"`
	// Project is the key of the project it happens in ("" for the wiki and the address book).
	Project string `json:"project,omitempty"`
	// Target is the existing thing it touches: the task changed, the task a new item goes to,
	// the parent of a new subtask, the wiki page changed or the parent of a new page.
	Target *Target `json:"target,omitempty"`
	// Title names the new thing: a new task's title, an item's name, a decision's question, a
	// page's title. Empty for changes.
	Title string `json:"title,omitempty"`
	// Fields are the values written, readable (names, not ids): From is the value before a
	// change (absent for new things).
	Fields []FieldChange `json:"fields,omitempty"`
	// Texts are the long texts written, with what was there before, for a diff.
	Texts []TextChange `json:"texts,omitempty"`
	// Warnings need the person's look.
	Warnings []string `json:"warnings,omitempty"`
	// Similar names a service provider in the address book that may be the same business as the
	// one to create.
	Similar string `json:"similar,omitempty"`
	// State after applying or undoing: applied, undone, kept (the undo left it: Note says why),
	// failed.
	State string `json:"state,omitempty"`
	Note  string `json:"note,omitempty"`
	// Result is the thing an applied operation made: the new task or page.
	Result *Target `json:"result,omitempty"`
}

// Target names a task, a wiki page or a service provider (by its title).
type Target struct {
	// Kind: task, wiki_page or provider.
	Kind  string `json:"kind"`
	Ref   string `json:"ref,omitempty"`
	Path  string `json:"path,omitempty"`
	Title string `json:"title,omitempty"`
}

// FieldChange is a value an operation writes.
type FieldChange struct {
	Field string `json:"field"`
	From  any    `json:"from,omitempty"`
	To    any    `json:"to"`
	// Source is where a service provider's detail comes from.
	Source *FieldSource `json:"source,omitempty"`
}

// Where a detail of a service provider comes from.
const (
	SourceOwnSite = "own_site" // a page of the business's own website
	SourceWeb     = "web"      // another page, a directory for example
	SourcePerson  = "person"   // the person said it
	SourceApp     = "app"      // a task, a note or a wiki page here
)

// FieldSource is the origin of a value: for own_site and web a page this conversation has seen.
type FieldSource struct {
	Kind  string `json:"kind"`
	URL   string `json:"url,omitempty"`
	Title string `json:"title,omitempty"`
}

// TextChange is a long text an operation writes.
type TextChange struct {
	Field string `json:"field"`
	Old   string `json:"old,omitempty"`
	New   string `json:"new"`
}

// Checked is a batch the applier checked.
type Checked struct {
	Items    []Item
	Warnings []string
	// Plan is what applying and undoing need: the applier's own, stored with the proposal.
	Plan json.RawMessage
	// Wiki says the batch touches the wiki.
	Wiki bool
	// Hints are for the model only.
	Hints []string
}

// CheckInput is what a check needs to know besides the operations.
type CheckInput struct {
	Access Access
	// Lang is the person's language, for words the check writes itself.
	Lang string
	// Pages are the web pages this conversation has seen.
	Pages WebPages
	// Files are the files the person attached in this conversation.
	Files []Attachment
	Now   time.Time
}

// Applier checks proposals and writes what a person applies, and its undoing. It is the only
// way the assistant's work reaches the data, and everything it does is a request of the HTTP
// API as the user.
type Applier interface {
	// Check reads a batch of operations and checks it as the API would, without writing; the
	// error is what is wrong, in words the model can repair it from.
	Check(ctx context.Context, userID int64, ops []json.RawMessage, in CheckInput) (*Checked, error)
	// Apply writes a checked batch. When a request fails, what was written is taken back and
	// applied is false; applied true with an error means something could not be taken back.
	// The items come back with their states and results.
	Apply(ctx context.Context, userID int64, items []Item, plan json.RawMessage) (out []Item, newPlan json.RawMessage, applied bool, err error)
	// Undo takes an applied batch back as far as nobody changed those things since. The items
	// come back as undone or kept (with a note saying why).
	Undo(ctx context.Context, userID int64, items []Item, plan json.RawMessage) (out []Item, newPlan json.RawMessage, err error)
}

// proposalRecord is a proposal with what the applier needs.
type proposalRecord struct {
	View Proposal
	Plan json.RawMessage
	busy bool
}

// Proposals answers a conversation's proposals, oldest first.
func (c *Conversation) Proposals() []Proposal {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Proposal, 0, len(c.proposals))
	for _, r := range c.proposals {
		out = append(out, r.View)
	}
	return out
}

// proposalEventLocked emits a proposal's state and marks it for the next write. (c.mu held)
func (a *Assistant) proposalEventLocked(c *Conversation, r *proposalRecord) {
	v := r.View
	v.Items = append([]Item(nil), v.Items...)
	c.dirtyProp[v.ID] = true
	c.emitLocked(Event{Type: "proposal", Proposal: &v}, a.o.Now())
}

// take finds a proposal in a state and reserves it: a second click while the first is under
// way is refused.
func (c *Conversation) take(id, state string) (*proposalRecord, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range c.proposals {
		if r.View.ID != id {
			continue
		}
		if r.View.State != state {
			return nil, &Error{CodeState, "the proposal is " + r.View.State}
		}
		if r.busy {
			return nil, &Error{CodeBusy, "the proposal is being worked on"}
		}
		r.busy = true
		return r, nil
	}
	return nil, &Error{CodeNotFound, "no such proposal"}
}

// Apply writes a proposal for the person who clicked.
func (a *Assistant) Apply(ctx context.Context, c *Conversation, id string) (Proposal, error) {
	if a.o.Applier == nil || a.o.Instance.Access().Write == WriteOff {
		return Proposal{}, &Error{CodeOff, "changes by the assistant are switched off in the settings"}
	}
	return a.apply(ctx, c, id, false)
}

func (a *Assistant) apply(ctx context.Context, c *Conversation, id string, auto bool) (Proposal, error) {
	r, err := c.take(id, Proposed)
	if err != nil {
		return Proposal{}, err
	}
	c.mu.Lock()
	items, plan := append([]Item(nil), r.View.Items...), r.Plan
	c.mu.Unlock()
	out, newPlan, applied, err := a.o.Applier.Apply(ctx, c.UserID, items, plan)
	c.mu.Lock()
	r.busy = false
	if out != nil {
		r.View.Items = out
	}
	if newPlan != nil {
		r.Plan = newPlan
	}
	r.View.Error = ""
	if err != nil {
		r.View.Error = err.Error()
	}
	if applied {
		r.View.State, r.View.Auto = Applied, auto
		if !auto {
			c.noticeLocked("the person applied proposal %s (%s)", id, resultsText(r.View.Items))
		}
	} else if !auto {
		c.noticeLocked("the person tried to apply proposal %s, which failed and changed nothing: %v", id, err)
	}
	a.proposalEventLocked(c, r)
	v := r.View
	c.mu.Unlock()
	a.flush(c)
	if !applied && err != nil {
		return v, &Error{CodeInvalid, err.Error()}
	}
	return v, nil
}

// resultsText names what an applied proposal made, for the model.
func resultsText(items []Item) string {
	var made []string
	for _, it := range items {
		if it.Result != nil && it.Result.Kind == "provider" {
			made = append(made, fmt.Sprintf("the service provider %q", it.Result.Title))
		} else if it.Result != nil {
			made = append(made, it.Result.Ref+it.Result.Path)
		}
	}
	if len(made) == 0 {
		return "it is written"
	}
	return "it made " + strings.Join(made, ", ")
}

// Discard drops a proposal that was not applied.
func (a *Assistant) Discard(c *Conversation, id string) (Proposal, error) {
	r, err := c.take(id, Proposed)
	if err != nil {
		return Proposal{}, err
	}
	c.mu.Lock()
	r.busy = false
	r.View.State, r.View.Error = Discarded, ""
	a.proposalEventLocked(c, r)
	c.noticeLocked("the person discarded proposal %s", id)
	v := r.View
	c.mu.Unlock()
	a.flush(c)
	return v, nil
}

// Undo takes an applied proposal back as far as nobody changed its things since.
func (a *Assistant) Undo(ctx context.Context, c *Conversation, id string) (Proposal, error) {
	if a.o.Applier == nil {
		return Proposal{}, &Error{CodeOff, "changes by the assistant are switched off"}
	}
	r, err := c.take(id, Applied)
	if err != nil {
		return Proposal{}, err
	}
	c.mu.Lock()
	items, plan := append([]Item(nil), r.View.Items...), r.Plan
	c.mu.Unlock()
	out, newPlan, err := a.o.Applier.Undo(ctx, c.UserID, items, plan)
	c.mu.Lock()
	r.busy = false
	if err != nil {
		r.View.Error = err.Error()
		a.proposalEventLocked(c, r)
		v := r.View
		c.mu.Unlock()
		a.flush(c)
		return v, &Error{CodeInvalid, err.Error()}
	}
	r.View.Items, r.Plan = out, newPlan
	r.View.State, r.View.Error = Undone, ""
	var kept []string
	for i, it := range out {
		if it.State == "kept" {
			kept = append(kept, fmt.Sprintf("%d (%s)", i+1, it.Note))
		}
	}
	if len(kept) > 0 {
		r.View.Error = "not taken back: operation " + strings.Join(kept, "; operation ")
		c.noticeLocked("the person undid proposal %s; %s", id, r.View.Error)
	} else {
		c.noticeLocked("the person undid proposal %s: everything it changed is as it was before", id)
	}
	a.proposalEventLocked(c, r)
	v := r.View
	c.mu.Unlock()
	a.flush(c)
	return v, nil
}

// propose is the proposing tool's work: check, keep, show - and apply at once when write
// access is "always" and nothing asks for the person.
func (t *turn) propose(ctx context.Context, in map[string]any) (string, error) {
	// the settings as they are now, not as they were when the turn began
	acc := t.a.o.Instance.Access()
	if t.a.o.Applier == nil || (acc.Write != WriteAsk && acc.Write != WriteAlways) {
		return "", refuse("write access was switched off in the settings: nothing can be proposed. Tell the person what they can change themselves")
	}
	summary := sArg(in, "summary")
	if summary == "" {
		return "", refuse("summary is empty: say in one line what the proposal does, in the person's language")
	}
	rawOps, _ := in["operations"].([]any)
	if len(rawOps) == 0 {
		return "", refuse("operations is empty: pass at least one operation")
	}
	if len(rawOps) > MaxOps {
		return "", refuse("at most %d operations in one proposal: split it, the most important part first", MaxOps)
	}
	ops := make([]json.RawMessage, len(rawOps))
	for i, o := range rawOps {
		if _, ok := o.(map[string]any); !ok {
			return "", refuse("operation %d is not an object", i+1)
		}
		ops[i], _ = json.Marshal(o)
	}
	files, err := t.attachmentsOf(ctx)
	if err != nil {
		return "", err
	}
	c := t.c
	c.mu.Lock()
	pages := append(WebPages(nil), c.st.Pages...)
	c.mu.Unlock()
	checked, err := t.a.o.Applier.Check(ctx, t.userID, ops, CheckInput{Access: acc, Lang: t.lang, Pages: pages, Files: files, Now: t.a.o.Now()})
	if err != nil {
		return "", refuse("the check refused it, nothing was proposed - fix it and propose again: %v", err)
	}
	c.mu.Lock()
	if len(c.proposals) >= MaxProposals {
		c.mu.Unlock()
		return "", refuse("this conversation holds %d proposals already; ask the person to start a new conversation", MaxProposals)
	}
	c.st.NextProposal++
	r := &proposalRecord{View: Proposal{ID: fmt.Sprintf("p%d", c.st.NextProposal), Summary: oneLine(summary, 300), State: Proposed, Items: checked.Items, Warnings: checked.Warnings}, Plan: checked.Plan}
	auto := acc.Write == WriteAlways
	if auto {
		switch {
		case c.st.Web:
			r.View.Ask = AskWeb
		case checked.Wiki:
			r.View.Ask = AskWiki
		case len(checked.Items) > MaxAutoItems:
			r.View.Ask = AskLarge
		}
		auto = r.View.Ask == ""
	}
	c.proposals = append(c.proposals, r)
	if !auto {
		// an auto-applied proposal is shown once, as applied
		t.a.proposalEventLocked(c, r)
	} else {
		c.dirtyProp[r.View.ID] = true
	}
	id, ask := r.View.ID, r.View.Ask
	c.mu.Unlock()

	var b strings.Builder
	switch {
	case auto:
		v, err := t.a.apply(ctx, c, id, true)
		if err != nil {
			fmt.Fprintf(&b, "Proposal %s could not be applied and changed nothing: %v. It is shown to the person as a card; fix the cause and propose again, or let them decide.\n", id, err)
		} else {
			fmt.Fprintf(&b, "Proposal %s was applied at once (write access is \"always\"): %s. The person sees it as an applied card and can undo it there.\n", id, resultsText(v.Items))
		}
	default:
		fmt.Fprintf(&b, "Proposal %s is shown to the person as a card with %d operation(s): they apply or discard it. It is NOT applied yet - do not say it is.\n", id, len(checked.Items))
		switch ask {
		case AskWeb:
			b.WriteString("It waits for the person although write access is \"always\": this conversation has used the web.\n")
		case AskWiki:
			b.WriteString("It waits for the person although write access is \"always\": it touches a wiki page.\n")
		case AskLarge:
			fmt.Fprintf(&b, "It waits for the person although write access is \"always\": it has more than %d operations.\n", MaxAutoItems)
		}
	}
	for _, w := range append(checked.Warnings, checked.Hints...) {
		b.WriteString("Note: " + w + "\n")
	}
	return b.String(), nil
}

// opSchema is the shape of one operation. One flat object for every kind of operation: models
// fill a flat schema more reliably than a union, and the check says exactly what is missing.
func opSchema(wiki, files bool) map[string]any {
	ops := []string{"create_task", "update_task", "add_dependency", "remove_dependency", "add_shopping_item", "add_decision", "add_option_dependency", "remove_option_dependency", "add_decision_dependency", "remove_decision_dependency", "add_booking", "add_comment", "create_provider", "update_provider"}
	if wiki {
		ops = append(ops, "create_wiki_page", "update_wiki_page")
	}
	if files {
		ops = append(ops, "add_attachment")
	}
	origin := str("a web page's address, \"person\" or \"beeproject\"")
	props := map[string]any{
		"op":                 enum("what to do", ops...),
		"project":            str("create_task: the key of the project the task goes to"),
		"task":               str("the ref of the task to change, or that the item, decision, booking, comment or dependency belongs to (BAD-12); or the as-name of a task created earlier in this batch"),
		"as":                 str("create_task: a name for the new task (t1, t2 …) so later operations of this batch can refer to it as task, parent or blocked_by; add_decision: a name for the new decision (d1, d2 …) for add_option_dependency and add_decision_dependency"),
		"parent":             str("create_task: the ref (or as-name) of the parent, to create a subtask; subtasks are one level deep"),
		"title":              str("a task's title; a booking's title (optional)"),
		"description":        str("a task's description, markdown: the whole text as it should be"),
		"status":             str("a status of the task's project by its name (get_project lists them); not for a task with subtasks, whose status follows from theirs. A new subtask needs none: it starts where its task stands"),
		"done":               boolean("update_task: true moves the task to the project's done status (\"Als erledigt markieren\")"),
		"priority":           enum("a task's priority", "urgent", "high", "medium", "low"),
		"assignees":          strs("who does the task: members of the project by name, \"me\" for the person; the whole list as it should be, empty to clear. Some projects allow one person per task (get_project says so)"),
		"planned_start_date": str("YYYY-MM-DD; \"none\" to clear"),
		"due_date":           str("YYYY-MM-DD; \"none\" to clear"),
		"repeat":             enum("how often the task comes back: when it is done, the app makes the next one by itself, due one interval later. Not for a subtask (its task comes back with all of them) and not in one operation with done", "week", "2_weeks", "month", "3_months", "6_months", "year", "never"),
		"labels":             strs("the task's labels by name: the whole set as it should be (existing labels of the project only; a subtask has those of its task anyway, leave them out)"),
		"blocked_by":         str("add_dependency, remove_dependency: the ref (or as-name) of the task that must be done first"),
		"name":               str("add_shopping_item: what to buy; create_provider: the business's name; update_provider: a new name, only to rename"),
		"quantity":           integer("add_shopping_item: how many (default 1)"),
		"unit_price":         map[string]any{"type": "number", "description": "add_shopping_item: price of one, in the project's currency (7.99)"},
		"url":                str("add_shopping_item: a link to the product (https://…), only one the person gave or a search found"),
		"note":               str("add_shopping_item, add_booking, create_provider: a note, markdown; update_provider: the whole note as it should be. Sources need no note: the app writes the web pages into a provider's note by itself"),
		"question":           str("add_decision: the question to decide; add_option_dependency, remove_option_dependency: only when the task has several decisions with such an option; add_decision_dependency, remove_decision_dependency: only when there are several decisions"),
		"decision":           str("add_option_dependency, add_decision_dependency: the as-name of a decision added earlier in this batch, or the ref of the task an existing decision is on"),
		"option":             str("add_option_dependency, remove_option_dependency: the title of the option the task is only needed for"),
		"context":            str("add_decision: background, markdown"),
		"options": map[string]any{"type": "array", "description": "add_decision: the options to choose from", "items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"title"},
			"properties": map[string]any{"title": str("the option"), "description": str("what speaks for and against it"), "price": map[string]any{"type": "number", "description": "what it costs, in the project's currency"}}}},
		"provider":               str("add_booking: the service provider by name (list_providers), or the name of one created earlier in this batch; leave out while nobody is found yet. update_provider: the name of the one to change"),
		"state":                  enum("add_booking: planned (someone has to be found, the default), requested (quote asked), quoted (quote received), commissioned (booked)", "planned", "requested", "quoted", "commissioned"),
		"quote":                  map[string]any{"type": "number", "description": "add_booking: the quoted amount, in the project's currency"},
		"appointment_start":      str("add_booking: when they come or the booked period begins, YYYY-MM-DD"),
		"appointment_end":        str("add_booking: the last day of the period, YYYY-MM-DD"),
		"appointment_start_time": str("add_booking: the time of day they come, HH:MM (14:00), only if one is known; needs appointment_start"),
		"appointment_end_time":   str("add_booking: the time of day it ends (on the last day), HH:MM, only if one is known; needs appointment_start_time"),
		"body":                   str("add_comment: the comment, markdown"),
		"trade":                  str("create_provider, update_provider: the kind of service in a word or two, in the person's language (Maler, Caterer)"),
		"contact_person":         str("create_provider, update_provider: who to ask for there"),
		"phone":                  str("create_provider, update_provider: the phone number as the source writes it"),
		"email":                  str("create_provider, update_provider: the e-mail address"),
		"website":                str("create_provider, update_provider: the business's own website as a complete address (https://…); never a directory's page about it"),
		"address":                str("create_provider, update_provider: the postal address"),
		"sources": map[string]any{"type": "object", "additionalProperties": false,
			"description": "create_provider, update_provider: where each detail comes from, required for every one of contact_person, phone, email, website and address you set: the complete address of the web page you read it on (one this conversation searched or opened), \"person\" when the person said it, or \"beeproject\" when it stands in a task, note or page here. A detail with none of these is a guess: leave it out",
			"properties":  map[string]any{"trade": origin, "contact_person": origin, "phone": origin, "email": origin, "website": origin, "address": origin}},
	}
	if wiki {
		props["title"] = str("a task's title; a booking's title (optional); a wiki page's title")
		props["body"] = str("add_comment: the comment, markdown; create_wiki_page, update_wiki_page: the page's whole text, markdown, without the title")
		props["path"] = str("update_wiki_page: the page's path")
		props["base_revision"] = str("update_wiki_page: the revision wiki_page showed; read the page first")
		props["parent_path"] = str("create_wiki_page: the path of the parent page; empty for the top level")
	}
	if files {
		props["file"] = str("add_attachment: the file the person attached in this conversation, as it is named there (att1)")
		props["name"] = str(props["name"].(map[string]any)["description"].(string) + "; add_attachment: a telling file name, when the file's own says nothing (IMG_1234.jpg)")
	}
	return map[string]any{"type": "object", "properties": props, "required": []string{"op"}, "additionalProperties": false}
}

func proposalTools(acc Access, files bool) map[string]*tool {
	desc := "Propose changes: a small batch of operations that belong together, shown to the person as ONE card. " +
		"Operations: create_task (also subtasks, with parent), update_task (title, description, status or done, priority, assignees, dates, labels), add_dependency and remove_dependency (task waits for blocked_by), add_shopping_item, add_decision (a question with options), add_option_dependency and remove_option_dependency (the task is only needed if that option of a decision is chosen), add_decision_dependency and remove_decision_dependency (the task waits until a decision is taken, whatever is chosen; also one on the task itself), add_booking (planning to hire or book a service provider), create_provider and update_provider (the address book of service providers, shared by everybody here; each detail with its source; look the name up with list_providers first), add_comment"
	if acc.Wiki {
		desc += ", create_wiki_page, update_wiki_page"
	}
	if files {
		desc += ", add_attachment (put a file the person attached to this conversation on a task, where everybody in the project finds it)"
	}
	desc += ". You can never delete anything, change a project's settings or members, or record payments: say so and tell the person where they do it. " +
		"The batch is checked like the app checks its forms; an error comes back saying which operation is wrong and what to send instead - fix it and call again. " +
		"Read what you change first (get_tasks, get_project for the names of statuses, labels and members). Name things as the tools show them: tasks by ref, statuses, labels and members by name. " +
		"Only set fields the person asked for or that clearly follow; leave the rest out."
	return toolMap(&tool{
		def: llm.Tool{Name: "propose_changes", Description: desc,
			Schema: obj(map[string]any{
				"summary":    str("one line saying what the proposal does, in the person's language: the card's heading"),
				"operations": map[string]any{"type": "array", "description": fmt.Sprintf("the operations, in the order to carry them out; at most %d", MaxOps), "items": opSchema(acc.Wiki, files)},
			}, "summary", "operations")},
		words:    Words{"Schlägt Änderungen vor", "Proposes changes"},
		serial:   true,
		describe: func(in map[string]any) string { return sArg(in, "summary") },
		run:      func(ctx context.Context, t *turn, in map[string]any) (string, error) { return t.propose(ctx, in) },
	})
}
