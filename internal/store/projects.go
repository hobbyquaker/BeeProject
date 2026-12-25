package store

import (
	"context"
	"errors"
	"strings"
)

// Project as the contract sends it, seen by one user (Role is that user's role).
type Project struct {
	ID            int64    `json:"id"`
	Key           string   `json:"key"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Role          Role     `json:"role"`
	Archived      bool     `json:"archived"`
	Currency      string   `json:"currency"`
	TargetDate    *string  `json:"target_date"`
	CreatedAt     Time     `json:"created_at"`
	OpenTaskCount int      `json:"open_task_count"` // top-level tasks that are not done and needed
	Members       []Member `json:"members"`         // by name
	Watching      bool     `json:"watching"`        // the user watches every task of it (watch.go)

	// MultipleAssignees false limits new assignments to one person per task (D-39).
	MultipleAssignees bool `json:"multiple_assignees"`
	// SharedTaskCount is the number of open tasks and subtasks with several assignees.
	SharedTaskCount int     `json:"shared_task_count"`
	Color           *string `json:"color"` // a key of the interface's palette, nil: not chosen
}

// Member is a user with a role in a project.
type Member struct {
	User User `json:"user"`
	Role Role `json:"role"`
}

// ErrLastOwner is returned when a change would leave a project without an owner.
var ErrLastOwner = errors.New("the project needs at least one owner")

// projects runs the one query for Project objects; only projects the user is a member of are
// found. The tail may use the aliases p (projects) and m (the user's membership). The members
// of all of them come from one more query, not one per project.
func (s *Store) projects(ctx context.Context, q Queryer, userID int64, tail string, args ...any) ([]Project, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT p.id, p.key, p.name, p.description, m.role, p.archived, p.currency, p.target_date, p.created_at,
		       (SELECT count(*) FROM tasks t JOIN statuses st ON st.id = t.status_id
		         WHERE t.project_id = p.id AND t.parent_id IS NULL AND st.category <> 'done' AND t.id NOT IN `+notNeededSQL+`),
		       EXISTS (SELECT 1 FROM project_watches pw WHERE pw.project_id = p.id AND pw.user_id = m.user_id),
		       p.multiple_assignees,
		       (SELECT count(*) FROM tasks t JOIN statuses st ON st.id = t.status_id
		         WHERE t.project_id = p.id AND st.category <> 'done'
		           AND (SELECT count(*) FROM task_assignees ta WHERE ta.task_id = t.id) > 1),
		       p.color
		FROM projects p JOIN project_members m ON m.project_id = p.id AND m.user_id = ? `+tail,
		append([]any{userID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Project{}
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Key, &p.Name, &p.Description, &p.Role, &p.Archived, &p.Currency,
			&p.TargetDate, &p.CreatedAt, &p.OpenTaskCount, &p.Watching,
			&p.MultipleAssignees, &p.SharedTaskCount, &p.Color); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	ids := make([]int64, len(list))
	for i := range list {
		ids[i] = list[i].ID
	}
	members, err := s.membersOf(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Members = members[list[i].ID]
	}
	return list, nil
}

// Projects returns the user's archived or active projects by name.
func (s *Store) Projects(ctx context.Context, q Queryer, userID int64, archived bool) ([]Project, error) {
	return s.projects(ctx, q, userID, `WHERE p.archived = ? ORDER BY p.name COLLATE NOCASE, p.id`, archived)
}

// Project returns a project as the user sees it; ErrNotFound for non-members.
func (s *Store) Project(ctx context.Context, q Queryer, projectID, userID int64) (*Project, error) {
	list, err := s.projects(ctx, q, userID, `WHERE p.id = ?`, projectID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// NewProject holds the fields of a project to create.
type NewProject struct {
	Key, Name, Description, Currency string
	TargetDate                       *string
	// Locale is the language of the default statuses' names ("de" or "en"; "" is English).
	Locale string
}

// CreateProject creates a project with the default statuses (named in in.Locale) and ownerID as its owner. A key
// that is taken is a unique violation (IsUniqueViolation).
func (s *Store) CreateProject(ctx context.Context, ownerID int64, in NewProject) (*Project, error) {
	var id int64
	err := s.Tx(ctx, func(tx *Tx) error {
		now := Now()
		res, err := tx.ExecContext(ctx, `
			INSERT INTO projects (key, name, description, currency, target_date, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			in.Key, in.Name, in.Description, in.Currency, in.TargetDate, ownerID, now, now)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		for i, st := range DefaultStatusesIn(in.Locale) {
			if _, err := tx.ExecContext(ctx, `INSERT INTO statuses (project_id, name, category, position, color) VALUES (?, ?, ?, ?, ?)`,
				id, st.Name, st.Category, i, st.Color); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_members (project_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`,
			id, ownerID, RoleOwner, now); err != nil {
			return err
		}
		// The owner's other tabs learn of the new project this way.
		tx.AfterCommit(func() { s.PublishProjectUpdated(id, ownerID) })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Project(ctx, s.db, id, ownerID)
}

// ProjectPatch lists the changes to a project; nil fields stay as they are.
type ProjectPatch struct {
	Name, Description, Currency *string
	Archived                    *bool
	SetTargetDate               bool // TargetDate applies, nil clears it
	TargetDate                  *string
	MultipleAssignees           *bool // false keeps the assignees there are; see checkAssignees
	SetColor                    bool  // Color applies, nil clears it
	Color                       *string
}

// UpdateProject applies the patch.
func (s *Store) UpdateProject(ctx context.Context, projectID, actorID int64, patch ProjectPatch) error {
	set := assignments{}
	if patch.Name != nil {
		set.add("name", *patch.Name)
	}
	if patch.Description != nil {
		set.add("description", *patch.Description)
	}
	if patch.Currency != nil {
		set.add("currency", *patch.Currency)
	}
	if patch.Archived != nil {
		set.add("archived", *patch.Archived)
	}
	if patch.SetTargetDate {
		set.add("target_date", patch.TargetDate)
	}
	if patch.MultipleAssignees != nil {
		set.add("multiple_assignees", *patch.MultipleAssignees)
	}
	if patch.SetColor {
		set.add("color", patch.Color)
	}
	if set.empty() {
		return nil
	}
	set.add("updated_at", Now())
	return s.Tx(ctx, func(tx *Tx) error {
		tx.AfterCommit(func() { s.PublishProjectUpdated(projectID, actorID) })
		return set.update(ctx, tx, "projects", projectID)
	})
}

// DeleteProject deletes a project with everything in it. Tasks of other projects that had a
// dependency on one of its tasks lose it; they are published as updated.
func (s *Store) DeleteProject(ctx context.Context, projectID, actorID int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		members, err := s.ProjectMemberIDs(ctx, tx, projectID)
		if err != nil {
			return err
		}
		outside, err := queryIDs(ctx, tx, `
			SELECT o.id FROM tasks o WHERE o.project_id <> ?1 AND (
				o.id IN (SELECT d.task_id FROM task_dependencies d JOIN tasks t ON t.id = d.blocked_by_id WHERE t.project_id = ?1)
				OR o.id IN (SELECT d.blocked_by_id FROM task_dependencies d JOIN tasks t ON t.id = d.task_id WHERE t.project_id = ?1))
			ORDER BY o.id`, projectID)
		if err != nil {
			return err
		}
		if err := execOne(ctx, tx, `DELETE FROM projects WHERE id = ?`, projectID); err != nil {
			return err
		}
		tx.AfterCommit(func() {
			s.PublishProjectDeleted(projectID, actorID, members)
			s.PublishTaskUpdated(ctx, actorID, outside...)
			s.publishDetailChanged(ctx, actorID, outside)
		})
		return nil
	})
}

// publishDetailChanged sends task.detail_changed for tasks of any project.
func (s *Store) publishDetailChanged(ctx context.Context, actorID int64, taskIDs []int64) {
	for _, id := range taskIDs {
		if projectID, err := s.TaskProjectID(context.WithoutCancel(ctx), s.db, id); err == nil {
			s.PublishTaskDetailChanged(projectID, actorID, id)
		}
	}
}

// Members returns the members of a project by name.
func (s *Store) Members(ctx context.Context, q Queryer, projectID int64) ([]Member, error) {
	members, err := s.membersOf(ctx, q, []int64{projectID})
	if err != nil {
		return nil, err
	}
	return members[projectID], nil
}

// membersOf returns the members of several projects in one query, each list by name. Every
// project asked for has an entry (an empty list if nobody is in it).
func (s *Store) membersOf(ctx context.Context, q Queryer, projectIDs []int64) (map[int64][]Member, error) {
	out := make(map[int64][]Member, len(projectIDs))
	if len(projectIDs) == 0 {
		return out, nil
	}
	for _, id := range projectIDs {
		out[id] = []Member{}
	}
	ph, args := In(projectIDs)
	rows, err := q.QueryContext(ctx, `
		SELECT m.project_id, u.id, u.name, u.email, u.avatar_url, m.role
		FROM project_members m JOIN users u ON u.id = m.user_id
		WHERE m.project_id IN (`+ph+`) ORDER BY u.name COLLATE NOCASE, u.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var projectID int64
		var m Member
		if err := rows.Scan(&projectID, &m.User.ID, &m.User.Name, &m.User.Email, &m.User.AvatarURL, &m.Role); err != nil {
			return nil, err
		}
		out[projectID] = append(out[projectID], m)
	}
	return out, rows.Err()
}

// SetMember adds a user to a project or changes the role. ErrNotFound for an unknown user,
// ErrLastOwner when the last owner would be demoted.
func (s *Store) SetMember(ctx context.Context, projectID, actorID, userID int64, role Role) (*Member, error) {
	var m Member
	err := s.Tx(ctx, func(tx *Tx) error {
		u, err := s.User(ctx, tx, userID)
		if err != nil {
			return err
		}
		m = Member{User: *u, Role: role}
		if role != RoleOwner {
			if err := checkOtherOwner(ctx, tx, projectID, userID); err != nil {
				return err
			}
		}
		tx.AfterCommit(func() { s.PublishProjectUpdated(projectID, actorID) })
		_, err = tx.ExecContext(ctx, `
			INSERT INTO project_members (project_id, user_id, role, created_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (project_id, user_id) DO UPDATE SET role = excluded.role`, projectID, userID, role, Now())
		return err
	})
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// RemoveMember takes a user out of a project. Tasks stay assigned to them. ErrNotFound if the
// user is not a member, ErrLastOwner for the last owner.
func (s *Store) RemoveMember(ctx context.Context, projectID, actorID, userID int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		if err := checkOtherOwner(ctx, tx, projectID, userID); err != nil {
			return err
		}
		tx.AfterCommit(func() { s.PublishProjectUpdated(projectID, actorID, userID) })
		return execOne(ctx, tx, `DELETE FROM project_members WHERE project_id = ? AND user_id = ?`, projectID, userID)
	})
}

// checkOtherOwner returns ErrLastOwner if the user is the only owner of the project.
func checkOtherOwner(ctx context.Context, q Queryer, projectID, userID int64) error {
	owners, err := queryIDs(ctx, q, `SELECT user_id FROM project_members WHERE project_id = ? AND role = 'owner'`, projectID)
	if err != nil {
		return err
	}
	if len(owners) == 1 && owners[0] == userID {
		return ErrLastOwner
	}
	return nil
}

// assignments collects the SET list of a partial UPDATE. Column names are constants of the code.
type assignments struct {
	cols []string
	args []any
}

func (a *assignments) add(col string, value any) {
	a.cols = append(a.cols, col+" = ?")
	a.args = append(a.args, value)
}

func (a *assignments) empty() bool { return len(a.cols) == 0 }

func (a *assignments) update(ctx context.Context, q Queryer, table string, id int64) error {
	return execOne(ctx, q, `UPDATE `+table+` SET `+strings.Join(a.cols, ", ")+` WHERE id = ?`, append(a.args, id)...)
}

// execOne runs a statement that must hit a row; ErrNotFound if it does not.
func execOne(ctx context.Context, q Queryer, query string, args ...any) error {
	res, err := q.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}
