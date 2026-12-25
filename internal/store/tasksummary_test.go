package store

import (
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/events"
)

func TestTaskSummary(t *testing.T) {
	s := newTestStore(t)
	d := s.DB()
	owner, max := dbtest.User(t, d, "Olga"), dbtest.User(t, d, "Max")
	p := dbtest.Project(t, d, "BEE", owner)
	ops := dbtest.Project(t, d, "OPS", max) // Olga is not a member
	now := dbtest.Now()

	plain := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, Title: "plain"})
	main := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, Title: "main", StatusID: p.InProgress, Priority: dbtest.Prio(3),
		AssigneeID: max, DueDate: "2027-01-31", PlannedStartDate: "2027-01-10"})
	sub1 := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, Title: "sub 1", ParentID: main, StatusID: p.Done})
	dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, Title: "sub 2", ParentID: main, StatusID: p.Ready})
	blockerOpen := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: ops.ID, Title: "foreign blocker"})
	blockerDone := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, Title: "done blocker", StatusID: p.Done})
	waiting := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, Title: "waits for main"})
	dbtest.Dependency(t, d, main, blockerOpen)
	dbtest.Dependency(t, d, main, blockerDone)
	dbtest.Dependency(t, d, waiting, main)
	dbtest.Dependency(t, d, plain, blockerDone)

	l1 := dbtest.Exec(t, d, `INSERT INTO labels (project_id, name, color) VALUES (?, 'bug', '#f00')`, p.ID)
	l2 := dbtest.Exec(t, d, `INSERT INTO labels (project_id, name, color) VALUES (?, 'ui', '#0f0')`, p.ID)
	dbtest.Exec(t, d, `INSERT INTO task_labels (task_id, label_id) VALUES (?, ?), (?, ?)`, main, l2, main, l1)
	for i := 0; i < 2; i++ {
		dbtest.Exec(t, d, `INSERT INTO comments (task_id, author_id, body, created_at, updated_at) VALUES (?, ?, 'hi', ?, ?)`, main, owner, now, now)
	}
	dbtest.Exec(t, d, `INSERT INTO attachments (project_id, task_id, filename, stored_name, content_type, size, uploader_id, created_at)
		VALUES (?, ?, 'a.png', 'x1', 'image/png', 1, ?, ?)`, p.ID, main, owner, now)
	dbtest.Exec(t, d, `INSERT INTO attachments (project_id, task_id, filename, stored_name, content_type, size, uploader_id, created_at)
		VALUES (?, NULL, 'inline.png', 'x2', 'image/png', 1, ?, ?)`, p.ID, owner, now)
	item := func(state string, qty int, price any) {
		dbtest.Exec(t, d, `INSERT INTO shopping_items (task_id, name, quantity, unit_price_cents, state, position, created_by, created_at, updated_at)
			VALUES (?, 'x', ?, ?, ?, 1, ?, ?, ?)`, main, qty, price, state, owner, now, now)
	}
	item("open", 2, 799)
	item("open", 1, 3000)
	item("open", 5, nil) // no price: counts, adds nothing
	item("ordered", 1, 10000)
	item("bought", 1, 20000)
	dbtest.Exec(t, d, `INSERT INTO decisions (task_id, question, state, created_by, created_at, updated_at)
		VALUES (?, 'a?', 'open', ?, ?, ?), (?, 'b?', 'decided', ?, ?, ?)`, main, owner, now, now, main, owner, now, now)
	commission := func(state string, price any, payments ...int) {
		id := dbtest.Exec(t, d, `INSERT INTO commissions (task_id, title, state, state_since, quote_cents, position, created_by, created_at, updated_at)
			VALUES (?, 'x', ?, ?, ?, 1, ?, ?, ?)`, main, state, now, price, owner, now, now)
		for _, cents := range payments {
			dbtest.Exec(t, d, `INSERT INTO commission_payments (commission_id, amount_cents, date, created_at) VALUES (?, ?, '2027-01-01', ?)`, id, cents, now)
		}
	}
	commission("planned", nil)
	commission("quoted", 100, 100)
	commission("done", 100, 60, 39) // finished but not paid: still something to do
	commission("done", 100, 60, 40)
	commission("done", nil, 60) // a deposit, and nobody knows the rest
	commission("done", nil, 60, 0)
	commission("done", 0)
	commission("done", 0, 0)
	commission("rejected", 100)

	dbtest.Exec(t, d, `UPDATE tasks SET description = ? WHERE id = ?`, "- [ ] a\n- [X] b\n- [x] c\n\n> - [ ] quoted", main)

	got, err := s.TaskSummary(ctx, d, main)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ref != "BEE-2" || got.Number != 2 || got.ProjectID != p.ID || got.ParentID != nil || got.Title != "main" ||
		got.StatusID != p.InProgress || got.StatusCategory != "active" || got.Priority != PriorityUrgent {
		t.Errorf("basics: %+v", got)
	}
	if len(got.Assignees) != 1 || got.Assignees[0].ID != max || got.Assignees[0].Name != "Max" {
		t.Errorf("assignees: %+v", got.Assignees)
	}
	if !reflect.DeepEqual(got.LabelIDs, []int64{l1, l2}) {
		t.Errorf("labels: %v", got.LabelIDs)
	}
	if got.DueDate == nil || *got.DueDate != "2027-01-31" || got.PlannedStartDate == nil || *got.PlannedStartDate != "2027-01-10" ||
		got.StartedAt == nil || got.CompletedAt != nil || got.CreatedAt.IsZero() {
		t.Errorf("dates: %+v", got)
	}
	want := map[string]int{"boxes": 3, "boxes ticked": 2, "subtasks": 2, "subtasks done": 1, "blocked by": 2, "blocks": 1, "comments": 2, "attachments": 1,
		"decisions": 1, "commissions": 5, "shopping": 3, "cents": 2*799 + 3000}
	have := map[string]int{"boxes": got.ChecklistCount, "boxes ticked": got.ChecklistDoneCount, "subtasks": got.SubtaskCount, "subtasks done": got.SubtaskDoneCount, "blocked by": got.BlockedByCount,
		"blocks": got.BlocksCount, "comments": got.CommentCount, "attachments": got.AttachmentCount,
		"decisions": got.OpenDecisionCount, "commissions": got.CommissionOpenCount, "shopping": got.ShoppingOpenCount,
		"cents": int(got.ShoppingOpenCents)}
	if !reflect.DeepEqual(have, want) {
		t.Errorf("derived fields:\n got %v\nwant %v", have, want)
	}
	if !got.Blocked || len(got.OpenBlockerIDs) != 1 || got.OpenBlockerIDs[0] == plain {
		t.Errorf("main has one open blocker: blocked %v by %v", got.Blocked, got.OpenBlockerIDs)
	}

	// A task whose only blocker is done is not blocked; a bare task has empty, non-null lists.
	pl, _ := s.TaskSummary(ctx, d, plain)
	if pl.Blocked || pl.OpenBlockerIDs == nil || len(pl.OpenBlockerIDs) != 0 || pl.BlockedByCount != 1 || pl.Assignees == nil || len(pl.Assignees) != 0 || pl.LabelIDs == nil || len(pl.LabelIDs) != 0 || pl.Priority != PriorityMedium {
		t.Errorf("plain: %+v", pl)
	}
	sb, _ := s.TaskSummary(ctx, d, sub1)
	if sb.ParentID == nil || *sb.ParentID != main || !sb.IsDone() || sb.CompletedAt == nil || sb.StartedAt == nil {
		t.Errorf("subtask: %+v", sb)
	}
	w, _ := s.TaskSummary(ctx, d, waiting)
	if !w.Blocked {
		t.Error("waiting is not blocked")
	}
	if _, err := s.TaskSummary(ctx, d, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown task: %v", err)
	}

	// The JSON has exactly the contract's keys.
	raw, _ := json.Marshal(got)
	var obj map[string]any
	json.Unmarshal(raw, &obj)
	var keys []string
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	wantKeys := strings.Fields(`assignees attachment_count blocked blocked_by_count blocks_count checklist_count checklist_done_count comment_count commission_open_count commissioned
		completed_at created_at due_date id inherited_label_ids label_ids number open_blocker_ids open_decision_count parent_id planned_start_date position priority
		project_id ref repeat repeat_next shopping_open_cents shopping_open_count started_at status_category status_id subtask_count
		subtask_done_count subtask_not_needed_count not_needed title updated_at waiting_decisions`)
	sort.Strings(wantKeys)
	if !reflect.DeepEqual(keys, wantKeys) {
		t.Errorf("json keys:\n got %v\nwant %v", keys, wantKeys)
	}
	if obj["priority"] != "urgent" || obj["parent_id"] != nil || obj["completed_at"] != nil {
		t.Errorf("json values: %s", raw)
	}

	// Tails: board query and a join.
	board, err := s.TaskSummaries(ctx, d, `WHERE t.project_id = ? AND t.parent_id IS NULL ORDER BY t.position`, p.ID)
	if err != nil || len(board) != 4 || board[0].ID != plain {
		t.Errorf("board: %d tasks, %v", len(board), err)
	}
	blockers, err := s.TaskSummaries(ctx, d, `JOIN task_dependencies d ON d.blocked_by_id = t.id WHERE d.task_id = ? ORDER BY t.id`, main)
	if err != nil || len(blockers) != 2 {
		t.Fatalf("blockers: %d, %v", len(blockers), err)
	}
	none, err := s.TaskSummaries(ctx, d, `WHERE t.id = -1`)
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("empty result: %v, %v", none, err)
	}
	byID, err := s.TaskSummariesByID(ctx, d, []int64{main, 999, plain})
	if err != nil || len(byID) != 2 || byID[main].Title != "main" {
		t.Errorf("by id: %v, %v", byID, err)
	}
	if m, err := s.TaskSummariesByID(ctx, d, nil); err != nil || len(m) != 0 {
		t.Errorf("by id, empty: %v, %v", m, err)
	}

	// Olga cannot see OPS: its task is sent in the restricted form. Max sees both.
	if err := s.RestrictTaskSummaries(ctx, d, owner, blockers, board); err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(blockers)
	if string(raw[:44]) != `[{"id":5,"ref":"OPS-1","restricted":true},{"` || blockers[1].Restricted || board[0].Restricted {
		t.Errorf("restricted form: %s", raw)
	}
	if err := s.RestrictTaskSummaries(ctx, d, max, blockers); err != nil {
		t.Fatal(err)
	}
	if blockers[0].Restricted || !blockers[1].Restricted {
		t.Errorf("for Max: OPS visible %v, BEE visible %v", !blockers[0].Restricted, !blockers[1].Restricted)
	}
	_ = blockerOpen
}

func TestTaskRef(t *testing.T) {
	if TaskRef("BEE", 42) != "BEE-42" {
		t.Error("TaskRef")
	}
	tests := []struct {
		in   string
		key  string
		n    int64
		want bool
	}{
		{"BEE-42", "BEE", 42, true}, {"bee-7", "BEE", 7, true}, {"A1-1", "A1", 1, true},
		{"BEE", "", 0, false}, {"BEE-", "", 0, false}, {"-4", "", 0, false}, {"BEE-x", "", 0, false}, {"BEE-0", "", 0, false}, {"", "", 0, false},
	}
	for _, tt := range tests {
		key, n, ok := ParseTaskRef(tt.in)
		if ok != tt.want || key != tt.key || n != tt.n {
			t.Errorf("ParseTaskRef(%q) = %q, %d, %v", tt.in, key, n, ok)
		}
	}
}

func TestActivityNotifyPublish(t *testing.T) {
	s := newTestStore(t)
	d := s.DB()
	olga, max, sam := dbtest.User(t, d, "Olga"), dbtest.User(t, d, "Max"), dbtest.User(t, d, "Sam")
	p := dbtest.Project(t, d, "BEE", olga)
	dbtest.Member(t, d, p.ID, max, "member")
	parent := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, Title: "parent"})
	task := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, Title: "child", ParentID: parent})

	subOlga, subMax, subSam := s.Hub().Subscribe(olga), s.Hub().Subscribe(max), s.Hub().Subscribe(sam)

	// Activity rows.
	if err := s.AddActivity(ctx, d, task, olga, ActStatusChanged, Change{From: "Ready", To: "Done"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddActivity(ctx, d, task, olga, ActTaskCreated, nil); err != nil {
		t.Fatal(err)
	}
	var kind, data string
	d.QueryRow(`SELECT kind, data FROM activity ORDER BY id LIMIT 1`).Scan(&kind, &data)
	if kind != "status_changed" || data != `{"from":"Ready","to":"Done"}` {
		t.Errorf("activity: %s %s", kind, data)
	}
	d.QueryRow(`SELECT data FROM activity ORDER BY id DESC LIMIT 1`).Scan(&data)
	if data != `{}` {
		t.Errorf("activity without data: %s", data)
	}

	// Notifications: to Max, not to the actor, not to a non-member; published after the commit.
	err := s.Tx(ctx, func(tx *Tx) error {
		for _, to := range []int64{max, olga, sam, 0} {
			if err := s.Notify(ctx, tx, to, NotifyAssigned, task, olga); err != nil {
				return err
			}
		}
		silent(t, subMax) // nothing before the commit
		return s.Notify(ctx, tx, max, NotifyUnblocked, task, 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	typ, ev := next(t, subMax)
	n := ev["notification"].(map[string]any)
	if typ != "notification.created" || ev["project_id"].(float64) != float64(p.ID) || ev["actor_id"].(float64) != float64(olga) ||
		n["kind"] != "assigned" || n["read"] != false || n["task"].(map[string]any)["ref"] != "BEE-2" ||
		n["actor"].(map[string]any)["name"] != "Olga" {
		t.Errorf("event: %s %v", typ, ev)
	}
	_, ev = next(t, subMax)
	if n := ev["notification"].(map[string]any); n["kind"] != "unblocked" || n["actor"] != nil || ev["actor_id"] != nil {
		t.Errorf("system notification: %v", ev)
	}
	silent(t, subOlga)
	silent(t, subSam)
	if c := dbtest.Count(t, d, `SELECT count(*) FROM notifications`); c != 2 {
		t.Errorf("notifications = %d, want 2", c)
	}
	// A rolled-back transaction notifies nobody.
	s.Tx(ctx, func(tx *Tx) error {
		s.Notify(ctx, tx, max, NotifyMentioned, task, olga)
		return errors.New("rollback")
	})
	silent(t, subMax)

	dbtest.Exec(t, d, `UPDATE notifications SET read_at = ? WHERE kind = 'unblocked'`, dbtest.Now())
	list, err := s.Notifications(ctx, d, `WHERE n.user_id = ? ORDER BY n.id DESC`, max)
	if err != nil || len(list) != 2 || !list[0].Read || list[1].Read || list[1].Task.Title != "child" || list[1].UserID != max {
		t.Errorf("list: %+v, %v", list, err)
	}
	if l, err := s.Notifications(ctx, d, `WHERE n.user_id = ?`, sam); err != nil || l == nil || len(l) != 0 {
		t.Errorf("empty list: %v, %v", l, err)
	}

	// Task events go to the members only, with fresh summaries.
	s.PublishTaskCreated(ctx, olga, task)
	for _, sub := range []*events.Subscription{subOlga, subMax} {
		typ, ev := next(t, sub)
		if typ != "task.created" || ev["actor_id"].(float64) != float64(olga) || ev["task"].(map[string]any)["title"] != "child" {
			t.Errorf("task.created: %s %v", typ, ev)
		}
	}
	silent(t, subSam)

	s.PublishTaskUpdated(ctx, max, task, parent, task, 999)
	var refs []string
	for i := 0; i < 2; i++ {
		typ, ev := next(t, subOlga)
		if typ != "task.updated" {
			t.Errorf("type %s", typ)
		}
		refs = append(refs, ev["task"].(map[string]any)["ref"].(string))
	}
	if strings.Join(refs, ",") != "BEE-2,BEE-1" {
		t.Errorf("task.updated for %v", refs)
	}
	silent(t, subOlga)
	next(t, subMax)
	next(t, subMax)

	s.PublishTaskDeleted(p.ID, olga, task, &parent)
	typ, ev = next(t, subMax)
	if typ != "task.deleted" || ev["task_id"].(float64) != float64(task) || ev["parent_id"].(float64) != float64(parent) {
		t.Errorf("task.deleted: %v", ev)
	}
	s.PublishTaskDeleted(p.ID, olga, parent, nil)
	if _, ev = next(t, subMax); ev["parent_id"] != nil {
		t.Errorf("task.deleted of a top-level task: %v", ev)
	}
	s.PublishTaskDetailChanged(p.ID, olga, task)
	if typ, ev = next(t, subMax); typ != "task.detail_changed" || ev["task_id"].(float64) != float64(task) {
		t.Errorf("task.detail_changed: %v", ev)
	}

	s.PublishProjectUpdated(p.ID, olga)
	if typ, ev = next(t, subMax); typ != "project.updated" || ev["project_id"].(float64) != float64(p.ID) {
		t.Errorf("project.updated: %v", ev)
	}
	silent(t, subSam)
	s.PublishProjectUpdated(p.ID, olga, sam) // Sam was just removed, say
	if typ, _ = next(t, subSam); typ != "project.updated" {
		t.Errorf("removed member got %s", typ)
	}
	next(t, subMax)

	members, _ := s.ProjectMemberIDs(ctx, d, p.ID)
	dbtest.Exec(t, d, `DELETE FROM projects WHERE id = ?`, p.ID)
	s.PublishProjectDeleted(p.ID, olga, members)
	if typ, _ = next(t, subMax); typ != "project.deleted" {
		t.Errorf("got %s", typ)
	}
	silent(t, subSam)
}
