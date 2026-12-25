// Package todo ranks the tasks of a project: what can be done next, what is waiting for
// something else, and in which order. It implements the rules under "Todo view" in docs/api.md
// as pure functions over plain structs; the store loads the data (store.TodoRanking).
//
// The rules look at two relations between open tasks:
//
//   - "Y waits for X": X is a direct open blocker of Y, or of Y's parent (a subtask cannot start
//     while its parent is blocked).
//     A task that is not needed takes part in neither, as if it were done.
//   - "S belongs to P": S is a subtask of P and stands in for it, so whatever makes P important
//     (its priority, its due date, the tasks waiting for it) makes S important.
//
// Everything a task inherits is found by following these relations from the task.
package todo

import (
	"cmp"
	"slices"
	"time"
)

// The status categories of the contract.
const (
	categoryReady  = "ready"
	categoryActive = "active"
	categoryDone   = "done"
)

// Task is what the ranking needs to know about a task.
type Task struct {
	ID          int64
	ProjectID   int64
	ParentID    int64 // 0 for a top-level task
	AssigneeIDs []int64
	Category    string // backlog, ready, active or done
	Priority    int    // the higher the more important
	DueDate     string // YYYY-MM-DD, "" if none
	CreatedAt   time.Time
	CompletedAt time.Time // zero while open
	NotNeeded   bool      // another option was chosen than the one it depends on
}

// Dependency says that the task BlockedID cannot start before BlockerID is done.
type Dependency struct {
	BlockerID, BlockedID int64
}

// DecisionWait says that the task TaskID waits for a decision that is still open. The decision is on the
// task HolderID (it may be TaskID itself), a subtask of HolderParentID (0: a top-level task). It can be
// taken at any time, so it holds up the task without making its holder a blocker.
type DecisionWait struct {
	TaskID, DecisionID, HolderID, HolderParentID int64
}

// State is where a task stands in the todo order.
type State string

// The states, in the order in which their tasks are ranked.
const (
	StateNext      State = "next"       // can be worked on, or a backlog blocker to deal with first
	StateBlocked   State = "blocked"    // waits for at least one open task or decision
	StateBacklog   State = "backlog"    // open, but not up for work yet
	StateNotNeeded State = "not_needed" // another option was chosen
	StateDone      State = "done"
)

func (s State) order() int {
	switch s {
	case StateNext:
		return 0
	case StateBlocked:
		return 1
	case StateBacklog:
		return 2
	case StateNotNeeded:
		return 3
	}
	return 4
}

// Entry is the ranking's result for one task.
type Entry struct {
	TaskID int64
	State  State

	// Listed says whether the todo view shows the task itself. It is false for backlog, done and not
	// needed tasks, and for a task whose subtasks are listed in its place. Such a parent still has its
	// own State and Position, for lists that show it (shopping, decisions, commissions).
	Listed bool

	// Position is the 0-based place among all tasks of the project: next, blocked, backlog, not needed, done.
	Position int

	// EffectivePriority is the highest priority among the task itself and all it inherits from.
	// For done and not needed tasks it is the task's own.
	EffectivePriority int

	// BoostedBy is the task the priority was inherited from, 0 if it is the task's own.
	BoostedBy int64

	// UnblocksCount is the number of open tasks that wait for this one, directly or not.
	UnblocksCount int

	// WaitingFor lists the open blockers, the task's own and its parent's, by id.
	WaitingFor []int64

	// Decisions lists the open decisions it waits for, its own and its parent's, by id.
	Decisions []int64

	// AssigneeIDs are the assignees, for a subtask without any the parent's; empty if nobody.
	AssigneeIDs []int64

	task *Task
	due  string // the earliest due date, own or inherited
}

// AssignedTo says whether the user is one of the entry's assignees.
func (e *Entry) AssignedTo(userID int64) bool { return slices.Contains(e.AssigneeIDs, userID) }

// Ranking is the ranked list of all tasks of one or several projects.
type Ranking struct {
	entries []Entry
	byID    map[int64]*Entry
}

// Entries returns all tasks of the project in todo order. Do not modify the result.
func (r *Ranking) Entries() []Entry { return r.entries }

// Entry returns the result for a task; ok is false if it is not a task of the project.
func (r *Ranking) Entry(taskID int64) (e Entry, ok bool) {
	if p := r.byID[taskID]; p != nil {
		return *p, true
	}
	return Entry{}, false
}

// Listed returns the entries the todo view shows in the given state, in order.
func (r *Ranking) Listed(state State) []Entry {
	var out []Entry
	for _, e := range r.entries {
		if e.Listed && e.State == state {
			out = append(out, e)
		}
	}
	return out
}

// Compare orders two task ids by the ranking, for slices.SortStableFunc. Unknown tasks go last.
func (r *Ranking) Compare(a, b int64) int {
	pos := func(id int64) int {
		if e := r.byID[id]; e != nil {
			return e.Position
		}
		return len(r.entries)
	}
	return cmp.Compare(pos(a), pos(b))
}

// Rank ranks the tasks of one project, see RankProjects.
func Rank(projectID int64, tasks []Task, deps []Dependency, waits ...DecisionWait) *Ranking {
	return RankProjects([]int64{projectID}, tasks, deps, waits...)
}

// RankProjects ranks the tasks of the given projects in one list, by the same rules. tasks and
// deps must also hold what the projects are connected to in others, directly or through further
// dependencies; dependencies on tasks that are not in tasks are ignored. It terminates on cyclic
// data too.
func RankProjects(projectIDs []int64, tasks []Task, deps []Dependency, waits ...DecisionWait) *Ranking {
	g := newGraph(tasks, deps, waits)
	r := &Ranking{byID: map[int64]*Entry{}}
	relevant := map[int64]bool{}         // may be listed, before subtasks replace their parent
	hasListedSubtask := map[int64]bool{} // by parent id

	for i := range tasks {
		t := &tasks[i]
		if !slices.Contains(projectIDs, t.ProjectID) {
			continue
		}
		e := Entry{TaskID: t.ID, State: StateDone, EffectivePriority: t.Priority, AssigneeIDs: t.AssigneeIDs, task: t}
		if parent := g.tasks[t.ParentID]; parent != nil && len(e.AssigneeIDs) == 0 {
			e.AssigneeIDs = parent.AssigneeIDs
		}
		switch {
		case t.Category == categoryDone:
		case t.NotNeeded:
			e.State = StateNotNeeded
		default:
			g.rank(&e)
			if relevant[t.ID] = e.State != StateBacklog; relevant[t.ID] {
				hasListedSubtask[t.ParentID] = true
			}
		}
		r.entries = append(r.entries, e)
	}

	slices.SortFunc(r.entries, compareEntries)
	for i := range r.entries {
		e := &r.entries[i]
		e.Position = i
		e.Listed = relevant[e.TaskID] && !hasListedSubtask[e.TaskID]
		r.byID[e.TaskID] = e
	}
	return r
}

func compareEntries(a, b Entry) int {
	if c := cmp.Compare(a.State.order(), b.State.order()); c != 0 {
		return c
	}
	created := func() int {
		return cmp.Or(a.task.CreatedAt.Compare(b.task.CreatedAt), cmp.Compare(a.TaskID, b.TaskID))
	}
	switch a.State {
	case StateDone: // the most recently finished first
		return cmp.Or(b.task.CompletedAt.Compare(a.task.CompletedAt), created())
	case StateBlocked:
		return cmp.Or(cmp.Compare(b.EffectivePriority, a.EffectivePriority), created())
	}
	return cmp.Or(
		cmp.Compare(b.EffectivePriority, a.EffectivePriority),
		cmp.Compare(categoryOrder(a.task.Category), categoryOrder(b.task.Category)),
		compareDue(a.due, b.due),
		cmp.Compare(b.UnblocksCount, a.UnblocksCount),
		created(),
	)
}

func categoryOrder(category string) int {
	switch category {
	case categoryActive:
		return 0
	case categoryReady:
		return 1
	}
	return 2
}

// compareDue orders dates ascending with "" (none) last.
func compareDue(a, b string) int {
	if (a == "") != (b == "") {
		if a == "" {
			return 1
		}
		return -1
	}
	return cmp.Compare(a, b)
}

// graph holds the relations between the open tasks.
type graph struct {
	tasks    map[int64]*Task   // all tasks, done ones too
	blockers map[int64][]int64 // what a task waits for
	waiting  map[int64][]int64 // the reverse: what waits for a task

	decisions map[int64][]int64 // the open decisions a task waits for
}

func newGraph(tasks []Task, deps []Dependency, waits []DecisionWait) *graph {
	g := &graph{tasks: make(map[int64]*Task, len(tasks)), decisions: map[int64][]int64{}}
	subtasks := map[int64][]int64{}
	for i := range tasks {
		t := &tasks[i]
		g.tasks[t.ID] = t
		if t.ParentID != 0 && g.open(t.ID) {
			subtasks[t.ParentID] = append(subtasks[t.ParentID], t.ID)
		}
	}

	var direct, inherited []Dependency
	for _, d := range deps {
		if !g.open(d.BlockerID) || !g.open(d.BlockedID) {
			continue
		}
		direct = append(direct, d)
		for _, sub := range subtasks[d.BlockedID] {
			// A parent that waits for one of its own subtasks does not hold up the others.
			if g.tasks[d.BlockerID].ParentID != d.BlockedID {
				inherited = append(inherited, Dependency{BlockerID: d.BlockerID, BlockedID: sub})
			}
		}
	}
	g.link(slices.Concat(direct, inherited))

	// If the parent's blocker itself waits for the subtask, both would wait forever. The subtask
	// has to go first, so it does not inherit that blocker.
	kept := slices.DeleteFunc(slices.Clone(inherited), func(d Dependency) bool {
		order, _ := g.reach(d.BlockedID)
		return slices.Contains(order, d.BlockerID)
	})
	if len(kept) < len(inherited) {
		g.link(slices.Concat(direct, kept))
	}

	// Decisions hold up the subtasks as well, with the same two exceptions.
	for _, w := range waits {
		if !g.open(w.TaskID) {
			continue
		}
		g.decisions[w.TaskID] = append(g.decisions[w.TaskID], w.DecisionID)
		if w.HolderParentID == w.TaskID {
			continue
		}
		for _, sub := range subtasks[w.TaskID] {
			order, waiting := g.reach(sub)
			first := slices.Contains(order, w.HolderID)
			if w.HolderID == w.TaskID { // its own decision: its subtasks wait too, but not those it waits for itself
				first = waiting[w.TaskID]
			}
			if !first {
				g.decisions[sub] = append(g.decisions[sub], w.DecisionID)
			}
		}
	}
	for id, list := range g.decisions {
		slices.Sort(list)
		g.decisions[id] = slices.Compact(list)
	}
	return g
}

func (g *graph) open(id int64) bool {
	t := g.tasks[id]
	return t != nil && t.Category != categoryDone && !t.NotNeeded
}

// link builds the adjacency lists, sorted by id and without duplicates.
func (g *graph) link(deps []Dependency) {
	g.blockers, g.waiting = map[int64][]int64{}, map[int64][]int64{}
	for _, d := range deps {
		g.blockers[d.BlockedID] = append(g.blockers[d.BlockedID], d.BlockerID)
		g.waiting[d.BlockerID] = append(g.waiting[d.BlockerID], d.BlockedID)
	}
	for _, m := range []map[int64][]int64{g.blockers, g.waiting} {
		for id, list := range m {
			slices.Sort(list)
			m[id] = slices.Compact(list)
		}
	}
}

// reach follows the relations from a task, breadth first: to the tasks waiting for it and to
// its parent, and on from there. order holds every task reached, the nearest first; waiting
// marks those that wait for the start task (a parent merely contains it). Neither has the start.
func (g *graph) reach(start int64) (order []int64, waiting map[int64]bool) {
	waiting = map[int64]bool{}
	seen := map[int64]bool{start: true}
	visit := func(id int64) {
		if !seen[id] {
			seen[id] = true
			order = append(order, id)
		}
	}
	for next, id := 0, start; ; next++ {
		for _, w := range g.waiting[id] {
			if w != start {
				waiting[w] = true
			}
			visit(w)
		}
		if parent := g.tasks[id].ParentID; g.open(parent) {
			visit(parent)
		}
		if next == len(order) {
			return order, waiting
		}
		id = order[next]
	}
}

// committed reports whether the task is up for work by its status: ready or active. The parent
// of a subtask has no say: its status follows from its subtasks, and one of them that is still an
// idea must not hide the others.
func (g *graph) committed(id int64) bool {
	c := g.tasks[id].Category
	return c == categoryReady || c == categoryActive
}

// rank fills in the entry of an open task.
func (g *graph) rank(e *Entry) {
	order, waiting := g.reach(e.TaskID)
	e.due = e.task.DueDate
	e.UnblocksCount = len(waiting)
	e.WaitingFor, e.Decisions = g.blockers[e.TaskID], g.decisions[e.TaskID]
	relevant := g.committed(e.TaskID)
	for _, id := range order {
		t := g.tasks[id]
		if t.Priority > e.EffectivePriority {
			e.EffectivePriority, e.BoostedBy = t.Priority, id
		}
		if compareDue(t.DueDate, e.due) < 0 {
			e.due = t.DueDate
		}
		relevant = relevant || waiting[id] && g.committed(id)
	}
	switch {
	case !relevant:
		e.State = StateBacklog
	case len(e.WaitingFor)+len(e.Decisions) > 0:
		e.State = StateBlocked
	default:
		e.State = StateNext
	}
}
