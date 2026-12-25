package store

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/checklist"
)

// Duplicating a project (roadmap item 101, D-51; docs/api.md, Projects): last year's birthday becomes the
// plan for this one. The copy is a plan nobody has started: every task in the first column, every
// decision open, nothing bought, no dates unless they are moved. A task that repeats goes on repeating;
// of the times it came round only the current one is part of the plan (item 105).

// DuplicateProject says what a copy is called and what comes along. Columns, labels, description,
// colour, currency and the rule for assignees always do.
type DuplicateProject struct {
	Key, Name string
	Tasks     bool // with subtasks, assignees, labels and the dependencies among them
	Decisions bool // with their options and what depends on them; needs Tasks
	Shopping  bool // needs Tasks
	Members   bool // in their roles; without it the copy is the caller's alone
	// TargetDate, when set, becomes the copy's target date, and the dates of the tasks move by as many
	// days as it is away from the source's (ErrNoTargetDate if that has none). nil: no dates.
	TargetDate *string
	// CopyFile copies a file of the upload directory and returns the new one's name, "" if the file is
	// missing. The caller removes the copies when DuplicateProject fails.
	CopyFile func(storedName string) (string, error)
}

// ErrNoTargetDate: the dates cannot be moved, as the source has no target date to count from.
var ErrNoTargetDate = errors.New("the project has no target date")

// duplication is a copy in the making. The maps lead from the ids of the source to those of the copy.
type duplication struct {
	s                 *Store
	tx                *Tx
	in                DuplicateProject
	actor, from, to   int64
	fromKey           string
	days              int // how far the dates move
	now               Time
	labels, tasks     map[int64]int64  // tasks that are left out are not in here
	numbers           map[string]int64 // task numbers, as they are written
	decisions, option map[int64]int64
	pictures          map[int64]int64 // 0: stays as it is
}

// DuplicateProject copies a project in one transaction and returns the copy, owned by the actor. A
// key that is taken is a unique violation. Nobody is notified; the members get project.updated.
func (s *Store) DuplicateProject(ctx context.Context, actorID, sourceID int64, in DuplicateProject) (*Project, error) {
	d := &duplication{
		s: s, in: in, actor: actorID, from: sourceID, now: Now(),
		labels: map[int64]int64{}, tasks: map[int64]int64{}, numbers: map[string]int64{},
		decisions: map[int64]int64{}, option: map[int64]int64{}, pictures: map[int64]int64{},
	}
	var project *Project
	err := s.Tx(ctx, func(tx *Tx) error {
		d.tx = tx
		steps := []func(context.Context) error{d.project, d.columnsAndLabels, d.members}
		if in.Tasks {
			steps = append(steps, d.allTasks)
			if in.Decisions {
				steps = append(steps, d.allDecisions)
			}
			if in.Shopping {
				steps = append(steps, d.shopping)
			}
		}
		// The texts come last: they may name tasks and pictures of any task.
		for _, step := range append(steps, d.texts) {
			if err := step(ctx); err != nil {
				return err
			}
		}
		tx.AfterCommit(func() { s.PublishProjectUpdated(d.to, actorID) })
		// Read in here: an error always means that there is no copy, and the caller removes its files.
		var err error
		project, err = s.Project(ctx, tx, d.to, actorID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return project, nil
}

// insert runs an INSERT and returns the new id.
func (d *duplication) insert(ctx context.Context, query string, args ...any) (int64, error) {
	res, err := d.tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *duplication) project(ctx context.Context) error {
	var target *string
	err := d.tx.QueryRowContext(ctx, `SELECT key, target_date FROM projects WHERE id = ?`, d.from).Scan(&d.fromKey, &target)
	if err != nil {
		return notFound(err)
	}
	if d.in.TargetDate != nil {
		if target == nil {
			return ErrNoTargetDate
		}
		old, err := time.Parse(DateFormat, *target)
		if err != nil {
			return err
		}
		next, err := time.Parse(DateFormat, *d.in.TargetDate)
		if err != nil {
			return err
		}
		d.days = int(next.Sub(old).Hours() / 24) // both are midnight UTC
	}
	d.to, err = d.insert(ctx, `
		INSERT INTO projects (key, name, description, currency, target_date, multiple_assignees, color, created_by, created_at, updated_at)
		SELECT ?, ?, description, currency, ?, multiple_assignees, color, ?, ?, ? FROM projects WHERE id = ?`,
		d.in.Key, d.in.Name, d.in.TargetDate, d.actor, d.now, d.now, d.from)
	return err
}

func (d *duplication) columnsAndLabels(ctx context.Context) error {
	if _, err := d.tx.ExecContext(ctx, `
		INSERT INTO statuses (project_id, name, category, position, color)
		SELECT ?, name, category, position, color FROM statuses WHERE project_id = ? ORDER BY position, id`, d.to, d.from); err != nil {
		return err
	}
	ids, err := queryIDs(ctx, d.tx, `SELECT id FROM labels WHERE project_id = ? ORDER BY id`, d.from)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if d.labels[id], err = d.insert(ctx, `INSERT INTO labels (project_id, name, color) SELECT ?, name, color FROM labels WHERE id = ?`, d.to, id); err != nil {
			return err
		}
	}
	return nil
}

func (d *duplication) members(ctx context.Context) error {
	if _, err := d.tx.ExecContext(ctx, `INSERT INTO project_members (project_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`,
		d.to, d.actor, RoleOwner, d.now); err != nil || !d.in.Members {
		return err
	}
	_, err := d.tx.ExecContext(ctx, `
		INSERT INTO project_members (project_id, user_id, role, created_at)
		SELECT ?, user_id, role, ? FROM project_members WHERE project_id = ? AND user_id <> ?`, d.to, d.now, d.from, d.actor)
	return err
}

// followedSQL are the tasks of a project (?1) that were done and came round again since: the one that
// follows is the plan. One that was opened again is something to do, and stays. (A follower that was made
// a subtask of the very task would go with it.)
const followedSQL = `(SELECT f.id FROM tasks f JOIN statuses fs ON fs.id = f.status_id AND fs.category = 'done'
	JOIN tasks n ON n.repeat_of = f.id AND n.project_id = f.project_id AND n.parent_id IS NOT f.id
	WHERE f.project_id = ?1)`

// allTasks copies the tasks with assignees, labels, repetition and the dependencies among them.
func (d *duplication) allTasks(ctx context.Context) error {
	first, err := d.s.projectStatus(ctx, d.tx, d.to, 0)
	if err != nil {
		return err
	}
	type task struct {
		id, number int64
		parent     *int64
		title      string
		start, due *string
		repeat     *string
		repeatDay  *int
	}
	// In the one column the tasks stand in the order they were done: what had come furthest is first, and
	// tasks that stood in one column keep their order. Subtasks follow all others and keep theirs.
	rows, err := d.tx.QueryContext(ctx, `
		SELECT t.id, row_number() OVER (ORDER BY t.number), t.number, t.parent_id, t.title, t.planned_start_date, t.due_date, t.repeat_every, t.repeat_day
		FROM tasks t JOIN statuses s ON s.id = t.status_id
		WHERE t.project_id = ?1 AND t.id NOT IN `+followedSQL+` AND coalesce(t.parent_id, 0) NOT IN `+followedSQL+`
		ORDER BY t.parent_id IS NOT NULL, CASE WHEN t.parent_id IS NULL THEN -s.position END, t.position, t.id`, d.from)
	if err != nil {
		return err
	}
	defer rows.Close()
	var tasks []task
	for rows.Next() {
		var t task
		var old int64
		if err := rows.Scan(&t.id, &t.number, &old, &t.parent, &t.title, &t.start, &t.due, &t.repeat, &t.repeatDay); err != nil {
			return err
		}
		d.numbers[strconv.FormatInt(old, 10)] = t.number
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	if len(tasks) == 0 {
		return nil
	}

	var started, completed *Time // a first column that means "in progress" or "done"
	if first.Category == CategoryActive || first.Category == CategoryDone {
		started = &d.now
	}
	if first.Category == CategoryDone {
		completed = &d.now
	}
	for i, t := range tasks {
		var parent *int64
		if t.parent != nil {
			id := d.tasks[*t.parent]
			parent = &id
		}
		var repeatDay *int
		if t.repeat != nil && repeatIntervals[*t.repeat].months > 0 {
			repeatDay = d.movedDay(cmp.Or(t.due, t.start), t.repeatDay)
		}
		id, err := d.insert(ctx, `
			INSERT INTO tasks (id, project_id, number, parent_id, title, description, status_id, priority, planned_start_date, due_date,
			                   repeat_every, repeat_day, started_at, completed_at, position, created_by, created_at, updated_at)
			SELECT `+newID("tasks")+`, ?, ?, ?, title, description, ?, priority, ?, ?, ?, ?, ?, ?, ?, ?, ?, ? FROM tasks WHERE id = ?`,
			d.to, t.number, parent, first.ID, d.moved(t.start), d.moved(t.due), t.repeat, repeatDay,
			started, completed, float64(i+1)*PositionGap, d.actor, d.now, d.now, t.id)
		if err != nil {
			return err
		}
		d.tasks[t.id] = id
		if err := d.taskPeopleAndLabels(ctx, t.id, id); err != nil {
			return err
		}
		// The history starts here; the actor and the assignees watch the task, as with any new one.
		if err := d.s.AddActivity(ctx, d.tx, id, d.actor, ActTaskCreated, map[string]any{"title": t.title}); err != nil {
			return err
		}
	}
	if _, err := d.tx.ExecContext(ctx, `UPDATE projects SET next_task_number = ? WHERE id = ?`, len(tasks)+1, d.to); err != nil {
		return err
	}
	return d.pairs(ctx, "task_dependencies", "blocked_by_id", d.tasks)
}

func (d *duplication) taskPeopleAndLabels(ctx context.Context, from, to int64) error {
	// Somebody who has left the source, or does not come along, is on no task of the copy.
	if _, err := d.tx.ExecContext(ctx, `
		INSERT INTO task_assignees (task_id, user_id, position)
		SELECT ?, a.user_id, row_number() OVER (ORDER BY a.position, a.user_id) - 1
		FROM task_assignees a JOIN project_members m ON m.user_id = a.user_id AND m.project_id = ?
		WHERE a.task_id = ?`, to, d.to, from); err != nil {
		return err
	}
	labels, err := queryIDs(ctx, d.tx, `SELECT label_id FROM task_labels WHERE task_id = ?`, from)
	if err != nil {
		return err
	}
	for _, label := range labels {
		if _, err := d.tx.ExecContext(ctx, `INSERT INTO task_labels (task_id, label_id) VALUES (?, ?)`, to, d.labels[label]); err != nil {
			return err
		}
	}
	return nil
}

// pairs copies a table of dependencies (task_id, <other>) as far as both ends are in the copy. What
// leads to or comes from another project is left out: it belongs to the plan that is over.
func (d *duplication) pairs(ctx context.Context, table, other string, others map[int64]int64) error {
	rows, err := d.tx.QueryContext(ctx, `
		SELECT x.task_id, x.`+other+` FROM `+table+` x JOIN tasks t ON t.id = x.task_id
		WHERE t.project_id = ? ORDER BY x.task_id, x.`+other, d.from)
	if err != nil {
		return err
	}
	defer rows.Close()
	var list [][2]int64
	for rows.Next() {
		var p [2]int64
		if err := rows.Scan(&p[0], &p[1]); err != nil {
			return err
		}
		if d.tasks[p[0]] != 0 && others[p[1]] != 0 {
			list = append(list, [2]int64{d.tasks[p[0]], others[p[1]]})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, p := range list {
		if _, err := d.tx.ExecContext(ctx, `INSERT INTO `+table+` (task_id, `+other+`, created_by, created_at) VALUES (?, ?, ?, ?)`,
			p[0], p[1], d.actor, d.now); err != nil {
			return err
		}
	}
	return nil
}

// allDecisions copies the questions with their options, open again, and what depends on them.
func (d *duplication) allDecisions(ctx context.Context) error {
	list, err := d.s.decisions(ctx, d.tx, `WHERE t.project_id = ? ORDER BY d.id`, d.from)
	if err != nil {
		return err
	}
	for _, old := range list {
		if d.tasks[old.TaskID] == 0 {
			continue
		}
		id, err := d.insert(ctx, `
			INSERT INTO decisions (id, task_id, question, context, created_by, created_at, updated_at) VALUES (`+newID("decisions")+`, ?, ?, ?, ?, ?, ?)`,
			d.tasks[old.TaskID], old.Question, old.Context, d.actor, d.now, d.now)
		if err != nil {
			return err
		}
		d.decisions[old.ID] = id
		for _, o := range old.Options {
			if d.option[o.ID], err = d.insert(ctx, `
				INSERT INTO decision_options (id, decision_id, title, description, price_cents, position)
				SELECT `+newID("decision_options")+`, ?, title, description, price_cents, position FROM decision_options WHERE id = ?`, id, o.ID); err != nil {
				return err
			}
		}
	}
	if err := d.pairs(ctx, "task_option_dependencies", "option_id", d.option); err != nil {
		return err
	}
	return d.pairs(ctx, "task_decision_dependencies", "decision_id", d.decisions)
}

func (d *duplication) shopping(ctx context.Context) error {
	for from, to := range d.tasks {
		if _, err := d.tx.ExecContext(ctx, `
			INSERT INTO shopping_items (id, task_id, name, url, vendor, quantity, unit_price_cents, note, position, created_by, created_at, updated_at)
			SELECT `+newID("shopping_items")+` - 1 + row_number() OVER (ORDER BY position, id), ?, name, url, vendor, quantity, unit_price_cents, note, position, ?, ?, ? FROM shopping_items WHERE task_id = ? ORDER BY position, id`,
			to, d.actor, d.now, d.now, from); err != nil {
			return err
		}
	}
	return nil
}

// moved is a date of the source in the copy.
func (d *duplication) moved(date *string) *string {
	if date == nil || d.in.TargetDate == nil {
		return nil
	}
	day, err := time.Parse(DateFormat, *date)
	if err != nil {
		return nil
	}
	out := day.AddDate(0, 0, d.days).Format(DateFormat)
	return &out
}

// movedDay is the repeat_day of the copy: the day of the month its date, moved from this one, stands
// for, where that is not the day it falls on. What was meant for the 31st (day, or the date itself) and is
// moved to the last day of a shorter month is meant for the 31st again after that. Moved to any other day,
// that day is the one that counts from now on. Only 28 February a year later stays what it was, also in a leap year.
func (d *duplication) movedDay(date *string, day *int) *int {
	moved := d.moved(date)
	if moved == nil {
		return nil
	}
	old, _ := time.Parse(DateFormat, *date) // both were read in moved
	to, _ := time.Parse(DateFormat, *moved)
	if day != nil && old.Month() == to.Month() && old.Day() == to.Day() {
		return day
	}
	meant := old.Day()
	if day != nil {
		meant = *day
	}
	if meant > to.Day() && to.AddDate(0, 0, 1).Day() == 1 {
		return &meant
	}
	return nil
}

// texts brings the markdown of the copy in line: checklists are open again, tasks that are named are
// those of the copy, and pictures are its own.
func (d *duplication) texts(ctx context.Context) error {
	const inCopy = ` IN (SELECT id FROM tasks WHERE project_id = ?)`
	for _, c := range []struct{ table, column, where string }{
		{"projects", "description", `id = ?`},
		{"tasks", "description", `project_id = ?`},
		{"decisions", "context", `task_id` + inCopy},
		{"decision_options", "description", `decision_id IN (SELECT id FROM decisions WHERE task_id` + inCopy + `)`},
		{"shopping_items", "note", `task_id` + inCopy},
	} {
		texts := map[int64]string{}
		rows, err := d.tx.QueryContext(ctx, `SELECT id, `+c.column+` FROM `+c.table+` WHERE `+c.column+` <> '' AND `+c.where, d.to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var text string
			if err := rows.Scan(&id, &text); err != nil {
				return err
			}
			texts[id] = text
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()
		for id, old := range texts {
			text, err := d.text(ctx, old)
			if err != nil {
				return err
			}
			if text == old {
				continue
			}
			if _, err := d.tx.ExecContext(ctx, `UPDATE `+c.table+` SET `+c.column+` = ? WHERE id = ?`, text, id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *duplication) text(ctx context.Context, text string) (string, error) {
	text = d.taskRefs(checklist.Untick(text))
	for _, m := range attachmentRef.FindAllStringSubmatch(text, -1) {
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			continue
		}
		if err := d.picture(ctx, id); err != nil {
			return "", err
		}
	}
	return attachmentRef.ReplaceAllStringFunc(text, func(ref string) string {
		id, _ := strconv.ParseInt(attachmentRef.FindStringSubmatch(ref)[1], 10, 64)
		if d.pictures[id] == 0 {
			return ref
		}
		return "/attachments/" + strconv.FormatInt(d.pictures[id], 10) + "/raw"
	}), nil
}

// picture gives the copy its own copy of a picture, once. Other files, and what belongs to another
// project, stay a link to where they are.
func (d *duplication) picture(ctx context.Context, id int64) error {
	if _, done := d.pictures[id]; done {
		return nil
	}
	d.pictures[id] = 0
	a, err := d.s.Attachment(ctx, d.tx, id)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if a.ProjectID != d.from || !IsInlineImage(a.ContentType) || d.in.CopyFile == nil {
		return nil
	}
	stored, err := d.in.CopyFile(a.StoredName)
	if err != nil || stored == "" {
		return err
	}
	var task *int64 // listed on the same task as before; without the tasks it is just in the text
	if a.TaskID != nil {
		if to := d.tasks[*a.TaskID]; to != 0 {
			task = &to
		}
	}
	d.pictures[id], err = d.insert(ctx, `INSERT INTO attachments
		(project_id, task_id, filename, stored_name, content_type, size, uploader_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		d.to, task, a.Filename, stored, a.ContentType, a.Size, d.actor, d.now)
	return err
}

var taskRefInText = regexp.MustCompile(`[A-Z][A-Z0-9]{1,5}-[0-9]+`)

// taskRefs turns "OLD-12" into the copy's name for the same task, where the page makes a link of it
// (TASK_REF in web/src/lib/features/markdown/render.ts).
func (d *duplication) taskRefs(text string) string {
	if len(d.numbers) == 0 || !strings.Contains(text, d.fromKey+"-") {
		return text
	}
	var out strings.Builder
	end := 0
	for _, at := range taskRefInText.FindAllStringIndex(text, -1) {
		before, _ := utf8.DecodeLastRuneInString(text[:at[0]])
		after, _ := utf8.DecodeRuneInString(text[at[1]:])
		key, number, _ := strings.Cut(text[at[0]:at[1]], "-")
		to, ok := d.numbers[number]
		if !ok || key != d.fromKey || (at[0] > 0 && (wordRune(before) || before == '/' || before == '.' || before == '@')) ||
			(at[1] < len(text) && wordRune(after)) {
			continue
		}
		out.WriteString(text[end:at[0]])
		out.WriteString(TaskRef(d.in.Key, to))
		end = at[1]
	}
	out.WriteString(text[end:])
	return out.String()
}

func wordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '-'
}
