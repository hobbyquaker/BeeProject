package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// The mail queue (roadmap item 66; docs/api.md, Watching, e-mail and the summary).
//
// All of its state is in the database, so a restart loses nothing:
//
//   - A notification waits for mail while notifications.mail_at is NULL. The oldest waiting one of
//     a user starts that user's window; nothing else stores the window.
//   - Closing a window is one transaction (CloseMailWindow): it decides what goes into the mail,
//     stores the finished message in mail_outbox and marks every notification of the window, so a
//     window is closed exactly once and makes at most one mail.
//   - A summary is decided the same way (DecideMail), under the UNIQUE (user, kind, period) of
//     mail_outbox: once per period, also when there was nothing to send.
//   - Delivery (DueMail, MailSent, MailFailed) works the outbox off. A crash between the mail
//     server's "250" and MailSent sends the message again after the restart: it is the same message
//     with the same Message-ID, which is the most a queue in front of SMTP can do.

// The kinds of mail in the outbox.
const (
	MailBundle = "bundle"
	MailDigest = "digest"
)

// MailWindow is the open window of a user: the notifications that wait for mail.
type MailWindow struct {
	UserID       int64
	Start        time.Time // when the oldest waiting notification was created
	DelayMinutes int       // the user's setting
}

// MailWindows returns the open window of every user who has one.
func (s *Store) MailWindows(ctx context.Context, q Queryer) ([]MailWindow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT n.user_id, min(n.created_at), coalesce(us.email_delay_minutes, 15)
		FROM notifications n LEFT JOIN user_settings us ON us.user_id = n.user_id
		WHERE n.mail_at IS NULL GROUP BY n.user_id ORDER BY n.user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []MailWindow
	for rows.Next() {
		var w MailWindow
		var start Time
		if err := rows.Scan(&w.UserID, &start, &w.DelayMinutes); err != nil {
			return nil, err
		}
		w.Start = start.Time
		list = append(list, w)
	}
	return list, rows.Err()
}

// MailItem is a notification on its way into a mail.
type MailItem struct {
	ID        int64
	Kind      string
	TaskID    int64
	ActorID   int64  // 0: nobody
	ActorName string // "" for nobody
	CreatedAt Time
	// The activity row it is about, "" and nil if none.
	ActivityKind string
	ActivityData json.RawMessage
	// Comment is the text of the comment it is about, "" if none or deleted.
	Comment string
}

// OutboxMail is a message in the outbox.
type OutboxMail struct {
	ID        int64
	UserID    int64
	Kind      string
	Period    string
	Recipient string
	Subject   string
	Message   []byte
	Attempts  int
}

// CloseMailWindow closes the user's window: everything that waits is looked at once and never
// again. build gets what is worth a mail: still unread, in a project the user is in, of a kind
// the user wants by mail (and only if the user wants mail at all). It returns the message, or
// nil for none. It runs inside the transaction and must read through q.
func (s *Store) CloseMailWindow(ctx context.Context, userID int64, now time.Time,
	build func(q Queryer, st *Settings, items []MailItem) (*OutboxMail, error)) (queued bool, err error) {
	err = s.Tx(ctx, func(tx *Tx) error {
		st, err := s.UserSettings(ctx, tx, userID)
		if err != nil {
			return err
		}
		all, items, err := waitingItems(ctx, tx, userID, "mail_at", st.EmailKinds)
		if err != nil || len(all) == 0 {
			return err
		}
		if !st.EmailEnabled {
			items = nil
		}
		var mailID int64
		if len(items) > 0 {
			m, err := build(tx, st, items)
			if err != nil {
				return err
			}
			if m != nil {
				m.UserID, m.Kind, m.Period = userID, MailBundle, fmt.Sprintf("n%d", all[0])
				if mailID, err = s.queueMail(ctx, tx, m, now); err != nil {
					return err
				}
				queued = true
			}
		}
		in, args := In(all)
		if _, err := tx.ExecContext(ctx, `UPDATE notifications SET mail_at = ? WHERE id IN (`+in+`)`, append([]any{TimeOf(now)}, args...)...); err != nil {
			return err
		}
		if mailID != 0 {
			ids := make([]int64, len(items))
			for i := range items {
				ids[i] = items[i].ID
			}
			in, args := In(ids)
			if _, err := tx.ExecContext(ctx, `UPDATE notifications SET mail_id = ? WHERE id IN (`+in+`)`, append([]any{mailID}, args...)...); err != nil {
				return err
			}
		}
		return nil
	})
	return queued, err
}

// waitingItems returns the ids of the user's notifications that nobody has looked at for a mail (pending: the
// column mail_at) or a push (push_at), and those of them that are worth one: still unread, in a
// project the user is in, of a kind that is wanted.
func waitingItems(ctx context.Context, q Queryer, userID int64, pending string, wanted Kinds) (all []int64, items []MailItem, err error) {
	rows, err := q.QueryContext(ctx, `
		SELECT n.id, n.kind, n.task_id, coalesce(n.actor_id, 0), coalesce(a.name, ''), n.created_at,
		       n.read_at IS NOT NULL, `+notificationVisible+`, coalesce(ac.kind, ''), ac.data, coalesce(c.body, '')
		FROM notifications n LEFT JOIN users a ON a.id = n.actor_id
		LEFT JOIN activity ac ON ac.id = n.activity_id LEFT JOIN comments c ON c.id = n.comment_id
		WHERE n.user_id = ? AND n.`+pending+` IS NULL ORDER BY n.id`, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it MailItem
		var read, visible bool
		var data *string
		if err := rows.Scan(&it.ID, &it.Kind, &it.TaskID, &it.ActorID, &it.ActorName, &it.CreatedAt,
			&read, &visible, &it.ActivityKind, &data, &it.Comment); err != nil {
			return nil, nil, err
		}
		if data != nil && json.Valid([]byte(*data)) {
			it.ActivityData = json.RawMessage(*data)
		}
		all = append(all, it.ID)
		if !read && visible && wanted.Has(it.Kind) {
			items = append(items, it)
		}
	}
	return all, items, rows.Err()
}

func (s *Store) queueMail(ctx context.Context, tx *Tx, m *OutboxMail, now time.Time) (int64, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO mail_outbox (user_id, kind, period, state, recipient, subject, message, next_attempt_at, created_at)
		VALUES (?, ?, ?, 'queued', ?, ?, ?, ?, ?)`,
		m.UserID, m.Kind, m.Period, m.Recipient, m.Subject, m.Message, TimeOf(now), TimeOf(now))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DecideMail decides once what is sent to a user for a period: build returns the message, or nil
// for nothing, which is remembered too. decided is false, and build is not called, when the period
// was decided before. build runs inside the transaction and must read through q.
func (s *Store) DecideMail(ctx context.Context, userID int64, kind, period string, now time.Time,
	build func(q Queryer, st *Settings) (*OutboxMail, error)) (decided bool, err error) {
	err = s.Tx(ctx, func(tx *Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mail_outbox WHERE user_id = ? AND kind = ? AND period = ?)`,
			userID, kind, period).Scan(&exists); err != nil || exists {
			return err
		}
		st, err := s.UserSettings(ctx, tx, userID)
		if err != nil {
			return err
		}
		m, err := build(tx, st)
		if err != nil {
			return err
		}
		decided = true
		if m == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO mail_outbox (user_id, kind, period, state, created_at) VALUES (?, ?, ?, 'skipped', ?)`,
				userID, kind, period, TimeOf(now))
			return err
		}
		m.UserID, m.Kind, m.Period = userID, kind, period
		_, err = s.queueMail(ctx, tx, m, now)
		return err
	})
	return decided, err
}

// DueMail returns the queued messages whose next attempt is due, oldest first.
func (s *Store) DueMail(ctx context.Context, q Queryer, now time.Time, limit int) ([]OutboxMail, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, user_id, kind, period, recipient, subject, message, attempts FROM mail_outbox
		WHERE state = 'queued' AND next_attempt_at <= ? ORDER BY next_attempt_at, id LIMIT ?`, TimeOf(now), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []OutboxMail
	for rows.Next() {
		var m OutboxMail
		if err := rows.Scan(&m.ID, &m.UserID, &m.Kind, &m.Period, &m.Recipient, &m.Subject, &m.Message, &m.Attempts); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// MailSent records that the mail server took the message. The text is not kept.
func (s *Store) MailSent(ctx context.Context, id int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE mail_outbox SET state = 'sent', sent_at = ?, attempts = attempts + 1, message = NULL,
		next_attempt_at = NULL, last_error = NULL WHERE id = ?`, TimeOf(now), id)
	return err
}

// MailFailed records a failed attempt. retryAt is when to try again; nil gives the message up.
func (s *Store) MailFailed(ctx context.Context, id int64, retryAt *time.Time, reason string) error {
	if retryAt == nil {
		_, err := s.db.ExecContext(ctx, `UPDATE mail_outbox SET state = 'failed', attempts = attempts + 1, message = NULL,
			next_attempt_at = NULL, last_error = ? WHERE id = ?`, reason, id)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE mail_outbox SET attempts = attempts + 1, next_attempt_at = ?, last_error = ? WHERE id = ?`,
		TimeOf(*retryAt), reason, id)
	return err
}

// PurgeMail forgets the outbox rows that are done with and older than the given moment.
func (s *Store) PurgeMail(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM mail_outbox WHERE state <> 'queued' AND created_at < ?`, TimeOf(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SkipWaitingMail takes everything that waits for mail or a push out of the queue: for data that was not
// made by people at work (the demo data of `beeproject seed`).
func (s *Store) SkipWaitingMail(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE notifications SET mail_at = coalesce(mail_at, created_at), push_at = coalesce(push_at, created_at)
		WHERE mail_at IS NULL OR push_at IS NULL`)
	return err
}

// DigestSettings returns the settings of the users who want a summary.
func (s *Store) DigestSettings(ctx context.Context, q Queryer) ([]Settings, error) {
	return s.settings(ctx, q, `WHERE us.digest <> 'off' ORDER BY u.id`)
}

// LastDigest returns when the user's latest summary was made, nil if there was none.
func (s *Store) LastDigest(ctx context.Context, q Queryer, userID int64) (*Time, error) {
	var t *Time
	err := q.QueryRowContext(ctx, `SELECT max(created_at) FROM mail_outbox WHERE user_id = ? AND kind = 'digest' AND state <> 'skipped'`,
		userID).Scan(&t)
	return t, err
}

// MailTask is what a mail says about a task.
type MailTask struct {
	ID          int64
	Ref         string
	Title       string
	ParentTitle string // "" for a top-level task
	ProjectID   int64
	ProjectKey  string
	ProjectName string
}

// MailTasks returns the tasks with the given ids, by id.
func (s *Store) MailTasks(ctx context.Context, q Queryer, ids []int64) (map[int64]MailTask, error) {
	in, args := In(ids)
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, p.key, t.number, t.title, coalesce(pt.title, ''), p.id, p.name
		FROM tasks t JOIN projects p ON p.id = t.project_id LEFT JOIN tasks pt ON pt.id = t.parent_id
		WHERE t.id IN (`+in+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]MailTask{}
	for rows.Next() {
		var t MailTask
		var number int64
		if err := rows.Scan(&t.ID, &t.ProjectKey, &number, &t.Title, &t.ParentTitle, &t.ProjectID, &t.ProjectName); err != nil {
			return nil, err
		}
		t.Ref = TaskRef(t.ProjectKey, number)
		out[t.ID] = t
	}
	return out, rows.Err()
}

// TaskChanges is how many notifications a user got about a task.
type TaskChanges struct {
	TaskID int64
	Count  int
}

// NotifiedSince counts, per task, the notifications the user got after the given moment, the
// busiest task first. Tasks of projects the user has left are not counted.
func (s *Store) NotifiedSince(ctx context.Context, q Queryer, userID int64, since time.Time) ([]TaskChanges, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT n.task_id, count(*) FROM notifications n
		WHERE n.user_id = ? AND n.created_at > ? AND`+notificationVisible+`
		GROUP BY n.task_id ORDER BY count(*) DESC, max(n.id) DESC`, userID, TimeOf(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []TaskChanges
	for rows.Next() {
		var c TaskChanges
		if err := rows.Scan(&c.TaskID, &c.Count); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// OpenCounts returns how many shopping items of a project are still to buy and how many of its
// decisions are open.
func (s *Store) OpenCounts(ctx context.Context, q Queryer, projectID int64) (shopping, decisions int, err error) {
	err = q.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM shopping_items i JOIN tasks t ON t.id = i.task_id WHERE t.project_id = ?1 AND i.state = 'open'
			AND t.id NOT IN `+notNeededSQL+`),
		(SELECT count(*) FROM decisions d JOIN tasks t ON t.id = d.task_id WHERE t.project_id = ?1 AND d.state = 'open'
			AND t.id NOT IN `+notNeededSQL+`)`,
		projectID).Scan(&shopping, &decisions)
	return shopping, decisions, err
}

// InstanceSecret returns a secret the instance made for itself (migration 0006), or ErrNotFound.
func (s *Store) InstanceSecret(ctx context.Context, name string) ([]byte, error) {
	var value []byte
	err := s.db.QueryRowContext(ctx, `SELECT value FROM instance_secrets WHERE name = ?`, name).Scan(&value)
	return value, notFound(err)
}
