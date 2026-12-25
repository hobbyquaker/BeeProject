package store

import (
	"context"
	"errors"
)

// The attachments of the assistant's conversations (item 97, migration 0011). Like everything of the
// assistant they are keyed by the user they belong to: somebody else's is ErrNotFound.

// The kinds of an attachment: how the model gets it.
const (
	AssistantImage = "image"
	AssistantPDF   = "pdf"
	AssistantText  = "text"
)

// AssistantAttachment is a file a person attached to a message. ConversationID is empty and Number
// 0 until the message is sent.
type AssistantAttachment struct {
	ID             string
	UserID         int64
	ConversationID string
	Number         int
	Kind           string
	Filename       string
	ContentType    string // detected from the content
	Size           int64
	StoredName     string // the file as uploaded; never sent
	ModelName      string // the file the model gets; never sent
	ModelSize      int64
	Width, Height  int
	Pages          int
	CreatedAt      Time
}

const assistantAttachmentColumns = `id, user_id, coalesce(conversation_id, ''), number, kind, filename, content_type, size, stored_name, model_name, model_size, width, height, pages, created_at`

func scanAssistantAttachment(row rowScanner) (*AssistantAttachment, error) {
	var a AssistantAttachment
	if err := row.Scan(&a.ID, &a.UserID, &a.ConversationID, &a.Number, &a.Kind, &a.Filename, &a.ContentType, &a.Size, &a.StoredName, &a.ModelName,
		&a.ModelSize, &a.Width, &a.Height, &a.Pages, &a.CreatedAt); err != nil {
		return nil, notFound(err)
	}
	return &a, nil
}

func insertAssistantAttachment(ctx context.Context, tx *Tx, a *AssistantAttachment) error {
	var conversation any
	if a.ConversationID != "" {
		conversation = a.ConversationID
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO assistant_attachments
		(id, user_id, conversation_id, number, kind, filename, content_type, size, stored_name, model_name, model_size, width, height, pages, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.UserID, conversation, a.Number, a.Kind, a.Filename, a.ContentType, a.Size, a.StoredName, a.ModelName, a.ModelSize, a.Width, a.Height, a.Pages, a.CreatedAt)
	return err
}

// CreateAssistantAttachment records an uploaded file that no message has yet.
func (s *Store) CreateAssistantAttachment(ctx context.Context, a *AssistantAttachment) error {
	a.ConversationID, a.Number, a.CreatedAt = "", 0, Now()
	return s.Tx(ctx, func(tx *Tx) error { return insertAssistantAttachment(ctx, tx, a) })
}

// AssistantAttachment returns a user's attachment; ErrNotFound for an unknown id and for one of
// somebody else alike.
func (s *Store) AssistantAttachment(ctx context.Context, q Queryer, userID int64, id string) (*AssistantAttachment, error) {
	return scanAssistantAttachment(q.QueryRowContext(ctx, `SELECT `+assistantAttachmentColumns+`
		FROM assistant_attachments WHERE id = ? AND user_id = ?`, id, userID))
}

// AssistantAttachments returns the attachments of a conversation in the order they were sent.
func (s *Store) AssistantAttachments(ctx context.Context, q Queryer, conversationID string) ([]AssistantAttachment, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+assistantAttachmentColumns+` FROM assistant_attachments
		WHERE conversation_id = ? ORDER BY number`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []AssistantAttachment
	for rows.Next() {
		a, err := scanAssistantAttachment(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *a)
	}
	return list, rows.Err()
}

// SendAssistantAttachments gives a user's attachments to the conversation their message goes to
// and returns them in the order of the ids, numbered. One the conversation has already (a message
// that is sent again) stays as it is; one of another conversation of the user is copied, with
// newID making the copy's id. ErrNotFound when one is not there (any more).
func (s *Store) SendAssistantAttachments(ctx context.Context, userID int64, conversationID string, ids []string, newID func() string) ([]AssistantAttachment, error) {
	var out []AssistantAttachment
	err := s.Tx(ctx, func(tx *Tx) error {
		out = nil
		var last int
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(number), 0) FROM assistant_attachments WHERE conversation_id = ?`, conversationID).Scan(&last); err != nil {
			return err
		}
		for _, id := range ids {
			a, err := s.AssistantAttachment(ctx, tx, userID, id)
			if err != nil {
				return err
			}
			switch a.ConversationID {
			case conversationID:
			case "":
				last++
				a.ConversationID, a.Number = conversationID, last
				if _, err := tx.ExecContext(ctx, `UPDATE assistant_attachments SET conversation_id = ?, number = ? WHERE id = ?`, conversationID, last, id); err != nil {
					return err
				}
			default:
				last++
				a.ID, a.ConversationID, a.Number = newID(), conversationID, last
				if err := insertAssistantAttachment(ctx, tx, a); err != nil {
					return err
				}
			}
			out = append(out, *a)
		}
		return nil
	})
	return out, err
}

// CopyAssistantAttachments gives a conversation copies of another one's attachments under the same
// numbers: it continues that one.
func (s *Store) CopyAssistantAttachments(ctx context.Context, from, to string, newID func() string) error {
	return s.Tx(ctx, func(tx *Tx) error {
		list, err := s.AssistantAttachments(ctx, tx, from)
		if err != nil {
			return err
		}
		for _, a := range list {
			a.ID, a.ConversationID = newID(), to
			if err := insertAssistantAttachment(ctx, tx, &a); err != nil {
				return err
			}
		}
		return nil
	})
}

// ErrAssistantAttachmentSent refuses to remove an attachment whose message was sent.
var ErrAssistantAttachmentSent = errors.New("the attachment belongs to a message")

// DeleteAssistantAttachment removes a user's attachment that no message has, and returns the
// names of the files nothing needs any more.
func (s *Store) DeleteAssistantAttachment(ctx context.Context, userID int64, id string) (files []string, err error) {
	err = s.Tx(ctx, func(tx *Tx) error {
		a, err := s.AssistantAttachment(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if a.ConversationID != "" {
			return ErrAssistantAttachmentSent
		}
		files, err = dropAssistantAttachments(ctx, tx, `id = ?`, id)
		return err
	})
	return files, err
}

// DeleteUnsentAssistantAttachments removes attachments uploaded before the given time whose
// message was never sent, and returns the names of their files.
func (s *Store) DeleteUnsentAssistantAttachments(ctx context.Context, before Time) (files []string, err error) {
	err = s.Tx(ctx, func(tx *Tx) error {
		files, err = dropAssistantAttachments(ctx, tx, `conversation_id IS NULL AND created_at < ?`, before)
		return err
	})
	return files, err
}

// dropAssistantAttachments deletes the attachments of a condition and returns the names of the files
// no other attachment names.
func dropAssistantAttachments(ctx context.Context, tx *Tx, where string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT stored_name FROM assistant_attachments WHERE `+where+`
		UNION SELECT model_name FROM assistant_attachments WHERE `+where, append(append([]any{}, args...), args...)...)
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, name)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil || len(names) == 0 {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM assistant_attachments WHERE `+where, args...); err != nil {
		return nil, err
	}
	var free []string
	for _, name := range names {
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM assistant_attachments WHERE stored_name = ?)
			OR EXISTS (SELECT 1 FROM assistant_attachments WHERE model_name = ?)`, name, name).Scan(&used); err != nil {
			return nil, err
		}
		if !used {
			free = append(free, name)
		}
	}
	return free, nil
}
