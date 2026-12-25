package store

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// ErrTaskNotInProject is returned when an attachment names a task that is not in its project.
var ErrTaskNotInProject = errors.New("task not in project")

// Attachment is an uploaded file. TaskID nil: an inline image for markdown.
type Attachment struct {
	ID          int64
	ProjectID   int64
	TaskID      *int64
	Filename    string
	StoredName  string // the file's name in the upload directory; never sent
	ContentType string // detected from the content, never the client's claim
	Size        int64
	Uploader    User
	CreatedAt   Time
}

// inlineImageTypes are the content types that browsers may show in place. SVG is not among
// them: it can carry scripts.
var inlineImageTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "image/avif": true, "image/bmp": true,
}

// IsInlineImage reports whether files of the content type are shown in place.
func IsInlineImage(contentType string) bool { return inlineImageTypes[contentType] }

// MarshalJSON writes the contract's Attachment object.
func (a Attachment) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		ID          int64  `json:"id"`
		TaskID      *int64 `json:"task_id"`
		Filename    string `json:"filename"`
		ContentType string `json:"content_type"`
		Size        int64  `json:"size"`
		URL         string `json:"url"`
		IsImage     bool   `json:"is_image"`
		Uploader    User   `json:"uploader"`
		CreatedAt   Time   `json:"created_at"`
	}{a.ID, a.TaskID, a.Filename, a.ContentType, a.Size, "/api/v1/attachments/" + strconv.FormatInt(a.ID, 10) + "/raw",
		IsInlineImage(a.ContentType), a.Uploader, a.CreatedAt})
}

func (s *Store) attachments(ctx context.Context, q Queryer, tail string, args ...any) ([]Attachment, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT a.id, a.project_id, a.task_id, a.filename, a.stored_name, a.content_type, a.size,
		       u.id, u.name, u.email, u.avatar_url, a.created_at
		FROM attachments a JOIN users u ON u.id = a.uploader_id `+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Attachment{}
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.TaskID, &a.Filename, &a.StoredName, &a.ContentType, &a.Size,
			&a.Uploader.ID, &a.Uploader.Name, &a.Uploader.Email, &a.Uploader.AvatarURL, &a.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// TaskAttachments returns the attachments listed on a task, oldest first.
func (s *Store) TaskAttachments(ctx context.Context, q Queryer, taskID int64) ([]Attachment, error) {
	return s.attachments(ctx, q, `WHERE a.task_id = ? ORDER BY a.id`, taskID)
}

// Attachment returns one attachment, or ErrNotFound.
func (s *Store) Attachment(ctx context.Context, q Queryer, id int64) (*Attachment, error) {
	list, err := s.attachments(ctx, q, `WHERE a.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// CreateAttachment records an uploaded file. It uses ProjectID, TaskID, Filename, StoredName,
// ContentType, Size and Uploader.ID of a. ErrTaskNotInProject if the task is not in the
// project, ErrNotFound if the project is gone.
func (s *Store) CreateAttachment(ctx context.Context, a Attachment) (*Attachment, error) {
	var created *Attachment
	err := s.Tx(ctx, func(tx *Tx) error {
		if a.TaskID != nil {
			projectID, err := s.TaskProjectID(ctx, tx, *a.TaskID)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			if err != nil || projectID != a.ProjectID {
				return ErrTaskNotInProject
			}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO attachments
			(project_id, task_id, filename, stored_name, content_type, size, uploader_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ProjectID, a.TaskID, a.Filename, a.StoredName, a.ContentType, a.Size, a.Uploader.ID, Now())
		if err != nil {
			if IsForeignKeyViolation(err) {
				return ErrNotFound
			}
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if created, err = s.Attachment(ctx, tx, id); err != nil || a.TaskID == nil {
			return err
		}
		s.publishDetailAfterCommit(ctx, tx, a.ProjectID, *a.TaskID, a.Uploader.ID)
		return s.AddActivity(ctx, tx, *a.TaskID, a.Uploader.ID, ActAttachmentAdded, Change{To: a.Filename})
	})
	return created, err
}

// DeleteAttachment removes the row and returns it, so that the caller can delete the file.
func (s *Store) DeleteAttachment(ctx context.Context, id, actorID int64) (*Attachment, error) {
	var a *Attachment
	err := s.Tx(ctx, func(tx *Tx) error {
		var err error
		if a, err = s.Attachment(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, id); err != nil || a.TaskID == nil {
			return err
		}
		s.publishDetailAfterCommit(ctx, tx, a.ProjectID, *a.TaskID, actorID)
		return s.AddActivity(ctx, tx, *a.TaskID, actorID, ActAttachmentRemoved, Change{From: a.Filename})
	})
	return a, err
}

// StoredNames returns the names of all files that the database knows.
func (s *Store) StoredNames(ctx context.Context, q Queryer) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT stored_name FROM attachments
		UNION SELECT stored_name FROM assistant_attachments UNION SELECT model_name FROM assistant_attachments
		UNION SELECT r.value ->> 'stored_name' FROM trash, json_each(trash.data, '$.rows.attachments') r`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names[name] = true
	}
	return names, rows.Err()
}

// markdownColumns are all columns that hold markdown and so can reference an inline image.
// A test compares the list with the schema.
var markdownColumns = [][2]string{
	{"projects", "description"},
	{"tasks", "description"},
	{"comments", "body"},
	{"shopping_items", "note"},
	{"decisions", "context"},
	{"decisions", "rationale"},
	{"decision_options", "description"},
	{"contractors", "note"},
	{"commissions", "note"},
}

var attachmentRef = regexp.MustCompile(`/attachments/([0-9]+)/raw`)

// DeleteUnreferencedInline removes the inline uploads (without a task) that were created
// before the given time and that no markdown of any project references. It returns the names of
// their files. Search and removal are one transaction, so a text saved meanwhile is seen.
func (s *Store) DeleteUnreferencedInline(ctx context.Context, before Time) ([]string, error) {
	var files []string
	err := s.Tx(ctx, func(tx *Tx) error {
		old, err := s.attachments(ctx, tx, `WHERE a.task_id IS NULL AND a.created_at < ?`, before)
		if err != nil || len(old) == 0 {
			return err
		}
		used, err := referencedAttachments(ctx, tx)
		if err != nil {
			return err
		}
		for _, a := range old {
			if used[a.ID] {
				continue
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, a.ID); err != nil {
				return err
			}
			files = append(files, a.StoredName)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func referencedAttachments(ctx context.Context, q Queryer) (map[int64]bool, error) {
	parts := make([]string, len(markdownColumns))
	for i, c := range markdownColumns {
		parts[i] = `SELECT ` + c[1] + ` FROM ` + c[0] + ` WHERE instr(` + c[1] + `, '/attachments/') > 0`
	}
	parts = append(parts, `SELECT data FROM trash WHERE instr(data, '/attachments/') > 0`) // the texts come back
	rows, err := q.QueryContext(ctx, strings.Join(parts, ` UNION ALL `))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	used := map[int64]bool{}
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		for _, m := range attachmentRef.FindAllStringSubmatch(text, -1) {
			if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				used[id] = true
			}
		}
	}
	return used, rows.Err()
}
