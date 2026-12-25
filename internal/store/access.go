package store

import (
	"context"
)

// ProjectRole returns the user's role in a project. ErrNotFound if the project does not exist
// or the user is not a member; the two are deliberately indistinguishable (the contract
// answers 404 to non-members).
func (s *Store) ProjectRole(ctx context.Context, q Queryer, projectID, userID int64) (Role, error) {
	var role Role
	err := q.QueryRowContext(ctx, `SELECT role FROM project_members WHERE project_id = ? AND user_id = ?`, projectID, userID).Scan(&role)
	return role, notFound(err)
}

// TaskProjectID returns the project a task belongs to, or ErrNotFound.
func (s *Store) TaskProjectID(ctx context.Context, q Queryer, taskID int64) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id = ?`, taskID).Scan(&id)
	return id, notFound(err)
}

// TaskRole returns the task's project and the user's role in it. ErrNotFound if the task does
// not exist or the user is not a member of its project.
func (s *Store) TaskRole(ctx context.Context, q Queryer, taskID, userID int64) (projectID int64, role Role, err error) {
	err = q.QueryRowContext(ctx, `
		SELECT t.project_id, m.role FROM tasks t
		JOIN project_members m ON m.project_id = t.project_id AND m.user_id = ?
		WHERE t.id = ?`, userID, taskID).Scan(&projectID, &role)
	return projectID, role, notFound(err)
}

// ProjectMemberIDs returns the ids of a project's members (all roles).
func (s *Store) ProjectMemberIDs(ctx context.Context, q Queryer, projectID int64) ([]int64, error) {
	return queryIDs(ctx, q, `SELECT user_id FROM project_members WHERE project_id = ? ORDER BY user_id`, projectID)
}

// MemberProjectIDs returns the ids of the projects the user is a member of.
func (s *Store) MemberProjectIDs(ctx context.Context, q Queryer, userID int64) ([]int64, error) {
	return queryIDs(ctx, q, `SELECT project_id FROM project_members WHERE user_id = ? ORDER BY project_id`, userID)
}

// ActiveProjectIDs returns the ids of the projects the user is a member of, without archived ones.
func (s *Store) ActiveProjectIDs(ctx context.Context, q Queryer, userID int64) ([]int64, error) {
	return queryIDs(ctx, q, `
		SELECT m.project_id FROM project_members m JOIN projects p ON p.id = m.project_id
		WHERE m.user_id = ? AND NOT p.archived ORDER BY m.project_id`, userID)
}

// NextTaskNumber hands out the next task number of a project (the 42 in BEE-42). Call it in
// the transaction that inserts the task: numbers then have no gaps and no duplicates.
func (s *Store) NextTaskNumber(ctx context.Context, tx *Tx, projectID int64) (int64, error) {
	var n int64
	err := tx.QueryRowContext(ctx, `UPDATE projects SET next_task_number = next_task_number + 1 WHERE id = ? RETURNING next_task_number - 1`,
		projectID).Scan(&n)
	return n, notFound(err)
}

func queryIDs(ctx context.Context, q Queryer, query string, args ...any) ([]int64, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
