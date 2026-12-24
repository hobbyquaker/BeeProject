package store

import (
	"context"
	"log/slog"

	"github.com/hobbyquaker/BeeProject/internal/events"
)

// The Publish… helpers send the contract's SSE events (docs/api.md, Live updates) to the
// members of the project. They read committed data, so call them after the transaction:
// either once Store.Tx has returned, or from Tx.AfterCommit. They never fail the request;
// problems are logged.

// PublishTaskCreated sends task.created with the task's summary.
func (s *Store) PublishTaskCreated(ctx context.Context, actorID, taskID int64) {
	s.publishTasks(ctx, events.TaskCreated, actorID, []int64{taskID})
}

// PublishTaskUpdated sends task.updated for each of the tasks with its fresh summary. Pass
// every task whose summary changed: the task itself and those whose derived fields moved with
// it (the parent's subtask counts, the blocked flag of tasks it blocks, …). Duplicate and
// unknown ids are ignored; tasks of several projects are fine.
func (s *Store) PublishTaskUpdated(ctx context.Context, actorID int64, taskIDs ...int64) {
	s.publishTasks(ctx, events.TaskUpdated, actorID, taskIDs)
}

func (s *Store) publishTasks(ctx context.Context, eventType string, actorID int64, taskIDs []int64) {
	if len(taskIDs) == 0 || s.hub.Subscribers() == 0 {
		return
	}
	// The request's context may already be cancelled when this runs; the event should still go out.
	tasks, err := s.TaskSummariesByID(context.WithoutCancel(ctx), s.db, taskIDs)
	if err != nil {
		slog.Error("store: cannot load tasks to publish them", "type", eventType, "err", err)
		return
	}
	sent := map[int64]bool{}
	for _, id := range taskIDs {
		t := tasks[id]
		if t == nil || sent[id] {
			continue
		}
		sent[id] = true
		s.hub.PublishToProject(t.ProjectID, eventType, map[string]any{
			"project_id": t.ProjectID, "actor_id": actorID, "task": t,
		})
	}
}

// PublishTaskDeleted sends task.deleted. The task is gone, so the caller passes what it knew.
func (s *Store) PublishTaskDeleted(projectID, actorID, taskID int64, parentID *int64) {
	s.hub.PublishToProject(projectID, events.TaskDeleted, map[string]any{
		"project_id": projectID, "actor_id": actorID, "task_id": taskID, "parent_id": parentID,
	})
}

// PublishTaskDetailChanged sends task.detail_changed: comments, attachments, dependencies,
// subtasks, shopping items, decisions or commissions of the task changed, refetch it if open.
func (s *Store) PublishTaskDetailChanged(projectID, actorID, taskID int64) {
	s.hub.PublishToProject(projectID, events.TaskDetailChanged, map[string]any{
		"project_id": projectID, "actor_id": actorID, "task_id": taskID,
	})
}

// PublishProjectUpdated sends project.updated (settings, statuses, labels or members changed).
// alsoTo names users who are no longer members but must hear of it: a member who was just
// removed refetches, gets a 404 and drops the project.
func (s *Store) PublishProjectUpdated(projectID, actorID int64, alsoTo ...int64) {
	data := map[string]any{"project_id": projectID, "actor_id": actorID}
	if len(alsoTo) == 0 {
		s.hub.PublishToProject(projectID, events.ProjectUpdated, data)
		return
	}
	ids, err := s.ProjectMemberIDs(context.Background(), s.db, projectID)
	if err != nil {
		slog.Error("store: cannot look up project members", "project_id", projectID, "err", err)
	}
	s.hub.PublishToUsers(append(ids, alsoTo...), events.ProjectUpdated, data)
}

// PublishProjectDeleted sends project.deleted to the users who were its members; collect them
// with ProjectMemberIDs before deleting.
func (s *Store) PublishProjectDeleted(projectID, actorID int64, formerMemberIDs []int64) {
	s.hub.PublishToUsers(formerMemberIDs, events.ProjectDeleted, map[string]any{
		"project_id": projectID, "actor_id": actorID,
	})
}
