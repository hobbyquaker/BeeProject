package store

import (
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/events"
)

func TestParentStatus(t *testing.T) {
	const idea, refine, ready, active, review, done, dropped = 1, 2, 3, 4, 5, 6, 7
	columns := []Status{{ID: idea, Category: "backlog"}, {ID: refine, Category: "backlog"}, {ID: ready, Category: "ready"},
		{ID: active, Category: "active"}, {ID: review, Category: "active"}, {ID: done, Category: "done"}, {ID: dropped, Category: "done"}}
	noActive := []Status{columns[0], columns[2], columns[5]}
	for _, tt := range []struct {
		name     string
		columns  []Status
		subtasks []int64
		want     int64
	}{
		{"no subtasks", columns, nil, 0},
		{"all done", columns, []int64{done, done}, done},
		{"all done, in several columns", columns, []int64{dropped}, done},
		{"one active", columns, []int64{idea, active}, active},
		{"a later active column", columns, []int64{review, done}, active},
		{"some done and some not", columns, []int64{done, idea}, active},
		{"the least advanced", columns, []int64{ready, refine, ready}, refine},
		{"all ready", columns, []int64{ready, ready}, ready},
		{"partly done without an active column", noActive, []int64{done, ready, ready}, ready},
		{"done without an active column", noActive, []int64{done}, done},
	} {
		t.Run(tt.name, func(t *testing.T) {
			count := map[int64]int{}
			for _, id := range tt.subtasks {
				count[id]++
			}
			var got int64
			if st := parentStatus(tt.columns, count); st != nil {
				got = st.ID
			}
			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

// Databases from before the rule: every parent is brought in line once, quietly, with the dates of
// the subtasks; the second run finds nothing to do.
func TestAlignParents(t *testing.T) {
	d := dbtest.Open(t)
	s := New(d, events.NewHub())
	olga, max := dbtest.User(t, d, "Olga"), dbtest.User(t, d, "Max")
	p := dbtest.Project(t, d, "BEE", olga)
	dbtest.Member(t, d, p.ID, max, "member")
	const longAgo, start, end = "2026-11-01T08:00:00.000Z", "2026-12-01T08:00:00.000Z", "2026-12-03T08:00:00.000Z"
	family := func(status int64, subtasks ...int64) int64 {
		id := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, StatusID: status, AssigneeID: max})
		for _, st := range subtasks {
			dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, ParentID: id, StatusID: st})
		}
		return id
	}
	finished := family(p.Ready, p.Done, p.Done)
	reopened := family(p.Done, p.Done, p.Idea)
	back := family(p.InProgress, p.Ready, p.Ready)
	inLine := family(p.InProgress, p.InProgress, p.Ready)
	alone := family(p.Done)
	waiting := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID, AssigneeID: max})
	dbtest.Dependency(t, d, waiting, finished)
	dbtest.Exec(t, d, `UPDATE tasks SET updated_at = ?`, longAgo)
	dbtest.Exec(t, d, `UPDATE tasks SET started_at = ?, completed_at = ? WHERE parent_id = ? AND status_id = ?`, start, end, finished, p.Done)
	dbtest.Exec(t, d, `INSERT INTO project_watches (project_id, user_id, created_at) VALUES (?, ?, ?)`, p.ID, max, longAgo)
	dbtest.Exec(t, d, `INSERT INTO activity (task_id, actor_id, kind, data, created_at)
		SELECT max(id), ?, 'status_changed', '{"from":"Ready","to":"Done"}', ? FROM tasks WHERE parent_id = ?`, max, end, finished)
	rows := dbtest.Count(t, d, `SELECT count(*) FROM activity`)

	refs, err := s.AlignParents(ctx)
	if err != nil || len(refs) != 3 {
		t.Fatalf("aligned %v, %v", refs, err)
	}
	get := func(id int64) *TaskSummary {
		t.Helper()
		sum, err := s.TaskSummary(ctx, d, id)
		if err != nil {
			t.Fatal(err)
		}
		if sum.UpdatedAt.String() != longAgo {
			t.Errorf("task %d: updated_at %v", id, sum.UpdatedAt)
		}
		return sum
	}
	if x := get(finished); x.StatusID != p.Done || x.CompletedAt.String() != end || x.StartedAt.String() != start {
		t.Errorf("finished: %+v", x)
	}
	if x := get(reopened); x.StatusID != p.InProgress || x.CompletedAt != nil || x.StartedAt == nil {
		t.Errorf("reopened: %+v", x)
	}
	if x := get(back); x.StatusID != p.Ready || x.StartedAt != nil {
		t.Errorf("back: %+v", x)
	}
	if get(inLine).StatusID != p.InProgress || get(alone).StatusID != p.Done || get(waiting).Blocked {
		t.Error("the others")
	}
	log, err := s.TaskActivity(ctx, d, finished)
	if err != nil || len(log) != 1 || string(log[0].Data) != `{"from":"Ready","to":"Done","automatic":true}` || log[0].Actor.Name != "Max" {
		t.Errorf("activity: %+v, %v", log, err)
	}
	if n := dbtest.Count(t, d, `SELECT count(*) FROM notifications`); n != 0 {
		t.Errorf("%d notifications", n)
	}

	if refs, err := s.AlignParents(ctx); err != nil || len(refs) != 0 {
		t.Errorf("again: %v, %v", refs, err)
	}
	if n := dbtest.Count(t, d, `SELECT count(*) FROM activity`); n != rows+3 {
		t.Errorf("%d activity rows, want %d", n, rows+3)
	}
}
