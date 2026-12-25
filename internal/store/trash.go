package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/events"
)

// The trash (roadmap item 103; docs/api.md, Trash). A deleted task is not marked, it is moved out: its rows
// leave their tables, so that no list, count, search, feed or summary has to know about the trash, and lie as
// JSON in one row of the table trash. Restoring puts them back under their old ids.
//
// What a task is made of stands in trashTables, what connects it with other tasks in trashLinks. A test
// compares both with the schema, so a new table that belongs to tasks cannot be forgotten.

// TrashDays is how long a deleted task can be restored.
const TrashDays = 30

// trashTable is a table whose rows go with a task: `column` names a row of `parent`.
type trashTable struct {
	name, column, parent string
	// refs are the columns that name something outside of the task that may be gone when it is restored.
	refs []trashRef
	// members: the column names a person the row is for, and it only comes back while they are in the project.
	members string
}

type trashRef struct {
	column, table string
	drop          bool // the row makes no sense without it; else the column becomes NULL
}

// trashTables, each after its parent. The first is the task itself with its subtasks.
var trashTables = []trashTable{
	{name: "tasks"},
	{name: "task_labels", column: "task_id", parent: "tasks", refs: []trashRef{{"label_id", "labels", true}}},
	{name: "task_assignees", column: "task_id", parent: "tasks", refs: []trashRef{{"user_id", "users", true}}},
	{name: "task_watches", column: "task_id", parent: "tasks", members: "user_id"},
	{name: "comments", column: "task_id", parent: "tasks"},
	{name: "activity", column: "task_id", parent: "tasks"},
	{name: "attachments", column: "task_id", parent: "tasks"},
	{name: "shopping_items", column: "task_id", parent: "tasks"},
	{name: "decisions", column: "task_id", parent: "tasks", refs: []trashRef{{"decided_by", "users", false}}},
	{name: "decision_options", column: "decision_id", parent: "decisions"},
	{name: "commissions", column: "task_id", parent: "tasks", refs: []trashRef{{"contractor_id", "contractors", false}}},
	{name: "commission_payments", column: "commission_id", parent: "commissions"},
	{name: "notifications", column: "task_id", parent: "tasks", members: "user_id",
		refs: []trashRef{{"actor_id", "users", false}, {"mail_id", "mail_outbox", false}}},
}

// trashLink is a table that connects a task with a row that may belong to another one.
type trashLink struct {
	name, source  string // source: what to read it from, where that is not the table itself
	other, otherT string // the column of the other end, and its table
}

var trashLinks = []trashLink{
	{name: "task_dependencies", other: "blocked_by_id", otherT: "tasks"},
	{name: "task_option_dependencies", other: "option_id", otherT: "decision_options"},
	{name: "task_decision_dependencies", other: "decision_id", otherT: "decisions"},
	{name: linkRepeats, source: `(SELECT id AS task_id, repeat_of FROM tasks WHERE repeat_of IS NOT NULL)`, other: "repeat_of", otherT: "tasks"},
}

// linkRepeats is tasks.repeat_of: that a task follows a done one.
const linkRepeats = "repeats"

type trashRow map[string]any

func (r trashRow) id(column string) int64 {
	switch v := r[column].(type) {
	case int64:
		return v
	case json.Number:
		n, _ := v.Int64()
		return n
	}
	return 0
}

// trashData is the content of trash.data.
type trashData struct {
	Rows map[string][]trashRow `json:"rows"` // by table
	// Links have at least one end in the task. The other one may be deleted meanwhile, or lie in the trash
	// itself: whichever is restored first leaves the link with the one that is still there.
	Links map[string][]trashRow `json:"links"`
	// Categories of the statuses the tasks stood in, for the case that one is gone or changed.
	Categories map[int64]string `json:"categories"`
}

// readRows returns whole rows, every column by its name.
func readRows(ctx context.Context, q Queryer, query string, args ...any) ([]trashRow, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var list []trashRow
	for rows.Next() {
		values, dest := make([]any, len(cols)), make([]any, len(cols))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		r := trashRow{}
		for i, c := range cols {
			r[c] = values[i]
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// trashContent reads everything the tasks are made of, before they are deleted.
func trashContent(ctx context.Context, tx *Tx, tasks []int64) (*trashData, error) {
	d := &trashData{Rows: map[string][]trashRow{}, Links: map[string][]trashRow{}, Categories: map[int64]string{}}
	ids := map[string][]int64{}
	for _, t := range trashTables {
		column, parents := "id", tasks
		if t.parent != "" {
			column, parents = t.column, ids[t.parent]
		}
		in, args := In(parents)
		rows, err := readRows(ctx, tx, `SELECT * FROM `+t.name+` WHERE `+column+` IN (`+in+`)`, args...)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			continue
		}
		d.Rows[t.name] = rows
		for _, r := range rows {
			ids[t.name] = append(ids[t.name], r.id("id"))
		}
	}
	for _, l := range trashLinks {
		source := l.source
		if source == "" {
			source = l.name
		}
		in, args := In(tasks)
		others, otherArgs := In(ids[l.otherT])
		rows, err := readRows(ctx, tx, `SELECT * FROM `+source+` WHERE task_id IN (`+in+`) OR `+l.other+` IN (`+others+`)`,
			slices.Concat(args, otherArgs)...)
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			d.Links[l.name] = rows
		}
	}
	for _, r := range d.Rows["tasks"] {
		var category string
		if err := tx.QueryRowContext(ctx, `SELECT category FROM statuses WHERE id = ?`, r.id("status_id")).Scan(&category); err != nil {
			return nil, err
		}
		d.Categories[r.id("status_id")] = category
	}
	return d, nil
}

// intoTrash writes the row for a task that was just deleted.
func (s *Store) intoTrash(ctx context.Context, tx *Tx, actorID int64, t *taskRow, d *trashData) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO trash (task_id, project_id, number, title, parent_title, subtasks, deleted_by, deleted_at, data)
		VALUES (?, ?, ?, ?, (SELECT title FROM tasks WHERE id = ?), ?, ?, ?, ?)`,
		t.ID, t.ProjectID, t.Number, t.Title, t.ParentID, len(d.Rows["tasks"])-1, actorID, Now(), string(raw))
	return err
}

// TrashedTask is a line of the trash.
type TrashedTask struct {
	TaskID       int64   `json:"task_id"`
	ProjectID    int64   `json:"project_id"`
	Ref          string  `json:"ref"`
	Title        string  `json:"title"`
	ParentTitle  *string `json:"parent_title"` // of a subtask that was deleted alone
	SubtaskCount int     `json:"subtask_count"`
	DeletedBy    *User   `json:"deleted_by"`
	DeletedAt    Time    `json:"deleted_at"`
	ExpiresAt    Time    `json:"expires_at"` // when it goes for good
}

// Trash lists the deleted tasks of a project, the latest first.
func (s *Store) Trash(ctx context.Context, q Queryer, projectID int64) ([]TrashedTask, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT x.task_id, x.project_id, p.key, x.number, x.title, x.parent_title, x.subtasks, x.deleted_at,
		       u.id, u.name, u.email, u.avatar_url
		FROM trash x JOIN projects p ON p.id = x.project_id LEFT JOIN users u ON u.id = x.deleted_by
		WHERE x.project_id = ? ORDER BY x.deleted_at DESC, x.task_id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []TrashedTask{}
	for rows.Next() {
		var t TrashedTask
		var key string
		var number int64
		var by nullableUser
		if err := rows.Scan(append([]any{&t.TaskID, &t.ProjectID, &key, &number, &t.Title, &t.ParentTitle, &t.SubtaskCount, &t.DeletedAt},
			by.dest()...)...); err != nil {
			return nil, err
		}
		t.Ref, t.DeletedBy = TaskRef(key, number), by.user()
		t.ExpiresAt = TimeOf(t.DeletedAt.AddDate(0, 0, TrashDays))
		list = append(list, t)
	}
	return list, rows.Err()
}

// TrashProjectID returns the project of a task in the trash, or ErrNotFound.
func (s *Store) TrashProjectID(ctx context.Context, q Queryer, taskID int64) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT project_id FROM trash WHERE task_id = ?`, taskID).Scan(&id)
	return id, notFound(err)
}

func (s *Store) publishTrashChanged(projectID, actorID int64) {
	s.hub.PublishToProject(projectID, events.TrashChanged, map[string]any{"project_id": projectID, "actor_id": actorID})
}

// restoration is one run of RestoreTask.
type restoration struct {
	s       *Store
	tx      *Tx
	project int64
	data    *trashData
	columns map[string][]string // of the tables, as they are now
}

// RestoreTask takes a task out of the trash with everything that was on it, under its old id and number.
//
//   - undo: right after deleting it. It gets its old place in the column; otherwise it goes to the end, where
//     it is found, and mails and pushes that were still waiting for it are not sent any more.
//   - A subtask goes back under its parent if that is there and still a task of its own; else it becomes one.
//   - If its status is gone it gets the first one of the same category, else the first of the project.
//   - A dependency comes back if its other end is there and it closes no cycle. If the other end is in the
//     trash too, it comes back with that.
//   - Labels, providers and memberships that are gone meanwhile stay gone.
//
// Nothing is logged and nobody is notified. Events: task.created for the task and its subtasks, task.updated
// and task.detail_changed for the others it touches, trash.changed. ErrNotFound if it is not in the trash.
func (s *Store) RestoreTask(ctx context.Context, actorID, taskID int64, undo bool) error {
	return s.Tx(ctx, func(tx *Tx) error {
		r := &restoration{s: s, tx: tx, columns: map[string][]string{}}
		var raw string
		if err := tx.QueryRowContext(ctx, `DELETE FROM trash WHERE task_id = ? RETURNING project_id, data`, taskID).Scan(&r.project, &raw); err != nil {
			return notFound(err)
		}
		var err error
		if r.data, err = parseTrash(raw); err != nil {
			return err
		}
		// A decision names its option and the option its decision: the check is for the end.
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
			return err
		}
		moved, err := r.tasks(ctx, taskID, undo)
		if err != nil {
			return err
		}
		links, waiting, err := r.links(ctx)
		if err != nil {
			return err
		}
		before, err := s.needsBefore(ctx, tx, waiting...)
		if err != nil {
			return err
		}
		if err := r.rows(ctx); err != nil {
			return err
		}
		if err := r.link(ctx, links); err != nil {
			return err
		}
		restored := []int64{}
		for _, t := range r.data.Rows["tasks"] {
			restored = append(restored, t.id("id"))
		}
		if !undo {
			in, args := In(restored)
			for _, column := range []string{"mail_at", "push_at"} {
				if _, err := tx.ExecContext(ctx, `UPDATE notifications SET `+column+` = ? WHERE `+column+` IS NULL AND task_id IN (`+in+`)`,
					append([]any{s.notifyNow()}, args...)...); err != nil {
					return err
				}
			}
		}

		updated, err := s.needsAfter(ctx, tx, actorID, before)
		if err != nil {
			return err
		}
		for _, m := range moved {
			more, err := s.statusApplied(ctx, tx, actorID, m.id, m.from, m.to)
			if err != nil {
				return err
			}
			updated = append(updated, more...)
		}
		cur, err := s.taskRow(ctx, tx, taskID)
		if err != nil {
			return err
		}
		follow := []int64{taskID}
		var detail []int64
		if cur.ParentID != nil {
			follow = append(follow, *cur.ParentID)
			detail = append(detail, *cur.ParentID)
		}
		more, err := s.followSubtasks(ctx, tx, actorID, follow...)
		if err != nil {
			return err
		}
		updated = append(updated, more...)
		// Whoever is at the other end of a link shows it.
		in, args := In(restored)
		far, err := queryIDs(ctx, tx, `
			SELECT blocked_by_id FROM task_dependencies WHERE task_id IN (`+in+`)
			UNION SELECT task_id FROM task_dependencies WHERE blocked_by_id IN (`+in+`)
			UNION SELECT d.task_id FROM `+onDecisionsSQL+` od JOIN decisions d ON d.id = od.decision_id WHERE od.task_id IN (`+in+`)
			UNION SELECT od.task_id FROM `+onDecisionsSQL+` od JOIN decisions d ON d.id = od.decision_id WHERE d.task_id IN (`+in+`)
			UNION SELECT repeat_of FROM tasks WHERE repeat_of IS NOT NULL AND id IN (`+in+`)`,
			slices.Concat(args, args, args, args, args)...)
		if err != nil {
			return err
		}
		detail = append(detail, far...)
		isNew := func(id int64) bool { return slices.Contains(restored, id) }
		updated = slices.DeleteFunc(append(updated, detail...), isNew)
		detail = slices.DeleteFunc(detail, isNew)
		slices.SortFunc(restored, func(a, b int64) int { // the task before its subtasks
			if a == taskID || b == taskID {
				return map[bool]int{true: -1, false: 1}[a == taskID]
			}
			return int(a - b)
		})
		tx.AfterCommit(func() {
			for _, id := range restored {
				s.PublishTaskCreated(ctx, actorID, id)
			}
		})
		s.tasksChanged(ctx, tx, actorID, updated, detail)
		tx.AfterCommit(func() { s.publishTrashChanged(r.project, actorID) })
		return nil
	})
}

func parseTrash(raw string) (*trashData, error) {
	d := &trashData{}
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.UseNumber() // ids stay whole numbers
	if err := dec.Decode(d); err != nil {
		return nil, fmt.Errorf("trash: %w", err)
	}
	return d, nil
}

func (r *restoration) exists(ctx context.Context, table string, id int64) (ok bool, err error) {
	err = r.tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = ?)`, id).Scan(&ok)
	return ok, err
}

// recategorized is a task that comes back into another category than it had.
type recategorized struct {
	id       int64
	from, to string
}

// tasks settles where the tasks go: parent, status and position.
func (r *restoration) tasks(ctx context.Context, root int64, undo bool) (moved []recategorized, err error) {
	for _, t := range r.data.Rows["tasks"] {
		delete(t, "repeat_of") // a link
		id, status := t.id("id"), t.id("status_id")
		own := false // place it at the end
		if id == root {
			own = !undo
			if parent := t.id("parent_id"); parent != 0 {
				var top bool
				if err := r.tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM tasks WHERE id = ? AND parent_id IS NULL)`, parent).Scan(&top); err != nil {
					return nil, err
				}
				if !top {
					t["parent_id"], own = nil, true
				}
			}
		}
		was := r.data.Categories[status]
		var now string
		switch err := r.tx.QueryRowContext(ctx, `SELECT category FROM statuses WHERE id = ?`, status).Scan(&now); {
		case errors.Is(notFound(err), ErrNotFound):
			if err := r.tx.QueryRowContext(ctx, `
				SELECT id, category FROM statuses WHERE project_id = ? ORDER BY category <> ?, position, id LIMIT 1`, r.project, was).Scan(&status, &now); err != nil {
				return nil, err
			}
			t["status_id"], own = status, own || id == root
		case err != nil:
			return nil, err
		}
		if now != was {
			moved = append(moved, recategorized{id, was, now})
		}
		if own {
			var parent *int64
			if p := t.id("parent_id"); p != 0 {
				parent = &p
			}
			if t["position"], err = r.s.endPosition(ctx, r.tx, r.project, status, parent); err != nil {
				return nil, err
			}
		}
	}
	// The subtasks first: what becomes of the task depends on them.
	slices.SortStableFunc(moved, func(a, b recategorized) int {
		return map[bool]int{true: 1}[a.id == root] - map[bool]int{true: 1}[b.id == root]
	})
	return moved, nil
}

// links returns the links whose ends are both there once the rows are back, and the tasks outside that will
// depend on something in them. One whose other end is in the trash as well is left with that.
func (r *restoration) links(ctx context.Context) (map[string][]trashRow, []int64, error) {
	here := map[string]map[int64]bool{}
	for table, rows := range r.data.Rows {
		here[table] = map[int64]bool{}
		for _, row := range rows {
			here[table][row.id("id")] = true
		}
	}
	links := map[string][]trashRow{}
	var waiting []int64
	for _, l := range trashLinks {
		for _, row := range r.data.Links[l.name] {
			table, id := "tasks", row.id("task_id")
			if here[table][id] {
				table, id = l.otherT, row.id(l.other)
			} else {
				waiting = append(waiting, id)
			}
			if !here[table][id] {
				there, err := r.exists(ctx, table, id)
				if err != nil {
					return nil, nil, err
				}
				if !there {
					if err := r.handOver(ctx, l.name, row, table, id); err != nil {
						return nil, nil, err
					}
					continue
				}
			}
			links[l.name] = append(links[l.name], row)
		}
	}
	return links, waiting, nil
}

// handOver adds a link to the task in the trash that the given row belongs to, if there is one.
func (r *restoration) handOver(ctx context.Context, link string, row trashRow, table string, id int64) error {
	var taskID int64
	var raw string
	err := r.tx.QueryRowContext(ctx, `
		SELECT x.task_id, x.data FROM trash x, json_each(x.data, '$.rows.' || ?) e WHERE e.value ->> 'id' = ?`, table, id).Scan(&taskID, &raw)
	if err = notFound(err); errors.Is(err, ErrNotFound) {
		return nil // deleted for good: the link goes with it
	}
	if err != nil {
		return err
	}
	d, err := parseTrash(raw)
	if err != nil {
		return err
	}
	if d.Links == nil {
		d.Links = map[string][]trashRow{}
	}
	d.Links[link] = append(d.Links[link], row)
	out, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = r.tx.ExecContext(ctx, `UPDATE trash SET data = ? WHERE task_id = ?`, string(out), taskID)
	return err
}

// rows writes the rows back.
func (r *restoration) rows(ctx context.Context) error {
	members, err := r.s.ProjectMemberIDs(ctx, r.tx, r.project)
	if err != nil {
		return err
	}
	for _, t := range trashTables {
	rows:
		for _, row := range r.data.Rows[t.name] {
			if t.members != "" && !slices.Contains(members, row.id(t.members)) {
				continue
			}
			for _, ref := range t.refs {
				if row[ref.column] == nil {
					continue
				}
				there, err := r.exists(ctx, ref.table, row.id(ref.column))
				if err != nil {
					return err
				}
				if !there && ref.drop {
					continue rows
				}
				if !there {
					row[ref.column] = nil
				}
			}
			if t.name == "attachments" {
				// A picture that the text of another task shows has stayed behind (deleteTask).
				res, err := r.tx.ExecContext(ctx, `UPDATE attachments SET task_id = ? WHERE id = ?`, row.id("task_id"), row.id("id"))
				if err != nil {
					return err
				}
				if n, err := res.RowsAffected(); err != nil {
					return err
				} else if n > 0 {
					continue
				}
			}
			if err := r.insert(ctx, t.name, row); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *restoration) insert(ctx context.Context, table string, row trashRow) error {
	columns := r.columns[table]
	if columns == nil {
		rows, err := r.tx.QueryContext(ctx, `SELECT name FROM pragma_table_info(?)`, table)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			columns = append(columns, name)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()
		r.columns[table] = columns
	}
	var names []string
	var args []any
	for _, name := range slices.Sorted(maps.Keys(row)) {
		if !slices.Contains(columns, name) {
			continue // dropped by a migration meanwhile
		}
		value := row[name]
		if n, ok := value.(json.Number); ok {
			if whole, err := n.Int64(); err == nil {
				value = whole
			} else if value, err = n.Float64(); err != nil {
				return err
			}
		}
		names, args = append(names, name), append(args, value)
	}
	_, err := r.tx.ExecContext(ctx, `INSERT INTO `+table+` (`+strings.Join(names, ", ")+`) VALUES (`+
		strings.TrimSuffix(strings.Repeat("?, ", len(names)), ", ")+`)`, args...)
	if err != nil {
		return fmt.Errorf("trash: %s: %w", table, err)
	}
	return nil
}

func (r *restoration) link(ctx context.Context, links map[string][]trashRow) error {
	for _, l := range trashLinks {
		for _, row := range links[l.name] {
			taskID, other := row.id("task_id"), row.id(l.other)
			switch l.name {
			case linkRepeats:
				// Unless the done task has been given a repetition of its own meanwhile.
				if _, err := r.tx.ExecContext(ctx, `
					UPDATE tasks SET repeat_of = ?1 WHERE id = ?2 AND repeat_of IS NULL
					AND NOT EXISTS (SELECT 1 FROM tasks WHERE repeat_of = ?1 OR (id = ?1 AND repeat_every IS NOT NULL))`, other, taskID); err != nil {
					return err
				}
				continue
			case "task_dependencies":
				cycle, err := closesCycle(ctx, r.tx, taskID, other)
				if err != nil {
					return err
				}
				if cycle {
					continue // the plan has been turned round meanwhile
				}
			}
			if row["created_by"] != nil {
				there, err := r.exists(ctx, "users", row.id("created_by"))
				if err != nil {
					return err
				}
				if !there {
					row["created_by"] = nil
				}
			}
			if err := r.insert(ctx, l.name, row); err != nil {
				return err
			}
		}
	}
	return nil
}

// PurgeTask deletes a task in the trash for good and returns the names of its files, which the caller
// removes. ErrNotFound if it is not there.
func (s *Store) PurgeTask(ctx context.Context, actorID, taskID int64) (files []string, err error) {
	err = s.Tx(ctx, func(tx *Tx) error {
		files, err = s.purge(ctx, tx, actorID, `task_id = ?`, taskID)
		if err == nil && files == nil {
			err = ErrNotFound
		}
		return err
	})
	return files, err
}

// EmptyTrash deletes for good what has been in the trash for TrashDays at the given time, and returns the
// names of the files that went with it.
func (s *Store) EmptyTrash(ctx context.Context, now time.Time) (files []string, err error) {
	err = s.Tx(ctx, func(tx *Tx) error {
		files, err = s.purge(ctx, tx, 0, `deleted_at <= ?`, TimeOf(now.AddDate(0, 0, -TrashDays)))
		return err
	})
	return files, err
}

// purge returns nil when there was nothing to delete, and an empty list when no file went with it.
func (s *Store) purge(ctx context.Context, tx *Tx, actorID int64, where string, args ...any) ([]string, error) {
	rows, err := readRows(ctx, tx, `SELECT x.project_id, e.value ->> 'stored_name' AS file
		FROM trash x LEFT JOIN json_each(x.data, '$.rows.attachments') e WHERE `+where, args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM trash WHERE `+where, args...); err != nil {
		return nil, err
	}
	known, err := s.StoredNames(ctx, tx) // a picture that another task shows stays
	if err != nil {
		return nil, err
	}
	files, projects := []string{}, []int64{}
	for _, r := range rows {
		projects = append(projects, r.id("project_id"))
		if name, ok := r["file"].(string); ok && !known[name] {
			files = append(files, name)
		}
	}
	tx.AfterCommit(func() {
		for _, id := range uniqueIDs(projects) {
			s.publishTrashChanged(id, actorID)
		}
	})
	return files, nil
}
