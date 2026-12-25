package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
	"github.com/hobbyquaker/BeeProject/internal/todo"
)

// Todo view (docs/api.md, Todo view). The rules are in internal/todo.
func (a *API) registerTodoRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /projects/{id}/todo", a.getTodo)
	a.route(mux, "GET /todo", a.getTodo)
}

type todoNext struct {
	Task              *store.TaskSummary `json:"task"`
	EffectivePriority store.Priority     `json:"effective_priority"`
	BoostedBy         *store.TaskSummary `json:"boosted_by"`
	UnblocksCount     int                `json:"unblocks_count"`
	Parent            *store.TaskSummary `json:"parent"`
	CommissionAction  *todoAction        `json:"commission_action"`
}

// todoAction is what the user has to do about a commission of the task.
type todoAction struct {
	Action     string            `json:"action"`
	Commission *store.Commission `json:"commission"`
}

// todoWaiting is a task that only waits for somebody else: the provider who is booked, or the
// quotes that were requested.
type todoWaiting struct {
	Task              *store.TaskSummary `json:"task"`
	EffectivePriority store.Priority     `json:"effective_priority"`
	UnblocksCount     int                `json:"unblocks_count"`
	Parent            *store.TaskSummary `json:"parent"`
	Commission        *store.Commission  `json:"commission"`
	RequestedCount    int                `json:"requested_count"`
}

type todoBlocked struct {
	Task              *store.TaskSummary   `json:"task"`
	EffectivePriority store.Priority       `json:"effective_priority"`
	WaitingFor        []*store.TaskSummary `json:"waiting_for"`
	WaitingDecisions  []store.DecisionRef  `json:"waiting_decisions"`
	Parent            *store.TaskSummary   `json:"parent"`
}

// todoDecision is an open decision that tasks of the todo view wait for.
type todoDecision struct {
	Decision          *store.Decision    `json:"decision"`
	Task              *store.TaskSummary `json:"task"`
	Parent            *store.TaskSummary `json:"parent"`
	EffectivePriority store.Priority     `json:"effective_priority"`
	WaitingCount      int                `json:"waiting_count"`
}

func (a *API) getTodo(w http.ResponseWriter, r *http.Request) error {
	projectIDs, err := a.projectScope(r)
	if err != nil {
		return err
	}
	matches, err := assigneeFilter(r)
	if err != nil {
		return err
	}
	ctx, db := r.Context(), a.store.DB()
	ranking, err := a.store.TodoRanking(ctx, db, projectIDs...)
	if err != nil {
		return err
	}
	turns, err := a.store.CommissionTurns(ctx, db, projectIDs...)
	if err != nil {
		return err
	}

	var entries []todo.Entry
	var ids []int64
	for _, e := range ranking.Entries() {
		if e.Listed && matches(&e) {
			entries = append(entries, e)
			ids = append(ids, e.TaskID)
			ids = append(ids, e.WaitingFor...)
			if e.BoostedBy != 0 {
				ids = append(ids, e.BoostedBy)
			}
		}
	}
	viewer := currentUser(r).ID
	tasks, err := a.store.TaskSummariesFor(ctx, db, viewer, ids)
	if err != nil {
		return err
	}
	var parentIDs []int64
	for _, e := range entries {
		if t := tasks[e.TaskID]; t != nil && t.ParentID != nil {
			parentIDs = append(parentIDs, *t.ParentID)
		}
	}
	parents, err := a.store.TaskSummariesFor(ctx, db, viewer, parentIDs)
	if err != nil {
		return err
	}

	decisions, refs, err := a.todoDecisions(ctx, viewer, ranking, matches)
	if err != nil {
		return err
	}

	next, waiting, blocked := []todoNext{}, []todoWaiting{}, []todoBlocked{}
	for _, e := range entries {
		task := tasks[e.TaskID]
		if task == nil {
			continue // deleted since the ranking was read
		}
		var parent *store.TaskSummary
		if task.ParentID != nil {
			parent = parents[*task.ParentID]
		}
		priority := store.Priority(e.EffectivePriority)
		if e.State == todo.StateNext {
			turn := turns[e.TaskID]
			if turn.Provider != nil {
				waiting = append(waiting, todoWaiting{task, priority, e.UnblocksCount, parent, turn.Provider, turn.Requested})
				continue
			}
			var action *todoAction
			if turn.Own != nil {
				action = &todoAction{turn.Action, turn.Own}
			}
			next = append(next, todoNext{task, priority, tasks[e.BoostedBy], e.UnblocksCount, parent, action})
			continue
		}
		waitingFor := []*store.TaskSummary{}
		for _, id := range e.WaitingFor {
			if t := tasks[id]; t != nil {
				waitingFor = append(waitingFor, t)
			}
		}
		waitingDecisions := []store.DecisionRef{}
		for _, id := range e.Decisions {
			if d, ok := refs[id]; ok {
				waitingDecisions = append(waitingDecisions, d)
			}
		}
		blocked = append(blocked, todoBlocked{task, priority, waitingFor, waitingDecisions, parent})
	}
	// Whoever comes first is first; equal ones keep the todo order.
	slices.SortStableFunc(waiting, func(x, y todoWaiting) int {
		return store.CompareWaiting(x.Commission, y.Commission)
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"decisions": decisions, "next": next, "waiting_for_provider": waiting, "blocked": blocked})
	return nil
}

// todoDecisions returns the open decisions that listed tasks wait for, the one that holds up the
// most important task first, and how to refer to each. Whoever does the waiting task or the one
// the decision is on is asked for it. A decision the viewer may not see is only referred to.
func (a *API) todoDecisions(ctx context.Context, viewer int64, ranking *store.TodoRanking, matches func(*todo.Entry) bool) ([]todoDecision, map[int64]store.DecisionRef, error) {
	db := a.store.DB()
	type hold struct {
		priority, count int
		wanted          bool
	}
	holds := map[int64]*hold{}
	var ids []int64
	for _, e := range ranking.Listed(todo.StateBlocked) { // the most important first
		for _, id := range e.Decisions {
			h := holds[id]
			if h == nil {
				h = &hold{priority: e.EffectivePriority}
				holds[id] = h
				ids = append(ids, id)
			}
			h.count++
			h.wanted = h.wanted || matches(&e)
		}
	}
	out, refs := []todoDecision{}, map[int64]store.DecisionRef{}
	if len(ids) == 0 {
		return out, refs, nil
	}
	list, err := a.store.DecisionsByID(ctx, db, ids)
	if err != nil {
		return nil, nil, err
	}
	var taskIDs []int64
	for _, d := range list {
		taskIDs = append(taskIDs, d.TaskID)
	}
	tasks, err := a.store.TaskSummariesFor(ctx, db, viewer, taskIDs)
	if err != nil {
		return nil, nil, err
	}
	var parentIDs []int64
	for _, t := range tasks {
		if t.ParentID != nil {
			parentIDs = append(parentIDs, *t.ParentID)
		}
	}
	parents, err := a.store.TaskSummariesFor(ctx, db, viewer, parentIDs)
	if err != nil {
		return nil, nil, err
	}
	var shown []*store.Decision
	for _, id := range ids {
		d := list[id]
		if d == nil || tasks[d.TaskID] == nil {
			continue
		}
		task, h := tasks[d.TaskID], holds[id]
		ref := store.DecisionRef{ID: d.ID, TaskID: d.TaskID, Ref: task.Ref}
		if !task.Restricted {
			ref.Question = &d.Question
		}
		refs[id] = ref
		if e, ok := ranking.Entry(d.TaskID); task.Restricted || !h.wanted && !(ok && matches(&e)) {
			continue
		}
		var parent *store.TaskSummary
		if task.ParentID != nil {
			parent = parents[*task.ParentID]
		}
		shown = append(shown, d)
		out = append(out, todoDecision{d, task, parent, store.Priority(h.priority), h.count})
	}
	return out, refs, a.store.AttachOptionTasks(ctx, db, viewer, shown...)
}

// assigneeFilter reads ?assignee=me|{user_id}|unassigned as a predicate on an entry of the
// ranking: a task of several people is everybody's.
func assigneeFilter(r *http.Request) (func(*todo.Entry) bool, error) {
	var want int64
	switch raw := r.URL.Query().Get("assignee"); raw {
	case "":
		return func(*todo.Entry) bool { return true }, nil
	case "me":
		want = currentUser(r).ID
	case "unassigned":
		return func(e *todo.Entry) bool { return len(e.AssigneeIDs) == 0 }, nil
	default:
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			return nil, httpx.BadRequest("assignee must be me, unassigned or a user id")
		}
		want = id
	}
	return func(e *todo.Entry) bool { return e.AssignedTo(want) }, nil
}
