package store

import (
	"context"
	"slices"
)

// The status of a task with subtasks (roadmap item 80, D-42; docs/api.md, Tasks). It is not set
// by anybody: it follows from the subtasks, and every change that touches them calls
// followSubtasks (one task) or followAllSubtasks (the columns of the project changed).

// CodeStatusFromSubtasks is the error code for setting the status of a task that has subtasks.
const CodeStatusFromSubtasks = "status_from_subtasks"

// parentStatus is the rule. columns are the project's statuses in board order, subtasks says how
// many subtasks are in each (by status id). It returns nil for a task without subtasks.
//
//   - all subtasks done: the first done status;
//   - one is active, or some are done and some not: the first active status;
//   - else the status of the least advanced subtask, the one furthest to the left.
//
// Subtasks that are not needed (needs.go) do not count, as if they were not there.
//
// A project may have no active status. A task that is partly done then stands with its least
// advanced open subtask.
func parentStatus(columns []Status, subtasks map[int64]int) *Status {
	first := func(category string) *Status {
		i := slices.IndexFunc(columns, func(c Status) bool { return c.Category == category })
		if i < 0 {
			return nil
		}
		return &columns[i]
	}
	var least *Status // the leftmost status that open subtasks are in
	begun, open := false, false
	for i := range columns {
		c := &columns[i]
		if subtasks[c.ID] == 0 {
			continue
		}
		if c.Category == CategoryDone {
			begun = true
			continue
		}
		open = true
		begun = begun || c.Category == CategoryActive
		if least == nil {
			least = c
		}
	}
	switch {
	case !open && begun:
		return first(CategoryDone)
	case begun:
		if active := first(CategoryActive); active != nil {
			return active
		}
	}
	return least
}

// statusFollowed is the activity data of a status that changed with the subtasks.
type statusFollowed struct {
	Change
	Automatic bool `json:"automatic"`
}

// columnChange is what a change to the project's statuses means for followSubtasks.
type columnChange struct {
	Gone int64   // a status about to be deleted: nothing may stand in it
	Was  *Status // a status as it was before its category changed
}

// followSubtasks brings the status of tasks in line with their subtasks after those changed.
// Ids of tasks without subtasks are ignored: a task that lost its last one keeps its status. A
// change means everything it means when somebody moves the task (statusApplied) and is logged as
// automatic, in the name of whoever changed the subtask. It returns the ids of all tasks whose
// summary changed.
func (s *Store) followSubtasks(ctx context.Context, tx *Tx, actorID int64, parentIDs ...int64) ([]int64, error) {
	return s.follow(ctx, tx, actorID, columnChange{}, uniqueIDs(parentIDs))
}

// followAllSubtasks is followSubtasks for every task of a project, after its statuses changed.
func (s *Store) followAllSubtasks(ctx context.Context, tx *Tx, actorID, projectID int64, change columnChange) ([]int64, error) {
	parents, err := queryIDs(ctx, tx, `
		SELECT t.id FROM tasks t JOIN statuses s ON s.id = t.status_id
		WHERE t.project_id = ? AND EXISTS (SELECT 1 FROM tasks c WHERE c.parent_id = t.id)
		ORDER BY s.position, t.position, t.id`, projectID)
	if err != nil {
		return nil, err
	}
	return s.follow(ctx, tx, actorID, change, parents)
}

func (s *Store) follow(ctx context.Context, tx *Tx, actorID int64, change columnChange, parentIDs []int64) ([]int64, error) {
	var touched []int64
	columns := map[int64][]Status{} // by project
	for _, id := range parentIDs {
		cur, to, err := s.followed(ctx, tx, id, change.Gone, columns)
		if err != nil {
			return nil, err
		}
		if to == nil {
			continue
		}
		from := cur.Category
		if change.Was != nil && change.Was.ID == cur.StatusID {
			from = change.Was.Category
		}
		if to.ID != cur.StatusID {
			next := *cur
			next.StatusID, next.UpdatedAt = to.ID, Now()
			if next.Position, err = s.endPosition(ctx, tx, cur.ProjectID, to.ID, nil); err != nil {
				return nil, err
			}
			if err := s.saveTaskRow(ctx, tx, &next); err != nil {
				return nil, err
			}
			if err := s.AddActivity(ctx, tx, id, actorID, ActStatusChanged, statusFollowed{Change{cur.StatusName, to.Name}, true}); err != nil {
				return nil, err
			}
			logged := &tx.watch.activities[len(tx.watch.activities)-1]
			logged.Automatic, logged.Finished = true, to.Category == CategoryDone
			touched = append(touched, id)
		}
		more, err := s.statusApplied(ctx, tx, actorID, id, from, to.Category)
		if err != nil {
			return nil, err
		}
		touched = append(touched, more...)
	}
	return touched, nil
}

// followed returns a task and the status its subtasks give it (nil: it has none). gone is a
// status that does not count any more (0: none), columns remembers the statuses by project.
func (s *Store) followed(ctx context.Context, q Queryer, taskID, gone int64, columns map[int64][]Status) (*taskRow, *Status, error) {
	cur, err := s.taskRow(ctx, q, taskID)
	if err != nil {
		return nil, nil, err
	}
	if columns[cur.ProjectID] == nil {
		all, err := s.Statuses(ctx, q, cur.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		columns[cur.ProjectID] = slices.DeleteFunc(all, func(c Status) bool { return c.ID == gone })
	}
	ids, err := queryIDs(ctx, q, `
		SELECT c.status_id FROM tasks c JOIN statuses cs ON cs.id = c.status_id
		WHERE c.parent_id = ? AND `+countedSubtaskSQL, taskID)
	if err != nil {
		return nil, nil, err
	}
	count := map[int64]int{}
	for _, id := range ids {
		count[id]++
	}
	return cur, parentStatus(columns[cur.ProjectID], count), nil
}

// hasSubtasks says whether the task has subtasks it follows: those that are not needed do not count.
func hasSubtasks(ctx context.Context, q Queryer, taskID int64) (bool, error) {
	var has bool
	err := q.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM tasks c JOIN statuses cs ON cs.id = c.status_id
		               WHERE c.parent_id = ? AND `+countedSubtaskSQL+`)`, taskID).Scan(&has)
	return has, err
}

// checkStatusIsFree refuses a status somebody chose for a task that has subtasks.
func checkStatusIsFree(ctx context.Context, q Queryer, taskID int64) error {
	has, err := hasSubtasks(ctx, q, taskID)
	if err == nil && has {
		return &TaskInvalid{Field: "status_id", Message: "follows from the subtasks of the task", Code: CodeStatusFromSubtasks}
	}
	return err
}

// newSubtaskStatus is the status of a new subtask nobody chose one for (0: the project's first
// status). That is the first one (D-44), except for the first subtask of a task: from then on the
// task follows it, so it starts where the task stands and the task does not fall back and lose its
// start. What a done task gets as its first subtask is still to do: it starts as active.
func (s *Store) newSubtaskStatus(ctx context.Context, q Queryer, parent *taskRow) (int64, error) {
	if has, err := hasSubtasks(ctx, q, parent.ID); err != nil || has {
		return 0, err
	}
	if parent.Category != CategoryDone {
		return parent.StatusID, nil
	}
	active, err := queryIDs(ctx, q, `SELECT id FROM statuses WHERE project_id = ? AND category = 'active' ORDER BY position, id LIMIT 1`, parent.ProjectID)
	if err != nil || len(active) == 0 {
		return 0, err
	}
	return active[0], nil
}

// AlignParents gives every task with subtasks the status that follows from them, and returns the
// refs of those it changed. It is for databases from before that was the rule and runs at every
// start: where everything is in line it changes nothing.
//
// Nobody did anything just now, so nobody is notified, updated_at stays, and the dates are those
// of the subtasks: a task whose last subtask was done three weeks ago was completed then. The
// history says that the status followed the subtasks, in the name of who last changed one.
func (s *Store) AlignParents(ctx context.Context) ([]string, error) {
	var refs []string
	err := s.Tx(ctx, func(tx *Tx) error {
		parents, err := queryIDs(ctx, tx, `
			SELECT t.id FROM tasks t JOIN statuses s ON s.id = t.status_id
			WHERE EXISTS (SELECT 1 FROM tasks c WHERE c.parent_id = t.id)
			ORDER BY t.project_id, s.position, t.position, t.id`)
		if err != nil {
			return err
		}
		columns := map[int64][]Status{}
		for _, id := range parents {
			cur, to, err := s.followed(ctx, tx, id, 0, columns)
			if err != nil {
				return err
			}
			if to == nil || to.ID == cur.StatusID {
				continue
			}
			position, err := s.endPosition(ctx, tx, cur.ProjectID, to.ID, nil)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET status_id = ?, position = ? WHERE id = ?`, to.ID, position, id); err != nil {
				return err
			}
			if err := alignDates(ctx, tx, id, to.Category); err != nil {
				return err
			}
			var actor int64
			if err := tx.QueryRowContext(ctx, `
				SELECT coalesce((SELECT a.actor_id FROM activity a JOIN tasks c ON c.id = a.task_id
				                 WHERE c.parent_id = t.id AND a.kind IN (?, ?) ORDER BY a.id DESC LIMIT 1), t.created_by)
				FROM tasks t WHERE t.id = ?`, ActStatusChanged, ActTaskCreated, id).Scan(&actor); err != nil {
				return err
			}
			if err := s.AddActivity(ctx, tx, id, actor, ActStatusChanged, statusFollowed{Change{cur.StatusName, to.Name}, true}); err != nil {
				return err
			}
			refs = append(refs, cur.ref())
		}
		tx.watch = txWatch{} // no news for anybody
		return nil
	})
	return refs, err
}

func alignDates(ctx context.Context, tx *Tx, taskID int64, category string) error {
	var err error
	switch category {
	case CategoryDone:
		_, err = tx.ExecContext(ctx, `
			WITH sub AS (SELECT min(started_at) AS started, max(completed_at) AS completed FROM tasks WHERE parent_id = ?1)
			UPDATE tasks SET
				completed_at = coalesce(completed_at, sub.completed, ?2),
				started_at = min(coalesce(tasks.started_at, sub.started, sub.completed, ?2), coalesce(completed_at, sub.completed, ?2))
			FROM sub WHERE id = ?1`, taskID, Now())
	case CategoryActive:
		_, err = tx.ExecContext(ctx, `
			UPDATE tasks SET completed_at = NULL,
				started_at = coalesce(started_at, (SELECT min(c.started_at) FROM tasks c WHERE c.parent_id = ?1), ?2)
			WHERE id = ?1`, taskID, Now())
	default:
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET completed_at = NULL, started_at = NULL WHERE id = ?`, taskID)
	}
	return err
}
