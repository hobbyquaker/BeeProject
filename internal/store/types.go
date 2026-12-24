package store

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// TimeFormat is how timestamps are stored: UTC with milliseconds, so they sort as text.
const TimeFormat = "2006-01-02T15:04:05.000Z"

// DateFormat is how dates (due_date, planned_start_date) are stored and sent.
const DateFormat = "2006-01-02"

// Time is a timestamp column. It scans from and writes the stored text form and marshals as
// RFC 3339 UTC. Use *Time for nullable columns.
type Time struct{ time.Time }

// Now is the current time in the precision of the database.
func Now() Time { return Time{time.Now().UTC().Truncate(time.Millisecond)} }

// TimeOf converts a time.Time.
func TimeOf(t time.Time) Time { return Time{t.UTC().Truncate(time.Millisecond)} }

// String returns the stored form.
func (t Time) String() string { return t.UTC().Format(TimeFormat) }

// Value implements driver.Valuer.
func (t Time) Value() (driver.Value, error) { return t.String(), nil }

// Scan implements sql.Scanner.
func (t *Time) Scan(src any) error {
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	case time.Time:
		t.Time = v.UTC()
		return nil
	default:
		return fmt.Errorf("store: cannot scan %T into a Time", src)
	}
	parsed, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return fmt.Errorf("store: bad timestamp %q", s)
	}
	t.Time = parsed.UTC()
	return nil
}

// MarshalJSON writes RFC 3339 UTC with milliseconds.
func (t Time) MarshalJSON() ([]byte, error) { return json.Marshal(t.String()) }

// UnmarshalJSON reads RFC 3339.
func (t *Time) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	parsed, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return err
	}
	t.Time = parsed.UTC()
	return nil
}

// ValidDate reports whether s is a calendar date in DateFormat.
func ValidDate(s string) bool {
	_, err := time.Parse(DateFormat, s)
	return err == nil
}

// Priority of a task. Stored as the number, sent as the name.
type Priority int

// The priorities, lowest first.
const (
	PriorityLow Priority = iota
	PriorityMedium
	PriorityHigh
	PriorityUrgent
)

var priorityNames = [...]string{"low", "medium", "high", "urgent"}

func (p Priority) String() string {
	if p < PriorityLow || p > PriorityUrgent {
		return fmt.Sprintf("priority(%d)", int(p))
	}
	return priorityNames[p]
}

// ParsePriority reads a priority name.
func ParsePriority(s string) (Priority, bool) {
	for i, name := range priorityNames {
		if name == s {
			return Priority(i), true
		}
	}
	return 0, false
}

// MarshalText makes a Priority a JSON string (and usable as a map key).
func (p Priority) MarshalText() ([]byte, error) { return []byte(p.String()), nil }

// UnmarshalText reads a priority name; an unknown name is an error (a bad_request in Decode).
func (p *Priority) UnmarshalText(text []byte) error {
	v, ok := ParsePriority(string(text))
	if !ok {
		return fmt.Errorf("unknown priority %q", text)
	}
	*p = v
	return nil
}

// Status categories.
const (
	CategoryBacklog = "backlog"
	CategoryReady   = "ready"
	CategoryActive  = "active"
	CategoryDone    = "done"
)

// ValidCategory reports whether s is a status category.
func ValidCategory(s string) bool {
	return s == CategoryBacklog || s == CategoryReady || s == CategoryActive || s == CategoryDone
}

// DefaultStatus is one of the statuses a new project starts with.
type DefaultStatus struct{ Name, Category, Color string }

// DefaultStatuses are the statuses of a new project, in board order (docs/api.md, D-3).
var DefaultStatuses = []DefaultStatus{
	{"Idea", CategoryBacklog, "#a8a29e"},
	{"To be refined", CategoryBacklog, "#a78bfa"},
	{"Ready", CategoryReady, "#3b82f6"},
	{"In Progress", CategoryActive, "#f59e0b"},
	{"Done", CategoryDone, "#22c55e"},
}

// defaultStatusNames holds the names of DefaultStatuses in the other languages a project can be
// created in (D-25), in the same order. English is DefaultStatuses itself.
var defaultStatusNames = map[string][]string{
	"de": {"Idee", "Zu klären", "Bereit", "In Arbeit", "Erledigt"},
}

// ValidProjectLocale reports whether a project's default statuses exist in the language.
func ValidProjectLocale(locale string) bool {
	return locale == "en" || defaultStatusNames[locale] != nil
}

// DefaultStatusesIn returns the statuses of a new project named in the language of the person
// who creates it; English for "en", "" and every language there are no names for. The names
// are plain data afterwards: nothing translates them when the project is read.
func DefaultStatusesIn(locale string) []DefaultStatus {
	names := defaultStatusNames[locale]
	if len(names) != len(DefaultStatuses) {
		return DefaultStatuses
	}
	out := make([]DefaultStatus, len(DefaultStatuses))
	for i, st := range DefaultStatuses {
		st.Name = names[i]
		out[i] = st
	}
	return out
}

// Role of a user in a project.
type Role string

// The roles, in rising order of rights.
const (
	RoleViewer Role = "viewer"
	RoleMember Role = "member"
	RoleOwner  Role = "owner"
)

func (r Role) rank() int {
	switch r {
	case RoleViewer:
		return 1
	case RoleMember:
		return 2
	case RoleOwner:
		return 3
	}
	return 0
}

// Valid reports whether r is one of the three roles.
func (r Role) Valid() bool { return r.rank() > 0 }

// AtLeast reports whether r grants what min grants.
func (r Role) AtLeast(min Role) bool { return r.rank() > 0 && r.rank() >= min.rank() }

// User as the contract sends it.
type User struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	AvatarURL *string `json:"avatar_url"`
}
