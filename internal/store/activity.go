package store

import (
	"context"
	"encoding/json"
)

// Activity is one row of a task's activity log as the contract sends it. Data holds the
// readable values the writer passed to AddActivity (see docs/api.md for the shape per kind).
type Activity struct {
	ID        int64           `json:"id"`
	TaskID    int64           `json:"task_id"`
	Actor     *User           `json:"actor"`
	Kind      string          `json:"kind"`
	Data      json.RawMessage `json:"data"`
	CreatedAt Time            `json:"created_at"`
}

// TaskActivity returns the activity log of a task, oldest first. Never nil.
func (s *Store) TaskActivity(ctx context.Context, q Queryer, taskID int64) ([]Activity, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT a.id, a.task_id, a.kind, a.data, a.created_at, u.id, u.name, u.email, u.avatar_url
		FROM activity a LEFT JOIN users u ON u.id = a.actor_id
		WHERE a.task_id = ? ORDER BY a.id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Activity{}
	for rows.Next() {
		var a Activity
		var actor nullableUser
		var data string
		dest := append([]any{&a.ID, &a.TaskID, &a.Kind, &data, &a.CreatedAt}, actor.dest()...)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		a.Actor = actor.user()
		a.Data = json.RawMessage(data)
		if !json.Valid(a.Data) {
			a.Data = json.RawMessage(`{}`)
		}
		list = append(list, a)
	}
	return list, rows.Err()
}
