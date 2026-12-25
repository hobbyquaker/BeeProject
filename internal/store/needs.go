package store

import (
	"context"
	"errors"
	"slices"
)

// Tasks that depend on an option of a decision (roadmap item 90, D-46; docs/api.md, Tasks). Such a
// task waits while the decision is open, is free when its option is chosen, and is "not needed"
// when another one is. Nothing of this is stored: it follows from the decisions when it is read.
//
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

// waitingDecisionsSQL is a JSON array of the open decisions the task t depends on (its own
// dependencies, not those of its parent), as DecisionRef.
const waitingDecisionsSQL = `
       (SELECT json_group_array(json_object('id', d.id, 'task_id', dt.id, 'ref', dp.key || '-' || dt.number,
                                            'question', CASE WHEN dt.project_id = t.project_id THEN d.question END) ORDER BY d.id)
          FROM decisions d JOIN tasks dt ON dt.id = d.task_id JOIN projects dp ON dp.id = dt.project_id
         WHERE d.state = 'open' AND d.id IN (SELECT o.decision_id FROM task_option_dependencies od
               JOIN decision_options o ON o.id = od.option_id WHERE od.task_id = t.id))`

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

// AttachOptionTasks fills in the tasks that depend on the options of the decisions, as the viewer
// may see them.
func (s *Store) AttachOptionTasks(ctx context.Context, q Queryer, viewerID int64, decisions ...*Decision) error {
	options := map[int64]*DecisionOption{}
	var ids []int64
	for _, d := range decisions {
		for i := range d.Options {
			o := &d.Options[i]
			o.Tasks = []TaskSummary{}
			options[o.ID] = o
			ids = append(ids, o.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	in, args := In(ids)
	rows, err := q.QueryContext(ctx, `
		SELECT option_id, task_id FROM task_option_dependencies WHERE option_id IN (`+in+`) ORDER BY created_at, task_id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	type pair struct{ option, task int64 }
	var pairs []pair
	var taskIDs []int64
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.option, &p.task); err != nil {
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
		if t := tasks[p.task]; t != nil {
			options[p.option].Tasks = append(options[p.option].Tasks, *t)
		}
	}
	return nil
}

// needs is how things stood for the tasks a change can reach, taken before it.
type needs struct {
	reached []int64 // those whose own need can change
	near    []int64 // those they block, whose blockers can change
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
		SELECT DISTINCT task_id FROM task_dependencies WHERE blocked_by_id IN (`+in+`) ORDER BY task_id`, args...); err != nil {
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

// optionDependents returns the tasks that depend on an option of the decision, or only on the
// given one (0: any).
func (s *Store) optionDependents(ctx context.Context, q Queryer, decisionID, optionID int64) ([]int64, error) {
	return queryIDs(ctx, q, `
		SELECT DISTINCT od.task_id FROM task_option_dependencies od JOIN decision_options o ON o.id = od.option_id
		WHERE o.decision_id = ?1 AND (?2 = 0 OR o.id = ?2) ORDER BY od.task_id`, decisionID, optionID)
}

// AddOptionDependency records that the task is only needed if the option is chosen. Adding one that
// exists changes nothing. ErrTaskDependencyCycle if the decision is on the task itself, ErrNotFound
// if one of them does not exist. Events: task.updated and task.detail_changed for the task and for
// the one the decision is on, task.updated for everybody else it touches.
func (s *Store) AddOptionDependency(ctx context.Context, actorID, taskID, optionID int64) error {
	return s.changeOptionDependency(ctx, actorID, taskID, optionID, ActOptionDependencyAdded, func(tx *Tx, exists bool) (bool, error) {
		if exists {
			return false, nil
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO task_option_dependencies (task_id, option_id, created_by, created_at) VALUES (?, ?, ?, ?)`,
			taskID, optionID, actorID, Now())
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
		before, err := s.needsBefore(ctx, tx, taskID)
		if err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM task_option_dependencies WHERE task_id = ? AND option_id = ?)`,
			taskID, optionID).Scan(&exists); err != nil {
			return err
		}
		if changed, err := change(tx, exists); err != nil || !changed {
			return err
		}
		if err := s.logOptionDependency(ctx, tx, actorID, kind, taskID, d, optionID); err != nil {
			return err
		}
		touched, err := s.needsAfter(ctx, tx, actorID, before)
		if err != nil {
			return err
		}
		s.tasksChanged(ctx, tx, actorID, append(touched, taskID, d.TaskID), []int64{taskID, d.TaskID})
		return nil
	})
}

// logOptionDependency writes the row on the waiting task. Like for a dependency on a task, only the
// reference is logged if the decision belongs to another project.
func (s *Store) logOptionDependency(ctx context.Context, tx *Tx, actorID int64, kind string, taskID int64, d *Decision, optionID int64) error {
	task, err := s.taskRow(ctx, tx, taskID)
	if err != nil {
		return err
	}
	holder, err := s.taskRow(ctx, tx, d.TaskID)
	if err != nil {
		return err
	}
	data := map[string]any{"decision_of": holder.ref(), "question": nil, "option": nil}
	if o := d.option(optionID); o != nil && task.ProjectID == holder.ProjectID {
		data["question"], data["option"] = d.Question, o.Title
	}
	return s.AddActivity(ctx, tx, taskID, actorID, kind, data)
}

// logOptionDependenciesGone logs, before a decision or one of its options (0: all) is deleted, that
// the tasks do not depend on it any more.
func (s *Store) logOptionDependenciesGone(ctx context.Context, tx *Tx, actorID int64, d *Decision, optionID int64) error {
	for _, o := range d.Options {
		if optionID != 0 && o.ID != optionID {
			continue
		}
		tasks, err := s.optionDependents(ctx, tx, d.ID, o.ID)
		if err != nil {
			return err
		}
		for _, id := range tasks {
			if err := s.logOptionDependency(ctx, tx, actorID, ActOptionDependencyRemoved, id, d, o.ID); err != nil {
				return err
			}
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
