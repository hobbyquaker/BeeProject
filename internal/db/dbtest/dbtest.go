// Package dbtest gives tests a migrated temporary database and a few fixtures written in plain
// SQL. It imports nothing from internal/store, so the tests of every package (store included)
// can use it; that also means features do not depend on each other's code to set up data.
package dbtest

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/db"
)

// Open returns a migrated database in the test's temporary directory, closed with the test.
func Open(t testing.TB) *sql.DB {
	t.Helper()
	d, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "beeproject.db"))
	if err != nil {
		t.Fatalf("dbtest: open: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

// Now is a timestamp in the format of the schema.
func Now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

// Exec runs a statement and fails the test on error. It returns the last insert id.
func Exec(t testing.TB, d *sql.DB, query string, args ...any) int64 {
	t.Helper()
	res, err := d.Exec(query, args...)
	if err != nil {
		t.Fatalf("dbtest: %s: %v", strings.Join(strings.Fields(query), " "), err)
	}
	id, _ := res.LastInsertId()
	return id
}

// User inserts a user (issuer "test") and returns its id. The e-mail is <name>@example.test.
func User(t testing.TB, d *sql.DB, name string) int64 {
	t.Helper()
	email := strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "@example.test"
	return Exec(t, d, `INSERT INTO users (issuer, subject, name, email, created_at) VALUES ('test', ?, ?, ?, ?)`,
		email, name, email, Now())
}

// ProjectFixture is a project with the five default statuses.
type ProjectFixture struct {
	ID  int64
	Key string
	// The default statuses, see docs/api.md: Idea and To be refined (backlog), Ready, In Progress, Done.
	Idea, Refine, Ready, InProgress, Done int64
}

// Project inserts a project with the default statuses and the given user as owner.
func Project(t testing.TB, d *sql.DB, key string, ownerID int64) ProjectFixture {
	t.Helper()
	now := Now()
	p := ProjectFixture{Key: key}
	p.ID = Exec(t, d, `INSERT INTO projects (key, name, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		key, "Project "+key, ownerID, now, now)
	status := func(pos int, name, category string) int64 {
		return Exec(t, d, `INSERT INTO statuses (project_id, name, category, position) VALUES (?, ?, ?, ?)`, p.ID, name, category, pos)
	}
	p.Idea = status(0, "Idea", "backlog")
	p.Refine = status(1, "To be refined", "backlog")
	p.Ready = status(2, "Ready", "ready")
	p.InProgress = status(3, "In Progress", "active")
	p.Done = status(4, "Done", "done")
	Member(t, d, p.ID, ownerID, "owner")
	return p
}

// Member adds a user to a project or changes the role ("owner", "member", "viewer").
func Member(t testing.TB, d *sql.DB, projectID, userID int64, role string) {
	t.Helper()
	Exec(t, d, `INSERT INTO project_members (project_id, user_id, role, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (project_id, user_id) DO UPDATE SET role = excluded.role`, projectID, userID, role, Now())
}

// TaskSpec describes a task row for Task. Zero values mean: status = the project's first
// status, priority medium (1), no parent, no assignee, created by the project's creator.
type TaskSpec struct {
	ProjectID        int64
	Title            string
	StatusID         int64
	Priority         *int // 0 low … 3 urgent
	ParentID         int64
	AssigneeID       int64   // short for one of AssigneeIDs
	AssigneeIDs      []int64 // in order
	CreatedBy        int64
	DueDate          string
	PlannedStartDate string
	Description      string
}

// Task inserts a task with the project's next number at the end of its column and returns its id.
func Task(t testing.TB, d *sql.DB, spec TaskSpec) int64 {
	t.Helper()
	if spec.Title == "" {
		spec.Title = "Task"
	}
	if spec.StatusID == 0 {
		if err := d.QueryRow(`SELECT id FROM statuses WHERE project_id = ? ORDER BY position LIMIT 1`, spec.ProjectID).Scan(&spec.StatusID); err != nil {
			t.Fatalf("dbtest: first status of project %d: %v", spec.ProjectID, err)
		}
	}
	if spec.CreatedBy == 0 {
		if err := d.QueryRow(`SELECT created_by FROM projects WHERE id = ?`, spec.ProjectID).Scan(&spec.CreatedBy); err != nil {
			t.Fatalf("dbtest: creator of project %d: %v", spec.ProjectID, err)
		}
	}
	priority := 1
	if spec.Priority != nil {
		priority = *spec.Priority
	}
	var number int64
	if err := d.QueryRow(`UPDATE projects SET next_task_number = next_task_number + 1 WHERE id = ? RETURNING next_task_number - 1`,
		spec.ProjectID).Scan(&number); err != nil {
		t.Fatalf("dbtest: task number: %v", err)
	}
	var category string
	if err := d.QueryRow(`SELECT category FROM statuses WHERE id = ?`, spec.StatusID).Scan(&category); err != nil {
		t.Fatalf("dbtest: status %d: %v", spec.StatusID, err)
	}
	now := Now()
	var started, completed any
	if category == "active" || category == "done" {
		started = now
	}
	if category == "done" {
		completed = now
	}
	id := Exec(t, d, `INSERT INTO tasks (project_id, number, parent_id, title, description, status_id, priority,
			planned_start_date, due_date, started_at, completed_at, position, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		spec.ProjectID, number, nullID(spec.ParentID), spec.Title, spec.Description, spec.StatusID, priority,
		nullStr(spec.PlannedStartDate), nullStr(spec.DueDate), started, completed,
		float64(number)*1024, spec.CreatedBy, now, now)
	if spec.AssigneeID != 0 {
		spec.AssigneeIDs = append([]int64{spec.AssigneeID}, spec.AssigneeIDs...)
	}
	for i, userID := range spec.AssigneeIDs {
		Exec(t, d, `INSERT INTO task_assignees (task_id, user_id, position) VALUES (?, ?, ?)`, id, userID, i)
	}
	return id
}

// Dependency records that taskID is blocked by blockedByID.
func Dependency(t testing.TB, d *sql.DB, taskID, blockedByID int64) {
	t.Helper()
	Exec(t, d, `INSERT INTO task_dependencies (task_id, blocked_by_id, created_at) VALUES (?, ?, ?)`, taskID, blockedByID, Now())
}

// Prio is a helper for TaskSpec.Priority.
func Prio(p int) *int { return &p }

// Count runs a "SELECT count(*) …" style query and returns the number.
func Count(t testing.TB, d *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("dbtest: %s: %v", query, err)
	}
	return n
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
