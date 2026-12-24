package store

import (
	"context"
	"slices"

	"github.com/hobbyquaker/BeeProject/internal/events"
)

// notificationVisible keeps notifications about projects the recipient has left out of sight:
// they carry the task's summary.
const notificationVisible = ` EXISTS (SELECT 1 FROM tasks nt JOIN project_members nm ON nm.project_id = nt.project_id
	WHERE nt.id = n.task_id AND nm.user_id = n.user_id) `

// UserNotifications returns the user's latest notifications, newest first.
func (s *Store) UserNotifications(ctx context.Context, q Queryer, userID int64, unreadOnly bool, limit int) ([]Notification, error) {
	tail := `WHERE n.user_id = ? AND` + notificationVisible
	if unreadOnly {
		tail += `AND n.read_at IS NULL `
	}
	return s.Notifications(ctx, q, tail+`ORDER BY n.id DESC LIMIT ?`, userID, limit)
}

// UnreadNotificationCount counts all unread notifications of the user.
func (s *Store) UnreadNotificationCount(ctx context.Context, q Queryer, userID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(*) FROM notifications n WHERE n.user_id = ? AND n.read_at IS NULL AND`+notificationVisible,
		userID).Scan(&n)
	return n, err
}

// MarkNotificationRead marks one of the user's notifications as read and tells the user's open
// sessions. ErrNotFound if it does not exist or belongs to someone else; reading it twice is fine.
func (s *Store) MarkNotificationRead(ctx context.Context, id, userID int64) error {
	read, err := s.markRead(ctx, userID, ` AND id = ?`, id)
	if err != nil || read > 0 {
		return err
	}
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notifications WHERE id = ? AND user_id = ?)`, id, userID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return nil
}

// MarkAllNotificationsRead marks everything the user has as read and tells the user's open sessions.
func (s *Store) MarkAllNotificationsRead(ctx context.Context, userID int64) error {
	_, err := s.markRead(ctx, userID, "")
	return err
}

// markRead marks the user's unread notifications that match the condition as read, sends those it
// changed as notification.read, and returns their number.
func (s *Store) markRead(ctx context.Context, userID int64, and string, args ...any) (int, error) {
	ids, err := queryIDs(ctx, s.db, `UPDATE notifications SET read_at = ? WHERE user_id = ? AND read_at IS NULL`+and+` RETURNING id`,
		append([]any{Now(), userID}, args...)...)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	slices.Sort(ids)
	s.hub.PublishToUser(userID, events.NotificationRead, map[string]any{"actor_id": userID, "ids": ids})
	return len(ids), nil
}
