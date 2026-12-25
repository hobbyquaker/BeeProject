package store

import "context"

// Label as the contract sends it.
type Label struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
}

// Labels returns the labels of a project by name.
func (s *Store) Labels(ctx context.Context, q Queryer, projectID int64) ([]Label, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, project_id, name, color FROM labels WHERE project_id = ? ORDER BY name COLLATE NOCASE, id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Label{}
	for rows.Next() {
		var l Label
		if err := rows.Scan(&l.ID, &l.ProjectID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	return list, rows.Err()
}

// Label returns one label, or ErrNotFound.
func (s *Store) Label(ctx context.Context, q Queryer, id int64) (*Label, error) {
	var l Label
	err := q.QueryRowContext(ctx, `SELECT id, project_id, name, color FROM labels WHERE id = ?`, id).
		Scan(&l.ID, &l.ProjectID, &l.Name, &l.Color)
	if err != nil {
		return nil, notFound(err)
	}
	return &l, nil
}

// CreateLabel adds a label. A name the project already has is a unique violation.
func (s *Store) CreateLabel(ctx context.Context, projectID, actorID int64, name, color string) (*Label, error) {
	l := Label{ProjectID: projectID, Name: name, Color: color}
	err := s.Tx(ctx, func(tx *Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO labels (project_id, name, color) VALUES (?, ?, ?)`, projectID, name, color)
		if err != nil {
			return err
		}
		tx.AfterCommit(func() { s.PublishProjectUpdated(projectID, actorID) })
		l.ID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return nil, err
	}
	return &l, nil
}

// UpdateLabel changes name and colour (nil: unchanged) and returns the label.
func (s *Store) UpdateLabel(ctx context.Context, id, actorID int64, name, color *string) (*Label, error) {
	set := assignments{}
	if name != nil {
		set.add("name", *name)
	}
	if color != nil {
		set.add("color", *color)
	}
	if set.empty() {
		return s.Label(ctx, s.db, id)
	}
	var l *Label
	err := s.Tx(ctx, func(tx *Tx) error {
		if err := set.update(ctx, tx, "labels", id); err != nil {
			return err
		}
		var err error
		if l, err = s.Label(ctx, tx, id); err != nil {
			return err
		}
		tx.AfterCommit(func() { s.PublishProjectUpdated(l.ProjectID, actorID) })
		return nil
	})
	return l, err
}

// DeleteLabel deletes a label and takes it off all tasks, which are published as updated,
// with the subtasks that inherited it.
func (s *Store) DeleteLabel(ctx context.Context, id, actorID int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		l, err := s.Label(ctx, tx, id)
		if err != nil {
			return err
		}
		tasks, err := queryIDs(ctx, tx, `
			SELECT task_id FROM task_labels WHERE label_id = ?1
			UNION SELECT c.id FROM tasks c JOIN task_labels tl ON tl.task_id = c.parent_id WHERE tl.label_id = ?1
			ORDER BY 1`, id)
		if err != nil {
			return err
		}
		tx.AfterCommit(func() {
			s.PublishProjectUpdated(l.ProjectID, actorID)
			s.PublishTaskUpdated(ctx, actorID, tasks...)
		})
		return execOne(ctx, tx, `DELETE FROM labels WHERE id = ?`, id)
	})
}
