package mail

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/store"
)

// A bundle is the one mail a user gets for a window of notifications. The notifications are
// grouped by project and task, and what happened on a task is said in as few lines as it takes:
// a field that changed three times is one line from its first value to its last, and a change
// that was taken back is no line at all.

// Limits of one mail. What is over them is counted ("and 12 more"), with a link to the app.
const (
	maxBundleTasks = 25
	maxTaskLines   = 6
	maxComments    = 3 // per task; further ones count as "more changes"
	excerptLength  = 280
)

// event is what one or several notifications about a task say.
type event struct {
	notification string // the notification's kind
	activity     string // the activity row's kind, "" if none
	actors       []string
	data         map[string]any
	comment      string
	names        []string // collected: the titles of added subtasks, shopping items …
}

func (e *event) addActor(name string) {
	if name == "" {
		return
	}
	for _, a := range e.actors {
		if a == name {
			return
		}
	}
	e.actors = append(e.actors, name)
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// fromTo are the kinds whose data is {"from", "to"}: later changes of the same field replace
// the "to" of the first.
var fromTo = map[string]bool{
	store.ActTitleChanged: true, store.ActStatusChanged: true, store.ActPriorityChanged: true,
	store.ActAssigneeChanged: true, store.ActPlannedStartChanged: true, store.ActDueDateChanged: true,
	store.ActParentChanged: true,
}

// changesOf reads the "changes" of a shopping or commission row.
func changesOf(data map[string]any) []map[string]any {
	list, _ := data["changes"].([]any)
	var out []map[string]any
	for _, c := range list {
		if m, ok := c.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// mergeChanges folds later field changes into earlier ones: per field the first "from" and the
// last "to"; a field that is back where it started goes away. Fields whose values are not told
// (notes: from and to are null) and payments stay.
func mergeChanges(a, b []map[string]any) []map[string]any {
	out := append([]map[string]any{}, a...)
next:
	for _, c := range b {
		field := str(c["field"])
		if field != "payment_cents" {
			for i, have := range out {
				if str(have["field"]) == field {
					out[i] = map[string]any{"field": field, "from": have["from"], "to": c["to"]}
					continue next
				}
			}
		}
		out = append(out, c)
	}
	kept := out[:0]
	for _, c := range out {
		if c["from"] != nil && c["to"] != nil && fmt.Sprint(c["from"]) == fmt.Sprint(c["to"]) && str(c["field"]) != "payment_cents" {
			continue
		}
		kept = append(kept, c)
	}
	return kept
}

// coalesce turns the notifications about one task, oldest first, into its events.
func coalesce(items []store.MailItem) []*event {
	var events []*event
	byKey := map[string]*event{}
	for _, it := range items {
		e := &event{notification: it.Kind, activity: it.ActivityKind, comment: it.Comment, data: map[string]any{}}
		if len(it.ActivityData) > 0 {
			json.Unmarshal(it.ActivityData, &e.data) //nolint:errcheck // broken data is no data
			if e.data == nil {
				e.data = map[string]any{}
			}
		}
		e.addActor(it.ActorName)

		// What may be folded into an earlier event of the same task.
		key := ""
		if it.Kind == store.NotifyChanged {
			switch {
			case fromTo[e.activity], e.activity == store.ActDescriptionChanged, e.activity == store.ActSubtaskAdded,
				e.activity == store.ActShoppingItemAdded, e.activity == store.ActShoppingItemRemoved:
				key = e.activity
			case e.activity == store.ActShoppingItemChanged:
				key = e.activity + "\x00" + str(e.data["name"])
			case e.activity == store.ActCommissionChanged:
				key = e.activity + "\x00" + str(e.data["title"]) + "\x00" + str(e.data["contractor"])
			case e.activity != store.ActCommentAdded:
				key = e.activity + "\x00" + string(it.ActivityData) // the same thing twice is said once
			}
		}
		if name := str(e.data["title"]); e.activity == store.ActSubtaskAdded && name != "" {
			e.names = []string{name}
		}
		if name := str(e.data["name"]); (e.activity == store.ActShoppingItemAdded || e.activity == store.ActShoppingItemRemoved) && name != "" {
			e.names = []string{name}
		}
		if have := byKey[key]; key != "" && have != nil {
			have.addActor(it.ActorName)
			switch {
			case fromTo[e.activity]:
				have.data["to"] = e.data["to"]
				if e.data["automatic"] == nil {
					delete(have.data, "automatic") // somebody took part in it
				}
			case e.activity == store.ActShoppingItemChanged, e.activity == store.ActCommissionChanged:
				merged := mergeChanges(changesOf(have.data), changesOf(e.data))
				list := make([]any, len(merged))
				for i, c := range merged {
					list[i] = c
				}
				have.data["changes"] = list
			default:
				have.names = append(have.names, e.names...)
			}
			continue
		}
		if key != "" {
			byKey[key] = e
		}
		events = append(events, e)
	}
	// What ended where it began is no news.
	kept := events[:0]
	for _, e := range events {
		if e.notification == store.NotifyChanged {
			if fromTo[e.activity] && fmt.Sprint(e.data["from"]) == fmt.Sprint(e.data["to"]) {
				continue
			}
			// The same people in another order are the same people.
			if from, to := names(e.data["from"]), names(e.data["to"]); e.activity == store.ActAssigneeChanged &&
				len(without(from, to))+len(without(to, from)) == 0 {
				continue
			}
			if (e.activity == store.ActShoppingItemChanged || e.activity == store.ActCommissionChanged) && len(changesOf(e.data)) == 0 {
				continue
			}
		}
		kept = append(kept, e)
	}
	return kept
}

// Line is one thing a mail says about a task.
type Line struct {
	Text  string
	Quote string // a comment's words, "" if none
}

// describer words events for one reader.
type describer struct {
	l      *lang
	reader string // the reader's name: "assigned to you"
	// taskName turns a task's reference (BEE-4) into what to call it: its title in quotes where
	// the reader may see it, else the reference.
	taskName func(ref string) string
}

func (d *describer) dateOr(v any) string { return d.l.date(str(v)) }

// line words an event.
func (d *describer) line(e *event) Line {
	l := d.l
	who, has := l.who(e.actors)
	say := func(key string, args ...any) Line {
		return Line{Text: l.t(key, append([]any{who, has}, args...)...)}
	}
	quote := func(v any) string { return l.quote(str(v)) }
	from, to := e.data["from"], e.data["to"]

	switch e.notification {
	case store.NotifyAssigned:
		return say("n.assigned")
	case store.NotifyUnblocked:
		return Line{Text: l.t("n.unblocked")}
	case store.NotifyMentioned:
		switch {
		case e.activity == store.ActCommentAdded && e.comment != "":
			return Line{Text: l.t("n.mentioned.comment", who, has), Quote: l.excerpt(e.comment, excerptLength)}
		case e.activity == store.ActDescriptionChanged || e.activity == store.ActTaskCreated:
			return say("n.mentioned.text")
		}
		return say("n.mentioned")
	case store.NotifyCommented:
		if e.comment == "" {
			return say("n.commented.gone")
		}
		return Line{Text: l.t("n.commented", who, has), Quote: l.excerpt(e.comment, excerptLength)}
	}

	switch e.activity {
	case store.ActCommentAdded:
		if e.comment == "" {
			return say("n.commented.gone")
		}
		return Line{Text: l.t("n.commented", who, has), Quote: l.excerpt(e.comment, excerptLength)}
	case store.ActTaskCreated, store.ActDescriptionChanged:
		return say("a." + e.activity)
	case store.ActTitleChanged:
		return say("a.title_changed", quote(from))
	case store.ActStatusChanged:
		if e.data["automatic"] == true {
			return Line{Text: l.t("a.status_followed", quote(from), quote(to))}
		}
		return say("a.status_changed", quote(from), quote(to))
	case store.ActPriorityChanged:
		return say("a.priority_changed", l.t("priority."+str(from)), l.t("priority."+str(to)))
	case store.ActAssigneeChanged:
		added, removed := without(names(to), names(from)), without(names(from), names(to))
		self := func(list []string) bool { return len(e.actors) == 1 && len(list) == 1 && list[0] == e.actors[0] }
		switch {
		case slices.Contains(added, d.reader):
			return say("a.assignee.you")
		case self(added):
			return say("a.assignee.self")
		case len(added) > 0:
			return say("a.assignee.to", "", l.list(added))
		case self(removed):
			return say("a.assignee.left")
		}
		return say("a.assignee.none", l.list(removed))
	case store.ActDueDateChanged, store.ActPlannedStartChanged:
		key := "a.due"
		if e.activity == store.ActPlannedStartChanged {
			key = "a.start"
		}
		switch {
		case to == nil:
			return say(key + ".none")
		case from == nil:
			return say(key+".set", "", d.dateOr(to))
		}
		return say(key+".moved", d.dateOr(from), d.dateOr(to))
	case store.ActParentChanged:
		if to == nil {
			return say("a.parent.none", d.taskName(str(from)))
		}
		return say("a.parent.set", "", d.taskName(str(to)))
	case store.ActDependencyAdded, store.ActDependencyRemoved:
		key := "a.dep.added"
		if e.activity == store.ActDependencyRemoved {
			key = "a.dep.removed"
		}
		if ref := str(e.data["blocked_by"]); ref != "" {
			return say(key+".waits", d.taskName(ref))
		}
		return say(key+".blocks", d.taskName(str(e.data["blocks"])))
	case store.ActOptionDependencyAdded, store.ActOptionDependencyRemoved:
		key := "a.optdep.added"
		if e.activity == store.ActOptionDependencyRemoved {
			key = "a.optdep.removed"
		}
		if str(e.data["question"]) == "" { // a decision of another project
			return say(key+".ref", d.taskName(str(e.data["decision_of"])))
		}
		return say(key, quote(e.data["question"]), quote(e.data["option"]))
	case store.ActDecisionDependencyAdded, store.ActDecisionDependencyRemoved:
		key := "a.decdep.added"
		if e.activity == store.ActDecisionDependencyRemoved {
			key = "a.decdep.removed"
		}
		if str(e.data["question"]) == "" { // a decision of another project
			return say(key+".ref", d.taskName(str(e.data["decision_of"])))
		}
		return say(key, quote(e.data["question"]))
	case store.ActSubtaskAdded:
		if len(e.names) > 1 {
			return say("a.subtasks_added", l.list(quoteAll(l, e.names)), len(e.names))
		}
		return say("a.subtask_added", quote(e.data["title"]))
	case store.ActAttachmentAdded:
		return say("a.attachment_added", quote(to))
	case store.ActShoppingItemAdded:
		return say("a.shopping.added", l.list(quoteAll(l, e.names)))
	case store.ActShoppingItemRemoved:
		return say("a.shopping.removed", l.list(quoteAll(l, e.names)))
	case store.ActShoppingItemChanged:
		for _, c := range changesOf(e.data) {
			if str(c["field"]) == "state" {
				switch str(c["to"]) {
				case "bought", "ordered", "open":
					return say("a.shopping."+str(c["to"]), quote(e.data["name"]))
				}
			}
		}
		return say("a.shopping.changed", quote(e.data["name"]))
	case store.ActDecisionAdded:
		return say("a.decision.added", quote(e.data["question"]))
	case store.ActDecisionDecided:
		return say("a.decision.decided", quote(e.data["question"]), quote(to))
	case store.ActDecisionReopened:
		return say("a.decision.reopened", quote(e.data["question"]))
	case store.ActDecisionRemoved:
		return say("a.decision.removed", quote(e.data["question"]))
	case store.ActCommissionAdded, store.ActCommissionRemoved, store.ActCommissionChanged, store.ActCommissionMoved:
		// Which booking: its title, else who it is with, else nothing (a task mostly has one).
		label := str(e.data["title"])
		if label == "" {
			label = str(e.data["contractor"])
		}
		if label != "" {
			label = l.t("commission.label", label)
		}
		switch e.activity {
		case store.ActCommissionAdded:
			return say("a.commission.added", label)
		case store.ActCommissionRemoved:
			return say("a.commission.removed", label)
		case store.ActCommissionMoved:
			if ref := str(to); ref != "" {
				return say("a.commission.moved.to", label, d.taskName(ref))
			}
			return say("a.commission.moved.in", label, d.taskName(str(from)))
		}
		// The most telling of the changes: the state, then the appointment, then a payment.
		changes := changesOf(e.data)
		find := func(field string) map[string]any {
			for _, c := range changes {
				if str(c["field"]) == field {
					return c
				}
			}
			return nil
		}
		if c := find("state"); c != nil && str(c["to"]) != "" {
			return say("a.commission.state", label, l.t("commission."+str(c["to"])))
		}
		if c := find("appointment_start"); c != nil && c["to"] != nil {
			date := d.dateOr(c["to"])
			if at := find("appointment_start_time"); at != nil && str(at["to"]) != "" {
				date += ", " + l.t("time", str(at["to"]))
			}
			return say("a.commission.date", label, date)
		}
		if c := find("appointment_start_time"); c != nil && str(c["to"]) != "" {
			return say("a.commission.time", label, l.t("time", str(c["to"])))
		}
		if c := find("payment_cents"); c != nil && c["to"] != nil {
			return say("a.commission.payment", label)
		}
		return say("a.commission.changed", label)
	}
	return say("n.changed")
}

// names reads the list of names of an assignee_changed row.
func names(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, n := range list {
		out = append(out, str(n))
	}
	return out
}

// without returns what of a is not in b.
func without(a, b []string) []string {
	var out []string
	for _, n := range a {
		if !slices.Contains(b, n) {
			out = append(out, n)
		}
	}
	return out
}

func quoteAll(l *lang, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = l.quote(n)
	}
	return out
}

// TaskView is a task in a mail.
type TaskView struct {
	Parent string // the parent's title for a subtask: shown as "Parent: Title"
	Title  string
	Ref    string
	URL    string
	Note   string // the summary: why it is listed ("due tomorrow")
	Hot    bool   // the summary: the note is a warning (overdue)
	Lines  []Line
	Cut    int    // how many lines were left out
	More   string // the same in words: "and 3 more changes", "" if nothing was cut
}

// Name is the task's title as it stands alone: "Parent: Title" (item 47).
func (t TaskView) Name() string {
	if t.Parent != "" {
		return t.Parent + ": " + t.Title
	}
	return t.Title
}

// ProjectView is a project's part of a bundle.
type ProjectView struct {
	Name  string
	URL   string
	Tasks []TaskView
}

// BundleView is everything the bundle templates show.
type BundleView struct {
	Lang      string
	Subject   string
	Greeting  string
	Intro     string
	Projects  []ProjectView
	More      string // "… and 4 more tasks with updates.", "" if nothing was cut
	MoreLabel string
	Footer    Footer

	// Count is the number of lines; TaskID the task when the whole mail is about one, else 0.
	Count  int
	TaskID int64
}

// Footer is the end of every mail.
type Footer struct {
	Why              string
	AppURL           string
	OpenLabel        string
	SettingsURL      string
	SettingsLabel    string
	UnsubscribeURL   string
	UnsubscribeLabel string
}

// SettingsPath is where the settings for notifications and mail are: a section of the personal
// settings (web/src/lib/features/settings/SettingsPage.svelte).
const SettingsPath = "/settings#notifications"

// links builds the addresses a mail points to. They carry nothing but public names.
type links struct{ base string }

func (k links) task(ref string) string    { return k.base + "/t/" + ref }
func (k links) project(key string) string { return k.base + "/p/" + key }
func (k links) todo(key string) string    { return k.base + "/p/" + key + "/todo" }
func (k links) settings() string          { return k.base + SettingsPath }
func (k links) app() string               { return k.base + "/" }

// buildBundle makes the view of a bundle from the notifications of a window, oldest first, and
// the tasks they are about. nil if nothing is left to say.
func buildBundle(l *lang, k links, readerName string, items []store.MailItem, tasks map[int64]store.MailTask,
	taskName func(ref string) string) *BundleView {
	d := &describer{l: l, reader: readerName, taskName: taskName}

	// Tasks in the order of their latest news, newest first; projects by their first task.
	byTask := map[int64][]store.MailItem{}
	var order []int64
	for _, it := range items {
		if _, ok := tasks[it.TaskID]; !ok {
			continue // deleted meanwhile
		}
		if byTask[it.TaskID] == nil {
			order = append(order, it.TaskID)
		}
		byTask[it.TaskID] = append(byTask[it.TaskID], it)
	}
	latest := func(id int64) int64 { list := byTask[id]; return list[len(list)-1].ID }
	sort.SliceStable(order, func(i, j int) bool { return latest(order[i]) > latest(order[j]) })

	v := &BundleView{Lang: l.code}
	projects := map[int64]int{}
	shown, cut := 0, 0
	var only *TaskView
	var firstLine string
	for _, id := range order {
		events := coalesce(byTask[id])
		if len(events) == 0 {
			continue
		}
		if shown == maxBundleTasks {
			cut++
			continue
		}
		t := tasks[id]
		tv := TaskView{Parent: t.ParentTitle, Title: t.Title, Ref: t.Ref, URL: k.task(t.Ref)}
		comments, dropped := 0, 0
		for _, e := range events {
			line := d.line(e)
			if line.Quote != "" {
				comments++
			}
			if len(tv.Lines) == maxTaskLines || (line.Quote != "" && comments > maxComments) {
				dropped++
				continue
			}
			tv.Lines = append(tv.Lines, line)
		}
		if dropped > 0 {
			tv.Cut, tv.More = dropped, l.n("bundle.more.lines", dropped)
		}
		v.Count += len(tv.Lines) + dropped
		i, ok := projects[t.ProjectID]
		if !ok {
			i = len(v.Projects)
			projects[t.ProjectID] = i
			v.Projects = append(v.Projects, ProjectView{Name: t.ProjectName, URL: k.project(t.ProjectKey)})
		}
		v.Projects[i].Tasks = append(v.Projects[i].Tasks, tv)
		if shown == 0 {
			only, firstLine = &v.Projects[i].Tasks[0], tv.Lines[0].Text
			v.TaskID = id
		}
		shown++
	}
	if shown == 0 {
		return nil
	}
	if cut > 0 {
		v.More, v.MoreLabel = l.n("bundle.more.tasks", cut), l.t("bundle.more.link")
	}

	switch {
	case shown+cut == 1 && v.Count == 1:
		v.Subject = l.t("bundle.subject.one", l.quote(only.Name()), strings.TrimRight(firstLine, ".:"))
	case shown+cut == 1:
		v.Subject = l.n("bundle.subject.task", v.Count, l.quote(only.Name()))
	case len(v.Projects) == 1:
		v.Subject = l.t("bundle.subject.project", v.Count, l.quote(v.Projects[0].Name))
	default:
		v.Subject = l.t("bundle.subject.projects", v.Count, len(v.Projects))
	}
	if shown+cut > 1 {
		v.TaskID = 0
	}
	v.Greeting = greeting(l, readerName)
	v.Intro = l.n("bundle.intro", v.Count)
	return v
}

// greeting says hello with the first name.
func greeting(l *lang, name string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(name), " ")
	if first == "" {
		return l.t("hello.anon")
	}
	return l.t("hello", first)
}
