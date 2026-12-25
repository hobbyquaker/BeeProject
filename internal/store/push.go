package store

import (
	"context"
	"time"
)

// Notifications on the phone (roadmap item 100; docs/api.md, Notifications on the phone). The queue works
// like the one of the mails (mailqueue.go): a notification waits while push_at is NULL, one
// transaction decides what is said about it, and push_outbox holds what the push services have
// not taken yet.

// PushLifetime is how long a device gets notifications after the app was last opened there while
// signed in. It is longer than a session, so that somebody who only reads the notifications does not stop
// getting them without a word, and it ends, so that somebody who was shut out does not get them for ever.
const PushLifetime = 60 * 24 * time.Hour

// maxPushDevices per person; the one not used for the longest time gives way.
const maxPushDevices = 20

// vapidKeyName is the instance's private key for push services in instance_secrets.
const vapidKeyName = "vapid_private_key"

// PushDevice is a device with notifications as its owner sees it.
type PushDevice struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt Time   `json:"created_at"`
	SeenAt    Time   `json:"seen_at"`
}

// PushSubscription is where and how to send to a device.
type PushSubscription struct {
	ID       int64
	UserID   int64
	Endpoint string
	P256dh   []byte
	Auth     []byte
}

// VAPIDKey returns the instance's private key for push services, which make creates the first time.
func (s *Store) VAPIDKey(ctx context.Context, make func() ([]byte, error)) ([]byte, error) {
	key, err := s.InstanceSecret(ctx, vapidKeyName)
	if err != ErrNotFound {
		return key, err
	}
	if key, err = make(); err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO instance_secrets (name, value) VALUES (?, ?) ON CONFLICT DO NOTHING`, vapidKeyName, key); err != nil {
		return nil, err
	}
	return s.InstanceSecret(ctx, vapidKeyName)
}

// PushDevices returns the user's devices, the one used last first.
func (s *Store) PushDevices(ctx context.Context, q Queryer, userID int64) ([]PushDevice, error) {
	return pushDevices(ctx, q, `WHERE user_id = ? ORDER BY seen_at DESC, id DESC`, userID)
}

func pushDevices(ctx context.Context, q Queryer, tail string, args ...any) ([]PushDevice, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name, created_at, seen_at FROM push_subscriptions `+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []PushDevice{}
	for rows.Next() {
		var d PushDevice
		if err := rows.Scan(&d.ID, &d.Name, &d.CreatedAt, &d.SeenAt); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func pushDevice(ctx context.Context, q Queryer, tail string, args ...any) (*PushDevice, error) {
	list, err := pushDevices(ctx, q, tail, args...)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// AddPushDevice switches notifications on for a device. An endpoint that is known already, also as
// somebody else's, belongs to the user from now on. token is the session's.
func (s *Store) AddPushDevice(ctx context.Context, sub PushSubscription, name, token string) (*PushDevice, error) {
	var d *PushDevice
	err := s.Tx(ctx, func(tx *Tx) error {
		now := s.now()
		// Not an update: what still waits for the person before must not reach the new one.
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = ? AND user_id <> ?`, sub.Endpoint, sub.UserID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, name, session_hash, created_at, seen_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (endpoint) DO UPDATE SET p256dh = excluded.p256dh, auth = excluded.auth, name = excluded.name,
				session_hash = excluded.session_hash, seen_at = excluded.seen_at`,
			sub.UserID, sub.Endpoint, sub.P256dh, sub.Auth, name, hashToken(token), now, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE user_id = ?1 AND id NOT IN
			(SELECT id FROM push_subscriptions WHERE user_id = ?1 ORDER BY seen_at DESC, id DESC LIMIT ?2)`, sub.UserID, maxPushDevices); err != nil {
			return err
		}
		var err error
		d, err = pushDevice(ctx, tx, `WHERE endpoint = ?`, sub.Endpoint)
		return err
	})
	return d, err
}

// SeePushDevice notes that the app was opened on a device. ErrNotFound when the user has no
// notifications there (any more); if they were another person's, who did not sign out, they end.
func (s *Store) SeePushDevice(ctx context.Context, userID int64, endpoint, token string) (*PushDevice, error) {
	var d *PushDevice
	err := s.Tx(ctx, func(tx *Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = ? AND user_id <> ?`, endpoint, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE push_subscriptions SET seen_at = ?, session_hash = ? WHERE endpoint = ?`,
			s.now(), hashToken(token), endpoint); err != nil {
			return err
		}
		var err error
		if d, err = pushDevice(ctx, tx, `WHERE endpoint = ?`, endpoint); err == ErrNotFound {
			return nil // the deletion counts
		}
		return err
	})
	if err == nil && d == nil {
		err = ErrNotFound
	}
	return d, err
}

// RenewPushDevice gives one of the user's devices the new address its browser got. ErrNotFound if
// the old one is none of theirs.
func (s *Store) RenewPushDevice(ctx context.Context, old string, sub PushSubscription) (*PushDevice, error) {
	var d *PushDevice
	err := s.Tx(ctx, func(tx *Tx) error {
		found, err := pushDevice(ctx, tx, `WHERE endpoint = ? AND user_id = ?`, old, sub.UserID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = ? AND id <> ?`, sub.Endpoint, found.ID); err != nil {
			return err
		}
		d = found
		_, err = tx.ExecContext(ctx, `UPDATE push_subscriptions SET endpoint = ?, p256dh = ?, auth = ? WHERE id = ?`,
			sub.Endpoint, sub.P256dh, sub.Auth, found.ID)
		return err
	})
	return d, err
}

// RemovePushDevice ends the notifications on one of the user's devices. ErrNotFound if it is none.
func (s *Store) RemovePushDevice(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// PushSubscriptionOf returns one of the user's devices with its keys, or ErrNotFound.
func (s *Store) PushSubscriptionOf(ctx context.Context, q Queryer, userID, id int64) (*PushSubscription, error) {
	p := &PushSubscription{ID: id, UserID: userID}
	err := q.QueryRowContext(ctx, `SELECT endpoint, p256dh, auth FROM push_subscriptions WHERE id = ? AND user_id = ?`, id, userID).
		Scan(&p.Endpoint, &p.P256dh, &p.Auth)
	if err != nil {
		return nil, notFound(err)
	}
	return p, nil
}

// PushSubscriptionGone forgets a device whose push service says that it does not exist any more.
func (s *Store) PushSubscriptionGone(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id = ?`, id)
	return err
}

// TidyPush removes the devices whose time is up and what is too old to be told, and passes over
// the notifications of people without a device. All of it is cheap when there is nothing to do.
func (s *Store) TidyPush(ctx context.Context, now time.Time, tooOld time.Duration) error {
	for _, step := range []struct {
		query string
		arg   Time
	}{
		{`DELETE FROM push_subscriptions WHERE seen_at < ?`, TimeOf(now.Add(-PushLifetime))},
		{`DELETE FROM push_outbox WHERE created_at < ?`, TimeOf(now.Add(-tooOld))},
		{`UPDATE notifications SET push_at = ? WHERE push_at IS NULL AND user_id NOT IN (SELECT user_id FROM push_subscriptions)`, TimeOf(now)},
	} {
		if _, err := s.db.ExecContext(ctx, step.query, step.arg); err != nil {
			return err
		}
	}
	return nil
}

// PushWaiting returns, per user, when the oldest notification that waits for a push was created.
func (s *Store) PushWaiting(ctx context.Context, q Queryer) (map[int64]time.Time, error) {
	rows, err := q.QueryContext(ctx, `SELECT user_id, min(created_at) FROM notifications WHERE push_at IS NULL GROUP BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]time.Time{}
	for rows.Next() {
		var id int64
		var at Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at.Time
	}
	return out, rows.Err()
}

// ClosePushWindow looks at everything that waits for a push to the user, once. build gets what is
// worth one (still unread, in a project the user is in, of a kind the user wants) and returns the
// messages, each of which goes to every device of the user. It must read through q.
func (s *Store) ClosePushWindow(ctx context.Context, userID int64, now time.Time,
	build func(q Queryer, st *Settings, items []MailItem) ([]string, error)) error {
	return s.Tx(ctx, func(tx *Tx) error {
		st, err := s.UserSettings(ctx, tx, userID)
		if err != nil {
			return err
		}
		all, items, err := waitingItems(ctx, tx, userID, "push_at", st.PushKinds)
		if err != nil || len(all) == 0 {
			return err
		}
		if len(items) > 0 {
			messages, err := build(tx, st, items)
			if err != nil {
				return err
			}
			for _, m := range messages {
				// Behind what already waits for the device, because its push service did not answer.
				if _, err := tx.ExecContext(ctx, `INSERT INTO push_outbox (subscription_id, payload, next_attempt_at, created_at)
					SELECT p.id, ?1, max(?2, coalesce((SELECT max(o.next_attempt_at) FROM push_outbox o WHERE o.subscription_id = p.id), '')), ?2
					FROM push_subscriptions p WHERE p.user_id = ?3 ORDER BY p.id`, m, TimeOf(now), userID); err != nil {
					return err
				}
			}
		}
		in, args := In(all)
		_, err = tx.ExecContext(ctx, `UPDATE notifications SET push_at = ? WHERE id IN (`+in+`)`, append([]any{TimeOf(now)}, args...)...)
		return err
	})
}

// OutboxPush is a message on its way to a device.
type OutboxPush struct {
	ID       int64
	Payload  string
	Attempts int
	To       PushSubscription
}

// DuePush returns the messages whose next attempt is due, oldest first.
func (s *Store) DuePush(ctx context.Context, q Queryer, now time.Time, limit int) ([]OutboxPush, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT o.id, o.payload, o.attempts, p.id, p.user_id, p.endpoint, p.p256dh, p.auth
		FROM push_outbox o JOIN push_subscriptions p ON p.id = o.subscription_id
		WHERE o.next_attempt_at <= ? ORDER BY o.id LIMIT ?`, TimeOf(now), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []OutboxPush
	for rows.Next() {
		var o OutboxPush
		if err := rows.Scan(&o.ID, &o.Payload, &o.Attempts, &o.To.ID, &o.To.UserID, &o.To.Endpoint, &o.To.P256dh, &o.To.Auth); err != nil {
			return nil, err
		}
		list = append(list, o)
	}
	return list, rows.Err()
}

// NextPush returns when the next message is due, nil without any.
func (s *Store) NextPush(ctx context.Context, q Queryer) (*Time, error) {
	var t *Time
	err := q.QueryRowContext(ctx, `SELECT min(next_attempt_at) FROM push_outbox`).Scan(&t)
	return t, err
}

// PushDone takes a message out of the queue: it was sent, or given up.
func (s *Store) PushDone(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM push_outbox WHERE id = ?`, id)
	return err
}

// PushLater notes a failed attempt and when to try again. The device's other messages wait with it.
func (s *Store) PushLater(ctx context.Context, m OutboxPush, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE push_outbox SET attempts = attempts + (id = ?1), next_attempt_at = max(next_attempt_at, ?2)
		WHERE subscription_id = ?3`, m.ID, TimeOf(at), m.To.ID)
	return err
}
