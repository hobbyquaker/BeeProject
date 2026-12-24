package db_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
)

func TestOpenAppliesSchemaOnce(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "sub", "bee.db")
	d, err := db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	v, err := db.Version(ctx, d)
	if err != nil || v < 1 {
		t.Fatalf("version = %d, %v", v, err)
	}
	for _, table := range []string{"users", "sessions", "projects", "project_members", "statuses", "labels", "tasks",
		"task_labels", "task_dependencies", "comments", "activity", "attachments", "shopping_items", "decisions",
		"decision_options", "contractors", "commissions", "commission_payments", "notifications"} {
		if n := dbtest.Count(t, d, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table); n != 1 {
			t.Errorf("table %s is missing", table)
		}
	}
	d.Close()

	// A second start finds everything applied and keeps the data.
	d, err = db.Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer d.Close()
	if n := dbtest.Count(t, d, `SELECT count(*) FROM schema_migrations`); n != v {
		t.Errorf("schema_migrations has %d rows, want %d", n, v)
	}
}

func TestPragmas(t *testing.T) {
	d := dbtest.Open(t)
	var mode string
	var fk, busy int
	if err := d.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q, %v", mode, err)
	}
	if err := d.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Errorf("foreign_keys = %d, %v", fk, err)
	}
	if err := d.QueryRow(`PRAGMA busy_timeout`).Scan(&busy); err != nil || busy != 5000 {
		t.Errorf("busy_timeout = %d, %v", busy, err)
	}
}

func TestForeignKeysAndCascades(t *testing.T) {
	d := dbtest.Open(t)
	owner := dbtest.User(t, d, "Olga")
	p := dbtest.Project(t, d, "BEE", owner)
	other := dbtest.Project(t, d, "OPS", owner)
	parent := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, Title: "parent", AssigneeID: owner})
	child := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, Title: "child", ParentID: parent})
	foreign := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: other.ID, Title: "foreign"})
	dbtest.Dependency(t, d, foreign, child)
	now := dbtest.Now()
	label := dbtest.Exec(t, d, `INSERT INTO labels (project_id, name, color) VALUES (?, 'bug', '#f00')`, p.ID)
	dbtest.Exec(t, d, `INSERT INTO task_labels (task_id, label_id) VALUES (?, ?)`, child, label)
	dbtest.Exec(t, d, `INSERT INTO comments (task_id, author_id, body, created_at, updated_at) VALUES (?, ?, 'hi', ?, ?)`, child, owner, now, now)
	dbtest.Exec(t, d, `INSERT INTO activity (task_id, actor_id, kind, created_at) VALUES (?, ?, 'task_created', ?)`, child, owner, now)
	dbtest.Exec(t, d, `INSERT INTO attachments (project_id, task_id, filename, stored_name, content_type, size, uploader_id, created_at)
		VALUES (?, ?, 'a.png', 'x1', 'image/png', 1, ?, ?)`, p.ID, child, owner, now)
	dbtest.Exec(t, d, `INSERT INTO shopping_items (task_id, name, position, created_by, created_at, updated_at) VALUES (?, 'screws', 1024, ?, ?, ?)`, child, owner, now, now)
	dec := dbtest.Exec(t, d, `INSERT INTO decisions (task_id, question, created_by, created_at, updated_at) VALUES (?, 'which?', ?, ?, ?)`, child, owner, now, now)
	opt := dbtest.Exec(t, d, `INSERT INTO decision_options (decision_id, title, position) VALUES (?, 'A', 1024)`, dec)
	dbtest.Exec(t, d, `UPDATE decisions SET state = 'decided', chosen_option_id = ? WHERE id = ?`, opt, dec)
	dbtest.Exec(t, d, `INSERT INTO notifications (user_id, kind, task_id, created_at) VALUES (?, 'assigned', ?, ?)`, owner, child, now)
	contractor := dbtest.Exec(t, d, `INSERT INTO contractors (name, created_at, updated_at) VALUES ('Elektro Müller', ?, ?)`, now, now)
	dbtest.Exec(t, d, `INSERT INTO commissions (task_id, contractor_id, title, position, created_by, created_at, updated_at)
		VALUES (?, ?, 'Rewire', 1024, ?, ?, ?)`, child, contractor, owner, now, now)

	// Constraints that must hold.
	for name, stmt := range map[string]string{
		"unknown status":       `INSERT INTO tasks (project_id, number, title, status_id, position, created_by, created_at, updated_at) VALUES (1, 99, 'x', 9999, 1, 1, '', '')`,
		"duplicate number":     `INSERT INTO tasks (project_id, number, title, status_id, position, created_by, created_at, updated_at) VALUES (1, 1, 'x', 1, 1, 1, '', '')`,
		"self dependency":      `INSERT INTO task_dependencies (task_id, blocked_by_id, created_at) VALUES (1, 1, '')`,
		"bad role":             `INSERT INTO project_members (project_id, user_id, role, created_at) VALUES (2, 1, 'admin', '')`,
		"bad category":         `INSERT INTO statuses (project_id, name, category, position) VALUES (1, 'x', 'later', 9)`,
		"bad priority":         `UPDATE tasks SET priority = 4`,
		"status in use":        `DELETE FROM statuses WHERE id = 1`,
		"duplicate key":        `INSERT INTO projects (key, name, created_at, updated_at) VALUES ('BEE', 'again', '', '')`,
		"bad shopping state":   `UPDATE shopping_items SET state = 'lost'`,
		"zero quantity":        `UPDATE shopping_items SET quantity = 0`,
		"bad decision state":   `UPDATE decisions SET state = 'maybe'`,
		"bad notification":     `UPDATE notifications SET kind = 'poked'`,
		"duplicate label":      `INSERT INTO labels (project_id, name, color) VALUES (1, 'bug', '#000')`,
		"contractor in use":    `DELETE FROM contractors`,
		"bad commission state": `UPDATE commissions SET state = 'lost'`,
		"user with tasks":      `DELETE FROM users WHERE id = 1`,
		"option of a stranger": `INSERT INTO decision_options (decision_id, title, position) VALUES (999, 'x', 1)`,
	} {
		if _, err := d.Exec(stmt); err == nil {
			t.Errorf("%s: the statement was accepted", name)
		}
	}

	// Deleting the chosen option clears the choice.
	dbtest.Exec(t, d, `DELETE FROM decision_options WHERE id = ?`, opt)
	var chosen sql.NullInt64
	if err := d.QueryRow(`SELECT chosen_option_id FROM decisions WHERE id = ?`, dec).Scan(&chosen); err != nil || chosen.Valid {
		t.Errorf("chosen_option_id = %v, %v; want NULL", chosen, err)
	}

	// Deleting the parent takes the subtask and everything on it along.
	dbtest.Exec(t, d, `DELETE FROM tasks WHERE id = ?`, parent)
	for _, table := range []string{"task_labels", "task_dependencies", "comments", "activity", "attachments",
		"shopping_items", "decisions", "decision_options", "commissions", "notifications"} {
		if n := dbtest.Count(t, d, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%s still has %d rows after deleting the task", table, n)
		}
	}
	if n := dbtest.Count(t, d, `SELECT count(*) FROM tasks`); n != 1 {
		t.Errorf("tasks = %d, want only the one of the other project", n)
	}

	// Deleting a project with tasks works although tasks reference its statuses.
	dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, StatusID: p.Done})
	dbtest.Exec(t, d, `DELETE FROM projects WHERE id = ?`, p.ID)
	if n := dbtest.Count(t, d, `SELECT (SELECT count(*) FROM tasks WHERE project_id = ?1) + (SELECT count(*) FROM statuses WHERE project_id = ?1)
		+ (SELECT count(*) FROM labels WHERE project_id = ?1) + (SELECT count(*) FROM project_members WHERE project_id = ?1)`, p.ID); n != 0 {
		t.Errorf("%d rows of the deleted project are left", n)
	}
}

// What the assistant keeps for a user goes with them; a shared note stays, without its author.
func TestAssistantRowsGoWithTheirUser(t *testing.T) {
	d := dbtest.Open(t)
	pia := dbtest.User(t, d, "Pia")
	now := dbtest.Now()
	dbtest.Exec(t, d, `INSERT INTO assistant_conversations (id, user_id, created_at, updated_at) VALUES ('c1', ?, ?, ?)`, pia, now, now)
	dbtest.Exec(t, d, `INSERT INTO assistant_events (conversation_id, seq, type, created_at) VALUES ('c1', 1, 'user', ?)`, now)
	dbtest.Exec(t, d, `INSERT INTO assistant_proposals (conversation_id, id, state, updated_at) VALUES ('c1', 'p1', 'proposed', ?)`, now)
	dbtest.Exec(t, d, `INSERT INTO assistant_notes (scope, user_id, author_id, content, by, created_at, updated_at) VALUES
		('personal', ?1, ?1, 'short answers', 'person', ?2, ?2), ('shared', NULL, ?1, 'heating in October', 'assistant', ?2, ?2)`, pia, now)
	dbtest.Exec(t, d, `INSERT INTO assistant_user_settings (user_id, updated_at) VALUES (?, ?)`, pia, now)
	if _, err := d.Exec(`INSERT INTO assistant_notes (scope, user_id, content, by, created_at, updated_at) VALUES ('shared', ?, 'x', 'person', '', '')`, pia); err == nil {
		t.Error("a shared note with an owner was accepted")
	}

	dbtest.Exec(t, d, `DELETE FROM users WHERE id = ?`, pia)
	for _, table := range []string{"assistant_conversations", "assistant_events", "assistant_proposals", "assistant_user_settings"} {
		if n := dbtest.Count(t, d, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%s still has %d rows after deleting the user", table, n)
		}
	}
	if all, shared := dbtest.Count(t, d, `SELECT count(*) FROM assistant_notes`),
		dbtest.Count(t, d, `SELECT count(*) FROM assistant_notes WHERE scope = 'shared' AND author_id IS NULL`); all != 1 || shared != 1 {
		t.Errorf("%d notes are left, %d of them shared without an author; want only that one", all, shared)
	}
}

// Concurrent write transactions queue up instead of failing with SQLITE_BUSY.
func TestConcurrentWriters(t *testing.T) {
	d := dbtest.Open(t)
	owner := dbtest.User(t, d, "Olga")
	p := dbtest.Project(t, d, "BEE", owner)
	ctx := context.Background()
	const workers, each = 8, 20
	var wg sync.WaitGroup
	errs := make(chan error, workers*each)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < each; i++ {
				tx, err := d.BeginTx(ctx, nil)
				if err != nil {
					errs <- err
					return
				}
				var n int64
				err = tx.QueryRowContext(ctx, `UPDATE projects SET next_task_number = next_task_number + 1 WHERE id = ? RETURNING next_task_number - 1`, p.ID).Scan(&n)
				if err == nil {
					_, err = tx.ExecContext(ctx, `INSERT INTO tasks (project_id, number, title, status_id, position, created_by, created_at, updated_at)
						VALUES (?, ?, 't', ?, ?, ?, '', '')`, p.ID, n, p.Idea, n, owner)
				}
				if err != nil {
					tx.Rollback()
					errs <- err
					return
				}
				if err := tx.Commit(); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent writer: %v", err)
	}
	if n := dbtest.Count(t, d, `SELECT count(*) FROM tasks`); n != workers*each {
		t.Errorf("tasks = %d, want %d", n, workers*each)
	}
	if n := dbtest.Count(t, d, `SELECT max(number) FROM tasks`); n != workers*each {
		t.Errorf("highest number = %d, want %d (no gaps)", n, workers*each)
	}
}

func TestMigrationNames(t *testing.T) {
	// The real set must load; the rules are tested through the error texts of bad sets below.
	d := dbtest.Open(t)
	var name string
	if err := d.QueryRow(`SELECT name FROM schema_migrations WHERE version = 1`).Scan(&name); err != nil || !strings.HasPrefix(name, "0001_") {
		t.Errorf("first migration = %q, %v", name, err)
	}
}
