package api

import (
	"testing"
)

type settingsJSON struct {
	Locale            string
	Timezone          string
	Initialized       bool
	Email             string
	EmailEnabled      bool            `json:"email_enabled"`
	EmailKinds        map[string]bool `json:"email_kinds"`
	EmailDelayMinutes int             `json:"email_delay_minutes"`
	Digest            string
	DigestTime        string `json:"digest_time"`
	DigestWeekday     int    `json:"digest_weekday"`
	MailAvailable     *bool  `json:"mail_available"`
}

func TestSettings(t *testing.T) {
	env := newTestEnv(t)
	env.store.SetDefaults("de", "Europe/Berlin")
	olga, max := env.user("Olga"), env.user("Max")

	var s settingsJSON
	olga.get("/me/settings").ok(t, 200, &s)
	if s.Locale != "de" || s.Timezone != "Europe/Berlin" || s.Initialized || s.Email != "olga@example.test" || !s.EmailEnabled ||
		len(s.EmailKinds) != 5 || !s.EmailKinds["assigned"] || !s.EmailKinds["changed"] || s.EmailDelayMinutes != 15 ||
		s.Digest != "off" || s.DigestTime != "07:00" || s.DigestWeekday != 1 || s.MailAvailable == nil || *s.MailAvailable {
		t.Errorf("defaults: %+v", s)
	}

	// The interface sends what the browser says on first use.
	olga.patch("/me/settings", map[string]any{"locale": "en"}).ok(t, 200, &s)
	if s.Locale != "en" || s.Timezone != "Europe/Berlin" || s.Initialized {
		t.Errorf("after the language alone: %+v", s)
	}
	olga.patch("/me/settings", map[string]any{"timezone": "America/New_York"}).ok(t, 200, &s)
	if s.Timezone != "America/New_York" || !s.Initialized {
		t.Errorf("after the time zone: %+v", s)
	}

	// Each field on its own; what is not named stays.
	olga.patch("/me/settings", map[string]any{"email_kinds": map[string]bool{"changed": false, "commented": false}}).ok(t, 200, &s)
	if s.EmailKinds["changed"] || s.EmailKinds["commented"] || !s.EmailKinds["assigned"] || !s.EmailEnabled {
		t.Errorf("kinds: %+v", s)
	}
	olga.patch("/me/settings", map[string]any{"email_enabled": false, "email_delay_minutes": 240, "digest": "weekly",
		"digest_time": "18:30", "digest_weekday": 7, "email": "evil@example.org", "mail_available": true}).ok(t, 200, &s)
	if s.EmailEnabled || s.EmailDelayMinutes != 240 || s.Digest != "weekly" || s.DigestTime != "18:30" || s.DigestWeekday != 7 ||
		s.Email != "olga@example.test" || *s.MailAvailable || s.EmailKinds["changed"] || s.Locale != "en" {
		t.Errorf("after the patch: %+v", s)
	}
	olga.get("/me/settings").ok(t, 200, &s)
	if s.EmailDelayMinutes != 240 || s.Digest != "weekly" {
		t.Errorf("not stored: %+v", s)
	}

	// Personal.
	max.get("/me/settings").ok(t, 200, &s)
	if s.Digest != "off" || s.Email != "max@example.test" {
		t.Errorf("Max sees Olga's settings: %+v", s)
	}

	for field, value := range map[string]any{
		"locale": "fr", "timezone": "Mars/Olympus", "email_delay_minutes": 5, "digest": "hourly", "digest_time": "7:00",
		"digest_weekday": 0, "email_enabled": nil, "email_kinds": map[string]bool{"everything": true},
	} {
		if e := max.patch("/me/settings", map[string]any{field: value}).fail(t, 422, "validation"); e.Fields[field] == "" {
			t.Errorf("%s: no field error in %+v", field, e)
		}
	}
	for _, zone := range []string{"Local", "../etc/passwd", "/etc/localtime", ""} {
		max.patch("/me/settings", map[string]any{"timezone": zone}).fail(t, 422, "validation")
	}
	max.patch("/me/settings", map[string]any{"digest_time": 7}).fail(t, 400, "bad_request")
	max.get("/me/settings").ok(t, 200, &s)
	if s.Initialized || s.Digest != "off" {
		t.Errorf("a refused patch changed something: %+v", s)
	}

	// Without a mail server.
	max.post("/me/settings/test-mail", nil).fail(t, 409, "conflict")
	max.get("/me/settings/summary-preview").fail(t, 400, "bad_request")
	env.anonymous().get("/me/settings").fail(t, 401, "unauthorized")
	env.anonymous().patch("/me/settings", map[string]any{"digest": "daily"}).fail(t, 401, "unauthorized")
}
