package store

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/hobbyquaker/BeeProject/internal/events"
)

// The notification kinds of the contract.
const (
	NotifyAssigned  = "assigned"
	NotifyCommented = "commented"
	NotifyUnblocked = "unblocked"
	NotifyMentioned = "mentioned"
	// NotifyChanged: a task the user watches changed. Never created through Notify: it follows from
	// the activity rows of a transaction (watch.go).
	NotifyChanged = "changed"
)

// NotificationActivity is the activity row a notification is about: for "changed" what changed,
// for the other kinds the row of the same event where there is one.
type NotificationActivity struct {
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data"`
}

// Notification as the contract sends it.
type Notification struct {
	ID        int64       `json:"id"`
	Kind      string      `json:"kind"`
	Task      TaskSummary `json:"task"`
	Actor     *User       `json:"actor"`
	Read      bool        `json:"read"`
	CreatedAt Time        `json:"created_at"`
	// Activity is nil where no activity row belongs to the notification (unblocked, a mention in
	// an edited comment, notifications from before 2026-12-23).
	Activity *NotificationActivity `json:"activity"`

	// UserID is the recipient; not part of the JSON.
	UserID int64 `json:"-"`
}

// Notify creates a notification for userID about a task and, once the transaction is
// committed, sends it to the recipient as a notification.created event.
//
// Nothing happens (and nil is returned) when the recipient is the actor, as nobody is notified
// of their own actions, or when the recipient is not a member of the task's project. actorID 0
// means "no actor" (the system).
func (s *Store) Notify(ctx context.Context, tx *Tx, userID int64, kind string, taskID, actorID int64) error {
	if userID == 0 || userID == actorID {
		return nil
	}
	if _, _, err := s.TaskRole(ctx, tx, taskID, userID); err != nil {
		if err == ErrNotFound {
			return nil
		}
		return err
	}
	if kind == NotifyCommented {
		// Who ended their watch on the task has said that its comments are not for them. What is
		// addressed to them (an assignment, a mention, "unblocked") still comes.
		var stopped bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM task_watches WHERE task_id = ? AND user_id = ? AND watching = 0)`,
			taskID, userID).Scan(&stopped); err != nil || stopped {
			return err
		}
	}
	id, err := s.insertNotification(ctx, tx, userID, kind, taskID, actorID, 0, 0)
	if err != nil {
		return err
	}
	tx.watch.notified = append(tx.watch.notified, txNotified{ID: id, UserID: userID, TaskID: taskID, Kind: kind})
	return nil
}

// insertNotification writes the row and announces it after the commit. activityID and commentID
// 0: none (yet).
func (s *Store) insertNotification(ctx context.Context, tx *Tx, userID int64, kind string, taskID, actorID, activityID, commentID int64) (int64, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO notifications (id, user_id, kind, task_id, actor_id, activity_id, comment_id, created_at) VALUES (`+newID("notifications")+`, ?, ?, ?, ?, ?, ?, ?)`,
		userID, kind, taskID, nullID(actorID), nullID(activityID), nullID(commentID), s.notifyNow())
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	tx.AfterCommit(func() { s.publishNotification(id) })
	return id, nil
}

func (s *Store) publishNotification(id int64) {
	if s.onNotification != nil {
		s.onNotification()
	}
	ctx := context.Background()
	list, err := s.Notifications(ctx, s.db, `WHERE n.id = ?`, id)
	if err != nil || len(list) == 0 {
		slog.Error("store: cannot load a notification to publish it", "id", id, "err", err)
		return
	}
	n := list[0]
	var actorID any
	if n.Actor != nil {
		actorID = n.Actor.ID
	}
	s.hub.PublishToUser(n.UserID, events.NotificationCreated, map[string]any{
		"project_id": n.Task.ProjectID, "actor_id": actorID, "notification": n,
	})
}

// Notifications is the one query shape for Notification objects. The tail (WHERE … ORDER BY …
// LIMIT …) may use the alias n (notifications), for example
//
//	st.Notifications(ctx, q, `WHERE n.user_id = ? AND n.read_at IS NULL ORDER BY n.id DESC LIMIT ?`, userID, limit)
//
// The result is never nil.
func (s *Store) Notifications(ctx context.Context, q Queryer, tail string, args ...any) ([]Notification, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT n.id, n.user_id, n.kind, n.task_id, n.read_at IS NOT NULL, n.created_at, ac.kind, ac.data,
		       a.id, a.name, a.email, a.avatar_url
		FROM notifications n LEFT JOIN users a ON a.id = n.actor_id LEFT JOIN activity ac ON ac.id = n.activity_id `+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Notification{}
	var taskIDs []int64
	for rows.Next() {
		var n Notification
		var actor nullableUser
		var actKind, actData *string
		dest := append([]any{&n.ID, &n.UserID, &n.Kind, &n.Task.ID, &n.Read, &n.CreatedAt, &actKind, &actData}, actor.dest()...)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		n.Actor = actor.user()
		if actKind != nil && actData != nil {
			n.Activity = &NotificationActivity{Kind: *actKind, Data: json.RawMessage(*actData)}
			if !json.Valid(n.Activity.Data) {
				n.Activity.Data = json.RawMessage(`{}`)
			}
		}
		list = append(list, n)
		taskIDs = append(taskIDs, n.Task.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	tasks, err := s.TaskSummariesByID(ctx, q, taskIDs)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if t := tasks[list[i].Task.ID]; t != nil {
			list[i].Task = *t
		}
	}
	return list, nil
}
