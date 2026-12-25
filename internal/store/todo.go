package store

import (
	"context"
	"slices"

	"github.com/hobbyquaker/BeeProject/internal/todo"
)

// TodoRanking is the todo order of a project's tasks with everything the ranking found out
// about them. See the methods of todo.Ranking (Entries, Entry, Listed, Compare) and the
// shorthands below.
type TodoRanking struct{ *todo.Ranking }

// EffectivePriority returns the task's own or inherited priority, whichever is higher (low for
// a task that is not in the project).
func (r *TodoRanking) EffectivePriority(taskID int64) Priority {
	e, _ := r.Entry(taskID)
	return Priority(e.EffectivePriority)
}

// State returns next, blocked, backlog or done ("" for a task that is not in the project).
func (r *TodoRanking) State(taskID int64) todo.State {
	e, _ := r.Entry(taskID)
	return e.State
}

// TodoRanking ranks all tasks of a project, or of several projects in one list, by the rules of
// the todo view (docs/api.md). Lists that follow "the todo order of the tasks" sort with it:
//
//	rank, err := s.TodoRanking(ctx, q, projectID)
//	slices.SortStableFunc(groups, func(a, b Group) int { return rank.Compare(a.Task.ID, b.Task.ID) })
//	group.Next = rank.State(id) == todo.StateNext
//	group.EffectivePriority = rank.EffectivePriority(id)
//
// The order is: next, blocked, backlog, not needed, done. It covers parents too, which the todo view itself
// replaces by their subtasks.
func (s *Store) TodoRanking(ctx context.Context, q Queryer, projectIDs ...int64) (*TodoRanking, error) {
	// Priorities are inherited across projects, so load the projects and every project they are
	// connected to through dependencies.
	in, args := In(projectIDs)
	projects, err := queryIDs(ctx, q, `
		WITH RECURSIVE
		pairs(a, b) AS (
			SELECT t.project_id, b.project_id FROM task_dependencies d
			JOIN tasks t ON t.id = d.task_id JOIN tasks b ON b.id = d.blocked_by_id
			WHERE t.project_id <> b.project_id
		),
		connected(id) AS (
			SELECT id FROM projects WHERE id IN (`+in+`)
			UNION SELECT p.b FROM connected c JOIN pairs p ON p.a = c.id
			UNION SELECT p.a FROM connected c JOIN pairs p ON p.b = c.id
		)
		SELECT id FROM connected ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	tasks, err := s.todoTasks(ctx, q, projects)
	if err != nil {
		return nil, err
	}
	in, args = In(projects)
	deps, err := queryDependencies(ctx, q, `WHERE t.project_id IN (`+in+`)`, args...)
	if err != nil {
		return nil, err
	}
	ranked := make([]todo.Dependency, len(deps))
	for i, d := range deps {
		ranked[i] = todo.Dependency{BlockerID: d.From, BlockedID: d.To}
	}
	waits, err := todoDecisions(ctx, q, projects)
	if err != nil {
		return nil, err
	}
	return &TodoRanking{todo.RankProjects(projectIDs, tasks, ranked, waits...)}, nil
}

// todoDecisions returns which tasks of the projects wait for an open decision.
func todoDecisions(ctx context.Context, q Queryer, projectIDs []int64) ([]todo.DecisionWait, error) {
	in, args := In(projectIDs)
	rows, err := q.QueryContext(ctx, `
		SELECT od.task_id, d.id, h.id, coalesce(h.parent_id, 0)
		FROM `+onDecisionsSQL+` od JOIN tasks t ON t.id = od.task_id
		JOIN decisions d ON d.id = od.decision_id JOIN tasks h ON h.id = d.task_id
		WHERE d.state = 'open' AND h.id NOT IN `+notNeededSQL+` AND t.project_id IN (`+in+`) ORDER BY od.task_id, d.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var waits []todo.DecisionWait
	for rows.Next() {
		var w todo.DecisionWait
		if err := rows.Scan(&w.TaskID, &w.DecisionID, &w.HolderID, &w.HolderParentID); err != nil {
			return nil, err
		}
		waits = append(waits, w)
	}
	return waits, rows.Err()
}

func (s *Store) todoTasks(ctx context.Context, q Queryer, projectIDs []int64) ([]todo.Task, error) {
	in, args := In(projectIDs)
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.project_id, coalesce(t.parent_id, 0), s.category,
		       (SELECT group_concat(user_id) FROM (SELECT user_id FROM task_assignees WHERE task_id = t.id ORDER BY position, user_id)),
		       t.priority, coalesce(t.due_date, ''), t.created_at, t.completed_at, t.id IN `+notNeededSQL+`
		FROM tasks t JOIN statuses s ON s.id = t.status_id
		WHERE t.project_id IN (`+in+`) ORDER BY t.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []todo.Task
	for rows.Next() {
		var (
			t         todo.Task
			created   Time
			completed *Time
			assignees *string
		)
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.ParentID, &t.Category, &assignees,
			&t.Priority, &t.DueDate, &created, &completed, &t.NotNeeded); err != nil {
			return nil, err
		}
		t.CreatedAt = created.Time
		t.AssigneeIDs = splitIDs(assignees)
		if completed != nil {
			t.CompletedAt = completed.Time
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

// DependencyEdge is a dependency as the graph and the timeline send it: From blocks To.
type DependencyEdge struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// queryDependencies reads dependencies. The tail may use the aliases d (task_dependencies),
// t and ts (the blocked task and its status), b and bs (the blocker and its status).
func queryDependencies(ctx context.Context, q Queryer, tail string, args ...any) ([]DependencyEdge, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT d.blocked_by_id, d.task_id FROM task_dependencies d
		JOIN tasks t ON t.id = d.task_id JOIN statuses ts ON ts.id = t.status_id
		JOIN tasks b ON b.id = d.blocked_by_id JOIN statuses bs ON bs.id = b.status_id
		`+tail+` ORDER BY d.blocked_by_id, d.task_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	edges := []DependencyEdge{}
	for rows.Next() {
		var e DependencyEdge
		if err := rows.Scan(&e.From, &e.To); err != nil {
			return nil, err
		}
		edges = append(edges, e)
	}
	return edges, rows.Err()
}

// TaskSummariesFor returns the summaries of the given tasks by id, those of projects the
// viewer is not a member of marked as Restricted.
func (s *Store) TaskSummariesFor(ctx context.Context, q Queryer, viewerID int64, ids []int64) (map[int64]*TaskSummary, error) {
	in, args := In(ids)
	list, err := s.TaskSummaries(ctx, q, `WHERE t.id IN (`+in+`)`, args...)
	if err != nil {
		return nil, err
	}
	if err := s.RestrictTaskSummaries(ctx, q, viewerID, list); err != nil {
		return nil, err
	}
	out := make(map[int64]*TaskSummary, len(list))
	for i := range list {
		out[list[i].ID] = &list[i]
	}
	return out, nil
}

// Graph is what the dependency view shows.
type Graph struct {
	Nodes     []TaskSummary    `json:"nodes"`
	Edges     []DependencyEdge `json:"edges"`
	Decisions []GraphDecision  `json:"decisions"`
}

// GraphDecision is a decision that tasks depend on, with what hangs on each of its options.
type GraphDecision struct {
	ID       int64   `json:"id"`
	Question *string `json:"question"` // nil where the viewer may not see its task
	State    string  `json:"state"`
	// Task is the one the decision is on; it is among the nodes only if it has dependencies itself.
	Task    TaskSummary   `json:"task"`
	Parent  *TaskSummary  `json:"parent"`
	Options []GraphOption `json:"options"`  // all of them, by position
	TaskIDs []int64       `json:"task_ids"` // the nodes that wait for it, whatever is chosen, never nil
}

// GraphOption is a branch of a GraphDecision.
type GraphOption struct {
	ID      int64   `json:"id"`
	Title   *string `json:"title"` // nil like the question
	Chosen  bool    `json:"chosen"`
	TaskIDs []int64 `json:"task_ids"` // the nodes that depend on it, never nil
}

// DependencyGraph returns the dependencies the projects' tasks take part in, on either end,
// and the tasks at their ends (by id; restricted where the viewer may not see them), and the
// decisions tasks depend on. Without includeDone, dependencies with a done task on an end are left
// out; a decision stays, decided or not, as long as a task that is not done depends on it.
func (s *Store) DependencyGraph(ctx context.Context, q Queryer, projectIDs []int64, viewerID int64, includeDone bool) (*Graph, error) {
	here, hereArgs := In(projectIDs)
	found, err := queryDependencies(ctx, q, `
		WHERE (t.project_id IN (`+here+`) OR b.project_id IN (`+here+`)) AND (? OR (ts.category <> 'done' AND bs.category <> 'done'))`,
		append(slices.Concat(hereArgs, hereArgs), includeDone)...)
	if err != nil {
		return nil, err
	}
	onDecisions, onOptions, decisions, err := s.graphDecisions(ctx, q, here, hereArgs, includeDone)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, e := range found {
		ids = append(ids, e.From, e.To)
	}
	for _, on := range []map[int64][]int64{onOptions, onDecisions} {
		for _, tasks := range on {
			ids = append(ids, tasks...)
		}
	}
	in, args := In(uniqueIDs(ids))
	out := &Graph{Decisions: []GraphDecision{}}
	if out.Nodes, err = s.TaskSummaries(ctx, q, `WHERE t.id IN (`+in+`) ORDER BY t.id`, args...); err != nil {
		return nil, err
	}
	if err := s.RestrictTaskSummaries(ctx, q, viewerID, out.Nodes); err != nil {
		return nil, err
	}
	out.Edges = edgesAmong(out.Nodes, found)
	if len(decisions) == 0 {
		return out, nil
	}

	list, err := s.DecisionsByID(ctx, q, decisions)
	if err != nil {
		return nil, err
	}
	var holders, parents []int64
	for _, d := range list {
		holders = append(holders, d.TaskID)
	}
	tasks, err := s.TaskSummariesFor(ctx, q, viewerID, holders)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		if t.ParentID != nil {
			parents = append(parents, *t.ParentID)
		}
	}
	tops, err := s.TaskSummariesFor(ctx, q, viewerID, parents)
	if err != nil {
		return nil, err
	}
	for _, id := range decisions {
		d := list[id]
		if d == nil || tasks[d.TaskID] == nil {
			continue
		}
		task := tasks[d.TaskID]
		g := GraphDecision{ID: id, State: d.State, Task: *task, Options: []GraphOption{}, TaskIDs: append([]int64{}, onDecisions[id]...)}
		if task.ParentID != nil && !task.Restricted {
			g.Parent = tops[*task.ParentID]
		}
		if !task.Restricted {
			g.Question = &d.Question
		}
		for i := range d.Options {
			o := &d.Options[i]
			branch := GraphOption{ID: o.ID, Chosen: d.ChosenOptionID != nil && *d.ChosenOptionID == o.ID, TaskIDs: []int64{}}
			branch.TaskIDs = append(branch.TaskIDs, onOptions[o.ID]...)
			if !task.Restricted {
				branch.Title = &o.Title
			}
			g.Options = append(g.Options, branch)
		}
		out.Decisions = append(out.Decisions, g)
	}
	return out, nil
}

// graphDecisions returns the tasks that depend on decisions as a whole, by decision, and those that
// depend on options, by option, where they or the decision belong to one of the projects, and the ids
// of the decisions.
func (s *Store) graphDecisions(ctx context.Context, q Queryer, here string, hereArgs []any, includeDone bool) (onDecisions, onOptions map[int64][]int64, decisions []int64, err error) {
	rows, err := q.QueryContext(ctx, `
		SELECT od.option_id, od.task_id, d.id FROM (
			SELECT od.task_id, od.option_id, o.decision_id FROM task_option_dependencies od JOIN decision_options o ON o.id = od.option_id
			UNION ALL SELECT task_id, 0, decision_id FROM task_decision_dependencies) od
		JOIN tasks t ON t.id = od.task_id JOIN statuses ts ON ts.id = t.status_id
		JOIN decisions d ON d.id = od.decision_id JOIN tasks h ON h.id = d.task_id
		WHERE (t.project_id IN (`+here+`) OR h.project_id IN (`+here+`)) AND (? OR ts.category <> 'done')
		ORDER BY d.id, od.option_id, od.task_id`, append(slices.Concat(hereArgs, hereArgs), includeDone)...)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()
	onDecisions, onOptions = map[int64][]int64{}, map[int64][]int64{}
	for rows.Next() {
		var option, task, decision int64
		if err := rows.Scan(&option, &task, &decision); err != nil {
			return nil, nil, nil, err
		}
		if option == 0 {
			onDecisions[decision] = append(onDecisions[decision], task)
		} else {
			onOptions[option] = append(onOptions[option], task)
		}
		decisions = append(decisions, decision)
	}
	return onDecisions, onOptions, uniqueIDs(decisions), rows.Err()
}

// Timeline returns all tasks of the projects, project by project (by name) in board order, each
// followed by its subtasks, and the dependencies among them. Without includeDone, done tasks are left out, except a done
// parent that still has open subtasks, and so are subtasks of a done one that are not needed.
func (s *Store) Timeline(ctx context.Context, q Queryer, projectIDs []int64, includeDone bool) ([]TaskSummary, []DependencyEdge, error) {
	in, args := In(projectIDs)
	tasks, err := s.TaskSummaries(ctx, q, `
		LEFT JOIN tasks top ON top.id = coalesce(t.parent_id, t.id)
		LEFT JOIN statuses tops ON tops.id = top.status_id
		WHERE t.project_id IN (`+in+`) AND (? OR (s.category <> 'done' AND NOT (tops.category = 'done' AND t.id IN `+notNeededSQL+`)) OR EXISTS (
			SELECT 1 FROM tasks c JOIN statuses cs ON cs.id = c.status_id
			WHERE c.parent_id = t.id AND cs.category <> 'done' AND c.id NOT IN `+notNeededSQL+`))
		ORDER BY p.name COLLATE NOCASE, p.id, tops.position, tops.id, top.position, top.id, t.parent_id IS NOT NULL, t.position, t.id`,
		append(slices.Clone(args), includeDone)...)
	if err != nil {
		return nil, nil, err
	}
	// Name the projects on one end only (edgesAmong drops edges that leave them): with both ends named,
	// SQLite pairs every task of a project with every other before it looks at the dependencies.
	found, err := queryDependencies(ctx, q, `WHERE t.project_id IN (`+in+`)`, args...)
	if err != nil {
		return nil, nil, err
	}
	return tasks, edgesAmong(tasks, found), nil
}

// edgesAmong keeps the edges with both ends in tasks.
func edgesAmong(tasks []TaskSummary, edges []DependencyEdge) []DependencyEdge {
	have := make(map[int64]bool, len(tasks))
	for i := range tasks {
		have[tasks[i].ID] = true
	}
	out := []DependencyEdge{}
	for _, e := range edges {
		if have[e.From] && have[e.To] {
			out = append(out, e)
		}
	}
	return out
}
