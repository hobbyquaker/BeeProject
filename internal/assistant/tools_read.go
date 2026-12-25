package assistant

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/hobbyquaker/BeeProject/docs"
	"github.com/hobbyquaker/BeeProject/internal/llm"
)

const projectArg = "the project's key, e.g. BAD (list_projects shows the keys)"

// readTools answers the tools that read projects, tasks and everything on them.
func readTools() map[string]*tool {
	return toolMap(
		&tool{
			def: llm.Tool{Name: "list_projects", Description: "List the projects this person is a member of: key, name, the person's role (owner, member, viewer: a viewer can read only), open tasks, target date, members with their roles. Archived projects are marked.",
				Schema: obj(map[string]any{})},
			words: Words{"Liest die Projekte", "Reads the projects"},
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				list, err := t.myProjects(ctx)
				if err != nil {
					return "", err
				}
				var lines []string
				for _, p := range list {
					lines = append(lines, projectLine(&p))
				}
				if len(lines) == 0 {
					return "(this person is in no project yet)", nil
				}
				return strings.Join(lines, "\n"), nil
			},
		},
		&tool{
			def: llm.Tool{Name: "get_project", Description: "Read one project: its description, the person's role, the statuses (the board's columns, each with its category backlog, ready, active or done), the labels, the members, the target date and the money at a glance (materials and service providers: spent, committed, planned).",
				Schema: obj(map[string]any{"project": str(projectArg)}, "project")},
			words:    Words{"Liest das Projekt", "Reads the project"},
			describe: func(in map[string]any) string { return sArg(in, "project") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				p, err := t.project(ctx, sArg(in, "project"))
				if err != nil {
					return "", err
				}
				t.sawData()
				var b strings.Builder
				b.WriteString(projectLine(p) + "\n")
				if p.Description != "" {
					fmt.Fprintf(&b, "description:\n%s\n", indent(p.Description))
				}
				if !p.Multiple {
					b.WriteString("one person per task: a second assignee is refused\n")
				}
				b.WriteString("statuses (in board order):")
				for _, s := range p.Statuses {
					fmt.Fprintf(&b, " %s (%s);", s.Name, s.Category)
				}
				b.WriteString("\nlabels:")
				if len(p.Labels) == 0 {
					b.WriteString(" none")
				}
				for _, l := range p.Labels {
					b.WriteString(" " + l.Name + ";")
				}
				b.WriteString("\n")
				var costs json.RawMessage
				if err := t.get(ctx, fmt.Sprintf("/projects/%d/costs", p.ID), &costs); err == nil {
					b.WriteString("money:\n" + indent(render(costs)) + "\n")
				}
				return b.String(), nil
			},
		},
		&tool{
			def: llm.Tool{Name: "list_tasks", Description: "List the tasks of a project, one line each: ref, title (a subtask as \"Parent: Subtask\"), status with its category, priority, assignees, dates, whether it is blocked, waits for a decision or is not needed (another option was chosen), subtasks done, labels, open decisions, things to buy, bookings. Filters combine; 60 lines a page. Done tasks are left out unless include_done is true.",
				Schema: obj(map[string]any{
					"project":      str(projectArg),
					"status":       str("only tasks in the status with this name"),
					"category":     enum("only tasks whose status has this category", "backlog", "ready", "active", "done"),
					"assignee":     str("only tasks the member with this name is assigned to (alone or with others); \"me\" for the person, \"none\" for unassigned ones"),
					"label":        str("only tasks with the label of this name, their own or inherited"),
					"priority":     enum("only tasks with this priority", "urgent", "high", "medium", "low"),
					"query":        str("only tasks whose line contains this text"),
					"due_before":   str("only tasks due on or before this date, YYYY-MM-DD"),
					"include_done": boolean("also list done tasks (default false; a category or status filter for done implies it)"),
					"page":         integer("page number, from 1"),
				}, "project")},
			words: Words{"Liest Aufgaben", "Reads tasks"},
			describe: func(in map[string]any) string {
				return strings.TrimSpace(sArg(in, "project") + " " + sArg(in, "status") + sArg(in, "category") + " " + sArg(in, "query"))
			},
			run: listTasks,
		},
		&tool{
			def: llm.Tool{Name: "get_tasks", Description: "Read tasks in full by their refs (up to 8): description, status, dates, subtasks, what they wait for (blocked_by) and what waits for them (blocks), the decisions they wait for, whatever is chosen (depends_on_decisions), the options of decisions they are only needed for (depends_on_options), attachments by name, things to buy, decisions with options, bookings of service providers with their payments. With comments: the comments; with history: the activity log (who changed what when).",
				Schema: obj(map[string]any{
					"refs":     strs("task refs like BAD-12, at most 8"),
					"comments": boolean("also the comments"),
					"history":  boolean("also the activity log"),
				}, "refs")},
			words:    Words{"Liest die Aufgabe", "Reads the task"},
			describe: func(in map[string]any) string { return strings.Join(listArg(in, "refs"), ", ") },
			run:      getTasks,
		},
		&tool{
			def: llm.Tool{Name: "get_todo", Description: "The todo view of a project: first the open decisions that tasks wait for (taking one is a next step), then what to do next, ranked (effective priority, started before ready, due date, how much waits for it), each with why it stands where it stands (boosted_by: the task whose priority it inherits; unblocks_count: open tasks waiting for it; commission_action: what to do about a booking); then what only waits for a service provider; then what is blocked and what it waits for (tasks or decisions). Tasks that are not needed are not in it. The answer to \"what next?\" and \"why is X blocked?\".",
				Schema: obj(map[string]any{
					"project":  str(projectArg),
					"assignee": str("\"me\" for the person's own tasks, a member's name, or \"none\" for unassigned ones; leave out for everybody's"),
				}, "project")},
			words:    Words{"Liest „Als Nächstes“", "Reads the todo view"},
			describe: func(in map[string]any) string { return sArg(in, "project") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				p, err := t.project(ctx, sArg(in, "project"))
				if err != nil {
					return "", err
				}
				path := fmt.Sprintf("/projects/%d/todo", p.ID)
				if who := sArg(in, "assignee"); who != "" {
					a, err := t.assigneeFilter(p, who)
					if err != nil {
						return "", err
					}
					path += "?assignee=" + url.QueryEscape(a)
				}
				return t.rendered(ctx, path)
			},
		},
		&tool{
			def: llm.Tool{Name: "get_timeline", Description: "The dates of a project's tasks for planning: every task with planned start, actual start, due date and completion, in board order, and the dependencies between them (\"A before B\"). Use it for \"what is due this week\", \"what is late\", \"does the plan fit the target date\".",
				Schema: obj(map[string]any{"project": str(projectArg), "include_done": boolean("also done tasks (default false)")}, "project")},
			words:    Words{"Liest den Zeitplan", "Reads the timeline"},
			describe: func(in map[string]any) string { return sArg(in, "project") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.taskGraph(ctx, in, "timeline", "tasks")
			},
		},
		&tool{
			def: llm.Tool{Name: "get_dependencies", Description: "The dependency graph of a project: the tasks that wait for others or are waited for, and every edge \"A must be done before B\" (also to tasks of other projects); then the decisions tasks depend on: the tasks that wait for the decision whatever is chosen, and each option with the tasks that are only needed if it is chosen.",
				Schema: obj(map[string]any{"project": str(projectArg), "include_done": boolean("also dependencies with a done task (default false)")}, "project")},
			words:    Words{"Liest die Abhängigkeiten", "Reads the dependencies"},
			describe: func(in map[string]any) string { return sArg(in, "project") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.taskGraph(ctx, in, "graph", "nodes")
			},
		},
		&tool{
			def: llm.Tool{Name: "get_shopping", Description: "Shopping lists: with project, what is to buy in the whole project, grouped by task in the todo order (what is needed next first), with prices and totals; with task, the items of that task. state filters the items.",
				Schema: obj(map[string]any{
					"project": str("the project's key, for the overview"),
					"task":    str("a task ref, for that task's list"),
					"state":   enum("only items in this state", "open", "ordered", "bought"),
				})},
			words:    Words{"Liest die Einkaufsliste", "Reads the shopping list"},
			describe: func(in map[string]any) string { return sArg(in, "project") + sArg(in, "task") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.perTaskOrProject(ctx, in, "shopping-items", "shopping", "state")
			},
		},
		&tool{
			def: llm.Tool{Name: "get_decisions", Description: "Decisions (a question on a task with options, decided later): with project, the decisions of the project (state open, decided or all; default open), the one that holds up the most important work first; with task, the decisions of that task. Each with its options, prices, the choice and the rationale; tasks of the decision itself wait until it is taken, tasks under an option are those only needed if it is chosen.",
				Schema: obj(map[string]any{
					"project": str("the project's key"),
					"task":    str("a task ref"),
					"state":   enum("with project: which decisions", "open", "decided", "all"),
				})},
			words:    Words{"Liest die Entscheidungen", "Reads the decisions"},
			describe: func(in map[string]any) string { return sArg(in, "project") + sArg(in, "task") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.perTaskOrProject(ctx, in, "decisions", "decisions", "state")
			},
		},
		&tool{
			def: llm.Tool{Name: "get_bookings", Description: "Bookings of service providers (a tradesperson, a caterer, a venue): with project, what to do next about them (find, wait for a quote, decide, wait for the appointment, confirm it is done, pay; on a task that is done or not needed: turn_down for quotes nobody needs any more, drop for a booking that was only planned), the upcoming appointments, the bookings per task and the totals; with task, the bookings of that task with quotes, appointments and payments. States: planned, requested, quoted, commissioned, done, rejected.",
				Schema: obj(map[string]any{"project": str("the project's key"), "task": str("a task ref")})},
			words:    Words{"Liest die Beauftragungen", "Reads the bookings"},
			describe: func(in map[string]any) string { return sArg(in, "project") + sArg(in, "task") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.perTaskOrProject(ctx, in, "commissions", "commissions", "")
			},
		},
		&tool{
			def: llm.Tool{Name: "list_providers", Description: "The service providers known to this instance (shared by all projects): name, kind of service, contact person, phone, e-mail, website, address, note. With history: also where this person's projects booked each of them before. query finds by any word.",
				Schema: obj(map[string]any{"query": str("words that must occur (name, kind, place)"), "history": boolean("also earlier bookings, for up to 5 providers")})},
			words:    Words{"Liest die Dienstleister", "Reads the service providers"},
			describe: func(in map[string]any) string { return sArg(in, "query") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				var list []struct {
					ID int64 `json:"id"`
				}
				var raw json.RawMessage
				if err := t.get(ctx, "/contractors?q="+url.QueryEscape(sArg(in, "query")), &raw); err != nil {
					return "", err
				}
				t.sawData()
				out := render(raw)
				if bArg(in, "history") {
					_ = json.Unmarshal(raw, &list)
					if len(list) > 5 {
						return out + "\n(history is shown for at most 5 providers: narrow the query)", nil
					}
					var names []struct {
						Name string `json:"name"`
					}
					_ = json.Unmarshal(raw, &names)
					for i, c := range list {
						var hist json.RawMessage
						if err := t.get(ctx, fmt.Sprintf("/contractors/%d/commissions", c.ID), &hist); err == nil {
							out += fmt.Sprintf("\n\nearlier bookings of %s:\n%s", names[i].Name, indent(render(hist)))
						}
					}
				}
				return out, nil
			},
		},
		&tool{
			def: llm.Tool{Name: "search", Description: "Find tasks by words in ref, title or description across all projects of this person (or one project), and, when the wiki may be read, wiki pages by full text. Every word must occur. Subtasks and done tasks are included.",
				Schema: obj(map[string]any{"query": str("the words to find"), "project": str("only in the project with this key")}, "query")},
			words:    Words{"Sucht", "Searches"},
			describe: func(in map[string]any) string { return sArg(in, "query") },
			run:      search,
		},
		&tool{
			def: llm.Tool{Name: "read_handbook", Description: "Read about BeeProject itself, to explain how it works: the overview of its features, the rules of the todo ranking, statuses, dependencies, bookings, shopping, decisions, the wiki, watching and e-mail, the assistant, and how it is installed and operated. Without topic: the list of chapters.",
				Schema: obj(map[string]any{"topic": str("a chapter from the list, e.g. api#todo-view (empty for the list)")})},
			words:    Words{"Liest im Handbuch", "Reads the handbook"},
			describe: func(in map[string]any) string { return sArg(in, "topic") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return handbook(sArg(in, "topic"))
			},
		},
	)
}

func indent(s string) string {
	return "  " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n  ")
}

func projectLine(p *project) string {
	parts := []string{fmt.Sprintf("%s %q", p.Key, p.Name), "your role: " + p.Role, fmt.Sprintf("%d open tasks", p.OpenTaskCount)}
	if p.TargetDate != nil {
		parts = append(parts, "target date "+*p.TargetDate)
	}
	if p.Currency != "" {
		parts = append(parts, p.Currency)
	}
	if p.Archived {
		parts = append(parts, "ARCHIVED")
	}
	var members []string
	for _, m := range p.Members {
		members = append(members, m.User.Name+" ("+m.Role+")")
	}
	if len(members) > 0 {
		parts = append(parts, "members: "+strings.Join(members, ", "))
	}
	return strings.Join(parts, " | ")
}

// rendered reads a path and renders the answer.
func (t *turn) rendered(ctx context.Context, path string, keep ...string) (string, error) {
	var raw json.RawMessage
	if err := t.get(ctx, path, &raw); err != nil {
		return "", err
	}
	t.sawData()
	return render(raw, keep...), nil
}

// assigneeFilter turns "me", "none" or a member's name into the todo view's filter value.
func (t *turn) assigneeFilter(p *project, who string) (string, error) {
	switch strings.ToLower(who) {
	case "me":
		return "me", nil
	case "none", "unassigned":
		return "unassigned", nil
	}
	id, err := memberID(p, who)
	if err != nil {
		return "", err
	}
	return fmt.Sprint(id), nil
}

// memberID finds a project member by name: the full name, or its beginning when that is
// unambiguous.
func memberID(p *project, name string) (int64, error) {
	var hits []int64
	var names []string
	for _, m := range p.Members {
		names = append(names, m.User.Name)
		if strings.EqualFold(m.User.Name, name) {
			return m.User.ID, nil
		}
		if strings.HasPrefix(strings.ToLower(m.User.Name), strings.ToLower(name)) {
			hits = append(hits, m.User.ID)
		}
	}
	if len(hits) == 1 {
		return hits[0], nil
	}
	return 0, refuse("%q is not a member of %s (or not one alone); its members are: %s", name, p.Key, strings.Join(names, ", "))
}

func listTasks(ctx context.Context, t *turn, in map[string]any) (string, error) {
	p, err := t.project(ctx, sArg(in, "project"))
	if err != nil {
		return "", err
	}
	status, category := sArg(in, "status"), sArg(in, "category")
	var statusID int64
	if status != "" {
		var names []string
		for _, s := range p.Statuses {
			names = append(names, s.Name)
			if strings.EqualFold(s.Name, status) {
				statusID = s.ID
				if s.Category == "done" {
					category = "done"
				}
			}
		}
		if statusID == 0 {
			return "", refuse("%s has no status %q; its statuses are: %s", p.Key, status, strings.Join(names, ", "))
		}
	}
	includeDone := bArg(in, "include_done") || category == "done"
	var list []taskSummary
	if err := t.get(ctx, fmt.Sprintf("/projects/%d/tasks?include_subtasks=true&include_done=%t", p.ID, includeDone), &list); err != nil {
		return "", err
	}
	t.sawData()
	var assignee int64 = -1
	if who := sArg(in, "assignee"); who != "" {
		switch strings.ToLower(who) {
		case "me":
			assignee = t.userID
		case "none", "unassigned":
			assignee = 0
		default:
			if assignee, err = memberID(p, who); err != nil {
				return "", err
			}
		}
	}
	var labelID int64
	if l := sArg(in, "label"); l != "" {
		var names []string
		for _, x := range p.Labels {
			names = append(names, x.Name)
			if strings.EqualFold(x.Name, l) {
				labelID = x.ID
			}
		}
		if labelID == 0 {
			return "", refuse("%s has no label %q; its labels are: %s", p.Key, l, strings.Join(names, ", "))
		}
	}
	titles := map[int64]string{}
	for i := range list {
		titles[list[i].ID] = list[i].Title
	}
	query, prio, dueBefore := strings.ToLower(sArg(in, "query")), sArg(in, "priority"), sArg(in, "due_before")
	var lines []string
	for i := range list {
		s := &list[i]
		switch {
		case statusID != 0 && s.StatusID != statusID,
			category != "" && s.StatusCategory != category,
			prio != "" && s.Priority != prio,
			assignee == 0 && len(s.Assignees) > 0,
			assignee > 0 && !slices.ContainsFunc(s.Assignees, func(u userName) bool { return u.ID == assignee }),
			dueBefore != "" && (s.DueDate == nil || *s.DueDate > dueBefore):
			continue
		}
		if labelID != 0 && !slices.Contains(s.LabelIDs, labelID) && !slices.Contains(s.InheritedLabelIDs, labelID) {
			continue
		}
		parent := ""
		if s.ParentID != nil {
			parent = titles[*s.ParentID]
		}
		line := taskLine(s, p, parent)
		if query != "" && !strings.Contains(strings.ToLower(line), query) {
			continue
		}
		lines = append(lines, line)
	}
	return page(lines, iArg(in, "page", 1)), nil
}

func getTasks(ctx context.Context, t *turn, in map[string]any) (string, error) {
	refs := listArg(in, "refs")
	if len(refs) == 0 {
		return "", refuse("name at least one ref")
	}
	if len(refs) > 8 {
		return "", refuse("at most 8 refs in one call")
	}
	var b strings.Builder
	for _, ref := range refs {
		raw, s, err := t.taskByRef(ctx, ref)
		if err != nil {
			fmt.Fprintf(&b, "## %s\n(%v)\n\n", strings.ToUpper(ref), err)
			continue
		}
		t.sawData()
		// the line names the status as the board does; the detail below has the rest
		key, _, _ := strings.Cut(s.Ref, "-")
		p, _ := t.project(ctx, key)
		fmt.Fprintf(&b, "## %s\n%s\n", taskLine(s, p, ""), render(raw, "updated_at", "created_at"))
		extra := []struct{ title, path string }{
			{"things to buy", "shopping-items"}, {"decisions", "decisions"}, {"bookings", "commissions"},
		}
		if bArg(in, "comments") {
			extra = append(extra, struct{ title, path string }{"comments (oldest first)", "comments"})
		}
		if bArg(in, "history") {
			extra = append(extra, struct{ title, path string }{"activity log (oldest first)", "activity"})
		}
		for _, x := range extra {
			if x.path == "comments" && s.CommentCount == 0 {
				continue
			}
			var part json.RawMessage
			if err := t.get(ctx, fmt.Sprintf("/tasks/%d/%s", s.ID, x.path), &part); err != nil {
				continue
			}
			if text := render(part, "created_at"); text != "(none)" {
				fmt.Fprintf(&b, "%s:\n%s\n", x.title, indent(text))
			}
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

// taskGraph answers the timeline or the graph of a project: its tasks, one line each with
// their dates, and the edges by ref.
func (t *turn) taskGraph(ctx context.Context, in map[string]any, endpoint, listKey string) (string, error) {
	p, err := t.project(ctx, sArg(in, "project"))
	if err != nil {
		return "", err
	}
	var raw map[string]json.RawMessage
	if err := t.get(ctx, fmt.Sprintf("/projects/%d/%s?include_done=%t", p.ID, endpoint, bArg(in, "include_done")), &raw); err != nil {
		return "", err
	}
	t.sawData()
	var tasks []taskSummary
	var edges []struct{ From, To int64 }
	_ = json.Unmarshal(raw[listKey], &tasks)
	_ = json.Unmarshal(raw["edges"], &edges)
	refs, titles := map[int64]string{}, map[int64]string{}
	for i := range tasks {
		refs[tasks[i].ID], titles[tasks[i].ID] = tasks[i].Ref, tasks[i].Title
	}
	var lines []string
	for i := range tasks {
		s := &tasks[i]
		parent := ""
		if s.ParentID != nil {
			parent = titles[*s.ParentID]
		}
		line := taskLine(s, p, parent)
		if s.StartedAt != nil {
			line += " | started " + day(*s.StartedAt)
		}
		if s.CompletedAt != nil {
			line += " | completed " + day(*s.CompletedAt)
		}
		lines = append(lines, line)
	}
	var b strings.Builder
	if p.TargetDate != nil {
		fmt.Fprintf(&b, "target date of the project: %s\n", *p.TargetDate)
	}
	fmt.Fprintf(&b, "tasks:\n%s\n", page(lines, iArg(in, "page", 1)))
	if len(edges) > 0 {
		b.WriteString("dependencies (first must be done before second):\n")
		for _, e := range edges {
			fmt.Fprintf(&b, "%s -> %s\n", refs[e.From], refs[e.To])
		}
	}
	b.WriteString(decisionLines(raw["decisions"], refs))
	return b.String(), nil
}

// decisionLines says what hangs on the decisions in a graph and on their options; refs are its tasks.
func decisionLines(raw json.RawMessage, refs map[int64]string) string {
	var list []struct {
		Question *string `json:"question"`
		State    string  `json:"state"`
		Task     struct {
			Ref string `json:"ref"`
		} `json:"task"`
		Options []struct {
			Title   *string `json:"title"`
			Chosen  bool    `json:"chosen"`
			TaskIDs []int64 `json:"task_ids"`
		} `json:"options"`
		TaskIDs []int64 `json:"task_ids"`
	}
	if json.Unmarshal(raw, &list) != nil || len(list) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("decisions (the tasks after an option are only needed if it is chosen):\n")
	for _, d := range list {
		fmt.Fprintf(&b, "%s (%s)\n", decisionRef{Ref: d.Task.Ref, Question: d.Question}.name(), d.State)
		if len(d.TaskIDs) > 0 {
			names := make([]string, len(d.TaskIDs))
			for i, id := range d.TaskIDs {
				names[i] = refs[id]
			}
			fmt.Fprintf(&b, "  whatever is chosen -> %s\n", strings.Join(names, ", "))
		}
		for _, o := range d.Options {
			title, names := "an option this person cannot see", []string{}
			if o.Title != nil {
				title = strconv.Quote(*o.Title)
			}
			if o.Chosen {
				title += " (chosen)"
			}
			for _, id := range o.TaskIDs {
				names = append(names, refs[id])
			}
			fmt.Fprintf(&b, "  %s -> %s\n", title, cmp.Or(strings.Join(names, ", "), "no task"))
		}
	}
	return b.String()
}

func day(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

// perTaskOrProject reads a list that exists per task (/tasks/{id}/<taskPath>) and as an
// overview per project (/projects/{id}/<projectPath>), with an optional state filter.
func (t *turn) perTaskOrProject(ctx context.Context, in map[string]any, taskPath, projectPath, filter string) (string, error) {
	state := ""
	if filter != "" {
		state = sArg(in, filter)
	}
	if ref := sArg(in, "task"); ref != "" {
		_, s, err := t.taskByRef(ctx, ref)
		if err != nil {
			return "", err
		}
		out, err := t.rendered(ctx, fmt.Sprintf("/tasks/%d/%s", s.ID, taskPath), "created_at")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s %q:\n%s", s.Ref, s.Title, out), nil
	}
	if sArg(in, "project") == "" {
		return "", refuse("name a project (its key) or a task (its ref)")
	}
	p, err := t.project(ctx, sArg(in, "project"))
	if err != nil {
		return "", err
	}
	path := fmt.Sprintf("/projects/%d/%s", p.ID, projectPath)
	if state != "" {
		path += "?state=" + url.QueryEscape(state)
	}
	return t.rendered(ctx, path)
}

func search(ctx context.Context, t *turn, in map[string]any) (string, error) {
	q := sArg(in, "query")
	if len([]rune(q)) < 2 {
		return "", refuse("search for at least 2 characters")
	}
	path := "/search?limit=30&q=" + url.QueryEscape(q)
	var p *project
	if key := sArg(in, "project"); key != "" {
		var err error
		if p, err = t.project(ctx, key); err != nil {
			return "", err
		}
		path += fmt.Sprintf("&project_id=%d", p.ID)
	}
	var tasks []taskSummary
	if err := t.get(ctx, path, &tasks); err != nil {
		return "", err
	}
	t.sawData()
	var b strings.Builder
	b.WriteString("tasks:\n")
	if len(tasks) == 0 {
		b.WriteString("(none)\n")
	}
	for i := range tasks {
		b.WriteString(taskLine(&tasks[i], p, "") + "\n")
	}
	// wiki pages only while the wiki may be read: with the switch off no wiki text reaches the model
	if t.access.Wiki && p == nil {
		if hits, err := t.wikiSearch(ctx, q); err == nil {
			b.WriteString("wiki pages:\n" + hits + "\n")
		}
	}
	return b.String(), nil
}

// handbook answers a chapter of the shipped documents, or the list of chapters.
func handbook(topic string) (string, error) {
	type chapter struct{ anchor, title, doc string }
	var chapters []chapter
	for _, name := range docs.Names {
		text := docs.Read(name)
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
				title := strings.TrimSpace(strings.TrimLeft(line, "#"))
				chapters = append(chapters, chapter{name + "#" + slug(title), title, name})
			}
		}
	}
	if topic == "" {
		var b strings.Builder
		b.WriteString("chapters (pass one as topic; a document's name alone, e.g. overview, gives its beginning):\n")
		for _, c := range chapters {
			fmt.Fprintf(&b, "%s: %s\n", c.anchor, c.title)
		}
		return b.String(), nil
	}
	name, anchor, _ := strings.Cut(topic, "#")
	text := docs.Read(name)
	if text == "" {
		return "", refuse("no document %q; read_handbook without topic lists the chapters", name)
	}
	if anchor == "" {
		return cutBytes(text, 6<<10, "pass a chapter to read on"), nil
	}
	lines := strings.Split(text, "\n")
	start, level := -1, 0
	for i, line := range lines {
		if !strings.HasPrefix(line, "#") {
			continue
		}
		l := len(line) - len(strings.TrimLeft(line, "#"))
		if start < 0 {
			if slug(strings.TrimSpace(line[l:])) == anchor {
				start, level = i, l
			}
			continue
		}
		if l <= level {
			return strings.Join(lines[start:i], "\n"), nil
		}
	}
	if start < 0 {
		return "", refuse("no chapter %q; read_handbook without topic lists them", topic)
	}
	return strings.Join(lines[start:], "\n"), nil
}

// slug is a heading as an anchor: lower case, letters and digits, dashes between words.
func slug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		default:
			dash = true
		}
	}
	return b.String()
}

// wikiTools answers the tools that read the wiki; they exist only while wiki access is on.
func wikiTools() map[string]*tool {
	return toolMap(
		&tool{
			def: llm.Tool{Name: "wiki_tree", Description: "The tree of the wiki's pages: every page with its path and title. The wiki is one for the whole instance.",
				Schema: obj(map[string]any{})},
			words: Words{"Liest den Wiki-Baum", "Reads the wiki tree"},
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				var nodes []wikiNode
				if err := t.get(ctx, "/wiki/tree", &nodes); err != nil {
					return "", err
				}
				t.sawData()
				var lines []string
				var walk func(ns []wikiNode, depth int)
				walk = func(ns []wikiNode, depth int) {
					for _, n := range ns {
						lines = append(lines, fmt.Sprintf("%s%s: %s", strings.Repeat("  ", depth), n.Path, n.Title))
						walk(n.Children, depth+1)
					}
				}
				walk(nodes, 0)
				if len(lines) == 0 {
					return "(the wiki has no pages yet)", nil
				}
				return capText(strings.Join(lines, "\n")), nil
			},
		},
		&tool{
			def: llm.Tool{Name: "wiki_page", Description: "Read a wiki page by its path: title, markdown text, its revision (needed to propose a change of the page), who changed it last, the pages that link to it. With revision: the page as of that revision.",
				Schema: obj(map[string]any{"path": str("the page's path, e.g. haus/heizung"), "revision": str("a revision from wiki_history (optional)")}, "path")},
			words:    Words{"Liest die Wiki-Seite", "Reads the wiki page"},
			describe: func(in map[string]any) string { return sArg(in, "path") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				path := "/wiki/pages/" + wikiPathEscape(sArg(in, "path"))
				if rev := sArg(in, "revision"); rev != "" {
					path += "?revision=" + url.QueryEscape(rev)
				}
				return t.rendered(ctx, path, "updated_at")
			},
		},
		&tool{
			def: llm.Tool{Name: "wiki_search", Description: "Full-text search in the wiki: pages with path, title and a snippet. All words must occur.",
				Schema: obj(map[string]any{"query": str("the words to find")}, "query")},
			words:    Words{"Sucht im Wiki", "Searches the wiki"},
			describe: func(in map[string]any) string { return sArg(in, "query") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				if len([]rune(sArg(in, "query"))) < 2 {
					return "", refuse("search for at least 2 characters")
				}
				return t.wikiSearch(ctx, sArg(in, "query"))
			},
		},
		&tool{
			def: llm.Tool{Name: "wiki_history", Description: "The history of a wiki page (who changed it when, with the revisions), or without path the recent changes of the whole wiki.",
				Schema: obj(map[string]any{"path": str("a page's path; leave out for the whole wiki")})},
			words:    Words{"Liest den Wiki-Verlauf", "Reads the wiki history"},
			describe: func(in map[string]any) string { return sArg(in, "path") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				if p := sArg(in, "path"); p != "" {
					return t.rendered(ctx, "/wiki/pages/"+wikiPathEscape(p)+"/history?limit=30", "created_at")
				}
				return t.rendered(ctx, "/wiki/history?limit=30", "created_at")
			},
		},
	)
}

type wikiNode struct {
	Path     string     `json:"path"`
	Title    string     `json:"title"`
	Children []wikiNode `json:"children"`
}

// wikiPathEscape escapes a page path for the API's address, level by level.
func wikiPathEscape(p string) string {
	if strings.Contains(p, "..") {
		return "-" // no page has such a path; the address must not be read as a way up
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(strings.TrimSpace(p), "/wiki/"), "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func (t *turn) wikiSearch(ctx context.Context, q string) (string, error) {
	var hits []struct {
		Path    string `json:"path"`
		Title   string `json:"title"`
		Snippet string `json:"snippet"`
	}
	if err := t.get(ctx, "/wiki/search?limit=20&q="+url.QueryEscape(q), &hits); err != nil {
		return "", err
	}
	t.sawData()
	if len(hits) == 0 {
		return "(none)", nil
	}
	var lines []string
	for _, h := range hits {
		snippet := strings.NewReplacer("\x02", "", "\x03", "", "\n", " ").Replace(h.Snippet)
		lines = append(lines, fmt.Sprintf("%s: %s - %s", h.Path, h.Title, snippet))
	}
	return strings.Join(lines, "\n"), nil
}
