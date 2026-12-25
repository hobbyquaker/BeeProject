package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	netmail "net/mail"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/config"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Service is the clockwork of the mail queue. Every Tick it closes the windows that are over,
// decides the summaries that are due and delivers what is in the outbox; Run calls Tick on a
// timer. All state is in the database (store/mailqueue.go), so a tick that is cut short by a
// crash or a restart is simply made up for by the next one. The clock is injected: tests set it
// and call Tick themselves.
//
// Nothing here runs on the path of a request, except SendTest, which the user asks for and waits
// for. A mail server that is down or slow costs at most the timeout of one delivery per tick.
type Service struct {
	store   *store.Store
	log     *slog.Logger
	baseURL string
	host    string
	from    netmail.Address
	tick    time.Duration
	unit    time.Duration // how long a "minute" of the users' collection periods lasts

	tickMu    sync.Mutex // one Tick at a time
	lastPurge time.Time  // only touched by Tick

	// mu guards the fields below and is never held while anything slow happens, so a request
	// (the settings, an unsubscribe link) never waits for a delivery.
	mu     sync.Mutex
	sender Sender // nil: no mail server configured
	now    func() time.Time
	signer *Signer
}

// New builds the service from the configuration.
func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Service {
	s := &Service{store: st, log: log, baseURL: cfg.BaseURL, host: "localhost", tick: cfg.MailTick, unit: cfg.MailDelayUnit, now: time.Now}
	if u, err := url.Parse(cfg.BaseURL); err == nil && u.Hostname() != "" {
		s.host = u.Hostname()
	}
	if s.tick <= 0 {
		s.tick = 30 * time.Second
	}
	if s.unit <= 0 {
		s.unit = time.Minute
	}
	s.from = netmail.Address{Name: "BeeProject", Address: "beeproject@" + s.host}
	if cfg.MailEnabled() {
		if a, err := netmail.ParseAddress(cfg.SMTPFrom); err == nil {
			s.from.Address = a.Address
			if a.Name != "" {
				s.from.Name = a.Name
			}
		}
		s.sender = &SMTP{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
			TLS: cfg.SMTPTLS, HelloName: s.host}
	}
	return s
}

// SetSender replaces the way mail is delivered (nil: none). For tests.
func (s *Service) SetSender(sender Sender) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sender = sender
}

// SetClock replaces the clock. For tests.
func (s *Service) SetClock(now func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

// Now is the service's clock.
func (s *Service) Now() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now()
}

func (s *Service) currentSender() Sender {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sender
}

// Available reports whether a mail server is configured.
func (s *Service) Available() bool { return s.currentSender() != nil }

// Run calls Tick until ctx is cancelled. A tick that fails or panics is logged and the next one
// comes all the same: this goroutine does not die before the server does.
func (s *Service) Run(ctx context.Context) {
	timer := time.NewTimer(s.tick)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		s.Tick(ctx)
		timer.Reset(s.tick)
	}
}

// Tick does everything that is due now. It never fails as a whole: each step and each user is
// tried, and what goes wrong is logged and tried again at the next tick.
func (s *Service) Tick(ctx context.Context) {
	s.tickMu.Lock()
	defer s.tickMu.Unlock()
	defer func() {
		if rec := recover(); rec != nil {
			s.log.Error("mail: panic in the queue; it goes on at the next tick", "panic", fmt.Sprint(rec), "stack", string(debug.Stack()))
		}
	}()
	now := s.Now()
	s.closeWindows(ctx, now)
	s.decideDigests(ctx, now)
	s.deliver(ctx, now)
	if now.Sub(s.lastPurge) > 24*time.Hour || now.Before(s.lastPurge) {
		s.lastPurge = now
		if _, err := s.store.PurgeMail(ctx, now.AddDate(0, 0, -90)); err != nil && ctx.Err() == nil {
			s.log.Error("mail: cannot tidy the outbox", "err", err)
		}
	}
}

func (s *Service) closeWindows(ctx context.Context, now time.Time) {
	windows, err := s.store.MailWindows(ctx, s.store.DB())
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("mail: cannot read the waiting notifications", "err", err)
		}
		return
	}
	for _, w := range windows {
		if ctx.Err() != nil {
			return
		}
		if w.Start.Add(time.Duration(w.DelayMinutes) * s.unit).After(now) {
			continue
		}
		queued, err := s.store.CloseMailWindow(ctx, w.UserID, now, func(q store.Queryer, st *store.Settings, items []store.MailItem) (*store.OutboxMail, error) {
			return s.bundleMail(ctx, q, st, items, now)
		})
		if err != nil {
			if ctx.Err() == nil {
				s.log.Error("mail: cannot close a user's window; trying again", "user_id", w.UserID, "err", err)
			}
			continue
		}
		s.log.Debug("mail: window closed", "user_id", w.UserID, "mail", queued)
	}
}

// catchUp is how late a summary may still be sent (the server was down at its time).
const catchUp = 12 * time.Hour

func (s *Service) decideDigests(ctx context.Context, now time.Time) {
	users, err := s.store.DigestSettings(ctx, s.store.DB())
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("mail: cannot read who wants a summary", "err", err)
		}
		return
	}
	for i := range users {
		st := &users[i]
		if ctx.Err() != nil {
			return
		}
		due, period, ok := lastDigestTime(st, now)
		if !ok || now.Sub(due) > catchUp || (st.DigestSince != nil && !due.After(st.DigestSince.Time)) {
			continue
		}
		weekly := st.Digest == store.DigestWeekly
		decided, err := s.store.DecideMail(ctx, st.UserID, store.MailDigest, period, now, func(q store.Queryer, st *store.Settings) (*store.OutboxMail, error) {
			return s.digestMail(ctx, q, st, weekly, now)
		})
		if err != nil {
			if ctx.Err() == nil {
				s.log.Error("mail: cannot make a user's summary; trying again", "user_id", st.UserID, "err", err)
			}
			continue
		}
		if decided {
			s.log.Debug("mail: summary decided", "user_id", st.UserID, "period", period)
		}
	}
}

// lastDigestTime returns the latest moment at or before now at which the user's summary was
// due, and the name of its period: the local date. The moment is built from the calendar of the
// user's time zone, so it follows daylight-saving changes: 07:00 stays 07:00, a time that a
// change skips moves to the next one that exists, and one that comes twice counts once.
func lastDigestTime(st *store.Settings, now time.Time) (due time.Time, period string, ok bool) {
	hour, minute, ok := parseClock(st.DigestTime)
	if !ok || st.Digest == store.DigestOff {
		return time.Time{}, "", false
	}
	loc := st.Location()
	local := now.In(loc)
	for back := 0; back <= 8; back++ {
		day := time.Date(local.Year(), local.Month(), local.Day()-back, 12, 0, 0, 0, loc)
		if st.Digest == store.DigestWeekly && isoWeekday(day) != st.DigestWeekday {
			continue
		}
		due = time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, loc)
		if !due.After(now) {
			return due, day.Format(store.DateFormat), true
		}
	}
	return time.Time{}, "", false
}

func isoWeekday(t time.Time) int {
	if wd := int(t.Weekday()); wd != 0 {
		return wd
	}
	return 7
}

// parseClock reads "07:00".
func parseClock(s string) (hour, minute int, ok bool) {
	h, m, found := strings.Cut(s, ":")
	if !found || len(h) != 2 || len(m) != 2 {
		return 0, 0, false
	}
	hour, err1 := strconv.Atoi(h)
	minute, err2 := strconv.Atoi(m)
	return hour, minute, err1 == nil && err2 == nil && hour >= 0 && hour < 24 && minute >= 0 && minute < 60
}

// ValidClock reports whether s is a time of day as HH:MM.
func ValidClock(s string) bool {
	_, _, ok := parseClock(s)
	return ok
}

// Delivery is tried at once and then after these pauses; after the last one the message is given up.
var retryAfter = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour}

// maxPerTick bounds how long one tick can take.
const maxPerTick = 20

func (s *Service) deliver(ctx context.Context, now time.Time) {
	sender := s.currentSender()
	if sender == nil {
		return
	}
	due, err := s.store.DueMail(ctx, s.store.DB(), now, maxPerTick)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("mail: cannot read the outbox", "err", err)
		}
		return
	}
	for _, m := range due {
		if ctx.Err() != nil {
			return
		}
		err := sender.Send(ctx, s.from.Address, m.Recipient, m.Message)
		if err != nil && ctx.Err() != nil {
			return // shutting down: the message stays queued
		}
		if err == nil {
			// Not with ctx: a shutdown at this moment must not lose the note that it is out.
			if err := s.store.MailSent(context.WithoutCancel(ctx), m.ID, now); err != nil {
				// It is out but not marked: it would go out again. Say so loudly.
				s.log.Error("mail: sent, but cannot record it; the message may be sent twice", "mail_id", m.ID, "err", err)
				return
			}
			s.log.Info("mail: sent", "mail_id", m.ID, "kind", m.Kind, "user_id", m.UserID)
			continue
		}
		var se *SendError
		permanent := errors.As(err, &se) && se.Permanent
		var retryAt *time.Time
		if !permanent && m.Attempts < len(retryAfter) {
			t := now.Add(retryAfter[m.Attempts])
			retryAt = &t
		}
		if retryAt == nil {
			s.log.Error("mail: giving a message up", "mail_id", m.ID, "kind", m.Kind, "user_id", m.UserID, "attempts", m.Attempts+1, "err", err)
		} else {
			s.log.Warn("mail: delivery failed; trying again later", "mail_id", m.ID, "kind", m.Kind, "user_id", m.UserID,
				"attempts", m.Attempts+1, "retry_at", retryAt.UTC().Format(time.RFC3339), "err", err)
		}
		if err := s.store.MailFailed(ctx, m.ID, retryAt, truncate(err.Error(), 500)); err != nil && ctx.Err() == nil {
			s.log.Error("mail: cannot record a failed delivery", "mail_id", m.ID, "err", err)
		}
		if !permanent {
			// The server is unreachable or unwell: the rest of the outbox waits for the next tick
			// instead of running into the same timeout one message after the other.
			return
		}
	}
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return strings.ToValidUTF8(s[:max], "") + "…"
}

func (s *Service) tokenSigner(ctx context.Context) (Signer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.signer != nil {
		return *s.signer, nil
	}
	key, err := s.store.InstanceSecret(ctx, "mail_token_key")
	if err != nil {
		return Signer{}, fmt.Errorf("mail: the key for unsubscribe links: %w", err)
	}
	if len(key) < 32 {
		return Signer{}, errors.New("mail: the key for unsubscribe links is too short")
	}
	sg := NewSigner(key)
	s.signer = &sg
	return sg, nil
}

// UnsubscribePath is where the unsubscribe links point.
const UnsubscribePath = "/api/v1/mail/unsubscribe"

// footer builds the end of a mail for a user. kind is the kind of mail the unsubscribe link
// switches off; "" for no such link.
func (s *Service) footer(ctx context.Context, l *lang, userID int64, kind, why string) (Footer, error) {
	k := links{s.baseURL}
	f := Footer{Why: why, AppURL: k.app(), OpenLabel: l.t("open"), SettingsURL: k.settings(), SettingsLabel: l.t("settings")}
	if kind != "" {
		sg, err := s.tokenSigner(ctx)
		if err != nil {
			return f, err
		}
		f.UnsubscribeURL = s.baseURL + UnsubscribePath + "?token=" + url.QueryEscape(sg.Token(userID, kind))
		f.UnsubscribeLabel = l.t("unsubscribe." + kind)
	}
	return f, nil
}

func (s *Service) message(st *store.Settings, now time.Time, idPrefix, subject, text, html, unsubscribe string) *Message {
	return &Message{From: s.from, To: netmail.Address{Name: st.Name, Address: st.Email}, Subject: subject, Date: now,
		ID: NewID(idPrefix, s.host), UnsubscribeURL: unsubscribe, Text: text, HTML: html}
}

// bundleView makes the view of a bundle for a user; nil if nothing is left to say.
func (s *Service) bundleView(ctx context.Context, q store.Queryer, st *store.Settings, items []store.MailItem) (*BundleView, error) {
	view, err := s.newsView(ctx, q, st, items)
	if err != nil || view == nil {
		return nil, err
	}
	l := langOf(st.Locale)
	if view.Footer, err = s.footer(ctx, l, st.UserID, store.MailBundle, l.t("bundle.why")); err != nil {
		return nil, err
	}
	return view, nil
}

// newsView is a bundle without its footer.
func (s *Service) newsView(ctx context.Context, q store.Queryer, st *store.Settings, items []store.MailItem) (*BundleView, error) {
	tasks, err := s.store.MailTasks(ctx, q, taskIDs(items))
	if err != nil {
		return nil, err
	}
	l := langOf(st.Locale)
	// A reference in an activity row becomes the task's title if the reader may see the task.
	names := map[string]string{}
	taskName := func(ref string) string {
		if name, ok := names[ref]; ok {
			return name
		}
		names[ref] = ref
		key, number, ok := store.ParseTaskRef(ref)
		if !ok {
			return ref
		}
		id, err := s.store.TaskIDByRef(ctx, q, key, number)
		if err != nil {
			return ref
		}
		if _, _, err := s.store.TaskRole(ctx, q, id, st.UserID); err != nil {
			return ref
		}
		if found, err := s.store.MailTasks(ctx, q, []int64{id}); err == nil {
			if t, ok := found[id]; ok {
				names[ref] = l.quote(TaskView{Parent: t.ParentTitle, Title: t.Title}.Name())
			}
		}
		return names[ref]
	}
	return buildBundle(l, links{s.baseURL}, st.Name, items, tasks, taskName), nil
}

func (s *Service) bundleMail(ctx context.Context, q store.Queryer, st *store.Settings, items []store.MailItem, now time.Time) (*store.OutboxMail, error) {
	if s.currentSender() == nil || !validAddress(st.Email) {
		return nil, nil
	}
	view, err := s.bundleView(ctx, q, st, items)
	if err != nil || view == nil {
		return nil, err
	}
	text, html, err := render("bundle", view)
	if err != nil {
		return nil, err
	}
	m := s.message(st, now, "bundle", view.Subject, text, html, view.Footer.UnsubscribeURL)
	if view.TaskID != 0 {
		// Mails about one task form a thread in the reader's mail program.
		m.References = fmt.Sprintf("task-%d@%s", view.TaskID, s.host)
	}
	return &store.OutboxMail{Recipient: st.Email, Subject: view.Subject, Message: m.Bytes()}, nil
}

// digestView makes the summary for a user as of now; nil if there is nothing to report.
func (s *Service) digestView(ctx context.Context, q store.Queryer, st *store.Settings, weekly bool, now time.Time) (*DigestView, error) {
	since := now.AddDate(0, 0, -1)
	if weekly {
		since = now.AddDate(0, 0, -7)
	}
	if last, err := s.store.LastDigest(ctx, q, st.UserID); err != nil {
		return nil, err
	} else if last != nil && last.After(since) {
		since = last.Time
	}
	view, err := s.buildDigest(ctx, q, st, weekly, now, since)
	if err != nil || view == nil {
		return nil, err
	}
	l := langOf(st.Locale)
	why := l.t("digest.why.daily")
	if weekly {
		why = l.t("digest.why.weekly")
	}
	if view.Footer, err = s.footer(ctx, l, st.UserID, store.MailDigest, why); err != nil {
		return nil, err
	}
	return view, nil
}

func (s *Service) digestMail(ctx context.Context, q store.Queryer, st *store.Settings, weekly bool, now time.Time) (*store.OutboxMail, error) {
	if s.currentSender() == nil || !st.EmailEnabled || !validAddress(st.Email) {
		return nil, nil
	}
	view, err := s.digestView(ctx, q, st, weekly, now)
	if err != nil || view == nil {
		return nil, err
	}
	text, html, err := render("digest", view)
	if err != nil {
		return nil, err
	}
	m := s.message(st, now, "summary", view.Subject, text, html, view.Footer.UnsubscribeURL)
	return &store.OutboxMail{Recipient: st.Email, Subject: view.Subject, Message: m.Bytes()}, nil
}

// Preview is a mail as the app can show it.
type Preview struct {
	Empty   bool   `json:"empty"` // there would be nothing to send
	Subject string `json:"subject"`
	Text    string `json:"text"`
	HTML    string `json:"html"`
}

// DigestPreview renders the summary the user would get now. kind is store.DigestDaily or
// store.DigestWeekly.
func (s *Service) DigestPreview(ctx context.Context, userID int64, kind string) (*Preview, error) {
	st, err := s.store.UserSettings(ctx, s.store.DB(), userID)
	if err != nil {
		return nil, err
	}
	view, err := s.digestView(ctx, s.store.DB(), st, kind == store.DigestWeekly, s.Now())
	if err != nil {
		return nil, err
	}
	if view == nil {
		return &Preview{Empty: true}, nil
	}
	text, html, err := render("digest", view)
	if err != nil {
		return nil, err
	}
	return &Preview{Subject: view.Subject, Text: text, HTML: html}, nil
}

// The reasons why SendTest sends nothing.
var (
	ErrUnavailable = errors.New("no mail server is configured")
	ErrNoAddress   = errors.New("the user has no usable e-mail address")
)

type testView struct {
	Lang, Subject, Greeting, Intro string
	Footer                         Footer
}

// SendTest sends a test message to the user and waits for the mail server's answer: the one
// mail that is not queued, because whoever asks for it wants to know whether it worked.
func (s *Service) SendTest(ctx context.Context, userID int64) error {
	sender, now := s.currentSender(), s.Now()
	if sender == nil {
		return ErrUnavailable
	}
	st, err := s.store.UserSettings(ctx, s.store.DB(), userID)
	if err != nil {
		return err
	}
	if !validAddress(st.Email) {
		return ErrNoAddress
	}
	l := langOf(st.Locale)
	view := testView{Lang: l.code, Subject: l.t("test.subject"), Greeting: greeting(l, st.Name), Intro: l.t("test.body")}
	k := links{s.baseURL}
	view.Footer = Footer{AppURL: k.app(), OpenLabel: l.t("open"), SettingsURL: k.settings(), SettingsLabel: l.t("settings")}
	text, html, err := render("test", view)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return sender.Send(ctx, s.from.Address, st.Email, s.message(st, now, "test", view.Subject, text, html, "").Bytes())
}

// SendProbe sends a plain test message to an address, straight through the configured mail server:
// `beeproject test-mail`, for whoever sets the server up. It needs no user and no database.
func SendProbe(ctx context.Context, cfg *config.Config, to string) error {
	if !cfg.MailEnabled() {
		return ErrUnavailable
	}
	if !validAddress(to) {
		return fmt.Errorf("%q is not an e-mail address", to)
	}
	s := New(cfg, nil, slog.Default())
	l := langOf(cfg.DefaultLocale)
	view := testView{Lang: l.code, Subject: l.t("test.subject"), Greeting: l.t("hello.anon"), Intro: l.t("test.body")}
	k := links{s.baseURL}
	view.Footer = Footer{AppURL: k.app(), OpenLabel: l.t("open"), SettingsURL: k.settings(), SettingsLabel: l.t("settings")}
	text, html, err := render("test", view)
	if err != nil {
		return err
	}
	m := &Message{From: s.from, To: netmail.Address{Address: to}, Subject: view.Subject, Date: time.Now(), ID: NewID("test", s.host), Text: text, HTML: html}
	return s.sender.Send(ctx, s.from.Address, to, m.Bytes())
}

// Unsubscribed is what an unsubscribe token names.
type Unsubscribed struct {
	UserID int64
	Kind   string // store.MailBundle or store.MailDigest
	Locale string
}

// CheckToken says what an unsubscribe token would do, without doing it. ok is false for a token
// that is not ours or names a user who is gone.
func (s *Service) CheckToken(ctx context.Context, token string) (u Unsubscribed, ok bool, err error) {
	sg, err := s.tokenSigner(ctx)
	if err != nil {
		return u, false, err
	}
	userID, kind, valid := sg.Verify(token)
	if !valid || (kind != store.MailBundle && kind != store.MailDigest) {
		return u, false, nil
	}
	st, err := s.store.UserSettings(ctx, s.store.DB(), userID)
	if errors.Is(err, store.ErrNotFound) {
		return u, false, nil
	}
	if err != nil {
		return u, false, err
	}
	return Unsubscribed{UserID: userID, Kind: kind, Locale: st.Locale}, true, nil
}

// Unsubscribe does the one thing a token is good for: it switches the kind of mail the token
// names off for the user it names. Doing it twice changes nothing.
func (s *Service) Unsubscribe(ctx context.Context, token string) (u Unsubscribed, ok bool, err error) {
	u, ok, err = s.CheckToken(ctx, token)
	if err != nil || !ok {
		return u, ok, err
	}
	var patch store.SettingsPatch
	if u.Kind == store.MailDigest {
		off := store.DigestOff
		patch.Digest = &off
	} else {
		patch.EmailKinds = map[string]bool{store.NotifyAssigned: false, store.NotifyMentioned: false, store.NotifyCommented: false,
			store.NotifyUnblocked: false, store.NotifyChanged: false}
	}
	if _, err := s.store.UpdateUserSettings(ctx, u.UserID, patch, s.Now()); err != nil {
		return u, false, err
	}
	s.log.Info("mail: unsubscribed through a mail's link", "user_id", u.UserID, "kind", u.Kind)
	return u, true, nil
}

// Words returns the words of the unsubscribe page in a language.
func Words(locale string) func(key string) string {
	l := langOf(locale)
	return func(key string) string { return l.t(key) }
}
