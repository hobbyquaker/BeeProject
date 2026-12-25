package store

import (
	"context"
	"encoding/json"
)

// The activity kinds of the contract.
const (
	ActTaskCreated         = "task_created"
	ActTitleChanged        = "title_changed"
	ActDescriptionChanged  = "description_changed"
	ActStatusChanged       = "status_changed"
	ActPriorityChanged     = "priority_changed"
	ActAssigneeChanged     = "assignee_changed"
	ActPlannedStartChanged = "planned_start_changed"
	ActDueDateChanged      = "due_date_changed"
	ActRepeatChanged       = "repeat_changed"
	ActLabelAdded          = "label_added"
	ActLabelRemoved        = "label_removed"
	ActParentChanged       = "parent_changed"
	ActDependencyAdded     = "dependency_added"
	ActDependencyRemoved   = "dependency_removed"
	ActSubtaskAdded        = "subtask_added"

	ActOptionDependencyAdded   = "option_dependency_added"
	ActOptionDependencyRemoved = "option_dependency_removed"

	ActDecisionDependencyAdded   = "decision_dependency_added"
	ActDecisionDependencyRemoved = "decision_dependency_removed"

	ActAttachmentAdded     = "attachment_added"
	ActAttachmentRemoved   = "attachment_removed"
	ActCommentAdded        = "comment_added"
	ActShoppingItemAdded   = "shopping_item_added"
	ActShoppingItemChanged = "shopping_item_changed"
	ActShoppingItemRemoved = "shopping_item_removed"
	ActDecisionAdded       = "decision_added"
	ActDecisionDecided     = "decision_decided"
	ActDecisionReopened    = "decision_reopened"
	ActDecisionRemoved     = "decision_removed"
	ActCommissionAdded     = "commission_added"
	ActCommissionChanged   = "commission_changed"
	ActCommissionMoved     = "commission_moved"
	ActCommissionRemoved   = "commission_removed"
)

// Change is the usual activity data: human-readable values before and after ("Ready" → "Done",
// a user's name, a date; nil for "nothing").
type Change struct {
	From any `json:"from"`
	To   any `json:"to"`
}

// AddActivity writes one row of a task's activity log. data becomes the JSON object in the
// Activity's "data" (a Change, a map or a small struct; nil means {}). It must carry readable
// values (names, refs, titles), not ids, so the UI renders it without lookups. Call it in the
// transaction of the change it describes.
//
// Nothing else is needed for watching: a row written through a *Tx is told to the task's watchers
// when the transaction commits, and creating, assigning and commenting make people watch (watch.go).
func (s *Store) AddActivity(ctx context.Context, q Queryer, taskID, actorID int64, kind string, data any) error {
	raw := []byte("{}")
	if data != nil {
		var err error
		if raw, err = json.Marshal(data); err != nil {
			return err
		}
	}
	if IsViaAssistant(ctx) {
		raw = markViaAssistant(raw) // a proposal of the assistant, applied by the actor (assistant.go)
	}
	res, err := q.ExecContext(ctx, `INSERT INTO activity (id, task_id, actor_id, kind, data, created_at) VALUES (`+newID("activity")+`, ?, ?, ?, ?, ?)`,
		taskID, actorID, kind, string(raw), Now())
	if err != nil {
		return err
	}
	if tx, ok := q.(*Tx); ok {
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		tx.watch.activities = append(tx.watch.activities, txActivity{ID: id, TaskID: taskID, ActorID: actorID, Kind: kind, Data: raw})
	}
	return nil
}
