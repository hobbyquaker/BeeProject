package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/checklist"
)

// Tasks that repeat (roadmap item 98; docs/api.md, Tasks). When a task with a repetition is done, the
// next one is made in the same transaction, and the repetition moves on to it: of all the tasks of a
// chain only the current one repeats, so "never" on that one ends it. Opening the done task again
// takes the next one back, unless somebody has done something with it by then.
//
// No feature that changes a status knows about this. applyCategory notes the tasks that became done
// or were opened, and Store.Tx calls applyRepeats just before the commit, when labels, subtasks and
// parents are settled.

// The intervals a task can repeat in. No interval (NULL) is never.
var repeatIntervals = map[string]struct{ days, months int }{
	"week":     {days: 7},
	"2_weeks":  {days: 14},
	"month":    {months: 1},
	"3_months": {months: 3},
	"6_months": {months: 6},
	"year":     {months: 12},
}

// ValidRepeat reports whether s is an interval a task can repeat in.
func ValidRepeat(s string) bool {
	_, ok := repeatIntervals[s]
	return ok
}

// RepeatNext is the task that follows a done one, as the summary of the done one names it.
type RepeatNext struct {
	ID               int64   `json:"id"`
	Ref              string  `json:"ref"`
	PlannedStartDate *string `json:"planned_start_date"`
	DueDate          *string `json:"due_date"`
}

// nextDate counts from a date in steps of the interval to the first one after the day `after`. The
// rhythm stays that of the plan: what is due on the 1st is due on the 1st again, also when it was done
// on the 3rd, and dates that have gone by are skipped.
//
// day is the day of the month that is meant (0: the one of from). keep is that day when the month is
// too short for it, else nil. ok is false when the calendar ends.
func nextDate(interval, from string, day int, after string) (next string, keep *int, ok bool) {
	step, known := repeatIntervals[interval]
	start, err := time.Parse(DateFormat, from)
	if !known || err != nil {
		return "", nil, false
	}
	if day == 0 {
		day = start.Day()
	}
	for n := 1; ; n++ {
		date := start.AddDate(0, 0, n*step.days)
		keep = nil
		if step.months > 0 {
			first := time.Date(start.Year(), start.Month()+time.Month(n*step.months), 1, 0, 0, 0, 0, time.UTC)
			last := first.AddDate(0, 1, -1).Day()
			date = first.AddDate(0, 0, min(day, last)-1)
			if day > last {
				keep = &day
			}
		}
		if date.Year() > 9999 {
			return "", nil, false
		}
		if next = date.Format(DateFormat); next > after {
			return next, keep, true
		}
	}
}

// moveDate moves a date by some days; nil stays nil.
func moveDate(date *string, days int) *string {
	if date == nil {
		return nil
	}
	d, err := time.Parse(DateFormat, *date)
	if err != nil {
		return date
	}
	moved := d.AddDate(0, 0, days).Format(DateFormat)
	return &moved
}

func daysBetween(from, to string) int {
	a, _ := time.Parse(DateFormat, from)
	b, _ := time.Parse(DateFormat, to)
	return int(b.Sub(a).Hours() / 24)
}

// txRepeat is a task that became done or was opened in a transaction, and by whom.
type txRepeat struct{ taskID, actorID int64 }

// applyRepeats is the hook of Store.Tx; see the comment at the top of the file. Only how things stand
// at the end of the transaction counts.
func (s *Store) applyRepeats(ctx context.Context, tx *Tx) error {
	seen := map[int64]bool{}
	for len(tx.repeats) > 0 {
		r := tx.repeats[0]
		tx.repeats = tx.repeats[1:]
		if seen[r.taskID] {
			continue
		}
		seen[r.taskID] = true
		t, err := s.taskRow(ctx, tx, r.taskID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		switch done := t.Category == CategoryDone; {
		case done && t.Repeat != nil:
			err = s.planNext(ctx, tx, r.actorID, t)
		case !done && t.Repeat == nil:
			err = s.takeNextBack(ctx, tx, r.actorID, t)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// planNext makes the task that follows the done task t: the same title, description (nothing ticked),
// priority, labels, people, watchers, shopping items and subtasks with their order, all open. The
// comments, files, decisions, bookings and dependencies on other tasks belong to the done one.
// Subtasks that were not needed are left out. Nobody is notified: that t is done is the news.
func (s *Store) planNext(ctx context.Context, tx *Tx, actorID int64, t *taskRow) error {
	var idle bool
	if err := tx.QueryRowContext(ctx, `SELECT ? IN `+notNeededSQL, t.ID).Scan(&idle); err != nil || idle {
		return err
	}
	// The column a new task starts in. (A project whose first column is a done one starts further right.)
	columns, err := s.Statuses(ctx, tx, t.ProjectID)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(columns, func(c Status) bool { return c.Category != CategoryDone })
	if at < 0 {
		return nil
	}
	column := columns[at]
	settings, err := s.UserSettings(ctx, tx, actorID)
	if err != nil {
		return err
	}
	today := time.Now().In(settings.Location()).Format(DateFormat)

	// What the dates are counted from: due, else the start, else the last date of the subtasks, else today.
	base := today
	switch {
	case t.Due != nil:
		base = *t.Due
	case t.PlannedStart != nil:
		base = *t.PlannedStart
	default:
		var last *string
		if err := tx.QueryRowContext(ctx, `SELECT max(coalesce(due_date, planned_start_date)) FROM tasks WHERE parent_id = ?`, t.ID).Scan(&last); err != nil {
			return err
		}
		if last != nil {
			base = *last
		}
	}
	day := 0
	if t.RepeatDay != nil {
		day = *t.RepeatDay
	}
	date, keep, ok := nextDate(*t.Repeat, base, day, today)
	if !ok {
		return nil
	}
	days := daysBetween(base, date)

	next := *t
	next.StatusID, next.RepeatDay = column.ID, keep
	next.PlannedStart, next.Due = moveDate(t.PlannedStart, days), moveDate(t.Due, days)
	if t.PlannedStart == nil && t.Due == nil {
		next.Due = &date
	}
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(min(position) - ?, ?) FROM tasks WHERE project_id = ? AND status_id = ? AND parent_id IS NULL`,
		PositionGap, PositionGap, t.ProjectID, column.ID).Scan(&next.Position); err != nil { // on top, like a task added on the board
		return err
	}
	copies := map[int64]int64{} // the copy of each task
	id, err := s.copyOpen(ctx, tx, actorID, &next, column.Category)
	if err != nil {
		return err
	}
	copies[t.ID] = id
	subtasks, err := queryIDs(ctx, tx, `SELECT id FROM tasks WHERE parent_id = ? AND id NOT IN `+notNeededSQL+` ORDER BY position, id`, t.ID)
	if err != nil {
		return err
	}
	created := []int64{id}
	for _, subID := range subtasks {
		sub, err := s.taskRow(ctx, tx, subID)
		if err != nil {
			return err
		}
		sub.ParentID, sub.StatusID = &id, column.ID
		sub.PlannedStart, sub.Due = moveDate(sub.PlannedStart, days), moveDate(sub.Due, days)
		if copies[subID], err = s.copyOpen(ctx, tx, actorID, sub, column.Category); err != nil {
			return err
		}
		created = append(created, copies[subID])
	}
	for _, subID := range subtasks {
		blockers, err := queryIDs(ctx, tx, `SELECT blocked_by_id FROM task_dependencies WHERE task_id = ? ORDER BY blocked_by_id`, subID)
		if err != nil {
			return err
		}
		for _, blocker := range blockers {
			if copies[blocker] == 0 || blocker == t.ID {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO task_dependencies (task_id, blocked_by_id, created_by, created_at) VALUES (?, ?, ?, ?)`,
				copies[subID], copies[blocker], actorID, Now()); err != nil {
				return err
			}
		}
	}
	// The repetition moves on. repeat_day stays: it says what the date of this one means.
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET repeat_every = NULL WHERE id = ?`, t.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET repeat_every = ?, repeat_of = ? WHERE id = ?`, *t.Repeat, t.ID, id); err != nil {
		return err
	}
	tx.AfterCommit(func() {
		for _, id := range created {
			s.PublishTaskCreated(ctx, actorID, id)
		}
	})
	return nil
}

// copyOpen writes a new open task from r, whose ID is still that of the task it is made from, and
// returns its id.
func (s *Store) copyOpen(ctx context.Context, tx *Tx, actorID int64, r *taskRow, category string) (int64, error) {
	number, err := s.NextTaskNumber(ctx, tx, r.ProjectID)
	if err != nil {
		return 0, err
	}
	now := Now()
	var started *Time
	if category == CategoryActive {
		started = &now
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO tasks (id, project_id, number, parent_id, title, description, status_id, priority, planned_start_date, due_date,
		                   repeat_day, started_at, position, created_by, created_at, updated_at)
		VALUES (`+newID("tasks")+`, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ProjectID, number, r.ParentID, r.Title, checklist.Untick(r.Description), r.StatusID, r.Priority, r.PlannedStart, r.Due,
		r.RepeatDay, started, r.Position, actorID, now, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, copyRows := range []string{
		`INSERT INTO task_labels (task_id, label_id) SELECT ?1, label_id FROM task_labels WHERE task_id = ?2`,
		// Who left the project is not asked again.
		`INSERT INTO task_assignees (task_id, user_id, position)
			SELECT ?1, a.user_id, a.position FROM task_assignees a JOIN project_members m ON m.user_id = a.user_id AND m.project_id = ?4
			WHERE a.task_id = ?2`,
		`INSERT INTO task_watches (task_id, user_id, watching, reason, created_at, updated_at)
			SELECT ?1, user_id, watching, reason, ?3, ?3 FROM task_watches WHERE task_id = ?2`,
		`INSERT INTO shopping_items (id, task_id, name, url, vendor, quantity, unit_price_cents, state, note, position, created_by, created_at, updated_at)
			SELECT ` + newID("shopping_items") + ` - 1 + row_number() OVER (ORDER BY position, id), ?1, name, url, vendor, quantity, unit_price_cents, 'open', note, position, created_by, ?3, ?3
			FROM shopping_items WHERE task_id = ?2 ORDER BY position, id`,
	} {
		if _, err := tx.ExecContext(ctx, copyRows, id, r.ID, now, r.ProjectID); err != nil {
			return 0, err
		}
	}
	// Past the watchers (tx.Tx, not tx): they have just heard that the one before is done.
	return id, s.AddActivity(ctx, tx.Tx, id, actorID, ActTaskCreated, map[string]any{"title": r.Title, "repeats": r.ref()})
}

// takeNextBack removes the task that was made when t was done and gives t its repetition back. If
// anything was done with that task or its subtasks, it stays and keeps the repetition.
func (s *Store) takeNextBack(ctx context.Context, tx *Tx, actorID int64, t *taskRow) error {
	next, err := queryIDs(ctx, tx, `
		SELECT n.id FROM tasks n WHERE n.repeat_of = ? AND n.repeat_every IS NOT NULL AND NOT EXISTS (
			SELECT 1 FROM activity a JOIN tasks x ON x.id = a.task_id
			WHERE (x.id = n.id OR x.parent_id = n.id) AND a.kind <> ?)`, t.ID, ActTaskCreated)
	if err != nil || len(next) == 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET repeat_every = (SELECT repeat_every FROM tasks WHERE id = ?) WHERE id = ?`, next[0], t.ID); err != nil {
		return err
	}
	return s.deleteTask(ctx, tx, actorID, next[0], false) // nobody deleted it: not into the trash
}
