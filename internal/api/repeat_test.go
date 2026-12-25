package api

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// dayFrom is a date some days from today (the users of these tests live in UTC).
func dayFrom(days int) string { return time.Now().UTC().AddDate(0, 0, days).Format(store.DateFormat) }

func str(p *string) string {
	if p == nil {
		return "-"
	}
	return *p
}

// follower returns the task that was made when this one was done.
func (tm *team) follower(t *testing.T, id int64) tk {
	t.Helper()
	next := tm.task(t, id).RepeatNext
	if next == nil {
		t.Fatalf("nothing follows task %d", id)
	}
	return tm.task(t, next.ID)
}

func (tm *team) set(t *testing.T, id int64, in body) tk {
	t.Helper()
	var out tk
	tm.member.patch(taskPath(id), in).ok(t, 200, &out)
	return out
}

// Ticking off a task that repeats makes the next one; opening it again takes that back (item 98).
func TestRepeat(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	label := dbtest.Exec(t, tm.db, `INSERT INTO labels (project_id, name, color) VALUES (?, ?, ?)`, p.ID, "Garden", "#22c55e")
	other := tm.newTask(t, body{"title": "Other"})
	task := tm.newTask(t, body{"title": "Clean the gutter", "description": "- [x] ladder\n- [ ] bucket", "status_id": p.InProgress, "priority": "high",
		"label_ids": []int64{label}, "assignee_ids": []int64{tm.member.ID, tm.owner.ID}, "planned_start_date": dayFrom(-1), "due_date": dayFrom(1), "repeat": "week"})
	if str(task.Repeat) != "week" || task.RepeatNext != nil {
		t.Fatalf("created: %+v", task)
	}
	tm.member.post(taskPath(task.ID, "/shopping-items"), body{"name": "Gloves", "quantity": 2, "unit_price_cents": 500, "state": "bought"}).ok(t, 201, nil)
	tm.member.post(taskPath(task.ID, "/comments"), body{"body": "done with it soon"}).ok(t, 201, nil)
	tm.member.post(taskPath(task.ID, "/dependencies"), body{"blocked_by_id": other.ID}).ok(t, 200, nil)
	tm.viewer.put(taskPath(task.ID, "/watch"), nil).ok(t, 200, nil)
	news := len(tm.viewer.kinds(t))
	mail := len(tm.owner.kinds(t))

	tap := tm.viewer.listen()
	done := tm.set(t, task.ID, body{"status_id": p.Done})
	if done.Repeat != nil || done.RepeatNext == nil || str(done.RepeatNext.DueDate) != dayFrom(8) || done.StatusID != p.Done {
		t.Fatalf("done: %+v", done)
	}
	next := tm.follower(t, task.ID)
	if got := tap.events(); !slices.Contains(got, "task.created "+next.Ref) {
		t.Errorf("events: %q", got)
	}
	if next.Title != task.Title || next.Description != "- [ ] ladder\n- [ ] bucket" || next.StatusID != p.Idea || next.Priority != "high" ||
		!slices.Equal(next.LabelIDs, task.LabelIDs) || len(next.Assignees) != 2 || next.Assignees[0].ID != tm.member.ID ||
		str(next.PlannedStartDate) != dayFrom(6) || str(next.DueDate) != dayFrom(8) || str(next.Repeat) != "week" ||
		next.StartedAt != nil || next.CompletedAt != nil || next.BlockedByCount != 0 || next.CreatedBy.ID != tm.member.ID {
		t.Errorf("next: %+v", next)
	}
	if col := tm.column(t, p.Idea); !strings.HasPrefix(col, "Clean the gutter") {
		t.Errorf("not on top of its column: %s", col)
	}
	var items []store.ShoppingItem
	tm.viewer.get(taskPath(next.ID, "/shopping-items")).ok(t, 200, &items)
	if len(items) != 1 || items[0].Name != "Gloves" || items[0].Quantity != 2 || items[0].State != "open" || items[0].BoughtAt != nil {
		t.Errorf("shopping: %+v", items)
	}
	if got, want := activityOf(t, tm.viewer, next.ID), []string{`task_created {"repeats":"` + task.Ref + `","title":"Clean the gutter"}`}; !slices.Equal(got, want) {
		t.Errorf("history: %q", got)
	}
	// Watchers go along; the news is that the task is done, not that another one is planned.
	if n := len(tm.viewer.kinds(t)) - news; n != 1 {
		t.Errorf("the watcher got %d notifications", n)
	}
	if n := len(tm.owner.kinds(t)) - mail; n != 1 {
		t.Errorf("the other assignee got %d notifications", n)
	}
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM task_watches WHERE task_id = ? AND user_id = ? AND watching = 1`, next.ID, tm.viewer.ID); n != 1 {
		t.Error("the watcher does not watch the next one")
	}

	// Undo: the next one goes, the repetition comes back. As often as one likes.
	for range 2 {
		tap.events()
		back := tm.set(t, task.ID, body{"status_id": p.InProgress})
		if str(back.Repeat) != "week" || back.RepeatNext != nil {
			t.Fatalf("undone: %+v", back)
		}
		wantEvents(t, tap, "notification.created changed", fmt.Sprintf("task.deleted %d", next.ID), "task.updated "+task.Ref)
		tm.member.get(taskPath(next.ID)).fail(t, 404, "not_found")
		tm.member.post(taskPath(task.ID, "/move"), body{"status_id": p.Done}).ok(t, 200, &done) // dragged on the board
		if done.RepeatNext == nil || str(done.RepeatNext.DueDate) != dayFrom(8) {
			t.Fatalf("done again: %+v", done)
		}
		next = tm.follower(t, task.ID)
	}

	// Once somebody has touched the next one it stays, and there is never a second one.
	tm.set(t, next.ID, body{"title": "Clean both gutters"})
	if back := tm.set(t, task.ID, body{"status_id": p.Ready}); back.Repeat != nil || back.RepeatNext == nil {
		t.Errorf("opened: %+v", back)
	}
	tm.member.patch(taskPath(task.ID), body{"repeat": "month"}).fail(t, 422, "validation")
	if again := tm.set(t, task.ID, body{"status_id": p.Done}); again.RepeatNext.ID != next.ID {
		t.Errorf("done again: %+v", again)
	}

	// The chain goes on, and ends where it is set to never.
	tm.set(t, next.ID, body{"status_id": p.Done})
	third := tm.follower(t, next.ID)
	if third.Title != "Clean both gutters" || str(third.DueDate) != dayFrom(15) {
		t.Errorf("third: %+v", third)
	}
	tm.set(t, third.ID, body{"repeat": nil, "status_id": p.Done})
	if last := tm.task(t, third.ID); last.RepeatNext != nil || last.Repeat != nil {
		t.Errorf("ended: %+v", last)
	}
	log := activityOf(t, tm.viewer, third.ID)
	if !slices.Contains(log, `repeat_changed {"from":"week","to":null}`) {
		t.Errorf("history: %q", log)
	}
	// Deleting the done one leaves the next.
	tm.member.delete(taskPath(task.ID)).ok(t, 204, nil)
	tm.task(t, next.ID)
}

// What the next date is counted from.
func TestRepeatDates(t *testing.T) {
	tm := newTeam(t)
	for _, c := range []struct {
		name       string
		start, due int // days from today, 0: none
		wantStart  string
		wantDue    string
	}{
		{"late", 0, -3, "-", dayFrom(4)},
		{"three weeks late", -25, -22, dayFrom(3), dayFrom(6)},
		{"early", 0, 5, "-", dayFrom(12)},
		{"no date", 0, 0, "-", dayFrom(7)},
		{"only a start", -2, 0, dayFrom(5), "-"},
	} {
		in := body{"title": c.name, "repeat": "week"}
		if c.start != 0 {
			in["planned_start_date"] = dayFrom(c.start)
		}
		if c.due != 0 {
			in["due_date"] = dayFrom(c.due)
		}
		task := tm.newTask(t, in)
		tm.set(t, task.ID, body{"status_id": tm.p.Done})
		if next := tm.follower(t, task.ID); str(next.PlannedStartDate) != c.wantStart || str(next.DueDate) != c.wantDue {
			t.Errorf("%s: %s to %s, want %s to %s", c.name, str(next.PlannedStartDate), str(next.DueDate), c.wantStart, c.wantDue)
		}
	}

	// The 31st survives short months, until somebody picks another day.
	task := tm.newTask(t, body{"title": "Rent", "repeat": "month", "due_date": "2099-01-31"})
	var dates []string
	id := task.ID
	for range 3 {
		tm.set(t, id, body{"status_id": tm.p.Done})
		next := tm.follower(t, id)
		dates, id = append(dates, str(next.DueDate)), next.ID
	}
	tm.set(t, id, body{"due_date": "2099-04-29"})
	tm.set(t, id, body{"status_id": tm.p.Done})
	dates = append(dates, str(tm.follower(t, id).DueDate))
	if want := []string{"2099-02-28", "2099-03-31", "2099-04-30", "2099-05-29"}; !slices.Equal(dates, want) {
		t.Errorf("dates: %v, want %v", dates, want)
	}
}

// A task with subtasks is followed when it becomes done with the last of them.
func TestRepeatWithSubtasks(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	task := tm.newTask(t, body{"title": "Birthday", "repeat": "year", "due_date": dayFrom(10)})
	cake := tm.newTask(t, body{"title": "Cake", "parent_id": task.ID, "due_date": dayFrom(9), "description": "- [x] flour", "assignee_ids": []int64{tm.member.ID}})
	guests := tm.newTask(t, body{"title": "Guests", "parent_id": task.ID})
	tm.member.post(taskPath(cake.ID, "/dependencies"), body{"blocked_by_id": guests.ID}).ok(t, 200, nil)
	tm.member.post(taskPath(cake.ID, "/shopping-items"), body{"name": "Candles", "state": "bought"}).ok(t, 201, nil)

	if d := tm.set(t, guests.ID, body{"status_id": p.Done}); d.Parent.RepeatNext != nil {
		t.Fatalf("half done: %+v", d.Parent)
	}
	saved := tm.set(t, cake.ID, body{"status_id": p.Done})
	if saved.Parent == nil || saved.Parent.RepeatNext == nil || saved.RepeatNext != nil {
		t.Fatalf("the answer names what follows the task: %+v", saved.Parent)
	}
	next := tm.follower(t, task.ID)
	if next.StatusID != p.Idea || next.SubtaskCount != 2 || next.SubtaskDoneCount != 0 || names(next.Subtasks) != "Cake Guests" {
		t.Fatalf("next: %+v", next)
	}
	copied := tm.task(t, next.Subtasks[0].ID)
	due, _ := time.Parse(store.DateFormat, *next.DueDate)
	if str(copied.DueDate) != due.AddDate(0, 0, -1).Format(store.DateFormat) || copied.Description != "- [ ] flour" || len(copied.Assignees) != 1 ||
		len(copied.BlockedBy) != 1 || copied.BlockedBy[0].ID != next.Subtasks[1].ID || !copied.Blocked {
		t.Errorf("subtask: %+v", copied)
	}
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM shopping_items WHERE task_id = ? AND state = 'open'`, copied.ID); n != 1 {
		t.Errorf("%d shopping items", n)
	}

	// Taking back the subtask takes back everything.
	tap := tm.viewer.listen()
	if back := tm.set(t, cake.ID, body{"status_id": p.Ready}); str(back.Parent.Repeat) != "year" || back.Parent.RepeatNext != nil {
		t.Errorf("undone: %+v", back.Parent)
	}
	if got := tap.events(); !slices.Contains(got, fmt.Sprintf("task.deleted %d", next.ID)) || !slices.Contains(got, fmt.Sprintf("task.deleted %d", copied.ID)) {
		t.Errorf("events: %q", got)
	}
	// A subtask of the next one that was touched keeps it.
	tm.set(t, cake.ID, body{"status_id": p.Done})
	next = tm.follower(t, task.ID)
	tm.member.post(taskPath(next.Subtasks[1].ID, "/comments"), body{"body": "Ask Pia"}).ok(t, 201, nil)
	tm.set(t, cake.ID, body{"status_id": p.Ready})
	tm.task(t, next.ID)

	// Subtasks do not repeat themselves.
	tm.member.patch(taskPath(cake.ID), body{"repeat": "week"}).fail(t, 422, "validation")
	tm.member.post(tm.tasksPath(), body{"title": "x", "parent_id": task.ID, "repeat": "week"}).fail(t, 422, "validation")
	loose := tm.newTask(t, body{"title": "loose", "repeat": "week"})
	if sub := tm.set(t, loose.ID, body{"parent_id": task.ID}); sub.Repeat != nil {
		t.Errorf("became a subtask: %+v", sub)
	}
}

func TestRepeatEdges(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	for _, bad := range []any{"day", "", 7} {
		if r := tm.member.post(tm.tasksPath(), body{"title": "x", "repeat": bad}); r.Code != 422 && r.Code != 400 {
			t.Errorf("repeat %v: %d", bad, r.Code)
		}
	}
	tm.viewer.patch(taskPath(tm.newTask(t, body{"title": "x"}).ID), body{"repeat": "week"}).fail(t, 403, "forbidden")

	// Set on a task that is done: the next one is made at once. Never again: it stays as it is.
	done := tm.newTask(t, body{"title": "Filter", "status_id": p.Done})
	if now := tm.set(t, done.ID, body{"repeat": "3_months"}); now.RepeatNext == nil || now.Repeat != nil {
		t.Errorf("set when done: %+v", now)
	}
	// From one done column to another nothing happens again.
	var second store.Status
	tm.owner.post(fmt.Sprintf("/projects/%d/statuses", p.ID), body{"name": "Archive", "category": "done"}).ok(t, 201, &second)
	was := tm.follower(t, done.ID).ID
	if now := tm.set(t, done.ID, body{"status_id": second.ID}); now.RepeatNext.ID != was {
		t.Errorf("moved on: %+v", now.RepeatNext)
	}

	// A task that is not needed does not repeat.
	holder := tm.newTask(t, body{"title": "Floor"})
	var d struct {
		ID      int64
		Options []struct{ ID int64 }
	}
	tm.member.post(taskPath(holder.ID, "/decisions"), body{"question": "Tiles or vinyl?", "options": []body{{"title": "Tiles"}, {"title": "Vinyl"}}}).ok(t, 201, &d)
	idle := tm.newTask(t, body{"title": "Oil the wood", "repeat": "year"})
	tm.member.post(taskPath(idle.ID, "/option-dependencies"), body{"option_id": d.Options[0].ID}).ok(t, 200, nil)
	// One that is needed, with a subtask that is not: the next one comes without that.
	house := tm.newTask(t, body{"title": "House", "repeat": "year"})
	wash := tm.newTask(t, body{"title": "Wash", "parent_id": house.ID})
	seal := tm.newTask(t, body{"title": "Seal", "parent_id": house.ID})
	tm.member.post(taskPath(seal.ID, "/option-dependencies"), body{"option_id": d.Options[0].ID}).ok(t, 200, nil)
	tm.member.post(fmt.Sprintf("/decisions/%d/decide", d.ID), body{"option_id": d.Options[1].ID}).ok(t, 200, nil)
	if now := tm.set(t, idle.ID, body{"status_id": p.Done}); now.RepeatNext != nil || str(now.Repeat) != "year" {
		t.Errorf("not needed: %+v", now)
	}
	tm.set(t, wash.ID, body{"status_id": p.Done})
	if next := tm.follower(t, house.ID); names(next.Subtasks) != "Wash" {
		t.Errorf("subtasks: %s", names(next.Subtasks))
	}

	// Who left the project is not on the next one.
	shared := tm.newTask(t, body{"title": "Heating", "repeat": "year", "assignee_ids": []int64{tm.member.ID, tm.owner.ID}})
	dbtest.Exec(t, tm.db, `DELETE FROM project_members WHERE project_id = ? AND user_id = ?`, p.ID, tm.member.ID)
	var now tk
	tm.owner.patch(taskPath(shared.ID), body{"status_id": p.Done}).ok(t, 200, &now)
	var next tk
	tm.owner.get(taskPath(now.RepeatNext.ID)).ok(t, 200, &next)
	if len(next.Assignees) != 1 || next.Assignees[0].ID != tm.owner.ID {
		t.Errorf("assignees: %+v", next.Assignees)
	}
}

// A picture in the text of a repeating task outlives the done task it was added to.
func TestRepeatKeepsPictures(t *testing.T) {
	tm := newTeam(t)
	task := tm.newTask(t, body{"title": "Heating", "repeat": "year"})
	var a store.Attachment
	tm.member.upload(fmt.Sprintf("/projects/%d/attachments", tm.p.ID), map[string]string{"task_id": fmt.Sprint(task.ID)}, "valve.png", pngBytes).ok(t, 201, &a)
	raw := fmt.Sprintf("/api/v1/attachments/%d/raw", a.ID)
	tm.set(t, task.ID, body{"description": "![valve](" + raw + ")"})
	tm.set(t, task.ID, body{"status_id": tm.p.Done})
	next := tm.follower(t, task.ID)
	tm.member.delete(taskPath(task.ID)).ok(t, 204, nil)
	tm.viewer.get(raw).ok(t, 200, nil)
	tm.member.delete(taskPath(next.ID)).ok(t, 204, nil)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM attachments WHERE id = ? AND task_id IS NULL`, a.ID); n != 1 {
		t.Error("it is not left to the cleaning of inline images")
	}
}
