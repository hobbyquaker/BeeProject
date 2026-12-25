package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/config"
	"github.com/hobbyquaker/BeeProject/internal/mail"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

const (
	// lifetime is how long a message is worth something: the push service keeps it that long for a phone
	// that is off, and so do we for a push service that does not answer.
	lifetime = 24 * time.Hour
	// settle is how long a notification waits for others of the same moment: what somebody does to a
	// task in one go is one push, and what the person has on the screen anyway is read by then.
	settle = 3 * time.Second
	// idle is how often the queue is looked at when nothing happens.
	idle = 10 * time.Minute
	// maxTasks: news about more tasks than this in one moment are one push that says how many.
	maxTasks = 3
	// parallel deliveries: one phone's push service that does not answer must not hold up the others.
	parallel = 8
)

// Failed attempts are repeated after these pauses; then the message is given up.
var retryAfter = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

// Service is the clockwork: it turns waiting notifications into messages and delivers them. Its
// state is in the database (store/push.go).
type Service struct {
	store  *store.Store
	mail   *mail.Service // the words
	log    *slog.Logger
	base   string
	sender *Sender
	wake   chan struct{}

	tickMu sync.Mutex // one Tick at a time

	mu  sync.Mutex
	id  *Identity
	now func() time.Time
}

// New builds the service and has the store tell it about notifications.
func New(cfg *config.Config, st *store.Store, words *mail.Service, log *slog.Logger) *Service {
	s := &Service{store: st, mail: words, log: log, base: cfg.BaseURL, sender: newSender(cfg.DevPushOrigin), wake: make(chan struct{}, 1), now: time.Now}
	st.OnNotification(func() {
		select {
		case s.wake <- struct{}{}:
		default:
		}
	})
	return s
}

// SetClock replaces the clock. For tests.
func (s *Service) SetClock(now func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

// SetDevOrigin allows one more origin of push services. For tests, before anything is sent.
func (s *Service) SetDevOrigin(origin string) { s.sender.devOrigin = origin }

func (s *Service) clock() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now()
}

// identity loads the instance's key, which is made the first time somebody asks.
func (s *Service) identity(ctx context.Context) (*Identity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.id != nil {
		return s.id, nil
	}
	key, err := s.store.VAPIDKey(ctx, NewKey)
	if err != nil {
		return nil, fmt.Errorf("push: the instance's key: %w", err)
	}
	// Whom a push service can turn to when this server misbehaves. Apple insists on an address.
	contact := s.base
	if !strings.HasPrefix(contact, "https://") {
		contact = "mailto:admin@localhost.invalid" // browsers subscribe over https only (and on localhost)
	}
	s.id, err = NewIdentity(key, contact)
	return s.id, err
}

// PublicKey is what browsers subscribe with.
func (s *Service) PublicKey(ctx context.Context) (string, error) {
	id, err := s.identity(ctx)
	if err != nil {
		return "", err
	}
	return id.PublicKey(), nil
}

// CheckEndpoint says why an address cannot be a device's, nil if it can.
func (s *Service) CheckEndpoint(raw string) error {
	_, err := checkEndpoint(raw, s.sender.devOrigin)
	return err
}

// Run calls Tick when there is something to do, until ctx is cancelled.
func (s *Service) Run(ctx context.Context) {
	timer := time.NewTimer(settle)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-timer.C:
		}
		timer.Reset(s.Tick(ctx))
	}
}

// Tick does everything that is due now and returns how long it can wait until the next time. What
// goes wrong is logged and tried again.
func (s *Service) Tick(ctx context.Context) (next time.Duration) {
	s.tickMu.Lock()
	defer s.tickMu.Unlock()
	next = time.Minute
	defer func() {
		if rec := recover(); rec != nil {
			s.log.Error("push: panic in the queue; it goes on in a minute", "panic", fmt.Sprint(rec), "stack", string(debug.Stack()))
		}
	}()
	failed := func(what string, err error) {
		if ctx.Err() == nil {
			s.log.Error("push: "+what, "err", err)
		}
	}
	if err := s.store.TidyPush(ctx, s.clock(), lifetime); err != nil {
		failed("cannot tidy the queue", err)
		return next
	}
	waiting, err := s.store.PushWaiting(ctx, s.store.DB())
	if err != nil {
		failed("cannot read the waiting notifications", err)
		return next
	}
	now, soonest := s.clock(), idle
	for user, since := range waiting {
		if left := since.Add(settle).Sub(now); left > 0 {
			soonest = min(soonest, left)
			continue
		}
		if err := s.store.ClosePushWindow(ctx, user, now, func(q store.Queryer, st *store.Settings, items []store.MailItem) ([]string, error) {
			return s.messages(ctx, q, st, items)
		}); err != nil {
			failed("cannot make the messages of a user; trying again", err)
			soonest = min(soonest, time.Minute)
		}
	}
	if err := s.deliver(ctx); err != nil {
		failed("cannot work the queue off; trying again", err)
		return next
	}
	due, err := s.store.NextPush(ctx, s.store.DB())
	if err != nil {
		failed("cannot read the queue", err)
		return next
	}
	if due != nil {
		soonest = min(soonest, due.Sub(s.clock()))
	}
	return max(soonest, 50*time.Millisecond)
}

func (s *Service) deliver(ctx context.Context) error {
	id, err := s.identity(ctx)
	if err != nil {
		return err
	}
	due, err := s.store.DuePush(ctx, s.store.DB(), s.clock(), 100)
	if err != nil {
		return err
	}
	// One after the other per device, so that they arrive in their order.
	devices := map[int64][]store.OutboxPush{}
	for _, m := range due {
		devices[m.To.ID] = append(devices[m.To.ID], m)
	}
	var wg sync.WaitGroup
	var unnoted atomic.Bool
	slots := make(chan struct{}, parallel)
	for _, list := range devices {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			for _, m := range list {
				if ctx.Err() != nil || !s.deliverOne(ctx, id, m, &unnoted) {
					return
				}
			}
		})
	}
	wg.Wait()
	if unnoted.Load() {
		return errors.New("what was delivered could not be recorded")
	}
	return nil
}

// deliverOne reports whether it is worth going on with this device's next message. It sets unnoted when
// the database did not take the result: then the queue has to pause, or it would send again at once.
func (s *Service) deliverOne(ctx context.Context, id *Identity, m store.OutboxPush, unnoted *atomic.Bool) bool {
	now := s.clock()
	err := s.sender.Send(ctx, id, m.To, []byte(m.Payload), now)
	if err != nil && ctx.Err() != nil {
		return false // shutting down: it stays in the queue
	}
	log := s.log.With("push_id", m.ID, "user_id", m.To.UserID, "device_id", m.To.ID)
	// Not with ctx: a shutdown at this moment must not lose the note that it is out.
	note := func(err error) {
		if err != nil {
			unnoted.Store(true)
			log.Error("push: cannot record a delivery", "err", err)
		}
	}
	keep := context.WithoutCancel(ctx)
	var pe *Error
	switch errors.As(err, &pe); {
	case err == nil:
		log.Debug("push: sent")
		note(s.store.PushDone(keep, m.ID))
		return true
	case pe != nil && pe.Gone:
		log.Info("push: the device is gone; removed")
		note(s.store.PushSubscriptionGone(keep, m.To.ID))
		return false
	case (pe != nil && pe.Permanent) || m.Attempts >= len(retryAfter):
		log.Error("push: giving a message up", "attempts", m.Attempts+1, "err", err)
		note(s.store.PushDone(keep, m.ID))
		return true
	}
	wait := retryAfter[m.Attempts]
	if pe != nil {
		wait = max(wait, pe.RetryAfter)
	}
	log.Warn("push: delivery failed; trying again later", "attempts", m.Attempts+1, "wait", wait.String(), "err", err)
	note(s.store.PushLater(keep, m, now.Add(wait)))
	return false
}

// message is what a device gets, in the form of a declarative push message (Push API, section
// 3.3): Safari from iOS 18.4 on shows it and opens the address by itself; elsewhere the service
// worker does the same (web/src/service-worker/push.ts).
type message struct {
	WebPush      int          `json:"web_push"` // 8030 says that it is one
	Notification notification `json:"notification"`
}

type notification struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Lang     string `json:"lang"`
	Navigate string `json:"navigate"`
	Tag      string `json:"tag"` // the same message twice replaces itself
	Silent   bool   `json:"silent"`
}

// Enough for a lock screen, and far below MaxPayload whatever the characters are.
const (
	maxTitle = 120
	maxBody  = 240
)

func encode(n notification) (string, error) {
	n.Title, n.Body = cut(n.Title, maxTitle), cut(n.Body, maxBody)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(message{8030, n}); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimRight(string(r[:n-1]), " ") + "…"
}

// messages words the news of a moment: one message per task, or one for all if they are many.
func (s *Service) messages(ctx context.Context, q store.Queryer, st *store.Settings, items []store.MailItem) ([]string, error) {
	news, err := s.mail.Headlines(ctx, q, st, items)
	if err != nil || news == nil {
		return nil, err
	}
	tag := fmt.Sprintf("n%d", items[0].ID)
	list := []notification{}
	if len(news.Tasks) > maxTasks {
		names := make([]string, len(news.Tasks))
		for i, t := range news.Tasks {
			names[i] = t.Title
		}
		list = append(list, notification{Title: news.Subject, Body: strings.Join(names, ", "), Lang: st.Locale,
			Navigate: s.base + "/m/all/notifications", Tag: tag})
	} else {
		for _, t := range news.Tasks {
			list = append(list, notification{Title: t.Title, Body: t.Text, Lang: st.Locale, Navigate: t.URL, Tag: tag + "-" + t.Ref})
		}
	}
	out := make([]string, len(list))
	for i, n := range list {
		if out[i], err = encode(n); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SendTest sends a message to one of the user's devices and waits for the push service's answer.
// store.ErrNotFound if it is none of theirs; an *Error otherwise. A device that is gone is removed.
func (s *Service) SendTest(ctx context.Context, userID, deviceID int64) error {
	to, err := s.store.PushSubscriptionOf(ctx, s.store.DB(), userID, deviceID)
	if err != nil {
		return err
	}
	st, err := s.store.UserSettings(ctx, s.store.DB(), userID)
	if err != nil {
		return err
	}
	id, err := s.identity(ctx)
	if err != nil {
		return err
	}
	t, now := mail.Words(st.Locale), s.clock()
	payload, err := encode(notification{Title: t("push.test.title"), Body: t("push.test.body"), Lang: st.Locale,
		Navigate: s.base + mail.SettingsPath, Tag: fmt.Sprintf("test-%d", now.Unix())})
	if err != nil {
		return err
	}
	err = s.sender.Send(ctx, id, *to, []byte(payload), now)
	var pe *Error
	if errors.As(err, &pe) && pe.Gone {
		if err := s.store.PushSubscriptionGone(ctx, to.ID); err != nil {
			return err
		}
	}
	return err
}
