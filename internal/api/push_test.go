package api

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/push/pushtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// pushTeam is a team whose instance pushes to a service in the test, by a clock the test moves.
type pushTeam struct {
	*team
	srv    *pushtest.Server
	offset time.Duration
}

func newPushTeam(t *testing.T) *pushTeam {
	tm := &pushTeam{team: newTeam(t), srv: pushtest.Start(t)}
	tm.store.SetDefaults("de", "Europe/Berlin")
	now := func() time.Time { return time.Now().Add(tm.offset) }
	tm.api.push.SetDevOrigin(tm.srv.URL)
	tm.api.push.SetClock(now)
	tm.store.SetNotificationClock(now)
	return tm
}

// tick lets a moment pass and the queue work, and returns when it wants to be called again.
func (tm *pushTeam) tick(forward time.Duration) time.Duration {
	tm.offset += forward
	return tm.api.push.Tick(ctx())
}

const aMoment = 4 * time.Second

func (c *testClient) subscribe(t *testing.T, srv *pushtest.Server, name string) (*pushtest.Device, store.PushDevice) {
	t.Helper()
	d := srv.Subscribe()
	var got store.PushDevice
	c.post("/me/push/devices", d.Body(name)).ok(t, 200, &got)
	return d, got
}

func (c *testClient) pushDevices(t *testing.T) []string {
	t.Helper()
	var got struct {
		PublicKey string `json:"public_key"`
		Devices   []store.PushDevice
	}
	r := c.get("/me/push").ok(t, 200, &got)
	if len(got.PublicKey) != 87 {
		t.Errorf("public key %q", got.PublicKey)
	}
	if body := r.Body.String(); strings.Contains(body, "endpoint") || strings.Contains(body, "/push/") || strings.Contains(body, "auth") {
		t.Errorf("a device's address or keys are in the answer: %s", body)
	}
	names := []string{}
	for _, d := range got.Devices {
		names = append(names, d.Name)
	}
	return names
}

// shown words what a device got as "title | body".
func shown(d *pushtest.Device) []string {
	out := []string{}
	for _, m := range d.Take() {
		out = append(out, m.Notification.Title+" | "+m.Notification.Body)
	}
	return out
}

func wantShown(t *testing.T, d *pushtest.Device, want ...string) {
	t.Helper()
	if got := shown(d); !reflect.DeepEqual(got, append([]string{}, want...)) {
		t.Errorf("the phone showed\n %q, want\n %q", got, want)
	}
}

func TestPushTellsWhatHappened(t *testing.T) {
	tm := newPushTeam(t)
	olga, max := tm.owner, tm.member
	phone, _ := max.subscribe(t, tm.srv, "iPhone")
	tablet, _ := max.subscribe(t, tm.srv, "iPad")
	own, _ := olga.subscribe(t, tm.srv, "iPhone")

	parent := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID, Title: "Bad"})
	var task store.TaskSummary
	olga.post(fmt.Sprintf("/projects/%d/tasks", tm.p.ID), map[string]any{"title": "Wände streichen", "parent_id": parent, "assignee_id": max.ID}).ok(t, 201, &task)
	if next := tm.tick(0); next > 3*time.Second {
		t.Errorf("a notification waits, but the queue sleeps for %s", next)
	}
	wantShown(t, phone) // not settled yet
	tm.tick(aMoment)
	got := phone.Take()
	if len(got) != 1 {
		t.Fatalf("%d messages", len(got))
	}
	n := got[0].Notification
	if got[0].WebPush != 8030 || n.Title != "Bad: Wände streichen" || n.Body != "Olga Meier hat dir die Aufgabe zugewiesen" ||
		n.Navigate != testBaseURL+"/t/"+task.Ref || n.Lang != "de" || n.Tag == "" {
		t.Errorf("got %s", got[0].Raw)
	}
	wantShown(t, tablet, "Bad: Wände streichen | Olga Meier hat dir die Aufgabe zugewiesen")
	wantShown(t, own) // nobody is told what they did themselves

	path := fmt.Sprintf("/tasks/%d", task.ID)
	// The words of a comment stay off the lock screen, as they stay out of a mail's subject.
	olga.post(path+"/comments", map[string]any{"body": "Der Code fürs Tor ist 4711"}).ok(t, 201, nil)
	tm.tick(aMoment)
	if got := phone.Take(); len(got) != 1 || strings.Contains(got[0].Raw, "4711") || got[0].Notification.Body != "Olga Meier hat kommentiert" {
		t.Errorf("a comment: %+v", got)
	}

	// What is done in one go is one message.
	olga.patch(path, map[string]any{"priority": "high", "due_date": "2027-01-31", "status_id": tm.p.InProgress}).ok(t, 200, nil)
	tm.tick(aMoment)
	if got := shown(phone); len(got) != 1 || !strings.HasSuffix(got[0], "(und 2 weitere Änderungen)") {
		t.Errorf("three changes: %q", got)
	}

	// Read in the app within the moment: nothing to tell.
	olga.post(path+"/comments", map[string]any{"body": "noch was"}).ok(t, 201, nil)
	max.post("/notifications/read-all", nil).ok(t, 204, nil)
	tablet.Take()
	tm.tick(aMoment)
	wantShown(t, phone)

	// Kinds that are switched off.
	var st struct {
		PushKinds  map[string]bool `json:"push_kinds"`
		EmailKinds map[string]bool `json:"email_kinds"`
	}
	max.patch("/me/settings", map[string]any{"push_kinds": map[string]bool{"changed": false}}).ok(t, 200, &st)
	if st.PushKinds["changed"] || !st.PushKinds["assigned"] || !st.EmailKinds["changed"] {
		t.Errorf("settings: %+v", st)
	}
	max.patch("/me/settings", map[string]any{"push_kinds": map[string]bool{"weather": false}}).fail(t, 422, "validation")
	olga.patch(path, map[string]any{"priority": "low"}).ok(t, 200, nil)
	tm.tick(aMoment)
	wantShown(t, phone)

	// Whoever has left the project hears nothing of it any more, also not of what was waiting.
	olga.post(path+"/comments", map[string]any{"body": "@Max schau mal"}).ok(t, 201, nil)
	olga.delete(fmt.Sprintf("/projects/%d/members/%d", tm.p.ID, max.ID)).ok(t, 204, nil)
	tm.tick(aMoment)
	wantShown(t, phone)
	if next := tm.tick(0); next < time.Minute {
		t.Errorf("nothing to do, but the queue wakes up in %s", next)
	}
}

func TestPushManyTasksAtOnce(t *testing.T) {
	tm := newPushTeam(t)
	phone, _ := tm.member.subscribe(t, tm.srv, "iPhone")
	for _, title := range []string{"Eins", "Zwei", "Drei", "Vier"} {
		tm.owner.post(fmt.Sprintf("/projects/%d/tasks", tm.p.ID), map[string]any{"title": title, "assignee_id": tm.member.ID}).ok(t, 201, nil)
	}
	tm.tick(aMoment)
	got := phone.Take()
	if len(got) != 1 || !strings.HasPrefix(got[0].Notification.Title, "4 Neuigkeiten in ") || got[0].Notification.Body != "Eins, Zwei, Drei, Vier" ||
		got[0].Notification.Navigate != testBaseURL+"/m/all/notifications" {
		t.Errorf("four tasks: %+v", got)
	}
}

func TestPushDevices(t *testing.T) {
	tm := newPushTeam(t)
	olga, max := tm.owner, tm.member
	phone, dev := max.subscribe(t, tm.srv, "  iPhone \n")
	if got := max.pushDevices(t); !reflect.DeepEqual(got, []string{"iPhone"}) {
		t.Errorf("Max has %q", got)
	}
	if got := olga.pushDevices(t); len(got) != 0 {
		t.Errorf("Olga has %q", got)
	}

	// Somebody else's device is as good as none.
	id := fmt.Sprintf("/me/push/devices/%d", dev.ID)
	olga.delete(id).fail(t, 404, "not_found")
	olga.post(id+"/test", nil).fail(t, 404, "not_found")
	for _, path := range []string{"/me/push", "/me/push/devices", "/me/push/devices/seen", id, id + "/test"} {
		method := "POST"
		if path == "/me/push" {
			method = "GET"
		} else if path == id {
			method = "DELETE"
		}
		tm.anonymous().request(method, path, nil, nil).fail(t, 401, "unauthorized")
	}

	// The test message.
	max.post(id+"/test", nil).ok(t, 204, nil)
	if got := phone.Take(); len(got) != 1 || got[0].Notification.Title != "Es klappt" {
		t.Errorf("test: %+v", got)
	}
	max.post(id+"/test", nil).fail(t, 429, "conflict")

	// The same endpoint again is the same device.
	max.post("/me/push/devices", phone.Body("Mein iPhone")).ok(t, 200, nil)
	if got := max.pushDevices(t); !reflect.DeepEqual(got, []string{"Mein iPhone"}) {
		t.Errorf("Max has %q", got)
	}

	// Opened by Max: fine. The browser moved to another address: the same device.
	seen := map[string]any{"endpoint": phone.Endpoint}
	max.post("/me/push/devices/seen", seen).ok(t, 200, nil)
	moved := tm.srv.Subscribe()
	body := moved.Body("")
	body["replaces"] = phone.Endpoint
	olga.post("/me/push/devices", body).fail(t, 404, "not_found")
	max.post("/me/push/devices", body).ok(t, 200, nil)
	max.post("/me/push/devices/seen", seen).fail(t, 404, "not_found")
	if got := max.pushDevices(t); !reflect.DeepEqual(got, []string{"Mein iPhone"}) {
		t.Errorf("after moving Max has %q", got)
	}

	// Olga signs in on Max's device: his news ends there, hers does not begin by itself.
	olga.post("/me/push/devices/seen", map[string]any{"endpoint": moved.Endpoint}).fail(t, 404, "not_found")
	if len(max.pushDevices(t))+len(olga.pushDevices(t)) != 0 {
		t.Error("the device still belongs to somebody")
	}
	max.delete(id).fail(t, 404, "not_found")
}

func TestPushDeviceIsChecked(t *testing.T) {
	tm := newPushTeam(t)
	good := tm.srv.Subscribe()
	with := func(key string, value any) map[string]any {
		b := good.Body("iPhone")
		b[key] = value
		return b
	}
	for field, bodies := range map[string][]map[string]any{
		"endpoint": {with("endpoint", ""), with("endpoint", "http://127.0.0.1:8080/api/v1/me"), with("endpoint", "https://192.168.1.5/"),
			with("endpoint", "https://example.org/#.push.apple.com"), with("endpoint", "https://web.push.apple.com/"+strings.Repeat("a", 3000))},
		"keys": {with("keys", nil), with("keys", map[string]string{"p256dh": good.P256dh, "auth": "AAAA"}), with("keys", map[string]string{"p256dh": "AAAA", "auth": good.Auth})},
		"name": {with("name", " "), with("name", strings.Repeat("x", 61))},
	} {
		for i, b := range bodies {
			if e := tm.member.post("/me/push/devices", b).fail(t, 422, "validation"); e.Fields[field] == "" || len(e.Fields) != 1 {
				t.Errorf("%s %d: %v", field, i, e.Fields)
			}
		}
	}
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM push_subscriptions`); n != 0 {
		t.Errorf("%d devices", n)
	}
	// At most 20 per person.
	for i := range 22 {
		tm.member.subscribe(t, tm.srv, fmt.Sprintf("Gerät %d", i))
	}
	if got := tm.member.pushDevices(t); len(got) != 20 || got[0] != "Gerät 21" {
		t.Errorf("%d devices: %q", len(got), got)
	}
}

func TestPushEndsWithSigningOut(t *testing.T) {
	tm := newPushTeam(t)
	max := tm.member
	second, err := tm.store.CreateSession(ctx(), max.ID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	tablet := &testClient{env: tm.testEnv, ID: max.ID, Name: max.Name, token: second}
	max.subscribe(t, tm.srv, "iPhone")
	pad, _ := tablet.subscribe(t, tm.srv, "iPad")

	max.post("/auth/logout", nil).ok(t, 204, nil)
	if got := tablet.pushDevices(t); !reflect.DeepEqual(got, []string{"iPad"}) {
		t.Errorf("after signing out on the phone: %q", got)
	}

	// A session that is over by itself does not end the notifications; the next one takes them over.
	dbtest.Exec(t, tm.db, `UPDATE sessions SET expires_at = '2026-01-01T00:00:00.000Z'`)
	if _, err := tm.store.DeleteExpiredSessions(ctx()); err != nil {
		t.Fatal(err)
	}
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM push_subscriptions`); n != 1 {
		t.Errorf("%d devices after the session expired", n)
	}
	if tablet.token, err = tm.store.CreateSession(ctx(), max.ID, time.Hour); err != nil {
		t.Fatal(err)
	}
	tablet.post("/me/push/devices/seen", map[string]any{"endpoint": pad.Endpoint}).ok(t, 200, nil)

	// Everywhere means the devices without a session, too.
	dbtest.Exec(t, tm.db, `INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, name, session_hash, created_at, seen_at)
		SELECT user_id, 'https://web.push.apple.com/lost', p256dh, auth, 'lost', 'gone', created_at, seen_at FROM push_subscriptions`)
	tablet.post("/auth/logout-all", nil).ok(t, 204, nil)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM push_subscriptions`); n != 0 {
		t.Errorf("%d devices after signing out everywhere", n)
	}

	// Not opened for two months.
	max.token, _ = tm.store.CreateSession(ctx(), max.ID, time.Hour)
	max.subscribe(t, tm.srv, "iPhone")
	dbtest.Exec(t, tm.db, `UPDATE push_subscriptions SET seen_at = ?`, store.TimeOf(time.Now().AddDate(0, 0, -59)))
	tm.tick(0)
	if got := max.pushDevices(t); len(got) != 1 {
		t.Errorf("after 59 days: %q", got)
	}
	dbtest.Exec(t, tm.db, `UPDATE push_subscriptions SET seen_at = ?`, store.TimeOf(time.Now().AddDate(0, 0, -61)))
	tm.tick(0)
	if got := max.pushDevices(t); len(got) != 0 {
		t.Errorf("after 61 days: %q", got)
	}
}

func TestPushFailures(t *testing.T) {
	tm := newPushTeam(t)
	olga, max := tm.owner, tm.member
	phone, dev := max.subscribe(t, tm.srv, "iPhone")
	task := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID, Title: "Dach"})
	max.put(fmt.Sprintf("/tasks/%d/watch", task), nil).ok(t, 200, nil)
	comment := func() {
		olga.post(fmt.Sprintf("/tasks/%d/comments", task), map[string]any{"body": "x"}).ok(t, 201, nil)
	}
	waiting := func() int { return dbtest.Count(t, tm.db, `SELECT count(*) FROM push_outbox`) }

	// The push service is unwell: both messages wait, one request is enough to know.
	phone.Answer(503, nil)
	comment()
	tm.tick(aMoment)
	comment()
	next := tm.tick(aMoment)
	if phone.Attempts() != 1 || waiting() != 2 || next > time.Minute || next < 30*time.Second {
		t.Errorf("%d requests, %d waiting, next in %s", phone.Attempts(), waiting(), next)
	}
	// It asks for patience.
	phone.Answer(429, http.Header{"Retry-After": {"1200"}})
	tm.tick(time.Minute)
	tm.tick(10 * time.Minute)
	if phone.Attempts() != 2 {
		t.Errorf("%d requests in spite of Retry-After", phone.Attempts())
	}
	phone.Answer(201, nil)
	tm.tick(10 * time.Minute)
	if got := shown(phone); len(got) != 2 || waiting() != 0 {
		t.Errorf("after it recovered: %q, %d waiting", got, waiting())
	}

	// It never recovers: given up.
	phone.Answer(500, nil)
	comment()
	before := phone.Attempts()
	for range 10 {
		tm.tick(3 * time.Hour / 2)
	}
	if n := phone.Attempts() - before; n != 5 || waiting() != 0 {
		t.Errorf("%d attempts, %d waiting", n, waiting())
	}
	tm.offset = 0

	// It refuses the message: no second try, the device stays.
	phone.Answer(400, nil)
	comment()
	tm.tick(aMoment)
	if waiting() != 0 || len(max.pushDevices(t)) != 1 {
		t.Error("a refused message")
	}
	max.post(fmt.Sprintf("/me/push/devices/%d/test", dev.ID), nil).fail(t, 502, "push_failed")

	// The device is gone, and with it everything for it.
	phone.Answer(410, nil)
	comment()
	tm.tick(aMoment)
	if waiting() != 0 || len(max.pushDevices(t)) != 0 {
		t.Error("a device that is gone is still there")
	}
}

// Nothing is written or sent for people without a device, and what they missed is not made up for.
func TestPushWithoutDevice(t *testing.T) {
	tm := newPushTeam(t)
	task := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID, Title: "Dach"})
	tm.member.put(fmt.Sprintf("/tasks/%d/watch", task), nil).ok(t, 200, nil)
	tm.owner.post(fmt.Sprintf("/tasks/%d/comments", task), map[string]any{"body": "x"}).ok(t, 201, nil)
	tm.tick(0)
	phone, _ := tm.member.subscribe(t, tm.srv, "iPhone")
	tm.tick(aMoment)
	wantShown(t, phone)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM notifications WHERE push_at IS NULL OR mail_at IS NOT NULL`); n != 0 {
		t.Errorf("%d notifications wait for a push or lost their mail", n)
	}
}
