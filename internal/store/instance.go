package store

import (
	"context"
	"database/sql"
	"errors"
)

// InstanceCounts is how much there is in the whole instance.
type InstanceCounts struct {
	Users    int `json:"users"`
	Projects int `json:"projects"` // archived ones included
}

// InstanceCounts counts people and projects, whoever they belong to.
func (s *Store) InstanceCounts(ctx context.Context, q Queryer) (c InstanceCounts, err error) {
	err = q.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM projects)`).Scan(&c.Users, &c.Projects)
	return c, err
}

// MailQueue is how the outgoing mail is doing: nothing about who gets what.
type MailQueue struct {
	Waiting    int     `json:"waiting"`      // decided on and not taken by the mail server yet
	Failed     int     `json:"failed"`       // given up since the last one that went out
	LastSentAt *Time   `json:"last_sent_at"` // nil: none so far (or none the queue remembers)
	LastError  *string `json:"last_error"`   // why the newest of those waiting or given up did not go out
}

// MailQueue looks at the outbox. What failed before the last success is history and not counted.
func (s *Store) MailQueue(ctx context.Context, q Queryer) (*MailQueue, error) {
	var m MailQueue
	err := q.QueryRowContext(ctx, `
		WITH last AS (SELECT max(sent_at) AS at FROM mail_outbox WHERE state = 'sent')
		SELECT (SELECT count(*) FROM mail_outbox WHERE state = 'queued'),
		       (SELECT count(*) FROM mail_outbox WHERE state = 'failed' AND created_at > coalesce(last.at, '')),
		       last.at
		FROM last`).Scan(&m.Waiting, &m.Failed, &m.LastSentAt)
	if err != nil {
		return nil, err
	}
	err = q.QueryRowContext(ctx, `
		SELECT last_error FROM mail_outbox
		WHERE last_error IS NOT NULL AND (state = 'queued' OR (state = 'failed' AND created_at > coalesce(?, '')))
		ORDER BY id DESC LIMIT 1`, m.LastSentAt).Scan(&m.LastError)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return &m, err
}
