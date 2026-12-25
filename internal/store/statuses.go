package store

import (
	"context"
	"errors"
	"slices"
)

// Status is a column of the board.
type Status struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	Position  int    `json:"position"`
	Color     string `json:"color"`
}

// What can be wrong with a change to the statuses of a project.
var (
	ErrLastDoneStatus = errors.New("the project needs at least one status of category done")
	ErrMoveToRequired = errors.New("tasks use the status; name the status they move to")
	ErrMoveToInvalid  = errors.New("must be another status of the same project")
	ErrStatusOrder    = errors.New("must list every status of the project exactly once")
)

// Statuses returns the statuses of a project in board order.
func (s *Store) Statuses(ctx context.Context, q Queryer, projectID int64) ([]Status, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, project_id, name, category, position, color FROM statuses WHERE project_id = ? ORDER BY position, id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Status{}
	for rows.Next() {
		var st Status
		if err := rows.Scan(&st.ID, &st.ProjectID, &st.Name, &st.Category, &st.Position, &st.Color); err != nil {
			return nil, err
		}
		list = append(list, st)
	}
	return list, rows.Err()
}

// Status returns one status, or ErrNotFound.
func (s *Store) Status(ctx context.Context, q Queryer, id int64) (*Status, error) {
	var st Status
	err := q.QueryRowContext(ctx, `SELECT id, project_id, name, category, position, color FROM statuses WHERE id = ?`, id).
		Scan(&st.ID, &st.ProjectID, &st.Name, &st.Category, &st.Position, &st.Color)
	if err != nil {
		return nil, notFound(err)
	}
	return &st, nil
}

// CreateStatus appends a status to the board.
func (s *Store) CreateStatus(ctx context.Context, projectID, actorID int64, name, category, color string) (*Status, error) {
	st := Status{ProjectID: projectID, Name: name, Category: category, Color: color}
	err := s.Tx(ctx, func(tx *Tx) error {
		err := tx.QueryRowContext(ctx, `
			INSERT INTO statuses (project_id, name, category, color, position)
			VALUES (?1, ?2, ?3, ?4, (SELECT coalesce(max(position) + 1, 0) FROM statuses WHERE project_id = ?1))
			RETURNING id, position`, projectID, name, category, color).Scan(&st.ID, &st.Position)
		if err != nil {
			return err
		}
		// The project's first active status is where tasks that are partly done belong.
		changed, err := s.followAllSubtasks(ctx, tx, actorID, projectID, columnChange{})
		if err != nil {
			return err
		}
		tx.AfterCommit(func() {
			s.PublishProjectUpdated(projectID, actorID)
			s.PublishTaskUpdated(ctx, actorID, changed...)
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// UpdateStatus changes name, category and colour (nil: unchanged) and returns the status. A new
// category applies to the tasks in the status as if they had been moved: their started_at and
// completed_at follow, see applyCategory. Tasks with subtasks follow those. ErrLastDoneStatus if no done status would be left.
func (s *Store) UpdateStatus(ctx context.Context, id, actorID int64, name, category, color *string) (*Status, error) {
	set := assignments{}
	if name != nil {
		set.add("name", *name)
	}
	if category != nil {
		set.add("category", *category)
	}
	if color != nil {
		set.add("color", *color)
	}
	if set.empty() {
		return s.Status(ctx, s.db, id)
	}
	var st *Status
	err := s.Tx(ctx, func(tx *Tx) error {
		old, err := s.Status(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := set.update(ctx, tx, "statuses", id); err != nil {
			return err
		}
		if st, err = s.Status(ctx, tx, id); err != nil {
			return err
		}
		var changed []int64
		if st.Category != old.Category {
			if err := checkDoneStatus(ctx, tx, st.ProjectID); err != nil {
				return err
			}
			tasks, err := queryIDs(ctx, tx, `SELECT id FROM tasks t WHERE status_id = ?
				AND NOT EXISTS (SELECT 1 FROM tasks c WHERE c.parent_id = t.id) ORDER BY id`, id)
			if err != nil {
				return err
			}
			if changed, err = s.applyCategory(ctx, tx, actorID, tasks, old.Category, st.Category); err != nil {
				return err
			}
			more, err := s.followAllSubtasks(ctx, tx, actorID, st.ProjectID, columnChange{Was: old})
			if err != nil {
				return err
			}
			changed = append(changed, more...)
		}
		tx.AfterCommit(func() {
			s.PublishProjectUpdated(st.ProjectID, actorID)
			s.PublishTaskUpdated(ctx, actorID, changed...)
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return st, nil
}

// OrderStatuses puts the statuses of a project in the given order, which must name each of
// them once (ErrStatusOrder), and returns them. Tasks with subtasks may get another status by it:
// which column is the first of its kind, or the furthest to the left, has changed.
func (s *Store) OrderStatuses(ctx context.Context, projectID, actorID int64, ids []int64) ([]Status, error) {
	var list []Status
	err := s.Tx(ctx, func(tx *Tx) error {
		have, err := queryIDs(ctx, tx, `SELECT id FROM statuses WHERE project_id = ? ORDER BY id`, projectID)
		if err != nil {
			return err
		}
		if want := slices.Sorted(slices.Values(ids)); !slices.Equal(have, want) {
			return ErrStatusOrder
		}
		if err := setStatusPositions(ctx, tx, ids); err != nil {
			return err
		}
		changed, err := s.followAllSubtasks(ctx, tx, actorID, projectID, columnChange{})
		if err != nil {
			return err
		}
		tx.AfterCommit(func() {
			s.PublishProjectUpdated(projectID, actorID)
			s.PublishTaskUpdated(ctx, actorID, changed...)
		})
		list, err = s.Statuses(ctx, tx, projectID)
		return err
	})
	return list, err
}

// DeleteStatus deletes a status. Its tasks move to the status moveTo (0: none given), top-level
// tasks to the end of that column in their old order, subtasks keep their place in the parent, and
// tasks with subtasks go where those lead them.
// Errors: ErrMoveToRequired, ErrMoveToInvalid, ErrLastDoneStatus.
func (s *Store) DeleteStatus(ctx context.Context, id, actorID, moveTo int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		st, err := s.Status(ctx, tx, id)
		if err != nil {
			return err
		}
		var target *Status
		if moveTo != 0 {
			target, err = s.Status(ctx, tx, moveTo)
			if errors.Is(err, ErrNotFound) || err == nil && (target.ID == id || target.ProjectID != st.ProjectID) {
				return ErrMoveToInvalid
			}
			if err != nil {
				return err
			}
		}
		tasks, err := queryIDs(ctx, tx, `SELECT id FROM tasks WHERE status_id = ? ORDER BY position, id`, id)
		if err != nil {
			return err
		}
		var changed []int64
		if len(tasks) > 0 {
			if target == nil {
				return ErrMoveToRequired
			}
			parents, err := queryIDs(ctx, tx, `SELECT DISTINCT c.parent_id FROM tasks c JOIN tasks t ON t.id = c.parent_id WHERE t.status_id = ?`, id)
			if err != nil {
				return err
			}
			tasks = slices.DeleteFunc(tasks, func(t int64) bool { return slices.Contains(parents, t) })
			if changed, err = s.moveTasksToStatus(ctx, tx, actorID, tasks, st, target); err != nil {
				return err
			}
			more, err := s.followAllSubtasks(ctx, tx, actorID, st.ProjectID, columnChange{Gone: id})
			if err != nil {
				return err
			}
			changed = append(changed, more...)
		}
		if err := execOne(ctx, tx, `DELETE FROM statuses WHERE id = ?`, id); err != nil {
			return err
		}
		if err := checkDoneStatus(ctx, tx, st.ProjectID); err != nil {
			return err
		}
		rest, err := queryIDs(ctx, tx, `SELECT id FROM statuses WHERE project_id = ? ORDER BY position, id`, st.ProjectID)
		if err != nil {
			return err
		}
		tx.AfterCommit(func() {
			s.PublishProjectUpdated(st.ProjectID, actorID)
			s.PublishTaskUpdated(ctx, actorID, changed...)
		})
		return setStatusPositions(ctx, tx, rest)
	})
}

// moveTasksToStatus moves the tasks (in this order) and logs it. It returns the ids of all
// tasks whose summary changed.
func (s *Store) moveTasksToStatus(ctx context.Context, tx *Tx, actorID int64, tasks []int64, from, to *Status) ([]int64, error) {
	var end float64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(position), 0) FROM tasks WHERE status_id = ? AND parent_id IS NULL`, to.ID).Scan(&end); err != nil {
		return nil, err
	}
	now := Now()
	for i, id := range tasks {
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks SET status_id = ?, updated_at = ?,
				position = CASE WHEN parent_id IS NULL THEN ? ELSE position END
			WHERE id = ?`, to.ID, now, end+float64(i+1)*1024, id); err != nil {
			return nil, err
		}
		if err := s.AddActivity(ctx, tx, id, actorID, ActStatusChanged, Change{From: from.Name, To: to.Name}); err != nil {
			return nil, err
		}
	}
	return s.applyCategory(ctx, tx, actorID, tasks, from.Category, to.Category)
}

// applyCategory brings tasks in line after their status category changed from one to another
// (the new one is already in the database): started_at and completed_at by the rules of
// docs/api.md (Tasks), and the "unblocked" notifications when they became done. It returns the
// ids of all tasks whose summary changed: these, and their parents and the tasks they block if
// "done" changed.
func (s *Store) applyCategory(ctx context.Context, tx *Tx, actorID int64, tasks []int64, from, to string) ([]int64, error) {
	if len(tasks) == 0 || from == to {
		return tasks, nil
	}
	ph, args := In(tasks)
	now := Now()
	var err error
	switch to {
	case CategoryDone:
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET completed_at = ?, started_at = coalesce(started_at, ?) WHERE id IN (`+ph+`)`,
			append([]any{now, now}, args...)...)
	case CategoryActive:
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET completed_at = NULL, started_at = coalesce(started_at, ?) WHERE id IN (`+ph+`)`,
			append([]any{now}, args...)...)
	default:
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET completed_at = NULL, started_at = NULL WHERE id IN (`+ph+`)`, args...)
	}
	if err != nil {
		return nil, err
	}
	if (from == CategoryDone) == (to == CategoryDone) {
		return tasks, nil
	}
	for _, id := range tasks {
		tx.repeats = append(tx.repeats, txRepeat{id, actorID})
	}
	parents, err := queryIDs(ctx, tx, `SELECT DISTINCT parent_id FROM tasks WHERE parent_id IS NOT NULL AND id IN (`+ph+`) ORDER BY parent_id`, args...)
	if err != nil {
		return nil, err
	}
	// A task that is not needed blocks nothing, so it frees nothing either.
	blocked, err := queryIDs(ctx, tx, `
		SELECT DISTINCT task_id FROM task_dependencies
		WHERE blocked_by_id IN (`+ph+`) AND blocked_by_id NOT IN `+notNeededSQL+` ORDER BY task_id`, args...)
	if err != nil {
		return nil, err
	}
	if to == CategoryDone {
		if err := s.notifyNowUnblocked(ctx, tx, actorID, blocked); err != nil {
			return nil, err
		}
	}
	return slices.Concat(tasks, parents, blocked), nil
}

// notifyNowUnblocked notifies the assignees of those of the tasks, all blocked (or not needed) until
// now, that are open, needed and wait for nothing any more.
func (s *Store) notifyNowUnblocked(ctx context.Context, tx *Tx, actorID int64, wereBlocked []int64) error {
	summaries, err := s.TaskSummariesByID(ctx, tx, wereBlocked)
	if err != nil {
		return err
	}
	for _, id := range wereBlocked {
		if t := summaries[id]; t != nil && !t.Blocked && t.NotNeeded == nil && !t.IsDone() {
			for _, u := range t.Assignees {
				if err := s.Notify(ctx, tx, u.ID, NotifyUnblocked, id, actorID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func setStatusPositions(ctx context.Context, q Queryer, ids []int64) error {
	for i, id := range ids {
		if _, err := q.ExecContext(ctx, `UPDATE statuses SET position = ? WHERE id = ?`, i, id); err != nil {
			return err
		}
	}
	return nil
}

func checkDoneStatus(ctx context.Context, q Queryer, projectID int64) error {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM statuses WHERE project_id = ? AND category = 'done'`, projectID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrLastDoneStatus
	}
	return nil
}
