package store

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/hobbyquaker/BeeProject/internal/todo"
)

// The states of a decision.
const (
	DecisionOpen    = "open"
	DecisionDecided = "decided"
)

// MaxDecisionOptions limits the options of one decision.
const MaxDecisionOptions = 50

// Changes that the current state of a decision forbids.
var (
	ErrNotAnOption    = errors.New("store: not an option of this decision")
	ErrOptionChosen   = errors.New("store: the option is the chosen one")
	ErrTooManyOptions = errors.New("store: the decision has too many options")
	ErrOptionOrder    = errors.New("store: the order does not name every option exactly once")
)

// Decision is a question on a task with several options (docs/api.md, Objects).
type Decision struct {
	ID             int64            `json:"id"`
	TaskID         int64            `json:"task_id"`
	Question       string           `json:"question"`
	Context        *string          `json:"context"`
	State          string           `json:"state"`
	Options        []DecisionOption `json:"options"` // by position
	ChosenOptionID *int64           `json:"chosen_option_id"`
	Rationale      *string          `json:"rationale"`
	DecidedBy      *User            `json:"decided_by"`
	DecidedAt      *Time            `json:"decided_at"`
	CreatedBy      *User            `json:"created_by"`
	CreatedAt      Time             `json:"created_at"`
	UpdatedAt      Time             `json:"updated_at"`

	// Tasks are those that wait until it is taken, whatever is chosen; filled in by AttachDependents.
	Tasks []TaskSummary `json:"tasks"`
}

// DecisionOption is one of the answers to choose from.
type DecisionOption struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	PriceCents  *int64  `json:"price_cents"` // in the project's currency; nil: no price known
	Position    float64 `json:"position"`

	// Tasks are those that are only needed if this option is chosen; filled in by AttachDependents.
	Tasks []TaskSummary `json:"tasks"`
}

// DecisionFields are the fields of a decision that a client edits directly.
type DecisionFields struct {
	Question string
	Context  *string
}

// DecisionOptionFields are the fields of an option that a client sets.
type DecisionOptionFields struct {
	Title       string
	Description *string
	PriceCents  *int64
}

func (d *Decision) option(id int64) *DecisionOption {
	for i := range d.Options {
		if d.Options[i].ID == id {
			return &d.Options[i]
		}
	}
	return nil
}

// chosenTitle is the title of the chosen option for the activity log, nil while open.
func (d *Decision) chosenTitle() any {
	if d.ChosenOptionID != nil {
		if o := d.option(*d.ChosenOptionID); o != nil {
			return o.Title
		}
	}
	return nil
}

// decisions is the one query shape for Decision. The tail may use the aliases d (decisions),
// t (its task), c (the creator) and b (who decided, LEFT JOINed).
func (s *Store) decisions(ctx context.Context, q Queryer, tail string, args ...any) ([]Decision, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT d.id, d.task_id, d.question, d.context, d.state, d.chosen_option_id, d.rationale,
		       b.id, b.name, b.email, b.avatar_url, d.decided_at,
		       c.id, c.name, c.email, c.avatar_url, d.created_at, d.updated_at
		FROM decisions d
		JOIN tasks t ON t.id = d.task_id
		JOIN users c ON c.id = d.created_by
		LEFT JOIN users b ON b.id = d.decided_by
		`+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Decision{}
	index := map[int64]int{}
	ids := []int64{}
	for rows.Next() {
		var (
			d         = Decision{Options: []DecisionOption{}}
			decidedBy nullableUser
			createdBy User
		)
		dest := []any{&d.ID, &d.TaskID, &d.Question, &d.Context, &d.State, &d.ChosenOptionID, &d.Rationale}
		dest = append(dest, decidedBy.dest()...)
		dest = append(dest, &d.DecidedAt, &createdBy.ID, &createdBy.Name, &createdBy.Email, &createdBy.AvatarURL,
			&d.CreatedAt, &d.UpdatedAt)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		d.DecidedBy, d.CreatedBy = decidedBy.user(), &createdBy
		index[d.ID] = len(list)
		ids = append(ids, d.ID)
		list = append(list, d)
	}
	if err := rows.Err(); err != nil || len(list) == 0 {
		return list, err
	}

	ph, idArgs := In(ids)
	options, err := q.QueryContext(ctx, `
		SELECT decision_id, id, title, description, price_cents, position FROM decision_options
		WHERE decision_id IN (`+ph+`) ORDER BY position, id`, idArgs...)
	if err != nil {
		return nil, err
	}
	defer options.Close()
	for options.Next() {
		var (
			decisionID int64
			o          DecisionOption
		)
		if err := options.Scan(&decisionID, &o.ID, &o.Title, &o.Description, &o.PriceCents, &o.Position); err != nil {
			return nil, err
		}
		d := &list[index[decisionID]]
		d.Options = append(d.Options, o)
	}
	return list, options.Err()
}

// Decision returns one decision with its options, or ErrNotFound.
func (s *Store) Decision(ctx context.Context, q Queryer, id int64) (*Decision, error) {
	list, err := s.decisions(ctx, q, `WHERE d.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// DecisionsByID returns the given decisions by id; those that do not exist are missing.
func (s *Store) DecisionsByID(ctx context.Context, q Queryer, ids []int64) (map[int64]*Decision, error) {
	in, args := In(ids)
	list, err := s.decisions(ctx, q, `WHERE d.id IN (`+in+`)`, args...)
	out := make(map[int64]*Decision, len(list))
	for i := range list {
		out[list[i].ID] = &list[i]
	}
	return out, err
}

// DecisionOfOption returns the id of the decision an option belongs to, or ErrNotFound.
func (s *Store) DecisionOfOption(ctx context.Context, q Queryer, optionID int64) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT decision_id FROM decision_options WHERE id = ?`, optionID).Scan(&id)
	return id, notFound(err)
}

// TaskDecisions returns the decisions of a task: open ones first, then by creation.
func (s *Store) TaskDecisions(ctx context.Context, q Queryer, taskID int64) ([]Decision, error) {
	return s.decisions(ctx, q, `WHERE d.task_id = ? ORDER BY d.state = 'decided', d.created_at, d.id`, taskID)
}

// CreateDecision adds an open decision to a task, with its activity row and events. With taskWaits the
// task depends on it from the start (AddDecisionDependency).
func (s *Store) CreateDecision(ctx context.Context, actorID, taskID int64, f DecisionFields, options []DecisionOptionFields, taskWaits bool) (*Decision, error) {
	if len(options) > MaxDecisionOptions {
		return nil, ErrTooManyOptions
	}
	var d *Decision
	err := s.Tx(ctx, func(tx *Tx) error {
		projectID, err := s.TaskProjectID(ctx, tx, taskID)
		if err != nil {
			return err
		}
		now := Now()
		var id int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO decisions (id, task_id, question, context, created_by, created_at, updated_at)
			VALUES (`+newID("decisions")+`, ?, ?, ?, ?, ?, ?) RETURNING id`, taskID, f.Question, f.Context, actorID, now, now).Scan(&id); err != nil {
			return err
		}
		for _, o := range options {
			if err := addDecisionOption(ctx, tx, id, o); err != nil {
				return err
			}
		}
		if err := s.AddActivity(ctx, tx, taskID, actorID, ActDecisionAdded, map[string]any{"question": f.Question}); err != nil {
			return err
		}
		if d, err = s.Decision(ctx, tx, id); err != nil {
			return err
		}
		if taskWaits {
			return s.addDecisionDependency(ctx, tx, actorID, taskID, d)
		}
		s.decisionsChanged(ctx, tx, projectID, actorID, taskID)
		return nil
	})
	return d, err
}

func addDecisionOption(ctx context.Context, tx *Tx, decisionID int64, o DecisionOptionFields) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO decision_options (id, decision_id, title, description, price_cents, position)
		VALUES (`+newID("decision_options")+`, ?, ?, ?, ?, (SELECT coalesce(max(position), 0) + 1024 FROM decision_options WHERE decision_id = ?))`,
		decisionID, o.Title, o.Description, o.PriceCents, decisionID)
	return err
}

// changeDecision runs change on the current decision in a transaction. If change reports that
// it wrote something, updated_at moves and the events go out, also for the tasks that depend on
// the decision (needs.go); otherwise nothing happens.
func (s *Store) changeDecision(ctx context.Context, actorID, id int64, change func(tx *Tx, d *Decision) (changed bool, err error)) (*Decision, error) {
	var d *Decision
	err := s.Tx(ctx, func(tx *Tx) error {
		var err error
		if d, err = s.Decision(ctx, tx, id); err != nil {
			return err
		}
		waited, err := s.dependents(ctx, tx, id)
		if err != nil {
			return err
		}
		before, err := s.needsBefore(ctx, tx, waited...)
		if err != nil {
			return err
		}
		changed, err := change(tx, d)
		if err != nil || !changed {
			return err
		}
		touched, err := s.needsAfter(ctx, tx, actorID, before)
		if err != nil {
			return err
		}
		s.tasksChanged(ctx, tx, actorID, touched, waited)
		if _, err := tx.ExecContext(ctx, `UPDATE decisions SET updated_at = ? WHERE id = ?`, Now(), id); err != nil {
			return err
		}
		projectID, err := s.TaskProjectID(ctx, tx, d.TaskID)
		if err != nil {
			return err
		}
		s.decisionsChanged(ctx, tx, projectID, actorID, d.TaskID)
		d, err = s.Decision(ctx, tx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return d, nil
}

// UpdateDecision lets edit change the question and the context. An error of edit aborts and is
// returned. The contract has no activity kind for this, so it is not logged; the same goes for
// changes to the options.
func (s *Store) UpdateDecision(ctx context.Context, actorID, id int64, edit func(*DecisionFields) error) (*Decision, error) {
	return s.changeDecision(ctx, actorID, id, func(tx *Tx, d *Decision) (bool, error) {
		f := DecisionFields{Question: d.Question, Context: d.Context}
		if err := edit(&f); err != nil {
			return false, err
		}
		if f.Question == d.Question && equalPtr(f.Context, d.Context) {
			return false, nil
		}
		_, err := tx.ExecContext(ctx, `UPDATE decisions SET question = ?, context = ? WHERE id = ?`, f.Question, f.Context, id)
		return true, err
	})
}

// AddDecisionOption appends an option. ErrTooManyOptions if the decision is full.
func (s *Store) AddDecisionOption(ctx context.Context, actorID, id int64, o DecisionOptionFields) (*Decision, error) {
	return s.changeDecision(ctx, actorID, id, func(tx *Tx, d *Decision) (bool, error) {
		if len(d.Options) >= MaxDecisionOptions {
			return false, ErrTooManyOptions
		}
		return true, addDecisionOption(ctx, tx, id, o)
	})
}

// UpdateDecisionOption lets edit change an option of the decision.
func (s *Store) UpdateDecisionOption(ctx context.Context, actorID, id, optionID int64, edit func(*DecisionOptionFields) error) (*Decision, error) {
	return s.changeDecision(ctx, actorID, id, func(tx *Tx, d *Decision) (bool, error) {
		o := d.option(optionID)
		if o == nil {
			return false, ErrNotFound
		}
		f := DecisionOptionFields{Title: o.Title, Description: o.Description, PriceCents: o.PriceCents}
		if err := edit(&f); err != nil {
			return false, err
		}
		if f.Title == o.Title && equalPtr(f.Description, o.Description) && equalPtr(f.PriceCents, o.PriceCents) {
			return false, nil
		}
		_, err := tx.ExecContext(ctx, `UPDATE decision_options SET title = ?, description = ?, price_cents = ? WHERE id = ?`,
			f.Title, f.Description, f.PriceCents, optionID)
		return true, err
	})
}

// DeleteDecisionOption removes an option; tasks that depended on it no longer do. ErrOptionChosen if it is the chosen one.
func (s *Store) DeleteDecisionOption(ctx context.Context, actorID, id, optionID int64) (*Decision, error) {
	return s.changeDecision(ctx, actorID, id, func(tx *Tx, d *Decision) (bool, error) {
		if d.option(optionID) == nil {
			return false, ErrNotFound
		}
		if d.ChosenOptionID != nil && *d.ChosenOptionID == optionID {
			return false, ErrOptionChosen
		}
		if err := s.logDependenciesGone(ctx, tx, actorID, d, optionID); err != nil {
			return false, err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM decision_options WHERE id = ?`, optionID)
		return true, err
	})
}

// OrderDecisionOptions puts the options into the given order. ErrOptionOrder unless ids holds
// every option of the decision exactly once.
func (s *Store) OrderDecisionOptions(ctx context.Context, actorID, id int64, ids []int64) (*Decision, error) {
	return s.changeDecision(ctx, actorID, id, func(tx *Tx, d *Decision) (bool, error) {
		current := make([]int64, len(d.Options))
		for i, o := range d.Options {
			current[i] = o.ID
		}
		if slices.Equal(current, ids) {
			return false, nil
		}
		if !slices.Equal(slices.Sorted(slices.Values(current)), slices.Sorted(slices.Values(ids))) {
			return false, ErrOptionOrder
		}
		for n, optionID := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE decision_options SET position = ? WHERE id = ?`, float64(n+1)*1024, optionID); err != nil {
				return false, err
			}
		}
		return true, nil
	})
}

// Decide chooses an option, also on a decision that is already decided. setRationale false
// keeps the rationale there is. ErrNotAnOption if the option is not one of this decision's.
// Who decided and when, and the activity log, follow the choice: correcting only the rationale
// leaves them alone.
func (s *Store) Decide(ctx context.Context, actorID, id, optionID int64, setRationale bool, rationale *string) (*Decision, error) {
	return s.changeDecision(ctx, actorID, id, func(tx *Tx, d *Decision) (bool, error) {
		option := d.option(optionID)
		if option == nil {
			return false, ErrNotAnOption
		}
		if !setRationale {
			rationale = d.Rationale
		}
		if d.ChosenOptionID != nil && *d.ChosenOptionID == optionID {
			if equalPtr(rationale, d.Rationale) {
				return false, nil
			}
			_, err := tx.ExecContext(ctx, `UPDATE decisions SET rationale = ? WHERE id = ?`, rationale, id)
			return true, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE decisions SET state = 'decided', chosen_option_id = ?, rationale = ?, decided_by = ?, decided_at = ? WHERE id = ?`,
			optionID, rationale, actorID, Now(), id); err != nil {
			return false, err
		}
		return true, s.AddActivity(ctx, tx, d.TaskID, actorID, ActDecisionDecided,
			map[string]any{"question": d.Question, "from": d.chosenTitle(), "to": option.Title})
	})
}

// ReopenDecision makes a decision open again: the choice goes, the rationale stays. Nothing
// happens if it is open already.
func (s *Store) ReopenDecision(ctx context.Context, actorID, id int64) (*Decision, error) {
	return s.changeDecision(ctx, actorID, id, func(tx *Tx, d *Decision) (bool, error) {
		if d.State == DecisionOpen {
			return false, nil
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE decisions SET state = 'open', chosen_option_id = NULL, decided_by = NULL, decided_at = NULL WHERE id = ?`, id); err != nil {
			return false, err
		}
		return true, s.AddActivity(ctx, tx, d.TaskID, actorID, ActDecisionReopened,
			map[string]any{"question": d.Question, "from": d.chosenTitle(), "to": nil})
	})
}

// DeleteDecision removes a decision and its options, with its activity row and events.
func (s *Store) DeleteDecision(ctx context.Context, actorID, id int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		d, err := s.Decision(ctx, tx, id)
		if err != nil {
			return err
		}
		projectID, err := s.TaskProjectID(ctx, tx, d.TaskID)
		if err != nil {
			return err
		}
		waited, err := s.dependents(ctx, tx, id)
		if err != nil {
			return err
		}
		before, err := s.needsBefore(ctx, tx, waited...)
		if err != nil {
			return err
		}
		if err := s.logDependenciesGone(ctx, tx, actorID, d, 0); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM decisions WHERE id = ?`, id); err != nil {
			return err
		}
		touched, err := s.needsAfter(ctx, tx, actorID, before)
		if err != nil {
			return err
		}
		s.tasksChanged(ctx, tx, actorID, touched, waited)
		if err := s.AddActivity(ctx, tx, d.TaskID, actorID, ActDecisionRemoved, map[string]any{"question": d.Question}); err != nil {
			return err
		}
		s.decisionsChanged(ctx, tx, projectID, actorID, d.TaskID)
		return nil
	})
}

// decisionsChanged publishes the events of a change to a task's decisions after the commit.
func (s *Store) decisionsChanged(ctx context.Context, tx *Tx, projectID, actorID, taskID int64) {
	tx.AfterCommit(func() {
		s.PublishTaskDetailChanged(projectID, actorID, taskID)
		s.PublishTaskUpdated(ctx, actorID, taskID)
	})
}

// ProjectDecision is one entry of a project's list of decisions.
type ProjectDecision struct {
	Decision          Decision     `json:"decision"`
	Task              *TaskSummary `json:"task"`
	EffectivePriority Priority     `json:"effective_priority"`
}

// ProjectDecisions lists the decisions of a project: first the open ones that tasks of the todo
// view wait for, in the order of those, then the other open ones in the todo order of their
// tasks (those of one task by creation), then the decided ones, newest first.
func (s *Store) ProjectDecisions(ctx context.Context, q Queryer, projectID int64, open, decided bool) ([]ProjectDecision, error) {
	list, err := s.decisions(ctx, q, `
		WHERE t.project_id = ? AND ((? AND d.state = 'open') OR (? AND d.state = 'decided'))
		ORDER BY d.state = 'decided', d.decided_at DESC,
		         CASE d.state WHEN 'open' THEN d.created_at END, CASE d.state WHEN 'open' THEN d.id ELSE -d.id END`,
		projectID, open, decided)
	if err != nil {
		return nil, err
	}
	out := []ProjectDecision{}
	if len(list) == 0 {
		return out, nil
	}
	tasks, err := s.TaskSummaries(ctx, q, `
		WHERE t.project_id = ? AND EXISTS (SELECT 1 FROM decisions d WHERE d.task_id = t.id)`, projectID)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*TaskSummary, len(tasks))
	for i := range tasks {
		byID[tasks[i].ID] = &tasks[i]
	}
	rank, err := s.TodoRanking(ctx, q, projectID)
	if err != nil {
		return nil, err
	}
	// What tasks that are up for work wait for comes first.
	type hold struct {
		position int
		priority Priority
	}
	holds := map[int64]hold{}
	for _, e := range rank.Listed(todo.StateBlocked) { // the most important first
		for _, id := range e.Decisions {
			if _, ok := holds[id]; !ok {
				holds[id] = hold{e.Position, Priority(e.EffectivePriority)}
			}
		}
	}
	openCount := 0
	for _, d := range list {
		task := byID[d.TaskID]
		if task == nil {
			continue // deleted between the queries
		}
		if d.State == DecisionOpen {
			openCount++
		}
		out = append(out, ProjectDecision{Decision: d, Task: task, EffectivePriority: max(rank.EffectivePriority(task.ID), holds[d.ID].priority)})
	}
	slices.SortStableFunc(out[:openCount], func(a, b ProjectDecision) int {
		x, xHolds := holds[a.Decision.ID]
		y, yHolds := holds[b.Decision.ID]
		switch {
		case xHolds && yHolds:
			return cmp.Compare(x.position, y.position)
		case xHolds:
			return -1
		case yHolds:
			return 1
		}
		return rank.Compare(a.Task.ID, b.Task.ID)
	})
	return out, nil
}
