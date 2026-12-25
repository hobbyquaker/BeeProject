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
// The order is: next, blocked, backlog, done. It covers parents too, which the todo view itself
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
	return &TodoRanking{todo.RankProjects(projectIDs, tasks, ranked)}, nil
}

func (s *Store) todoTasks(ctx context.Context, q Queryer, projectIDs []int64) ([]todo.Task, error) {
	in, args := In(projectIDs)
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.project_id, coalesce(t.parent_id, 0), s.category,
		       (SELECT group_concat(user_id) FROM (SELECT user_id FROM task_assignees WHERE task_id = t.id ORDER BY position, user_id)),
		       t.priority, coalesce(t.due_date, ''), t.created_at, t.completed_at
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
			&t.Priority, &t.DueDate, &created, &completed); err != nil {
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

// DependencyGraph returns the dependencies the projects' tasks take part in, on either end,
// and the tasks at their ends (by id; restricted where the viewer may not see them). Without
// includeDone, dependencies with a done task on an end are left out.
func (s *Store) DependencyGraph(ctx context.Context, q Queryer, projectIDs []int64, viewerID int64, includeDone bool) ([]TaskSummary, []DependencyEdge, error) {
	here, hereArgs := In(projectIDs)
	found, err := queryDependencies(ctx, q, `
		WHERE (t.project_id IN (`+here+`) OR b.project_id IN (`+here+`)) AND (? OR (ts.category <> 'done' AND bs.category <> 'done'))`,
		append(slices.Concat(hereArgs, hereArgs), includeDone)...)
	if err != nil {
		return nil, nil, err
	}
	ids := []int64{}
	seen := map[int64]bool{}
	for _, e := range found {
		for _, id := range []int64{e.From, e.To} {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	in, args := In(ids)
	nodes, err := s.TaskSummaries(ctx, q, `WHERE t.id IN (`+in+`) ORDER BY t.id`, args...)
	if err != nil {
		return nil, nil, err
	}
	if err := s.RestrictTaskSummaries(ctx, q, viewerID, nodes); err != nil {
		return nil, nil, err
	}
	return nodes, edgesAmong(nodes, found), nil
}

// Timeline returns all tasks of the projects, project by project (by name) in board order, each
// followed by its subtasks, and the dependencies among them. Without includeDone, done tasks are left out, except a done
// parent that still has open subtasks.
func (s *Store) Timeline(ctx context.Context, q Queryer, projectIDs []int64, includeDone bool) ([]TaskSummary, []DependencyEdge, error) {
	in, args := In(projectIDs)
	tasks, err := s.TaskSummaries(ctx, q, `
		LEFT JOIN tasks top ON top.id = coalesce(t.parent_id, t.id)
		LEFT JOIN statuses tops ON tops.id = top.status_id
		WHERE t.project_id IN (`+in+`) AND (? OR s.category <> 'done' OR EXISTS (
			SELECT 1 FROM tasks c JOIN statuses cs ON cs.id = c.status_id WHERE c.parent_id = t.id AND cs.category <> 'done'))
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
