package store

import (
	"context"

	"github.com/hobbyquaker/BeeProject/internal/mentions"
)

// Comment as the contract sends it.
type Comment struct {
	ID        int64  `json:"id"`
	TaskID    int64  `json:"task_id"`
	Author    User   `json:"author"`
	Body      string `json:"body"`
	CreatedAt Time   `json:"created_at"`
	UpdatedAt Time   `json:"updated_at"`
	Edited    bool   `json:"edited"`

	// ProjectID is the task's project; not part of the JSON.
	ProjectID int64 `json:"-"`
}

func (s *Store) comments(ctx context.Context, q Queryer, tail string, args ...any) ([]Comment, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT c.id, c.task_id, t.project_id, u.id, u.name, u.email, u.avatar_url, c.body, c.created_at, c.updated_at, c.edited
		FROM comments c JOIN tasks t ON t.id = c.task_id JOIN users u ON u.id = c.author_id `+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Comment{}
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.TaskID, &c.ProjectID, &c.Author.ID, &c.Author.Name, &c.Author.Email, &c.Author.AvatarURL,
			&c.Body, &c.CreatedAt, &c.UpdatedAt, &c.Edited); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// Comments returns a task's comments, oldest first.
func (s *Store) Comments(ctx context.Context, q Queryer, taskID int64) ([]Comment, error) {
	return s.comments(ctx, q, `WHERE c.task_id = ? ORDER BY c.id`, taskID)
}

// Comment returns one comment, or ErrNotFound.
func (s *Store) Comment(ctx context.Context, q Queryer, id int64) (*Comment, error) {
	list, err := s.comments(ctx, q, `WHERE c.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// CreateComment adds a comment with its activity row, notifications and events. Whoever is
// mentioned gets a "mentioned" notification; the task's assignees, its creator and everyone who
// commented before get a "commented" one, unless they were already told of the mention.
func (s *Store) CreateComment(ctx context.Context, projectID, taskID, authorID int64, body string) (*Comment, error) {
	var c *Comment
	err := s.Tx(ctx, func(tx *Tx) error {
		participants, err := queryIDs(ctx, tx, `
			SELECT user_id FROM task_assignees WHERE task_id = ?1
			UNION SELECT created_by FROM tasks WHERE id = ?1
			UNION SELECT author_id FROM comments WHERE task_id = ?1`, taskID)
		if err != nil {
			return err
		}
		now := Now()
		res, err := tx.ExecContext(ctx, `INSERT INTO comments (id, task_id, author_id, body, created_at, updated_at) VALUES (`+newID("comments")+`, ?, ?, ?, ?, ?)`,
			taskID, authorID, body, now, now)
		if err != nil {
			if IsForeignKeyViolation(err) {
				return ErrNotFound // the task was deleted meanwhile
			}
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if c, err = s.Comment(ctx, tx, id); err != nil {
			return err
		}
		if err := s.AddActivity(ctx, tx, taskID, authorID, ActCommentAdded, nil); err != nil {
			return err
		}
		s.publishDetailAfterCommit(ctx, tx, projectID, taskID, authorID)
		mentioned, err := s.NotifyMentions(ctx, tx, projectID, taskID, authorID, "", body)
		if err != nil {
			return err
		}
		told := map[int64]bool{}
		for _, id := range mentioned {
			told[id] = true
		}
		for _, id := range participants {
			if told[id] {
				continue
			}
			if err := s.Notify(ctx, tx, id, NotifyCommented, taskID, authorID); err != nil {
				return err
			}
		}
		return nil
	})
	return c, err
}

// UpdateComment changes a comment's text and marks it as edited; the same text again changes
// nothing. Only people the edit newly mentions are notified.
func (s *Store) UpdateComment(ctx context.Context, id, actorID int64, body string) (*Comment, error) {
	var c *Comment
	err := s.Tx(ctx, func(tx *Tx) error {
		old, err := s.Comment(ctx, tx, id)
		if err != nil {
			return err
		}
		if old.Body == body {
			c = old
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE comments SET body = ?, edited = 1, updated_at = ? WHERE id = ?`, body, Now(), id); err != nil {
			return err
		}
		if c, err = s.Comment(ctx, tx, id); err != nil {
			return err
		}
		tx.AfterCommit(func() { s.PublishTaskDetailChanged(c.ProjectID, actorID, c.TaskID) })
		_, err = s.NotifyMentions(ctx, tx, c.ProjectID, c.TaskID, actorID, old.Body, body)
		return err
	})
	return c, err
}

// DeleteComment removes a comment, or returns ErrNotFound.
func (s *Store) DeleteComment(ctx context.Context, id, actorID int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		c, err := s.Comment(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, id); err != nil {
			return err
		}
		s.publishDetailAfterCommit(ctx, tx, c.ProjectID, c.TaskID, actorID)
		return nil
	})
}

// NotifyMentions notifies the project members whom newText mentions (@name) and oldText did
// not; oldText is "" for a new text. It returns the ids of those newly mentioned people (the
// actor may be among them, but is not notified). For comments and task descriptions alike;
// call it in the transaction of the change.
func (s *Store) NotifyMentions(ctx context.Context, tx *Tx, projectID, taskID, actorID int64, oldText, newText string) ([]int64, error) {
	members, err := queryUsers(ctx, tx, `SELECT u.id, u.name, u.email, u.avatar_url
		FROM users u JOIN project_members m ON m.user_id = u.id WHERE m.project_id = ? ORDER BY u.id`, projectID)
	if err != nil {
		return nil, err
	}
	people := make([]mentions.Person, len(members))
	for i, m := range members {
		people[i] = mentions.Person{ID: m.ID, Name: m.Name}
	}
	ids := mentions.Added(oldText, newText, people)
	for _, id := range ids {
		if err := s.Notify(ctx, tx, id, NotifyMentioned, taskID, actorID); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// publishDetailAfterCommit announces a change to a task's comments or attachments: the detail
// view refetches, and the lists get the new count.
func (s *Store) publishDetailAfterCommit(ctx context.Context, tx *Tx, projectID, taskID, actorID int64) {
	tx.AfterCommit(func() {
		s.PublishTaskDetailChanged(projectID, actorID, taskID)
		s.PublishTaskUpdated(ctx, actorID, taskID)
	})
}
