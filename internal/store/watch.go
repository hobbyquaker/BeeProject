package store

import (
	"context"

	"github.com/hobbyquaker/BeeProject/internal/events"
)

// Watching (roadmap item 66, D-29; docs/api.md, Watching, e-mail and the summary).
//
// A user watches a task through a row in task_watches or through a watch on its project; a row
// with watching = 0 is a watch the user ended, which wins over the project's. Watchers get a
// "changed" notification for what happens on the task.
//
// No feature knows about this. A transaction remembers the activity rows it wrote (AddActivity)
// and the notifications it created (Notify), and Store.Tx calls applyWatching just before the
// commit: there the people who became involved start to watch, and the watchers are told.

// The reasons for watching a task. WatchProject is not stored: it says that the user watches
// the task only through its project.
const (
	WatchManual    = "manual"
	WatchCreated   = "created"
	WatchAssigned  = "assigned"
	WatchCommented = "commented"
	WatchMentioned = "mentioned"
	WatchProject   = "project"
)

// txActivity is an activity row a transaction wrote.
type txActivity struct {
	ID, TaskID, ActorID int64
	Kind                string
	Data                []byte
	// Automatic: a status that followed the subtasks (parents.go). Finished: to done.
	Automatic, Finished bool
}

// txNotified is a notification a transaction created through Notify.
type txNotified struct {
	ID, UserID, TaskID int64
	Kind               string
}

type txWatch struct {
	activities []txActivity
	notified   []txNotified
}

// toldToWatchers are the activity kinds a watcher hears of. Labels, the repetition and removed attachments are
// housekeeping and stay in the task's log only. A kind that is added later and is missing here
// is simply not told; TestEveryActivityKindIsClassified keeps the two lists together.
var toldToWatchers = map[string]bool{
	ActTaskCreated:         true,
	ActTitleChanged:        true,
	ActDescriptionChanged:  true,
	ActStatusChanged:       true,
	ActPriorityChanged:     true,
	ActAssigneeChanged:     true,
	ActPlannedStartChanged: true,
	ActDueDateChanged:      true,
	ActRepeatChanged:       false,
	ActLabelAdded:          false,
	ActLabelRemoved:        false,
	ActParentChanged:       true,
	ActDependencyAdded:     true,
	ActDependencyRemoved:   true,

	ActOptionDependencyAdded:   true,
	ActOptionDependencyRemoved: true,

	ActDecisionDependencyAdded:   true,
	ActDecisionDependencyRemoved: true,

	ActSubtaskAdded:        true,
	ActAttachmentAdded:     true,
	ActAttachmentRemoved:   false,
	ActCommentAdded:        true,
	ActShoppingItemAdded:   true,
	ActShoppingItemChanged: true,
	ActShoppingItemRemoved: true,
	ActDecisionAdded:       true,
	ActDecisionDecided:     true,
	ActDecisionReopened:    true,
	ActDecisionRemoved:     true,
	ActCommissionAdded:     true,
	ActCommissionChanged:   true,
	ActCommissionMoved:     true,
	ActCommissionRemoved:   true,
}

// saidBy names, per activity kind, the notification kinds that already tell the same event: who
// got one of those for the task in the same transaction gets no "changed" on top.
var saidBy = map[string][]string{
	ActAssigneeChanged:    {NotifyAssigned},
	ActTaskCreated:        {NotifyAssigned, NotifyMentioned},
	ActCommentAdded:       {NotifyCommented, NotifyMentioned},
	ActDescriptionChanged: {NotifyMentioned},
}

// twoSided are the kinds that one event logs on two tasks: a dependency on the waiting task and on
// its blocker, a moved booking on the task it left and the one it went to.
var twoSided = map[string]bool{ActDependencyAdded: true, ActDependencyRemoved: true, ActCommissionMoved: true}

// maxWatchedTasksPerChange: a single change that logs something on more tasks than this is a
// reorganisation of the project (deleting a column moves all its tasks), not news about each
// task, and is not told to watchers at all.
const maxWatchedTasksPerChange = 10

// applyWatching is the hook of Store.Tx; see the comment at the top of the file.
func (s *Store) applyWatching(ctx context.Context, tx *Tx) error {
	w := tx.watch
	tx.watch = txWatch{}
	if len(w.activities) == 0 && len(w.notified) == 0 {
		return nil
	}

	// Who watched before this change: someone who starts to watch through it has just been told
	// why (assigned, mentioned) or did it themselves.
	var told []int64
	seen := map[int64]bool{}
	for _, a := range w.activities {
		if toldToWatchers[a.Kind] && !seen[a.TaskID] {
			seen[a.TaskID] = true
			told = append(told, a.TaskID)
		}
	}
	bulk := len(told) > maxWatchedTasksPerChange
	watchers := map[int64][]int64{}
	if !bulk {
		for _, taskID := range told {
			ids, err := s.taskWatcherIDs(ctx, tx, taskID)
			if err != nil {
				return err
			}
			watchers[taskID] = ids
		}
	}

	// Involvement makes people watch.
	for _, a := range w.activities {
		var err error
		switch a.Kind {
		case ActTaskCreated:
			err = s.autoWatch(ctx, tx, a.TaskID, a.ActorID, WatchCreated)
		case ActCommentAdded:
			err = s.autoWatch(ctx, tx, a.TaskID, a.ActorID, WatchCommented)
		}
		if err != nil {
			return err
		}
		if a.Kind == ActTaskCreated || a.Kind == ActAssigneeChanged {
			if err := s.watchAsAssignees(ctx, tx, a.TaskID); err != nil {
				return err
			}
		}
	}
	for _, n := range w.notified {
		if n.Kind == NotifyMentioned {
			if err := s.autoWatch(ctx, tx, n.TaskID, n.UserID, WatchMentioned); err != nil {
				return err
			}
		}
	}

	// The notifications of the specific kinds learn which activity row and comment they are about.
	commentOf := map[int64]int64{} // activity id → comment id
	for _, a := range w.activities {
		if a.Kind != ActCommentAdded {
			continue
		}
		var id *int64
		if err := tx.QueryRowContext(ctx, `SELECT max(id) FROM comments WHERE task_id = ? AND author_id = ?`, a.TaskID, a.ActorID).Scan(&id); err != nil {
			return err
		}
		if id != nil {
			commentOf[a.ID] = *id
		}
	}
	said := map[[2]int64]map[string]bool{} // (user, task) → notification kinds of this transaction
	for _, n := range w.notified {
		key := [2]int64{n.UserID, n.TaskID}
		if said[key] == nil {
			said[key] = map[string]bool{}
		}
		said[key][n.Kind] = true
		for _, a := range w.activities {
			if a.TaskID != n.TaskID || !contains(saidBy[a.Kind], n.Kind) {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE notifications SET activity_id = ?, comment_id = ? WHERE id = ?`,
				a.ID, nullID(commentOf[a.ID]), n.ID); err != nil {
				return err
			}
			break
		}
	}
	if bulk {
		return nil
	}

	// The watchers hear of the rest.
	gotCreated := map[int64]bool{}
	gotPair := map[int64]map[string]bool{} // user → kinds of twoSided already told
	gotAny := map[int64]bool{}
	for _, n := range w.notified {
		gotAny[n.UserID] = true
	}
	for _, a := range w.activities {
		if !toldToWatchers[a.Kind] {
			continue
		}
		for _, userID := range watchers[a.TaskID] {
			if userID == a.ActorID {
				continue
			}
			covered := false
			for _, kind := range saidBy[a.Kind] {
				covered = covered || said[[2]int64{userID, a.TaskID}][kind]
			}
			// A new subtask is one piece of news, not two: who hears of the subtask itself
			// (through the project) is not told again on the parent.
			if covered || (a.Kind == ActSubtaskAdded && gotCreated[userID]) {
				continue
			}
			// A task that follows its subtasks is no second piece of news for who hears of the subtask,
			// unless it is done with that.
			if a.Automatic && !a.Finished && gotAny[userID] {
				continue
			}
			// The same goes for what is logged on two tasks at once: who watches both hears it on
			// the first, which is the task it was done to.
			if twoSided[a.Kind] {
				if gotPair[userID][a.Kind] {
					continue
				}
				if gotPair[userID] == nil {
					gotPair[userID] = map[string]bool{}
				}
				gotPair[userID][a.Kind] = true
			}
			if _, err := s.insertNotification(ctx, tx, userID, NotifyChanged, a.TaskID, a.ActorID, a.ID, commentOf[a.ID]); err != nil {
				return err
			}
			gotAny[userID] = true
			if a.Kind == ActTaskCreated {
				gotCreated[userID] = true
			}
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// watchingSQL is the condition "user m watches task t", for a query that has t (tasks) and the
// LEFT JOINs w (the user's task_watches row) and pw (the user's project_watches row).
const watchingSQL = `(w.watching = 1 OR (w.watching IS NULL AND pw.user_id IS NOT NULL))`

// taskWatcherIDs returns the members of the task's project who watch it.
func (s *Store) taskWatcherIDs(ctx context.Context, q Queryer, taskID int64) ([]int64, error) {
	return queryIDs(ctx, q, `
		SELECT m.user_id FROM tasks t JOIN project_members m ON m.project_id = t.project_id
		LEFT JOIN task_watches w ON w.task_id = t.id AND w.user_id = m.user_id
		LEFT JOIN project_watches pw ON pw.project_id = t.project_id AND pw.user_id = m.user_id
		WHERE t.id = ? AND `+watchingSQL+` ORDER BY m.user_id`, taskID)
}

// TaskWatchers returns the people who watch a task, by name.
func (s *Store) TaskWatchers(ctx context.Context, q Queryer, taskID int64) ([]User, error) {
	return queryUsers(ctx, q, `
		SELECT u.id, u.name, u.email, u.avatar_url
		FROM tasks t JOIN project_members m ON m.project_id = t.project_id JOIN users u ON u.id = m.user_id
		LEFT JOIN task_watches w ON w.task_id = t.id AND w.user_id = m.user_id
		LEFT JOIN project_watches pw ON pw.project_id = t.project_id AND pw.user_id = m.user_id
		WHERE t.id = ? AND `+watchingSQL+` ORDER BY u.name COLLATE NOCASE, u.id`, taskID)
}

// TaskWatch says whether the user watches the task and why: one of the Watch… reasons, nil when
// not watching.
func (s *Store) TaskWatch(ctx context.Context, q Queryer, taskID, userID int64) (watching bool, reason *string, err error) {
	var on *bool
	var stored *string
	var project bool
	err = q.QueryRowContext(ctx, `
		SELECT w.watching, w.reason, pw.user_id IS NOT NULL
		FROM tasks t JOIN project_members m ON m.project_id = t.project_id AND m.user_id = ?
		LEFT JOIN task_watches w ON w.task_id = t.id AND w.user_id = m.user_id
		LEFT JOIN project_watches pw ON pw.project_id = t.project_id AND pw.user_id = m.user_id
		WHERE t.id = ?`, userID, taskID).Scan(&on, &stored, &project)
	if err != nil {
		return false, nil, notFound(err)
	}
	switch {
	case on != nil && *on:
		return true, stored, nil
	case on == nil && project:
		r := WatchProject
		return true, &r, nil
	}
	return false, nil, nil
}

// autoWatch makes a member of the task's project watch it for an automatic reason. Who watches
// already keeps the reason they have.
//
// "created" and "commented" respect a watch the user ended. "assigned" and "mentioned" are news
// addressed to the user and bring the task back.
func (s *Store) autoWatch(ctx context.Context, tx *Tx, taskID, userID int64, reason string) error {
	conflict := `DO NOTHING`
	if reason == WatchMentioned || reason == WatchAssigned {
		conflict = `DO UPDATE SET watching = 1, reason = excluded.reason, updated_at = excluded.updated_at
			WHERE task_watches.watching = 0`
	}
	now := Now()
	_, err := tx.ExecContext(ctx, `
		INSERT INTO task_watches (task_id, user_id, watching, reason, created_at, updated_at)
		SELECT t.id, m.user_id, 1, ?, ?, ? FROM tasks t
		JOIN project_members m ON m.project_id = t.project_id AND m.user_id = ?
		WHERE t.id = ?
		ON CONFLICT (task_id, user_id) `+conflict, reason, now, now, userID, taskID)
	return err
}

// watchAsAssignees brings the watches in line with the task's assignees after it was created or
// its assignees changed: they watch, and who watched only for having been assigned stops.
func (s *Store) watchAsAssignees(ctx context.Context, tx *Tx, taskID int64) error {
	assignees, err := taskAssigneeIDs(ctx, tx, taskID) // none for a task deleted in the same transaction
	if err != nil {
		return err
	}
	for _, id := range assignees {
		if err := s.autoWatch(ctx, tx, taskID, id, WatchAssigned); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM task_watches WHERE task_id = ?1 AND reason = 'assigned' AND watching = 1
		AND user_id NOT IN (SELECT user_id FROM task_assignees WHERE task_id = ?1)`, taskID)
	return err
}

// SetTaskWatch starts (reason "manual") or ends the user's watch on a task; ending is remembered.
// The task's detail view is told, as it shows the watchers.
func (s *Store) SetTaskWatch(ctx context.Context, projectID, taskID, userID int64, watching bool) error {
	return s.Tx(ctx, func(tx *Tx) error {
		now := Now()
		res, err := tx.ExecContext(ctx, `
			INSERT INTO task_watches (task_id, user_id, watching, reason, created_at, updated_at) VALUES (?, ?, ?, 'manual', ?, ?)
			ON CONFLICT (task_id, user_id) DO UPDATE SET watching = excluded.watching,
				reason = CASE WHEN excluded.watching = 1 THEN 'manual' ELSE task_watches.reason END, updated_at = excluded.updated_at
			WHERE task_watches.watching <> excluded.watching OR (excluded.watching = 1 AND task_watches.reason <> 'manual')`,
			taskID, userID, watching, now, now)
		if err != nil {
			if IsForeignKeyViolation(err) {
				return ErrNotFound
			}
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			tx.AfterCommit(func() { s.PublishTaskDetailChanged(projectID, userID, taskID) })
		}
		return nil
	})
}

// SetProjectWatch starts or ends the user's watch on all tasks of a project. Starting it also
// forgets the tasks of the project the user had stopped watching: "all" means all. Ending it
// leaves the watches on single tasks alone. The user's other sessions hear project.updated.
func (s *Store) SetProjectWatch(ctx context.Context, projectID, userID int64, watching bool) error {
	return s.Tx(ctx, func(tx *Tx) error {
		var err error
		if watching {
			if _, err = tx.ExecContext(ctx, `INSERT INTO project_watches (project_id, user_id, created_at) VALUES (?, ?, ?)
				ON CONFLICT DO NOTHING`, projectID, userID, Now()); err == nil {
				_, err = tx.ExecContext(ctx, `DELETE FROM task_watches WHERE user_id = ? AND watching = 0
					AND task_id IN (SELECT id FROM tasks WHERE project_id = ?)`, userID, projectID)
			}
		} else {
			_, err = tx.ExecContext(ctx, `DELETE FROM project_watches WHERE project_id = ? AND user_id = ?`, projectID, userID)
		}
		if err != nil {
			if IsForeignKeyViolation(err) {
				return ErrNotFound
			}
			return err
		}
		tx.AfterCommit(func() {
			s.hub.PublishToUser(userID, events.ProjectUpdated, map[string]any{"project_id": projectID, "actor_id": userID})
		})
		return nil
	})
}

// ProjectWatched says whether the user watches the whole project.
func (s *Store) ProjectWatched(ctx context.Context, q Queryer, projectID, userID int64) (bool, error) {
	var on bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM project_watches WHERE project_id = ? AND user_id = ?)`, projectID, userID).Scan(&on)
	return on, err
}
