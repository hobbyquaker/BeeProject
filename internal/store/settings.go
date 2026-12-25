package store

import (
	"context"
	"time"
)

// Personal settings (roadmap item 66; docs/api.md, Watching, e-mail and the summary). A user
// without a row in user_settings has the defaults.

// The kinds of summary.
const (
	DigestOff    = "off"
	DigestDaily  = "daily"
	DigestWeekly = "weekly"
)

// EmailDelays are the periods, in minutes, over which notifications can be collected for one mail.
var EmailDelays = []int{0, 15, 60, 240}

// Kinds says which kinds of notification go into e-mails, or to the phone.
type Kinds struct {
	Assigned  bool `json:"assigned"`
	Mentioned bool `json:"mentioned"`
	Commented bool `json:"commented"`
	Unblocked bool `json:"unblocked"`
	Changed   bool `json:"changed"`
}

// Has reports whether notifications of the kind are wanted.
func (k Kinds) Has(kind string) bool {
	switch kind {
	case NotifyAssigned:
		return k.Assigned
	case NotifyMentioned:
		return k.Mentioned
	case NotifyCommented:
		return k.Commented
	case NotifyUnblocked:
		return k.Unblocked
	case NotifyChanged:
		return k.Changed
	}
	return false
}

// set changes the kinds that are named.
func (k *Kinds) set(change map[string]bool) {
	for kind, on := range change {
		switch kind {
		case NotifyAssigned:
			k.Assigned = on
		case NotifyMentioned:
			k.Mentioned = on
		case NotifyCommented:
			k.Commented = on
		case NotifyUnblocked:
			k.Unblocked = on
		case NotifyChanged:
			k.Changed = on
		}
	}
}

// Settings are a user's personal settings as the contract sends them. mail_available is added
// by the API.
type Settings struct {
	UserID int64  `json:"-"`
	Name   string `json:"-"`

	Locale   string `json:"locale"`
	Timezone string `json:"timezone"`
	// Initialized is false while locale or timezone are still the server's defaults: the
	// interface then sends what the browser says.
	Initialized       bool   `json:"initialized"`
	Email             string `json:"email"`
	EmailEnabled      bool   `json:"email_enabled"`
	EmailKinds        Kinds  `json:"email_kinds"`
	EmailDelayMinutes int    `json:"email_delay_minutes"`
	Digest            string `json:"digest"`
	DigestTime        string `json:"digest_time"`
	DigestWeekday     int    `json:"digest_weekday"`
	// PushKinds go to the devices with notifications (push.go).
	PushKinds Kinds `json:"push_kinds"`

	// DigestSince: no summary is sent for a moment before it. Not part of the JSON.
	DigestSince *Time `json:"-"`
}

// Location is the user's time zone; UTC if the stored name is not known to this machine.
func (st *Settings) Location() *time.Location {
	if loc, err := time.LoadLocation(st.Timezone); err == nil {
		return loc
	}
	return time.UTC
}

// SetDefaults sets the language and time zone of users who have not chosen any ("en" and "UTC"
// until it is called).
func (s *Store) SetDefaults(locale, timezone string) {
	s.defaultLocale, s.defaultTimezone = locale, timezone
}

const settingsSelect = `
	SELECT u.id, u.name, u.email, us.locale, us.timezone, coalesce(us.email_enabled, 1),
	       coalesce(us.email_assigned, 1), coalesce(us.email_mentioned, 1), coalesce(us.email_commented, 1),
	       coalesce(us.email_unblocked, 1), coalesce(us.email_changed, 1), coalesce(us.email_delay_minutes, 15),
	       coalesce(us.digest, 'off'), coalesce(us.digest_time, '07:00'), coalesce(us.digest_weekday, 1), us.digest_since,
	       coalesce(us.push_assigned, 1), coalesce(us.push_mentioned, 1), coalesce(us.push_commented, 1),
	       coalesce(us.push_unblocked, 1), coalesce(us.push_changed, 1)
	FROM users u LEFT JOIN user_settings us ON us.user_id = u.id `

func (s *Store) settings(ctx context.Context, q Queryer, tail string, args ...any) ([]Settings, error) {
	rows, err := q.QueryContext(ctx, settingsSelect+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Settings
	for rows.Next() {
		var st Settings
		var locale, timezone *string
		k, p := &st.EmailKinds, &st.PushKinds
		if err := rows.Scan(&st.UserID, &st.Name, &st.Email, &locale, &timezone, &st.EmailEnabled,
			&k.Assigned, &k.Mentioned, &k.Commented, &k.Unblocked, &k.Changed, &st.EmailDelayMinutes,
			&st.Digest, &st.DigestTime, &st.DigestWeekday, &st.DigestSince,
			&p.Assigned, &p.Mentioned, &p.Commented, &p.Unblocked, &p.Changed); err != nil {
			return nil, err
		}
		st.Initialized = locale != nil && timezone != nil
		st.Locale, st.Timezone = s.defaultLocale, s.defaultTimezone
		if locale != nil {
			st.Locale = *locale
		}
		if timezone != nil {
			st.Timezone = *timezone
		}
		list = append(list, st)
	}
	return list, rows.Err()
}

// UserSettings returns the settings of a user, or ErrNotFound.
func (s *Store) UserSettings(ctx context.Context, q Queryer, userID int64) (*Settings, error) {
	list, err := s.settings(ctx, q, `WHERE u.id = ?`, userID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// SettingsPatch names the settings to change; nil fields stay as they are. The caller has
// validated the values.
type SettingsPatch struct {
	Locale, Timezone  *string
	EmailEnabled      *bool
	EmailKinds        map[string]bool // by notification kind
	EmailDelayMinutes *int
	Digest            *string
	DigestTime        *string
	DigestWeekday     *int
	PushKinds         map[string]bool // by notification kind
}

// UpdateUserSettings applies a patch and returns the new settings. now is the moment from which
// a summary that was switched on or moved counts.
func (s *Store) UpdateUserSettings(ctx context.Context, userID int64, p SettingsPatch, now time.Time) (*Settings, error) {
	var out *Settings
	err := s.Tx(ctx, func(tx *Tx) error {
		cur, err := s.UserSettings(ctx, tx, userID)
		if err != nil {
			return err
		}
		next := *cur
		var locale, timezone *string
		if err := tx.QueryRowContext(ctx, `SELECT locale, timezone FROM user_settings WHERE user_id = ?`, userID).Scan(&locale, &timezone); err != nil && notFound(err) != ErrNotFound {
			return err
		}
		if p.Locale != nil {
			locale, next.Locale = p.Locale, *p.Locale
		}
		if p.Timezone != nil {
			timezone, next.Timezone = p.Timezone, *p.Timezone
		}
		if p.EmailEnabled != nil {
			next.EmailEnabled = *p.EmailEnabled
		}
		next.EmailKinds.set(p.EmailKinds)
		next.PushKinds.set(p.PushKinds)
		if p.EmailDelayMinutes != nil {
			next.EmailDelayMinutes = *p.EmailDelayMinutes
		}
		if p.Digest != nil {
			next.Digest = *p.Digest
		}
		if p.DigestTime != nil {
			next.DigestTime = *p.DigestTime
		}
		if p.DigestWeekday != nil {
			next.DigestWeekday = *p.DigestWeekday
		}
		// A summary that was switched on or moved starts from now: the moment it would have been
		// due earlier today is not made up for.
		if next.Digest != cur.Digest || next.DigestTime != cur.DigestTime || next.DigestWeekday != cur.DigestWeekday ||
			next.Timezone != cur.Timezone {
			t := TimeOf(now)
			next.DigestSince = &t
		}
		k, push := next.EmailKinds, next.PushKinds
		_, err = tx.ExecContext(ctx, `
			INSERT INTO user_settings (user_id, locale, timezone, email_enabled, email_assigned, email_mentioned, email_commented,
				email_unblocked, email_changed, email_delay_minutes, digest, digest_time, digest_weekday, digest_since, updated_at,
				push_assigned, push_mentioned, push_commented, push_unblocked, push_changed)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (user_id) DO UPDATE SET locale = excluded.locale, timezone = excluded.timezone,
				email_enabled = excluded.email_enabled, email_assigned = excluded.email_assigned,
				email_mentioned = excluded.email_mentioned, email_commented = excluded.email_commented,
				email_unblocked = excluded.email_unblocked, email_changed = excluded.email_changed,
				email_delay_minutes = excluded.email_delay_minutes, digest = excluded.digest, digest_time = excluded.digest_time,
				digest_weekday = excluded.digest_weekday, digest_since = excluded.digest_since, updated_at = excluded.updated_at,
				push_assigned = excluded.push_assigned, push_mentioned = excluded.push_mentioned, push_commented = excluded.push_commented,
				push_unblocked = excluded.push_unblocked, push_changed = excluded.push_changed`,
			userID, locale, timezone, next.EmailEnabled, k.Assigned, k.Mentioned, k.Commented, k.Unblocked, k.Changed,
			next.EmailDelayMinutes, next.Digest, next.DigestTime, next.DigestWeekday, next.DigestSince, TimeOf(now),
			push.Assigned, push.Mentioned, push.Commented, push.Unblocked, push.Changed)
		if err != nil {
			return err
		}
		out, err = s.UserSettings(ctx, tx, userID)
		return err
	})
	return out, err
}
