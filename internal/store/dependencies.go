package store

import (
	"context"
)

// Task dependencies (roadmap item 7). "task is blocked by blocker"; the two may be in
// different projects.

// AddTaskDependency records that the task is blocked by the blocker. Adding an edge that
// already exists changes nothing. ErrTaskDependencyCycle if the task already blocks the blocker,
// directly or through other tasks, or if the two are the same; ErrNotFound if one of them does
// not exist. Events: task.updated and task.detail_changed for both.
func (s *Store) AddTaskDependency(ctx context.Context, actorID, taskID, blockerID int64) error {
	if taskID == blockerID {
		return ErrTaskDependencyCycle
	}
	return s.Tx(ctx, func(tx *Tx) error {
		task, err := s.taskRow(ctx, tx, taskID)
		if err != nil {
			return err
		}
		blocker, err := s.taskRow(ctx, tx, blockerID)
		if err != nil {
			return err
		}
		var exists bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM task_dependencies WHERE task_id = ? AND blocked_by_id = ?)`,
			taskID, blockerID).Scan(&exists)
		if err != nil || exists {
			return err
		}
		// A cycle closes if the blocker is itself waiting for the task: walk up from the
		// blocker through everything it is blocked by.
		var cycle bool
		err = tx.QueryRowContext(ctx, `
			WITH RECURSIVE waits_for(id) AS (
				SELECT ?
				UNION
				SELECT d.blocked_by_id FROM task_dependencies d JOIN waits_for w ON d.task_id = w.id
			)
			SELECT EXISTS (SELECT 1 FROM waits_for WHERE id = ?)`, blockerID, taskID).Scan(&cycle)
		if err != nil {
			return err
		}
		if cycle {
			return ErrTaskDependencyCycle
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO task_dependencies (task_id, blocked_by_id, created_by, created_at) VALUES (?, ?, ?, ?)`,
			taskID, blockerID, actorID, Now())
		if err != nil {
			return err
		}
		return s.dependencyChanged(ctx, tx, actorID, ActDependencyAdded, task, blocker)
	})
}

// RemoveTaskDependency removes the edge "task is blocked by blocker". ErrNotFound if there is
// none. Events: task.updated and task.detail_changed for both. If that frees the task (it was
// blocked and no open blocker is left), its assignee gets the "unblocked" notification.
func (s *Store) RemoveTaskDependency(ctx context.Context, actorID, taskID, blockerID int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		task, err := s.taskRow(ctx, tx, taskID)
		if err != nil {
			return err
		}
		blocker, err := s.taskRow(ctx, tx, blockerID)
		if err != nil {
			return err
		}
		wasBlocked, err := s.blockedAmong(ctx, tx, []int64{taskID})
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM task_dependencies WHERE task_id = ? AND blocked_by_id = ?`, taskID, blockerID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err == nil {
				err = ErrNotFound
			}
			return err
		}
		if err := s.notifyNowUnblocked(ctx, tx, actorID, wasBlocked); err != nil {
			return err
		}
		return s.dependencyChanged(ctx, tx, actorID, ActDependencyRemoved, task, blocker)
	})
}

// dependencyChanged logs the change on both tasks and publishes their events. The log carries
// the reference of the other task only (no title), as the reader of one project's log need not
// be a member of the other project.
func (s *Store) dependencyChanged(ctx context.Context, tx *Tx, actorID int64, kind string, task, blocker *taskRow) error {
	if err := s.AddActivity(ctx, tx, task.ID, actorID, kind, map[string]any{"blocked_by": blocker.ref()}); err != nil {
		return err
	}
	if err := s.AddActivity(ctx, tx, blocker.ID, actorID, kind, map[string]any{"blocks": task.ref()}); err != nil {
		return err
	}
	tx.AfterCommit(func() {
		s.PublishTaskUpdated(ctx, actorID, task.ID, blocker.ID)
		s.PublishTaskDetailChanged(task.ProjectID, actorID, task.ID)
		s.PublishTaskDetailChanged(blocker.ProjectID, actorID, blocker.ID)
	})
	return nil
}

// blockedAmong returns those of the tasks that are blocked right now (an open blocker), in the
// given order. Taken before a blocker or a dependency goes away, it is what notifyNowUnblocked
// needs afterwards.
func (s *Store) blockedAmong(ctx context.Context, q Queryer, tasks []int64) ([]int64, error) {
	summaries, err := s.TaskSummariesByID(ctx, q, tasks)
	if err != nil {
		return nil, err
	}
	var blocked []int64
	for _, id := range tasks {
		if t := summaries[id]; t != nil && t.Blocked {
			blocked = append(blocked, id)
		}
	}
	return blocked, nil
}
