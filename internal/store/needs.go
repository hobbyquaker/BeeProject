package store

import (
	"context"
	"errors"
	"slices"
)

// Tasks that depend on a decision (docs/api.md, Tasks). On one of its options (roadmap item 90, D-46):
// the task waits while the decision is open, is free when its option is chosen, and is "not needed"
// when another one is. On the decision as a whole (item 94): it waits while the decision is open and is
// free once it is taken, whatever was chosen. Nothing of this is stored: it follows from the decisions
// when it is read.
//
//   - A task depends on a decision as a whole or on options of it: the later one replaces the other.
//   - The decision may be on the task itself only as a whole ("first decide how").
//   - Nobody waits for a decision that nobody has to take any more (see "not needed goes down").
//   - Several options of one decision: one of them has to be chosen. Of several decisions: each.
//   - Not needed goes down: to the subtasks, and to the tasks that depend on a decision nobody has
//     to take any more, because it is open on a task that is not needed itself.
//   - A done task is done, whatever was decided. The rule below does not look at the status, so
//     that ticking off one task never changes whether another one is needed.
//
// Whatever can change it (decisions, options, dependencies, parents) is wrapped in needsBefore and
// needsAfter, which see to the notifications, the events and the tasks that follow their subtasks.

// notNeededSQL is the set of the ids that the rule calls not needed, done tasks included: for "id IN".
// It depends on nothing around it, so SQLite works it out once per statement; without dependencies
// on options it is empty at once (CROSS JOIN: SQLite starts with those).
const notNeededSQL = `(WITH RECURSIVE
	unneeded(id) AS (
		SELECT * FROM (
			SELECT od.task_id FROM task_option_dependencies od
			CROSS JOIN decision_options o ON o.id = od.option_id CROSS JOIN decisions d ON d.id = o.decision_id
			WHERE d.state = 'decided' GROUP BY od.task_id, d.id HAVING max(o.id = d.chosen_option_id) = 0)
		UNION
		SELECT c.id FROM unneeded u JOIN tasks c ON c.parent_id = u.id
		UNION
		SELECT od.task_id FROM unneeded u JOIN decisions d ON d.task_id = u.id AND d.state = 'open'
		JOIN decision_options o ON o.decision_id = d.id JOIN task_option_dependencies od ON od.option_id = o.id
	)
	SELECT id FROM unneeded)`

// countedSubtaskSQL says whether the subtask c (in the status cs) counts for its parent: one that
// is not needed does not, unless the parent is not needed either.
const countedSubtaskSQL = `(cs.category = 'done' OR c.id NOT IN ` + notNeededSQL + ` OR c.parent_id IN ` + notNeededSQL + `)`

// DecisionRef names a decision in the summary of another task. The question (and what was chosen)
// is left out where the decision belongs to a task of another project, which a reader of the
// summary need not be allowed to see.
type DecisionRef struct {
	ID       int64   `json:"id"`
	TaskID   int64   `json:"task_id"`
	Ref      string  `json:"ref"` // of the task the decision is on
	Question *string `json:"question"`
}

// NotNeeded is why a task is not needed: the decision and what was chosen instead.
type NotNeeded struct {
	DecisionRef
	Chosen *string `json:"chosen"`
}

// onDecisionsSQL lists which task depends on which decision, on an option of it or as a whole.
const onDecisionsSQL = `(SELECT od.task_id, o.decision_id FROM task_option_dependencies od JOIN decision_options o ON o.id = od.option_id
	UNION SELECT task_id, decision_id FROM task_decision_dependencies)`

// waitingDecisionsSQL is a JSON array of the open decisions the task t depends on (its own
// dependencies, not those of its parent), as DecisionRef.
const waitingDecisionsSQL = `
       (SELECT json_group_array(json_object('id', d.id, 'task_id', dt.id, 'ref', dp.key || '-' || dt.number,
                                            'question', CASE WHEN dt.project_id = t.project_id THEN d.question END) ORDER BY d.id)
          FROM decisions d JOIN tasks dt ON dt.id = d.task_id JOIN projects dp ON dp.id = dt.project_id
         WHERE d.state = 'open' AND d.id IN (SELECT o.decision_id FROM task_option_dependencies od
               JOIN decision_options o ON o.id = od.option_id WHERE od.task_id = t.id
               UNION ALL SELECT dd.decision_id FROM task_decision_dependencies dd WHERE dd.task_id = t.id)
           AND d.task_id NOT IN ` + notNeededSQL + `)`

// fillNotNeeded puts the reason into the summaries that are not needed (NotNeeded is set, but
// empty): the task's own decision, else its parent's, else the reason why the open decision it
// depends on is not needed.
func (s *Store) fillNotNeeded(ctx context.Context, q Queryer, list []TaskSummary) error {
	if !slices.ContainsFunc(list, func(t TaskSummary) bool { return t.NotNeeded != nil }) {
		return nil
	}
	type loss struct {
		reason  NotNeeded
		project int64
	}
	lost := map[int64]loss{}
	rows, err := q.QueryContext(ctx, `
		SELECT od.task_id, d.id, dt.id, dp.key, dt.number, dt.project_id, d.question, ch.title
		FROM task_option_dependencies od JOIN decision_options o ON o.id = od.option_id JOIN decisions d ON d.id = o.decision_id
		JOIN decision_options ch ON ch.id = d.chosen_option_id
		JOIN tasks dt ON dt.id = d.task_id JOIN projects dp ON dp.id = dt.project_id
		WHERE d.state = 'decided' GROUP BY od.task_id, d.id HAVING max(o.id = d.chosen_option_id) = 0
		ORDER BY od.task_id, d.decided_at DESC, d.id DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			taskID, number int64
			l              loss
			key            string
		)
		if err := rows.Scan(&taskID, &l.reason.ID, &l.reason.TaskID, &key, &number, &l.project, &l.reason.Question, &l.reason.Chosen); err != nil {
			return err
		}
		l.reason.Ref = TaskRef(key, number)
		lost[taskID] = l // the last one: the decision that was made first
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	// What passes it on: the parent, and the tasks with open decisions the task depends on.
	from := map[int64][]int64{}
	rows, err = q.QueryContext(ctx, `
		SELECT id, parent_id FROM tasks WHERE parent_id IN `+notNeededSQL+`
		UNION ALL
		SELECT od.task_id, d.task_id FROM task_option_dependencies od JOIN decision_options o ON o.id = od.option_id
		JOIN decisions d ON d.id = o.decision_id WHERE d.state = 'open' AND d.task_id IN `+notNeededSQL)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, source int64
		if err := rows.Scan(&id, &source); err != nil {
			return err
		}
		from[id] = append(from[id], source)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range list {
		t := &list[i]
		if t.NotNeeded == nil {
			continue
		}
		// Breadth first, so the nearest reason wins.
		queue, seen := []int64{t.ID}, map[int64]bool{t.ID: true}
		for n := 0; n < len(queue); n++ {
			if l, ok := lost[queue[n]]; ok {
				reason := l.reason
				if l.project != t.ProjectID {
					reason.Question, reason.Chosen = nil, nil
				}
				t.NotNeeded = &reason
				break
			}
			for _, id := range from[queue[n]] {
				if !seen[id] {
					seen[id] = true
					queue = append(queue, id)
				}
			}
		}
	}
	return nil
}

// OptionDependency is an option a task depends on, as the task's detail object lists it.
type OptionDependency struct {
	OptionID   int64  `json:"option_id"`
	DecisionID int64  `json:"decision_id"`
	State      string `json:"state"` // OptionOpen, OptionChosen or OptionNotChosen
	// Option, Question and Chosen are nil where the viewer may not see the decision's task, Chosen
	// also while the decision is open.
	Option   *string `json:"option"`
	Question *string `json:"question"`
	Chosen   *string `json:"chosen"`
	// Task is the one the decision is on.
	Task TaskSummary `json:"task"`
}

// The states of an option somebody depends on.
const (
	OptionOpen      = "open"
	OptionChosen    = "chosen"
	OptionNotChosen = "not_chosen"
)

// TaskOptionDependencies returns the options a task depends on, those of one decision together.
func (s *Store) TaskOptionDependencies(ctx context.Context, q Queryer, taskID, viewerID int64) ([]OptionDependency, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT o.id, o.title, d.id, d.task_id, d.question, ch.title,
		       CASE WHEN d.state = 'open' THEN 'open' WHEN d.chosen_option_id = o.id THEN 'chosen' ELSE 'not_chosen' END
		FROM task_option_dependencies od JOIN decision_options o ON o.id = od.option_id
		JOIN decisions d ON d.id = o.decision_id LEFT JOIN decision_options ch ON ch.id = d.chosen_option_id
		WHERE od.task_id = ? ORDER BY d.created_at, d.id, o.position, o.id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []OptionDependency{}
	var holders []int64
	for rows.Next() {
		var d OptionDependency
		if err := rows.Scan(&d.OptionID, &d.Option, &d.DecisionID, &d.Task.ID, &d.Question, &d.Chosen, &d.State); err != nil {
			return nil, err
		}
		holders = append(holders, d.Task.ID)
		list = append(list, d)
	}
	if err := rows.Err(); err != nil || len(list) == 0 {
		return list, err
	}
	rows.Close()
	tasks, err := s.TaskSummariesFor(ctx, q, viewerID, uniqueIDs(holders))
	if err != nil {
		return nil, err
	}
	for i := range list {
		if t := tasks[list[i].Task.ID]; t != nil {
			list[i].Task = *t
		}
		if list[i].Task.Restricted {
			list[i].Option, list[i].Question, list[i].Chosen = nil, nil, nil
		}
	}
	return list, nil
}

// DecisionDependency is a decision a task depends on as a whole, as the task's detail object lists it.
type DecisionDependency struct {
	DecisionID int64  `json:"decision_id"`
	State      string `json:"state"` // DecisionOpen or DecisionDecided
	// Question and Chosen are nil where the viewer may not see the decision's task, Chosen also while
	// the decision is open. Options are empty then.
	Question *string        `json:"question"`
	Chosen   *string        `json:"chosen"`
	Options  []OptionChoice `json:"options"` // by position
	// Task is the one the decision is on: also the task itself.
	Task TaskSummary `json:"task"`
}

// OptionChoice names an option of a decision.
type OptionChoice struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// TaskDecisionDependencies returns the decisions a task depends on as a whole.
func (s *Store) TaskDecisionDependencies(ctx context.Context, q Queryer, taskID, viewerID int64) ([]DecisionDependency, error) {
	decisions, err := s.decisions(ctx, q, `
		WHERE d.id IN (SELECT decision_id FROM task_decision_dependencies WHERE task_id = ?) ORDER BY d.created_at, d.id`, taskID)
	list := []DecisionDependency{}
	if err != nil || len(decisions) == 0 {
		return list, err
	}
	var holders []int64
	for _, d := range decisions {
		holders = append(holders, d.TaskID)
	}
	tasks, err := s.TaskSummariesFor(ctx, q, viewerID, uniqueIDs(holders))
	if err != nil {
		return nil, err
	}
	for i := range decisions {
		d := &decisions[i]
		holder := tasks[d.TaskID]
		if holder == nil {
			continue
		}
		dep := DecisionDependency{DecisionID: d.ID, State: d.State, Options: []OptionChoice{}, Task: *holder}
		if !holder.Restricted {
			dep.Question = &d.Question
			for _, o := range d.Options {
				dep.Options = append(dep.Options, OptionChoice{o.ID, o.Title})
				if d.ChosenOptionID != nil && *d.ChosenOptionID == o.ID {
					dep.Chosen = &o.Title
				}
			}
		}
		list = append(list, dep)
	}
	return list, nil
}

// AttachDependents fills in the tasks that depend on the decisions as a whole and on their options, as
// the viewer may see them.
func (s *Store) AttachDependents(ctx context.Context, q Queryer, viewerID int64, decisions ...*Decision) error {
	if len(decisions) == 0 {
		return nil
	}
	whole, options := map[int64]*Decision{}, map[int64]*DecisionOption{}
	var decisionIDs, ids []int64
	for _, d := range decisions {
		d.Tasks = []TaskSummary{}
		whole[d.ID] = d
		decisionIDs = append(decisionIDs, d.ID)
		for i := range d.Options {
			o := &d.Options[i]
			o.Tasks = []TaskSummary{}
			options[o.ID] = o
			ids = append(ids, o.ID)
		}
	}
	in, args := In(ids)
	inWhole, wholeArgs := In(decisionIDs)
	rows, err := q.QueryContext(ctx, `
		SELECT 0, option_id, task_id, created_at FROM task_option_dependencies WHERE option_id IN (`+in+`)
		UNION ALL SELECT decision_id, 0, task_id, created_at FROM task_decision_dependencies WHERE decision_id IN (`+inWhole+`)
		ORDER BY created_at, task_id`, slices.Concat(args, wholeArgs)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	type pair struct{ decision, option, task int64 }
	var pairs []pair
	var taskIDs []int64
	for rows.Next() {
		var p pair
		var at Time
		if err := rows.Scan(&p.decision, &p.option, &p.task, &at); err != nil {
			return err
		}
		pairs = append(pairs, p)
		taskIDs = append(taskIDs, p.task)
	}
	if err := rows.Err(); err != nil || len(pairs) == 0 {
		return err
	}
	rows.Close()
	tasks, err := s.TaskSummariesFor(ctx, q, viewerID, uniqueIDs(taskIDs))
	if err != nil {
		return err
	}
	for _, p := range pairs {
		t := tasks[p.task]
		switch {
		case t == nil:
		case p.decision != 0:
			whole[p.decision].Tasks = append(whole[p.decision].Tasks, *t)
		default:
			options[p.option].Tasks = append(options[p.option].Tasks, *t)
		}
	}
	return nil
}

// needs is how things stood for the tasks a change can reach, taken before it.
type needs struct {
	reached []int64 // those whose own need can change
	near    []int64 // those they block, and those that wait for a decision on them: what holds them up can change
	parents []int64
	idle    []int64 // of reached and near: blocked or not needed
}

// needsBefore looks at the given tasks and everything their need is passed on to. Call it before a
// change to what they depend on, and needsAfter once it is written.
func (s *Store) needsBefore(ctx context.Context, tx *Tx, tasks ...int64) (*needs, error) {
	n := &needs{}
	if len(tasks) == 0 {
		return n, nil
	}
	in, args := In(tasks)
	var err error
	if n.reached, err = queryIDs(ctx, tx, `
		WITH RECURSIVE reached(id) AS (
			SELECT id FROM tasks WHERE id IN (`+in+`)
			UNION
			SELECT c.id FROM reached r JOIN tasks c ON c.parent_id = r.id
			UNION
			SELECT od.task_id FROM reached r JOIN decisions d ON d.task_id = r.id JOIN decision_options o ON o.decision_id = d.id
			JOIN task_option_dependencies od ON od.option_id = o.id
		)
		SELECT id FROM reached ORDER BY id`, args...); err != nil {
		return nil, err
	}
	in, args = In(n.reached)
	if n.near, err = queryIDs(ctx, tx, `
		SELECT task_id FROM task_dependencies WHERE blocked_by_id IN (`+in+`)
		UNION SELECT dd.task_id FROM task_decision_dependencies dd JOIN decisions d ON d.id = dd.decision_id WHERE d.task_id IN (`+in+`)
		ORDER BY task_id`, slices.Concat(args, args)...); err != nil {
		return nil, err
	}
	if n.parents, err = queryIDs(ctx, tx, `
		SELECT DISTINCT parent_id FROM tasks WHERE parent_id IS NOT NULL AND id IN (`+in+`) ORDER BY parent_id`, args...); err != nil {
		return nil, err
	}
	all := uniqueIDs(slices.Concat(n.reached, n.near))
	n.idle, err = s.idleAmong(ctx, tx, all)
	return n, err
}

// needsAfter ends what needsBefore began: the assignees of tasks that waited or were not needed and
// can be worked on now get the "unblocked" notification, and tasks with subtasks follow those that
// count. It returns the ids of all tasks whose summary may have changed.
func (s *Store) needsAfter(ctx context.Context, tx *Tx, actorID int64, n *needs) ([]int64, error) {
	if len(n.reached) == 0 {
		return nil, nil
	}
	if err := s.notifyNowUnblocked(ctx, tx, actorID, n.idle); err != nil {
		return nil, err
	}
	in, args := In(n.parents)
	parents, err := queryIDs(ctx, tx, `SELECT id FROM tasks WHERE id IN (`+in+`) ORDER BY id`, args...) // those still there
	if err != nil {
		return nil, err
	}
	more, err := s.followSubtasks(ctx, tx, actorID, parents...)
	if err != nil {
		return nil, err
	}
	return uniqueIDs(slices.Concat(n.reached, n.near, n.parents, more)), nil
}

// idleAmong returns those of the tasks that wait for something or are not needed right now. Taken
// before that goes away, it is what notifyNowUnblocked needs afterwards.
func (s *Store) idleAmong(ctx context.Context, q Queryer, tasks []int64) ([]int64, error) {
	summaries, err := s.TaskSummariesByID(ctx, q, tasks)
	if err != nil {
		return nil, err
	}
	var idle []int64
	for _, id := range tasks {
		if t := summaries[id]; t != nil && (t.Blocked || t.NotNeeded != nil) {
			idle = append(idle, id)
		}
	}
	return idle, nil
}

// dependents returns the tasks that depend on the decision, on an option of it or as a whole.
func (s *Store) dependents(ctx context.Context, q Queryer, decisionID int64) ([]int64, error) {
	return queryIDs(ctx, q, `SELECT task_id FROM `+onDecisionsSQL+` WHERE decision_id = ? ORDER BY task_id`, decisionID)
}

// AddOptionDependency records that the task is only needed if the option is chosen. It replaces a
// dependency on the decision as a whole. Adding one that exists changes nothing. ErrTaskDependencyCycle if the decision is on the task itself, ErrNotFound
// if one of them does not exist. Events: task.updated and task.detail_changed for the task and for
// the one the decision is on, task.updated for everybody else it touches.
func (s *Store) AddOptionDependency(ctx context.Context, actorID, taskID, optionID int64) error {
	return s.changeOptionDependency(ctx, actorID, taskID, optionID, ActOptionDependencyAdded, func(tx *Tx, exists bool) (bool, error) {
		if exists {
			return false, nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO task_option_dependencies (task_id, option_id, created_by, created_at) VALUES (?, ?, ?, ?)`,
			taskID, optionID, actorID, Now()); err != nil {
			return false, err
		}
		_, err := tx.ExecContext(ctx, `
			DELETE FROM task_decision_dependencies WHERE task_id = ? AND decision_id = (SELECT decision_id FROM decision_options WHERE id = ?)`,
			taskID, optionID)
		return true, err
	})
}

// RemoveOptionDependency removes it. ErrNotFound if there is none.
func (s *Store) RemoveOptionDependency(ctx context.Context, actorID, taskID, optionID int64) error {
	return s.changeOptionDependency(ctx, actorID, taskID, optionID, ActOptionDependencyRemoved, func(tx *Tx, exists bool) (bool, error) {
		if !exists {
			return false, ErrNotFound
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM task_option_dependencies WHERE task_id = ? AND option_id = ?`, taskID, optionID)
		return true, err
	})
}

func (s *Store) changeOptionDependency(ctx context.Context, actorID, taskID, optionID int64, kind string, change func(tx *Tx, exists bool) (bool, error)) error {
	return s.Tx(ctx, func(tx *Tx) error {
		decisionID, err := s.DecisionOfOption(ctx, tx, optionID)
		if err != nil {
			return err
		}
		d, err := s.Decision(ctx, tx, decisionID)
		if err != nil {
			return err
		}
		if d.TaskID == taskID {
			return ErrTaskDependencyCycle
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM task_option_dependencies WHERE task_id = ? AND option_id = ?)`,
			taskID, optionID).Scan(&exists); err != nil {
			return err
		}
		return s.changeDependency(ctx, tx, actorID, taskID, d, kind, optionID, func() (bool, error) { return change(tx, exists) })
	})
}

// AddDecisionDependency records that the task waits until the decision is taken, whatever is chosen. It
// replaces dependencies on options of that decision. Adding one that exists changes nothing. The
// decision may be on the task itself. ErrNotFound if one of them does not exist. Events as for
// AddOptionDependency.
func (s *Store) AddDecisionDependency(ctx context.Context, actorID, taskID, decisionID int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		d, err := s.Decision(ctx, tx, decisionID)
		if err != nil {
			return err
		}
		return s.addDecisionDependency(ctx, tx, actorID, taskID, d)
	})
}

func (s *Store) addDecisionDependency(ctx context.Context, tx *Tx, actorID, taskID int64, d *Decision) error {
	return s.changeDependency(ctx, tx, actorID, taskID, d, ActDecisionDependencyAdded, 0, func() (bool, error) {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO task_decision_dependencies (task_id, decision_id, created_by, created_at) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			taskID, d.ID, actorID, Now())
		if err != nil {
			return false, err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return false, err
		}
		_, err = tx.ExecContext(ctx, `
			DELETE FROM task_option_dependencies WHERE task_id = ? AND option_id IN (SELECT id FROM decision_options WHERE decision_id = ?)`,
			taskID, d.ID)
		return true, err
	})
}

// RemoveDecisionDependency removes it. ErrNotFound if there is none.
func (s *Store) RemoveDecisionDependency(ctx context.Context, actorID, taskID, decisionID int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		d, err := s.Decision(ctx, tx, decisionID)
		if err != nil {
			return err
		}
		return s.changeDependency(ctx, tx, actorID, taskID, d, ActDecisionDependencyRemoved, 0, func() (bool, error) {
			res, err := tx.ExecContext(ctx, `DELETE FROM task_decision_dependencies WHERE task_id = ? AND decision_id = ?`, taskID, decisionID)
			if err != nil {
				return false, err
			}
			n, err := res.RowsAffected()
			if err == nil && n == 0 {
				err = ErrNotFound
			}
			return true, err
		})
	})
}

// changeDependency runs a change to what the task depends on of the decision, with its activity row
// (optionID 0: the decision as a whole), notifications and events, unless change reports that it wrote nothing.
func (s *Store) changeDependency(ctx context.Context, tx *Tx, actorID, taskID int64, d *Decision, kind string, optionID int64, change func() (bool, error)) error {
	before, err := s.needsBefore(ctx, tx, taskID)
	if err != nil {
		return err
	}
	if changed, err := change(); err != nil || !changed {
		return err
	}
	if err := s.logDependency(ctx, tx, actorID, kind, taskID, d, optionID); err != nil {
		return err
	}
	touched, err := s.needsAfter(ctx, tx, actorID, before)
	if err != nil {
		return err
	}
	s.tasksChanged(ctx, tx, actorID, append(touched, taskID, d.TaskID), []int64{taskID, d.TaskID})
	return nil
}

// logDependency writes the row on the waiting task (optionID 0: it is about the decision as a whole).
// Like for a dependency on a task, only the reference is logged if the decision belongs to another project.
func (s *Store) logDependency(ctx context.Context, tx *Tx, actorID int64, kind string, taskID int64, d *Decision, optionID int64) error {
	task, err := s.taskRow(ctx, tx, taskID)
	if err != nil {
		return err
	}
	holder, err := s.taskRow(ctx, tx, d.TaskID)
	if err != nil {
		return err
	}
	data := map[string]any{"decision_of": holder.ref(), "question": nil}
	visible := task.ProjectID == holder.ProjectID
	if visible {
		data["question"] = d.Question
	}
	if optionID != 0 {
		data["option"] = nil
		if o := d.option(optionID); o != nil && visible {
			data["option"] = o.Title
		}
	}
	return s.AddActivity(ctx, tx, taskID, actorID, kind, data)
}

// logDependenciesGone logs, before a decision (optionID 0) or one of its options is deleted, that the
// tasks do not depend on it any more.
func (s *Store) logDependenciesGone(ctx context.Context, tx *Tx, actorID int64, d *Decision, optionID int64) error {
	for _, o := range d.Options {
		if optionID != 0 && o.ID != optionID {
			continue
		}
		tasks, err := queryIDs(ctx, tx, `SELECT task_id FROM task_option_dependencies WHERE option_id = ? ORDER BY task_id`, o.ID)
		if err != nil {
			return err
		}
		for _, id := range tasks {
			if err := s.logDependency(ctx, tx, actorID, ActOptionDependencyRemoved, id, d, o.ID); err != nil {
				return err
			}
		}
	}
	if optionID != 0 {
		return nil
	}
	tasks, err := queryIDs(ctx, tx, `SELECT task_id FROM task_decision_dependencies WHERE decision_id = ? ORDER BY task_id`, d.ID)
	if err != nil {
		return err
	}
	for _, id := range tasks {
		if id == d.TaskID {
			continue // its log says that the decision is gone
		}
		if err := s.logDependency(ctx, tx, actorID, ActDecisionDependencyRemoved, id, d, 0); err != nil {
			return err
		}
	}
	return nil
}

// tasksChanged publishes task.updated and task.detail_changed for tasks of any project after the commit.
func (s *Store) tasksChanged(ctx context.Context, tx *Tx, actorID int64, updated, detail []int64) {
	tx.AfterCommit(func() {
		s.PublishTaskUpdated(ctx, actorID, updated...)
		for _, id := range uniqueIDs(detail) {
			projectID, err := s.TaskProjectID(context.WithoutCancel(ctx), s.db, id)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err == nil {
				s.PublishTaskDetailChanged(projectID, actorID, id)
			}
		}
	})
}
