// Package store is the SQL access layer. Handlers never write SQL; they call the store.
//
// This file and types.go, users.go, sessions.go, access.go, tasksummary.go, activitylog.go,
// notify.go and publish.go are the foundation (roadmap item 3). The features add one file
// per resource next to them (projects.go, tasks.go, …) and build on the helpers here.
//
// Conventions:
//   - Every helper takes a Queryer, so it runs on the database (s.DB()) or inside a transaction
//     (the *Tx passed by Store.Tx) alike.
//   - "Not there" is ErrNotFound (wrapped or not); the API layer turns it into a 404.
//   - Events are published after the commit, never inside a transaction: use Tx.AfterCommit or
//     call the Publish… helpers once Store.Tx has returned.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	sqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/hobbyquaker/BeeProject/internal/events"
)

// ErrNotFound is returned when a row does not exist (or is not visible to the caller).
var ErrNotFound = errors.New("not found")

// Queryer is what *sql.DB, *sql.Tx and *Tx have in common.
type Queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Store gives access to the database and publishes the events that follow from changes.
type Store struct {
	db  *sql.DB
	hub *events.Hub
	now func() Time // the clock of the sessions, see SetSessionClock

	// notifyNow stamps notifications: the mail queue counts its windows from these stamps, so its
	// tests move this clock together with the queue's (SetNotificationClock).
	notifyNow func() Time

	onNotification func() // see OnNotification

	// Language and time zone of users who have not chosen any (settings.go).
	defaultLocale, defaultTimezone string
}

// New returns a store on a migrated database. It registers the store's membership lookup with
// the hub, so hub.PublishToProject reaches the project's members.
func New(db *sql.DB, hub *events.Hub) *Store {
	s := &Store{db: db, hub: hub, now: Now, notifyNow: Now, defaultLocale: "en", defaultTimezone: "UTC"}
	hub.SetMembers(func(projectID int64) ([]int64, error) {
		return s.ProjectMemberIDs(context.Background(), s.db, projectID)
	})
	return s
}

// SetSessionClock replaces the clock that sessions begin and end by. For tests.
func (s *Store) SetSessionClock(now func() time.Time) {
	s.now = func() Time { return TimeOf(now()) }
}

// SetNotificationClock replaces the clock that notifications are stamped by. For tests.
func (s *Store) SetNotificationClock(now func() time.Time) {
	s.notifyNow = func() Time { return TimeOf(now()) }
}

// OnNotification sets what is called after a notification was created and committed. It must not
// block. Call it before the store is used.
func (s *Store) OnNotification(fn func()) { s.onNotification = fn }

// DB returns the database, to be passed as the Queryer of helpers outside a transaction.
func (s *Store) DB() *sql.DB { return s.db }

// Hub returns the event hub.
func (s *Store) Hub() *events.Hub { return s.hub }

// Tx is a write transaction. It is a Queryer, and it collects what has to happen once the
// transaction is committed (publishing events).
type Tx struct {
	*sql.Tx
	after []func()
	watch txWatch // what the transaction logged and whom it notified, for the watchers (watch.go)

	repeats []txRepeat // the tasks that became done or were opened (repeat.go)
}

// AfterCommit registers fn to run after a successful commit, in the order of registration.
// Nothing runs if the transaction is rolled back.
func (tx *Tx) AfterCommit(fn func()) { tx.after = append(tx.after, fn) }

// Tx runs fn in a transaction: commit if it returns nil, rollback on an error or a panic.
// Transactions begin IMMEDIATE (see db.Open): at most one runs at a time, others wait, so
// read-modify-write sequences in fn are safe (task numbers, positions, the last-owner rule).
// Do not use s.DB() for writes inside fn; that would wait for fn's own transaction.
func (s *Store) Tx(ctx context.Context, fn func(tx *Tx) error) error {
	sqlTx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	tx := &Tx{Tx: sqlTx}
	committed := false
	defer func() {
		if !committed {
			sqlTx.Rollback() //nolint:errcheck // the original error matters
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	// The one place where a repeating task that is done is followed by the next one (repeat.go).
	if err := s.applyRepeats(ctx, tx); err != nil {
		return fmt.Errorf("store: repeat: %w", err)
	}
	// The one place where watching happens: whatever fn logged with AddActivity is told to the
	// task's watchers, and whoever became involved starts to watch (watch.go).
	if err := s.applyWatching(ctx, tx); err != nil {
		return fmt.Errorf("store: watchers: %w", err)
	}
	if err := sqlTx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	committed = true
	for _, f := range tx.after {
		f()
	}
	return nil
}

// newID is the SQL for the id of a new row in one of the tables whose rows can come back from the trash:
// an id that was given away once is never given to something else (migration 0015, last_ids). Every INSERT
// into these tables uses it; a test looks for one that does not.
func newID(table string) string {
	return `(SELECT max(coalesce((SELECT max(id) FROM ` + table + `), 0), (SELECT id FROM last_ids WHERE name = '` + table + `')) + 1)`
}

// In builds the placeholders and arguments for an IN list: In([]int64{1,2}) → "?,?", [1 2].
// For an empty list it returns "NULL", which matches nothing.
func In(ids []int64) (placeholders string, args []any) {
	if len(ids) == 0 {
		return "NULL", nil
	}
	args = make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return strings.TrimSuffix(strings.Repeat("?,", len(ids)), ","), args
}

// IsUniqueViolation reports whether err is a UNIQUE or PRIMARY KEY constraint failure.
func IsUniqueViolation(err error) bool {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return false
	}
	return se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || se.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}

// IsForeignKeyViolation reports whether err is a FOREIGN KEY constraint failure.
func IsForeignKeyViolation(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY
}

// notFound maps sql.ErrNoRows to ErrNotFound.
func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// NotFoundIfNoRows maps sql.ErrNoRows to ErrNotFound and leaves other errors alone.
func NotFoundIfNoRows(err error) error { return notFound(err) }
