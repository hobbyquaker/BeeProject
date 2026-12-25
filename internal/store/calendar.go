package store

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"time"
)

// The calendar subscription (item 99; docs/api.md, Calendar): one secret link per person, and
// what the calendar behind it shows.

// CalendarFeed is a person's link as the contract sends it, without the link itself: only its hash
// is stored.
type CalendarFeed struct {
	UserID       int64 `json:"-"`
	AllTasks     bool  `json:"all_tasks"`    // also the tasks of others
	Appointments bool  `json:"appointments"` // with service providers
	TargetDates  bool  `json:"target_dates"` // of the projects
	CreatedAt    Time  `json:"created_at"`   // of the link
	LastUsedAt   *Time `json:"last_used_at"` // when a calendar last fetched it, within calendarUsedAfter
}

// calendarUsedAfter: last_used_at is written at most this often.
const calendarUsedAfter = 10 * time.Minute

// calendarTokenBytes is how much chance is in a link. Nobody guesses 256 bits.
const calendarTokenBytes = 32

// ValidCalendarToken reports whether the text has the form of a token. It says nothing about
// whether there is such a link.
func ValidCalendarToken(token string) bool {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil && len(raw) == calendarTokenBytes
}

const calendarFeedSelect = `SELECT user_id, token_hash, all_tasks, appointments, target_dates, created_at, last_used_at FROM calendar_feeds `

func (s *Store) calendarFeed(ctx context.Context, q Queryer, tail string, arg any) (*CalendarFeed, string, error) {
	var f CalendarFeed
	var hash string
	err := q.QueryRowContext(ctx, calendarFeedSelect+tail, arg).
		Scan(&f.UserID, &hash, &f.AllTasks, &f.Appointments, &f.TargetDates, &f.CreatedAt, &f.LastUsedAt)
	if err != nil {
		return nil, "", notFound(err)
	}
	return &f, hash, nil
}

// CalendarFeedOf returns the person's link, or ErrNotFound if they have none.
func (s *Store) CalendarFeedOf(ctx context.Context, userID int64) (*CalendarFeed, error) {
	f, _, err := s.calendarFeed(ctx, s.db, `WHERE user_id = ?`, userID)
	return f, err
}

// CalendarFeedByToken returns the link a token belongs to. A token that never was one and one that
// was replaced are the same ErrNotFound: nothing is kept of the latter. Only the hash is looked up
// and compared, so the time it takes tells nothing about the token.
func (s *Store) CalendarFeedByToken(ctx context.Context, token string) (*CalendarFeed, error) {
	want := hashToken(token)
	f, hash, err := s.calendarFeed(ctx, s.db, `WHERE token_hash = ?`, want)
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(hash), []byte(want)) != 1 {
		return nil, ErrNotFound
	}
	now := Now()
	if f.LastUsedAt == nil || now.Sub(f.LastUsedAt.Time) > calendarUsedAfter {
		if _, err := s.db.ExecContext(ctx, `UPDATE calendar_feeds SET last_used_at = ? WHERE token_hash = ?`, now, want); err != nil {
			return nil, err
		}
		f.LastUsedAt = &now
	}
	return f, nil
}

// NewCalendarFeed gives the person a new link and returns its token, which is not stored. The one
// before stops working; what the calendar shows stays as it was chosen.
func (s *Store) NewCalendarFeed(ctx context.Context, userID int64) (token string, f *CalendarFeed, err error) {
	raw := make([]byte, calendarTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO calendar_feeds (user_id, token_hash, created_at) VALUES (?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET token_hash = excluded.token_hash, created_at = excluded.created_at, last_used_at = NULL`,
		userID, hashToken(token), Now()); err != nil {
		return "", nil, err
	}
	f, err = s.CalendarFeedOf(ctx, userID)
	return token, f, err
}

// UpdateCalendarFeed changes what the calendar shows; nil stays as it is. ErrNotFound without a link.
func (s *Store) UpdateCalendarFeed(ctx context.Context, userID int64, allTasks, appointments, targetDates *bool) (*CalendarFeed, error) {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE calendar_feeds SET all_tasks = coalesce(?, all_tasks), appointments = coalesce(?, appointments),
			target_dates = coalesce(?, target_dates) WHERE user_id = ?`, allTasks, appointments, targetDates, userID); err != nil {
		return nil, err
	}
	return s.CalendarFeedOf(ctx, userID)
}

// DeleteCalendarFeed ends the subscription: the link stops working. Without one it does nothing.
func (s *Store) DeleteCalendarFeed(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM calendar_feeds WHERE user_id = ?`, userID)
	return err
}

// CalendarTask is a task as a calendar entry shows it.
type CalendarTask struct {
	ID          int64
	Ref         string
	Title       string
	ParentTitle string // "" for a top-level task
	ProjectName string
	DueDate     string // "" where only the appointment counts
	ChangedAt   Time   // the task, its parent or its project
}

// CalendarAppointment is a booking with a date.
type CalendarAppointment struct {
	ID         int64
	Title      string // "": it is about the task as a whole
	Contractor string // "" while nobody is chosen
	Fixed      bool   // ordered; before that the date is an idea
	Start, End string // days, both included
	StartTime  string // "" for whole days, else HH:MM on the first day
	EndTime    string // "" while nobody knows, else HH:MM on the last day
	ChangedAt  Time
	Task       CalendarTask
}

// CalendarProject is a project with a target date.
type CalendarProject struct {
	ID         int64
	Key, Name  string
	TargetDate string
	ChangedAt  Time
}

// calendarFrom joins what a calendar entry says about a task, for the projects that the user is a
// member of at this moment, without the archived ones. Its one argument is the user.
const calendarFrom = `
	JOIN statuses s ON s.id = t.status_id
	JOIN projects p ON p.id = t.project_id AND NOT p.archived
	JOIN project_members m ON m.project_id = p.id AND m.user_id = ?1
	LEFT JOIN tasks pt ON pt.id = t.parent_id `

const calendarTaskColumns = `t.id, p.key, t.number, t.title, coalesce(pt.title, ''), p.name, coalesce(t.due_date, ''),
	max(t.updated_at, p.updated_at, coalesce(pt.updated_at, ''))`

func (t *CalendarTask) scan(rows interface{ Scan(...any) error }, more ...any) error {
	var key string
	var number int64
	err := rows.Scan(append([]any{&t.ID, &key, &number, &t.Title, &t.ParentTitle, &t.ProjectName, &t.DueDate, &t.ChangedAt}, more...)...)
	t.Ref = TaskRef(key, number)
	return err
}

// CalendarTasks returns the open tasks with a due date that the user may see, by date: their own and
// those of nobody, or everybody's. A subtask without anybody belongs to who has its parent, as in the
// todo view. Tasks that are not needed are left out.
func (s *Store) CalendarTasks(ctx context.Context, q Queryer, userID int64, all bool) ([]CalendarTask, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT `+calendarTaskColumns+` FROM tasks t`+calendarFrom+`
		WHERE t.due_date IS NOT NULL AND s.category <> 'done' AND t.id NOT IN `+notNeededSQL+`
		  AND (?2 OR EXISTS (SELECT 1 FROM task_assignees a WHERE a.task_id = t.id AND a.user_id = ?1)
		       OR NOT EXISTS (SELECT 1 FROM task_assignees a WHERE a.task_id = t.id)
		          AND (EXISTS (SELECT 1 FROM task_assignees a WHERE a.task_id = t.parent_id AND a.user_id = ?1)
		               OR NOT EXISTS (SELECT 1 FROM task_assignees a WHERE a.task_id = t.parent_id)))
		ORDER BY t.due_date, t.id`, userID, all)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []CalendarTask
	for rows.Next() {
		var t CalendarTask
		if err := t.scan(rows); err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// CalendarAppointments returns the bookings with a date in the user's projects, by date, whoever has
// the task: somebody has to open the door. An ordered one stays whatever becomes of its task, until
// it is called off; one that took place stays too, unless it was done before its day came. Before the
// order the date is an idea, and it goes with a task that is done or not needed.
func (s *Store) CalendarAppointments(ctx context.Context, q Queryer, userID int64) ([]CalendarAppointment, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT `+calendarTaskColumns+`,
		       c.id, trim(c.title), coalesce(k.name, ''), c.state IN ('commissioned', 'done'), c.appointment_start,
		       coalesce(c.appointment_end, c.appointment_start), coalesce(c.appointment_start_time, ''),
		       coalesce(c.appointment_end_time, ''), max(c.updated_at, coalesce(k.updated_at, ''))
		FROM commissions c JOIN tasks t ON t.id = c.task_id`+calendarFrom+`
		LEFT JOIN contractors k ON k.id = c.contractor_id
		WHERE c.appointment_start IS NOT NULL
		  AND (c.state = 'commissioned'
		       OR c.state = 'done' AND substr(c.state_since, 1, 10) >= c.appointment_start
		       OR c.state IN ('planned', 'requested', 'quoted') AND s.category <> 'done' AND t.id NOT IN `+notNeededSQL+`)
		ORDER BY c.appointment_start, c.appointment_start_time, c.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []CalendarAppointment
	for rows.Next() {
		var a CalendarAppointment
		if err := a.Task.scan(rows, &a.ID, &a.Title, &a.Contractor, &a.Fixed, &a.Start, &a.End, &a.StartTime, &a.EndTime, &a.ChangedAt); err != nil {
			return nil, err
		}
		if a.Task.ChangedAt.After(a.ChangedAt.Time) {
			a.ChangedAt = a.Task.ChangedAt
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// CalendarProjects returns the user's projects with a target date, by date.
func (s *Store) CalendarProjects(ctx context.Context, q Queryer, userID int64) ([]CalendarProject, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT p.id, p.key, p.name, p.target_date, p.updated_at
		FROM projects p JOIN project_members m ON m.project_id = p.id AND m.user_id = ?
		WHERE p.target_date IS NOT NULL AND NOT p.archived ORDER BY p.target_date, p.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []CalendarProject
	for rows.Next() {
		var p CalendarProject
		if err := rows.Scan(&p.ID, &p.Key, &p.Name, &p.TargetDate, &p.ChangedAt); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}
