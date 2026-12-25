package todo

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	low = iota
	medium
	high
	urgent
)

// tk builds an open task of project 1; the modifiers change the rest. Tasks are created in the
// order of their ids.
func tk(id int64, category string, priority int, mods ...func(*Task)) Task {
	t := Task{ID: id, ProjectID: 1, Category: category, Priority: priority,
		CreatedAt: time.Date(2026, 12, 1, 0, 0, int(id), 0, time.UTC)}
	for _, m := range mods {
		m(&t)
	}
	return t
}

func sub(parent int64) func(*Task) { return func(t *Task) { t.ParentID = parent } }
func due(date string) func(*Task)  { return func(t *Task) { t.DueDate = date } }
func in(project int64) func(*Task) { return func(t *Task) { t.ProjectID = project } }
func assigned(user int64) func(*Task) {
	return func(t *Task) { t.AssigneeIDs = append(t.AssigneeIDs, user) }
}
func created(at time.Time) func(*Task) { return func(t *Task) { t.CreatedAt = at } }
func completed(second int) func(*Task) {
	return func(t *Task) { t.CompletedAt = time.Unix(int64(second), 0) }
}
func dep(blocker, blocked int64) Dependency {
	return Dependency{BlockerID: blocker, BlockedID: blocked}
}

// show writes a listed state compactly: "id" in order.
func show(r *Ranking, s State) string {
	var ids []string
	for _, e := range r.Listed(s) {
		ids = append(ids, fmt.Sprint(e.TaskID))
	}
	return strings.Join(ids, " ")
}

func TestLists(t *testing.T) {
	tests := []struct {
		name          string
		tasks         []Task
		deps          []Dependency
		next, blocked string
	}{
		{name: "empty project"},
		// Rules 1 and 4: categories.
		{name: "ready and active are listed, backlog and done are not",
			tasks: []Task{tk(1, "ready", medium), tk(2, "active", medium), tk(3, "backlog", urgent), tk(4, "done", urgent)},
			next:  "2 1"},
		{name: "tasks of other projects are not listed",
			tasks: []Task{tk(1, "ready", medium), tk(2, "ready", medium, in(2))},
			next:  "1"},
		// Rule 2: blocked.
		{name: "blocked by an open task",
			tasks: []Task{tk(1, "ready", medium), tk(2, "ready", medium)},
			deps:  []Dependency{dep(1, 2)}, next: "1", blocked: "2"},
		{name: "a done blocker does not block",
			tasks: []Task{tk(1, "done", medium), tk(2, "ready", medium)},
			deps:  []Dependency{dep(1, 2)}, next: "2"},
		{name: "one open blocker of two is enough",
			tasks: []Task{tk(1, "done", medium), tk(2, "ready", medium), tk(3, "ready", medium)},
			deps:  []Dependency{dep(1, 3), dep(2, 3)}, next: "2", blocked: "3"},
		{name: "blocked by a task of another project",
			tasks: []Task{tk(1, "ready", medium, in(2)), tk(2, "ready", medium)},
			deps:  []Dependency{dep(1, 2)}, blocked: "2"},
		{name: "an active task can be blocked",
			tasks: []Task{tk(1, "ready", medium), tk(2, "active", medium)},
			deps:  []Dependency{dep(1, 2)}, next: "1", blocked: "2"},
		{name: "a subtask is blocked with its parent",
			tasks: []Task{tk(1, "ready", medium), tk(2, "ready", medium), tk(3, "ready", medium, sub(2))},
			deps:  []Dependency{dep(1, 2)}, next: "1", blocked: "3"},
		{name: "a parent waiting for its own subtask holds up no subtask",
			tasks: []Task{tk(1, "ready", medium), tk(2, "ready", medium, sub(1)), tk(3, "ready", medium, sub(1))},
			deps:  []Dependency{dep(2, 1)}, next: "2 3"},
		{name: "a subtask its parent's blocker waits for is not blocked by it",
			tasks: []Task{tk(1, "ready", medium), tk(2, "ready", medium, sub(1)), tk(3, "ready", medium), tk(4, "ready", medium, sub(1))},
			deps:  []Dependency{dep(3, 1), dep(2, 3)}, next: "2", blocked: "3 4"},
		// Rule 3: subtasks stand in for the parent.
		{name: "subtasks replace the parent",
			tasks: []Task{tk(1, "active", medium), tk(2, "ready", medium, sub(1)), tk(3, "ready", medium, sub(1))},
			next:  "2 3"},
		{name: "the parent is back once all subtasks are done",
			tasks: []Task{tk(1, "active", medium), tk(2, "done", medium, sub(1))},
			next:  "1"},
		{name: "backlog subtasks cannot stand in, the parent stays",
			tasks: []Task{tk(1, "active", medium), tk(2, "backlog", medium, sub(1))},
			next:  "1"},
		{name: "a blocked parent with backlog subtasks stays too",
			tasks: []Task{tk(1, "ready", medium), tk(2, "backlog", medium, sub(1)), tk(3, "ready", medium)},
			deps:  []Dependency{dep(3, 1)}, next: "3", blocked: "1"},
		// Rule 4: the parent's status follows from its subtasks (here from the idea) and hides none.
		{name: "ready subtask next to one in the backlog",
			tasks: []Task{tk(1, "backlog", medium), tk(2, "ready", medium, sub(1)), tk(3, "backlog", medium, sub(1))}, next: "2"},
		// Rule 4: backlog blockers surface.
		{name: "backlog blocker of a ready task",
			tasks: []Task{tk(1, "backlog", medium), tk(2, "ready", medium)},
			deps:  []Dependency{dep(1, 2)}, next: "1", blocked: "2"},
		{name: "ideas that only block ideas stay in the backlog",
			tasks: []Task{tk(1, "backlog", medium), tk(2, "backlog", medium)},
			deps:  []Dependency{dep(1, 2)}},
		{name: "a chain of backlog blockers surfaces as a whole",
			tasks: []Task{tk(1, "backlog", medium), tk(2, "backlog", medium), tk(3, "ready", medium)},
			deps:  []Dependency{dep(1, 2), dep(2, 3)}, next: "1", blocked: "2 3"},
		{name: "a backlog blocker of a task in another project",
			tasks: []Task{tk(1, "backlog", medium), tk(2, "ready", medium, in(2))},
			deps:  []Dependency{dep(1, 2)}, next: "1"},
		{name: "the subtasks of a backlog blocker surface in its place",
			tasks: []Task{tk(1, "backlog", medium), tk(2, "backlog", medium, sub(1)), tk(3, "ready", medium)},
			deps:  []Dependency{dep(1, 3)}, next: "2", blocked: "3"},
		// Rule 6: the order of next.
		{name: "priority before category",
			tasks: []Task{tk(1, "active", medium), tk(2, "ready", high)}, next: "2 1"},
		{name: "active before ready before backlog, before the due date",
			tasks: []Task{tk(1, "backlog", medium, due("2027-01-01")), tk(2, "ready", medium, due("2027-01-02")),
				tk(3, "active", medium), tk(4, "ready", medium)},
			deps: []Dependency{dep(1, 4)}, next: "3 2 1", blocked: "4"},
		{name: "due date, none last",
			tasks: []Task{tk(1, "ready", medium), tk(2, "ready", medium, due("2027-02-01")), tk(3, "ready", medium, due("2027-01-01"))},
			next:  "3 2 1"},
		{name: "the due date of a blocked task counts for its blocker",
			tasks: []Task{tk(1, "ready", medium, due("2027-02-01")), tk(2, "ready", medium), tk(3, "ready", medium), tk(4, "ready", medium, due("2027-01-01"))},
			deps:  []Dependency{dep(2, 3), dep(3, 4)}, next: "2 1", blocked: "3 4"},
		{name: "the due date of the parent counts for its subtasks",
			tasks: []Task{tk(1, "ready", medium, due("2027-02-01")), tk(2, "ready", medium, due("2027-01-01")), tk(3, "ready", medium, sub(2))},
			next:  "3 1"},
		{name: "due date before the unblock count",
			tasks: []Task{tk(1, "ready", medium), tk(2, "ready", medium, due("2027-01-01")), tk(3, "ready", medium)},
			deps:  []Dependency{dep(1, 3)}, next: "2 1", blocked: "3"},
		{name: "unblock count, transitively",
			tasks: []Task{tk(1, "ready", medium), tk(2, "ready", medium), tk(3, "ready", medium), tk(4, "ready", medium), tk(5, "ready", medium)},
			deps:  []Dependency{dep(1, 3), dep(2, 4), dep(4, 5)}, next: "2 1", blocked: "3 4 5"},
		{name: "creation, then id",
			tasks: []Task{tk(1, "ready", medium, created(time.Unix(9, 0))), tk(2, "ready", medium, created(time.Unix(5, 0))), tk(3, "ready", medium, created(time.Unix(5, 0)))},
			next:  "2 3 1"},
		// Rule 7: the order of blocked.
		{name: "blocked by priority, then creation, not by due date",
			tasks: []Task{tk(1, "ready", medium), tk(2, "ready", medium), tk(3, "ready", medium, due("2027-01-01")), tk(4, "ready", high)},
			deps:  []Dependency{dep(1, 2), dep(1, 3), dep(1, 4)}, next: "1", blocked: "4 2 3"},
		// Robustness.
		{name: "cyclic data terminates",
			tasks: []Task{tk(1, "ready", medium), tk(2, "ready", high)},
			deps:  []Dependency{dep(1, 2), dep(2, 1)}, blocked: "1 2"},
		{name: "dependencies on unknown tasks are ignored",
			tasks: []Task{tk(1, "ready", medium)}, deps: []Dependency{dep(9, 1), dep(1, 8)}, next: "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Rank(1, tt.tasks, tt.deps)
			if got := show(r, StateNext); got != tt.next {
				t.Errorf("next = %q, want %q", got, tt.next)
			}
			if got := show(r, StateBlocked); got != tt.blocked {
				t.Errorf("blocked = %q, want %q", got, tt.blocked)
			}
			// The input order must not matter.
			slices.Reverse(tt.tasks)
			slices.Reverse(tt.deps)
			r = Rank(1, tt.tasks, tt.deps)
			if n, b := show(r, StateNext), show(r, StateBlocked); n != tt.next || b != tt.blocked {
				t.Errorf("reversed input: next %q, blocked %q", n, b)
			}
		})
	}
}

// Rule 5, and the details of the entries.
func TestInheritance(t *testing.T) {
	tests := []struct {
		name     string
		tasks    []Task
		deps     []Dependency
		id       int64
		priority int
		boosted  int64
		unblocks int
		waiting  []int64
	}{
		{name: "own priority", tasks: []Task{tk(1, "ready", high)}, id: 1, priority: high},
		{name: "a less important waiting task changes nothing",
			tasks: []Task{tk(1, "ready", high), tk(2, "ready", low)}, deps: []Dependency{dep(1, 2)},
			id: 1, priority: high, unblocks: 1},
		{name: "through a chain",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", medium), tk(3, "ready", urgent)},
			deps:  []Dependency{dep(1, 2), dep(2, 3)}, id: 1, priority: urgent, boosted: 3, unblocks: 2},
		{name: "not from a done task",
			tasks: []Task{tk(1, "ready", low), tk(2, "done", urgent)}, deps: []Dependency{dep(1, 2)},
			id: 1, priority: low},
		{name: "not from the blocker",
			tasks: []Task{tk(1, "ready", urgent), tk(2, "ready", low)}, deps: []Dependency{dep(1, 2)},
			id: 2, priority: low, waiting: []int64{1}},
		{name: "through another project and back",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", low, in(2)), tk(3, "ready", urgent)},
			deps:  []Dependency{dep(1, 2), dep(2, 3)}, id: 1, priority: urgent, boosted: 3, unblocks: 2},
		{name: "from the parent",
			tasks: []Task{tk(1, "ready", urgent), tk(2, "ready", low, sub(1))}, id: 2, priority: urgent, boosted: 1},
		{name: "not from a subtask",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", urgent, sub(1))}, id: 1, priority: low},
		{name: "from what waits for the parent",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", low, sub(1)), tk(3, "ready", urgent)},
			deps:  []Dependency{dep(1, 3)}, id: 2, priority: urgent, boosted: 3, unblocks: 1},
		{name: "from the parent of a waiting subtask",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", high), tk(3, "ready", low, sub(2))},
			deps:  []Dependency{dep(1, 3)}, id: 1, priority: high, boosted: 2, unblocks: 1},
		{name: "from the subtask of a waiting parent",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", low), tk(3, "ready", urgent, sub(2))},
			deps:  []Dependency{dep(1, 2)}, id: 1, priority: urgent, boosted: 3, unblocks: 2},
		{name: "the nearest source is named",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", low), tk(3, "ready", high), tk(4, "ready", high)},
			deps:  []Dependency{dep(1, 2), dep(2, 3), dep(1, 4)}, id: 1, priority: high, boosted: 4, unblocks: 3},
		{name: "a diamond is counted once",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", low), tk(3, "ready", low), tk(4, "ready", low)},
			deps:  []Dependency{dep(1, 2), dep(1, 3), dep(2, 4), dep(3, 4)}, id: 1, priority: low, unblocks: 3},
		{name: "a subtask waits for its own and its parent's blockers, each once",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", low), tk(3, "ready", low), tk(4, "ready", low, sub(3)), tk(5, "done", low)},
			deps:  []Dependency{dep(2, 4), dep(1, 3), dep(1, 4), dep(5, 4)}, id: 4, priority: low, waiting: []int64{1, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, ok := Rank(1, tt.tasks, tt.deps).Entry(tt.id)
			if !ok {
				t.Fatal("no entry")
			}
			if e.EffectivePriority != tt.priority || e.BoostedBy != tt.boosted {
				t.Errorf("priority %d from %d, want %d from %d", e.EffectivePriority, e.BoostedBy, tt.priority, tt.boosted)
			}
			if e.UnblocksCount != tt.unblocks {
				t.Errorf("unblocks %d, want %d", e.UnblocksCount, tt.unblocks)
			}
			if !slices.Equal(e.WaitingFor, tt.waiting) {
				t.Errorf("waiting for %v, want %v", e.WaitingFor, tt.waiting)
			}
		})
	}
}

// What the other project lists rely on: every task has a state and a place, parents included.
func TestWholeOrder(t *testing.T) {
	r := Rank(1, []Task{
		tk(1, "done", urgent, completed(10)),
		tk(2, "done", low, completed(20)),
		tk(3, "backlog", high),
		tk(4, "backlog", urgent),
		tk(5, "ready", medium), // blocked by 6
		tk(6, "ready", high),   // the parent of 7
		tk(7, "ready", low, sub(6)),
		tk(8, "active", low),
		tk(9, "ready", urgent, in(2)),
	}, []Dependency{dep(6, 5)})

	want := []struct {
		id     int64
		state  State
		listed bool
	}{
		{6, StateNext, false}, {7, StateNext, true}, {8, StateNext, true}, {5, StateBlocked, true},
		{4, StateBacklog, false}, {3, StateBacklog, false}, {2, StateDone, false}, {1, StateDone, false},
	}
	if len(r.Entries()) != len(want) {
		t.Fatalf("%d entries, want %d", len(r.Entries()), len(want))
	}
	for i, w := range want {
		e := r.Entries()[i]
		if e.TaskID != w.id || e.State != w.state || e.Listed != w.listed || e.Position != i {
			t.Errorf("place %d: task %d %s listed=%v position=%d, want %+v", i, e.TaskID, e.State, e.Listed, e.Position, w)
		}
	}
	ids := []int64{99, 1, 5, 8, 6}
	slices.SortStableFunc(ids, r.Compare)
	if !slices.Equal(ids, []int64{6, 8, 5, 1, 99}) {
		t.Errorf("sorted by Compare: %v", ids)
	}
	if _, ok := r.Entry(9); ok {
		t.Error("a task of another project has an entry")
	}
}

func TestAssigneeOfSubtasks(t *testing.T) {
	r := Rank(1, []Task{
		tk(1, "ready", medium, assigned(7)),
		tk(2, "ready", medium, sub(1)),
		tk(3, "ready", medium, sub(1), assigned(8)),
		tk(4, "ready", medium),
		tk(5, "ready", medium, assigned(8), assigned(7)),
		tk(6, "ready", medium, sub(5)),
	}, nil)
	for id, want := range map[int64][]int64{1: {7}, 2: {7}, 3: {8}, 4: nil, 5: {8, 7}, 6: {8, 7}} {
		if e, _ := r.Entry(id); !slices.Equal(e.AssigneeIDs, want) {
			t.Errorf("task %d: assignees %d, want %d", id, e.AssigneeIDs, want)
		}
	}
}

// Item 90: open decisions hold tasks up, and tasks that are not needed are out of it.
func TestDecisions(t *testing.T) {
	notNeeded := func(t *Task) { t.NotNeeded = true }
	wait := func(task, decision, holder, holderParent int64) DecisionWait {
		return DecisionWait{TaskID: task, DecisionID: decision, HolderID: holder, HolderParentID: holderParent}
	}
	for _, c := range []struct {
		name          string
		tasks         []Task
		deps          []Dependency
		waits         []DecisionWait
		next, blocked string
	}{
		{name: "waits for a decision; the task with it is not pulled out of the backlog",
			tasks: []Task{tk(1, "backlog", low), tk(2, "ready", high)}, waits: []DecisionWait{wait(2, 9, 1, 0)}, next: "", blocked: "2"},
		{name: "a parent's decision holds up its subtasks",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", low), tk(3, "ready", low, sub(2))}, waits: []DecisionWait{wait(2, 9, 1, 0)}, next: "1", blocked: "3"},
		{name: "but not when it is taken on one of them",
			tasks: []Task{tk(2, "ready", low), tk(3, "ready", low, sub(2)), tk(4, "ready", low, sub(2))}, waits: []DecisionWait{wait(2, 9, 3, 2)}, next: "3 4"},
		{name: "a decision on the task itself holds up its subtasks, but not what it waits for itself",
			tasks: []Task{tk(2, "ready", low), tk(3, "ready", low, sub(2)), tk(4, "ready", low, sub(2))},
			deps:  []Dependency{dep(3, 2)}, waits: []DecisionWait{wait(2, 9, 2, 0)}, next: "3", blocked: "4"},
		{name: "nor the subtask the decision's task waits for",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", low), tk(3, "ready", low, sub(2)), tk(4, "ready", low, sub(2))},
			deps:  []Dependency{dep(3, 1)}, waits: []DecisionWait{wait(2, 9, 1, 0)}, next: "3", blocked: "1 4"},
		{name: "what is not needed is not listed, blocks nothing and passes nothing on",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", urgent, notNeeded), tk(3, "ready", low)},
			deps:  []Dependency{dep(1, 2), dep(2, 3)}, next: "1 3"},
		{name: "a subtask that is not needed does not stand in for its task",
			tasks: []Task{tk(1, "ready", low), tk(2, "ready", low, sub(1), notNeeded)}, next: "1"},
	} {
		r := Rank(1, c.tasks, c.deps, c.waits...)
		if next, blocked := show(r, StateNext), show(r, StateBlocked); next != c.next || blocked != c.blocked {
			t.Errorf("%s: next %q, blocked %q", c.name, next, blocked)
		}
	}
	r := Rank(1, []Task{tk(1, "done", low), tk(2, "ready", urgent, notNeeded), tk(3, "backlog", low), tk(4, "ready", low)}, []Dependency{dep(4, 2)})
	var order []int64
	for _, e := range r.Entries() {
		order = append(order, e.TaskID)
	}
	if !slices.Equal(order, []int64{4, 3, 2, 1}) {
		t.Errorf("order %v", order)
	}
	if e, _ := r.Entry(4); e.EffectivePriority != low || e.UnblocksCount != 0 {
		t.Errorf("inherited from a task that is not needed: %+v", e)
	}
}
