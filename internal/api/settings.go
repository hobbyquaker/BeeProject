package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/mail"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Personal settings, the test mail, the preview of the summary and the unsubscribe links
// (docs/api.md, Watching, e-mail and the summary).
func (a *API) registerSettingsRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /me/settings", a.getSettings)
	a.route(mux, "PATCH /me/settings", a.patchSettings)
	a.route(mux, "POST /me/settings/test-mail", a.sendTestMail)
	a.route(mux, "GET /me/settings/summary-preview", a.previewSummary)
}

type settingsBody struct {
	*store.Settings
	MailAvailable bool `json:"mail_available"`
}

func (a *API) writeSettings(w http.ResponseWriter, st *store.Settings) {
	httpx.WriteJSON(w, http.StatusOK, settingsBody{st, a.mail.Available()})
}

func (a *API) getSettings(w http.ResponseWriter, r *http.Request) error {
	st, err := a.store.UserSettings(r.Context(), a.store.DB(), currentUser(r).ID)
	if err != nil {
		return err
	}
	a.writeSettings(w, st)
	return nil
}

// validTimezone accepts the names of the time zone database ("Europe/Berlin", "UTC").
func validTimezone(name string) bool {
	if name == "" || name == "Local" || len(name) > 64 || strings.ContainsAny(name, " \\") || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

func (a *API) patchSettings(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Locale            httpx.Optional[string]          `json:"locale"`
		Timezone          httpx.Optional[string]          `json:"timezone"`
		EmailEnabled      httpx.Optional[bool]            `json:"email_enabled"`
		EmailKinds        httpx.Optional[map[string]bool] `json:"email_kinds"`
		EmailDelayMinutes httpx.Optional[int]             `json:"email_delay_minutes"`
		Digest            httpx.Optional[string]          `json:"digest"`
		DigestTime        httpx.Optional[string]          `json:"digest_time"`
		DigestWeekday     httpx.Optional[int]             `json:"digest_weekday"`
		PushKinds         httpx.Optional[map[string]bool] `json:"push_kinds"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	var p store.SettingsPatch
	notNull := func(field string, null bool) bool { return v.Check(!null, field, "must not be null") }
	if in.Locale.Set && notNull("locale", in.Locale.Null) && v.Check(in.Locale.Value == "de" || in.Locale.Value == "en", "locale", "must be de or en") {
		p.Locale = &in.Locale.Value
	}
	if in.Timezone.Set && notNull("timezone", in.Timezone.Null) && v.Check(validTimezone(in.Timezone.Value), "timezone", "must be a time zone name such as Europe/Berlin") {
		p.Timezone = &in.Timezone.Value
	}
	if in.EmailEnabled.Set && notNull("email_enabled", in.EmailEnabled.Null) {
		p.EmailEnabled = &in.EmailEnabled.Value
	}
	kinds := func(field string, in httpx.Optional[map[string]bool]) map[string]bool {
		if !in.Set || !notNull(field, in.Null) {
			return nil
		}
		for kind := range in.Value {
			v.Check(slices.Contains([]string{store.NotifyAssigned, store.NotifyMentioned, store.NotifyCommented, store.NotifyUnblocked, store.NotifyChanged}, kind),
				field, "knows assigned, mentioned, commented, unblocked and changed")
		}
		return in.Value
	}
	p.EmailKinds = kinds("email_kinds", in.EmailKinds)
	p.PushKinds = kinds("push_kinds", in.PushKinds)
	if in.EmailDelayMinutes.Set && notNull("email_delay_minutes", in.EmailDelayMinutes.Null) &&
		v.Check(slices.Contains(store.EmailDelays, in.EmailDelayMinutes.Value), "email_delay_minutes", "must be 0, 15, 60 or 240") {
		p.EmailDelayMinutes = &in.EmailDelayMinutes.Value
	}
	if in.Digest.Set && notNull("digest", in.Digest.Null) &&
		v.Check(slices.Contains([]string{store.DigestOff, store.DigestDaily, store.DigestWeekly}, in.Digest.Value), "digest", "must be off, daily or weekly") {
		p.Digest = &in.Digest.Value
	}
	if in.DigestTime.Set && notNull("digest_time", in.DigestTime.Null) && v.Check(mail.ValidClock(in.DigestTime.Value), "digest_time", "must be a time of day as HH:MM") {
		p.DigestTime = &in.DigestTime.Value
	}
	if in.DigestWeekday.Set && notNull("digest_weekday", in.DigestWeekday.Null) &&
		v.Check(in.DigestWeekday.Value >= 1 && in.DigestWeekday.Value <= 7, "digest_weekday", "must be 1 (Monday) to 7 (Sunday)") {
		p.DigestWeekday = &in.DigestWeekday.Value
	}
	if err := v.Err(); err != nil {
		return err
	}
	st, err := a.store.UpdateUserSettings(r.Context(), currentUser(r).ID, p, a.mail.Now())
	if err != nil {
		return err
	}
	a.writeSettings(w, st)
	return nil
}

// testPause is how long a user waits between two test mails, or two test messages to a phone.
const testPause = 10 * time.Second

// testLimit remembers when each user last asked for a test.
type testLimit struct {
	mu   sync.Mutex
	last map[int64]time.Time
}

func (l *testLimit) allow(userID int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = map[int64]time.Time{}
	}
	if time.Since(l.last[userID]) < testPause {
		return false
	}
	l.last[userID] = time.Now()
	return true
}

// codeMailFailed: the mail server could not be reached or did not take the message.
const codeMailFailed = "mail_failed"

func (a *API) sendTestMail(w http.ResponseWriter, r *http.Request) error {
	user := currentUser(r).ID
	if !a.mail.Available() {
		return httpx.Conflict("no mail server is configured")
	}
	if !a.testMails.allow(user) {
		return &httpx.Error{Status: http.StatusTooManyRequests, Code: httpx.CodeConflict, Message: "a test mail was sent a moment ago; try again in a few seconds"}
	}
	err := a.mail.SendTest(r.Context(), user)
	var se *mail.SendError
	switch {
	case err == nil:
		httpx.NoContent(w)
		return nil
	case errors.Is(err, mail.ErrUnavailable):
		return httpx.Conflict("no mail server is configured")
	case errors.Is(err, mail.ErrNoAddress):
		return httpx.Conflict("your account has no e-mail address to send to")
	case errors.As(err, &se):
		// The details are for whoever runs the server, not for every user of it. The answer is
		// written here, not returned: a returned 5xx is logged as an error of ours, and the request
		// log already has this one at that level.
		a.log.Warn("mail: test mail failed", "user_id", user, "err", err)
		message := "the mail server did not take the message"
		switch se.Stage {
		case "connect":
			message = "the mail server cannot be reached"
		case "tls":
			message = "no secure connection to the mail server"
		case "auth":
			message = "the mail server refused the sign-in"
		}
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]any{"error": &httpx.Error{Code: codeMailFailed, Message: message}})
		return nil
	}
	return err
}

func (a *API) previewSummary(w http.ResponseWriter, r *http.Request) error {
	kind := r.URL.Query().Get("digest")
	if kind != store.DigestDaily && kind != store.DigestWeekly {
		return httpx.BadRequest("digest must be daily or weekly")
	}
	p, err := a.mail.DigestPreview(r.Context(), currentUser(r).ID, kind)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

// The unsubscribe link of a mail (mail.UnsubscribePath).
//
// It is the one address under /api/ that works without a session and without the same-origin
// rule, and deliberately so: a mail program follows the List-Unsubscribe header with a POST of
// its own (RFC 8058), without cookies and from no origin of ours. That is safe because nothing
// here acts on a session: the signed token in the address is the whole authority, it names one
// user and one kind of mail, and all it can do is switch that kind of mail off. A forged request
// from another site can do no more than its author could do with the token directly. Cookies are
// ignored.
//
// GET changes nothing (mail scanners follow links): it shows a page with a button. POST does it.
func (a *API) handleUnsubscribe(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	var (
		u   mail.Unsubscribed
		ok  bool
		err error
	)
	if r.Method == http.MethodPost {
		u, ok, err = a.mail.Unsubscribe(r.Context(), token)
	} else {
		u, ok, err = a.mail.CheckToken(r.Context(), token)
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer") // the token must not travel on with a click
	html := strings.Contains(r.Header.Get("Accept"), "text/html")
	if !html && r.Method == http.MethodPost {
		// A mail program: a plain answer.
		if !ok {
			httpx.WriteError(w, r, httpx.NotFound("this unsubscribe link is not valid"))
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"unsubscribed": true})
		return
	}
	locale := u.Locale
	if !ok {
		locale = a.cfg.DefaultLocale
		if strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "de") {
			locale = "de"
		}
	}
	t := mail.Words(locale)
	page := mail.Page{Lang: locale, Title: t("unsub.title"), SettingsURL: a.cfg.BaseURL + mail.SettingsPath, SettingsLabel: t("settings")}
	status := http.StatusOK
	switch {
	case !ok:
		status = http.StatusNotFound
		page.Text, page.Detail = t("unsub.invalid"), t("unsub.invalid.detail")
	case r.Method == http.MethodPost:
		page.Text, page.Detail = t("unsub.done."+u.Kind), t("unsub.back")
	default:
		page.Text, page.Button = t("unsub.ask."+u.Kind), t("unsub.button")
		page.Action = mail.UnsubscribePath + "?token=" + token
	}
	body, err := mail.RenderPage(page)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	w.Write(body) //nolint:errcheck // the client went away
}
