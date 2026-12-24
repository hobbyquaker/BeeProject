package api

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/mail"
	"github.com/hobbyquaker/BeeProject/internal/mail/mailtest"
)

// mailTeam is a team whose instance sends mail to a server in the test, by a clock the test moves.
// Nothing here sleeps: time passes by forward, and the queue works when tick is called.
type mailTeam struct {
	*team
	srv    *mailtest.Server
	offset time.Duration
	start  time.Time
}

func newMailTeam(t *testing.T) *mailTeam {
	tm := &mailTeam{team: newTeam(t), srv: mailtest.Start(t, mailtest.Options{}), start: time.Now()}
	tm.store.SetDefaults("de", "Europe/Berlin")
	tm.api.mail.SetSender(&mail.SMTP{Host: tm.srv.Host, Port: tm.srv.Port, Timeout: 2 * time.Second})
	tm.api.mail.SetClock(tm.now)
	tm.store.SetNotificationClock(tm.now)
	return tm
}

func (tm *mailTeam) now() time.Time          { return time.Now().Add(tm.offset) }
func (tm *mailTeam) forward(d time.Duration) { tm.offset += d }
func (tm *mailTeam) tick()                   { tm.api.mail.Tick(ctx()) }

// mails moves the clock, lets the queue work and returns what the server got, by recipient.
func (tm *mailTeam) mails(t *testing.T, forward time.Duration) map[string][]mailtest.Parsed {
	t.Helper()
	tm.forward(forward)
	tm.tick()
	out := map[string][]mailtest.Parsed{}
	for _, m := range tm.srv.Take() {
		if len(m.To) != 1 || m.From != "beeproject@bee.test" {
			t.Fatalf("envelope: from %s to %v", m.From, m.To)
		}
		out[m.To[0]] = append(out[m.To[0]], m.Parse(t))
	}
	return out
}

func (tm *mailTeam) noMail(t *testing.T, forward time.Duration) {
	t.Helper()
	if got := tm.mails(t, forward); len(got) != 0 {
		for to, list := range got {
			t.Errorf("unexpected mail to %s: %q\n%s", to, list[0].Subject, list[0].Text)
		}
	}
}

func one(t *testing.T, got map[string][]mailtest.Parsed, to string) mailtest.Parsed {
	t.Helper()
	if len(got[to]) != 1 {
		t.Fatalf("%d mails to %s, want 1 (all: %d recipients)", len(got[to]), to, len(got))
	}
	return got[to][0]
}

func contains(t *testing.T, what, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("%s lacks %q:\n%s", what, p, text)
		}
	}
}

func lacks(t *testing.T, what, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(text, p) {
			t.Errorf("%s contains %q:\n%s", what, p, text)
		}
	}
}

const (
	maxMail  = "max@example.test"
	veraMail = "vera@example.test"
	olgaMail = "olga.meier@example.test"
)

func TestMailBundle(t *testing.T) {
	tm := newMailTeam(t)
	olga, max, vera := tm.owner, tm.member, tm.viewer
	dbtest.Exec(t, tm.db, `UPDATE projects SET name = 'Umbau Dachgeschoss' WHERE id = ?`, tm.p.ID)
	garden := dbtest.Project(t, tm.db, "GAR", olga.ID)
	dbtest.Exec(t, tm.db, `UPDATE projects SET name = 'Garten' WHERE id = ?`, garden.ID)
	dbtest.Member(t, tm.db, garden.ID, max.ID, "member")

	// Max creates a task with a subtask, and one in the garden; Vera watches the whole first project.
	var stairs, paint, beds struct {
		ID  int64
		Ref string
	}
	tasks := fmt.Sprintf("/projects/%d/tasks", tm.p.ID)
	max.post(tasks, map[string]any{"title": "Gästezimmer", "status_id": tm.p.Ready}).ok(t, 201, &stairs)
	max.post(tasks, map[string]any{"title": "Streichen <b>fett</b>", "parent_id": stairs.ID, "status_id": tm.p.Ready}).ok(t, 201, &paint)
	max.post(fmt.Sprintf("/projects/%d/tasks", garden.ID), map[string]any{"title": "Hochbeet bauen"}).ok(t, 201, &beds)
	vera.put(fmt.Sprintf("/projects/%d/watch", tm.p.ID), nil).ok(t, 200, nil)
	tm.noMail(t, time.Hour) // nothing happened that anybody else did

	// Olga works: several changes on three tasks in two projects.
	task := func(id int64) string { return fmt.Sprintf("/tasks/%d", id) }
	olga.patch(task(paint.ID), map[string]any{"status_id": tm.p.InProgress}).ok(t, 200, nil)
	olga.post(task(paint.ID)+"/comments", map[string]any{"body": "Die **Farbe** ist da, siehe [Angebot](https://example.org/a) & mehr <script>alert(1)</script>"}).ok(t, 201, nil)
	olga.patch(task(stairs.ID), map[string]any{"due_date": "2027-01-31", "priority": "high"}).ok(t, 200, nil)
	olga.patch(task(stairs.ID), map[string]any{"due_date": "2027-02-14"}).ok(t, 200, nil)
	olga.patch(task(beds.ID), map[string]any{"assignee_id": max.ID}).ok(t, 200, nil)

	// The window is open: no mail yet. Max reads the comment in the app meanwhile.
	tm.noMail(t, 14*time.Minute)
	var list notificationList
	max.get("/notifications").ok(t, 200, &list)
	for _, n := range list.Items {
		if n.Kind == "commented" {
			max.post(fmt.Sprintf("/notifications/%d/read", n.ID), nil).ok(t, 204, nil)
		}
	}

	// The window closes: one mail each, with what is still unread.
	got := tm.mails(t, 2*time.Minute)
	if len(got) != 2 {
		t.Fatalf("mail to %d people, want 2", len(got))
	}
	m := one(t, got, maxMail)
	if m.Subject != "4 Neuigkeiten in 2 Projekten" {
		t.Errorf("subject %q", m.Subject)
	}
	contains(t, "text", m.Text,
		"Hallo Max,", "es gibt 4 Neuigkeiten in BeeProject:",
		"UMBAU DACHGESCHOSS", "GARTEN",
		"Gästezimmer: Streichen <b>fett</b> ("+paint.Ref+")",
		"Olga Meier hat den Status von „Ready“ auf „In Progress“ gesetzt.",
		"Olga Meier hat die Fälligkeit auf den 14.02.2027 gesetzt.", // set and moved within the window: one line
		"Olga Meier hat die Priorität von Mittel auf Hoch gesetzt.",
		"Olga Meier hat dir die Aufgabe zugewiesen.",
		"http://bee.test/t/"+paint.Ref, "http://bee.test/t/"+beds.Ref,
		"Einstellungen für Benachrichtigungen: http://bee.test/settings#notifications\n", "http://bee.test/api/v1/mail/unsubscribe?token=")
	lacks(t, "text", m.Text, "Farbe", "31.01.2027", "@example.test") // read in the app; folded; nobody's address
	contains(t, "html", m.HTML, `href="http://bee.test/t/`+paint.Ref+`"`, "Streichen &lt;b&gt;fett&lt;/b&gt;", "Gästezimmer: </span>", `lang="de"`,
		`href="http://bee.test/settings#notifications"`)
	lacks(t, "html", m.HTML, "<b>fett</b>", "<script", "http://bee.test/t/"+paint.Ref+"?", "@example.test")
	if to, _ := m.Header.AddressList("To"); len(to) != 1 || to[0].Address != maxMail || to[0].Name != "Max" {
		t.Errorf("To: %v", to)
	}
	if m.Header.Get("List-Unsubscribe-Post") != "List-Unsubscribe=One-Click" || !strings.HasPrefix(m.Header.Get("List-Unsubscribe"), "<http://bee.test/api/v1/mail/unsubscribe?token=") {
		t.Errorf("unsubscribe headers: %v", m.Header)
	}

	// Vera watches the first project only, read nothing, and so gets the comment too: as text.
	v := one(t, got, veraMail)
	if v.Subject != "4 Neuigkeiten in „Umbau Dachgeschoss“" {
		t.Errorf("subject %q", v.Subject)
	}
	contains(t, "text", v.Text, "Olga Meier hat kommentiert:", "Die Farbe ist da, siehe Angebot & mehr alert(1)")
	lacks(t, "text", v.Text, "GARTEN", "Hochbeet", "**", "https://example.org")
	contains(t, "html", v.HTML, "Die Farbe ist da, siehe Angebot &amp; mehr alert(1)")
	lacks(t, "html", v.HTML, "<script", "example.org/a")

	// Once: nothing more, however long one waits, and the queue is empty.
	tm.noMail(t, time.Minute)
	tm.noMail(t, 24*time.Hour)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM notifications WHERE mail_at IS NULL`); n != 0 {
		t.Errorf("%d notifications still wait", n)
	}
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM mail_outbox WHERE state = 'sent' AND message IS NULL AND kind = 'bundle'`); n != 2 {
		t.Errorf("%d sent bundles in the outbox, want 2", n)
	}
	// What was read was left out, and says so.
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM notifications WHERE user_id = ? AND mail_id IS NULL AND kind = 'commented'`, max.ID); n != 1 {
		t.Errorf("the read notification: %d", n)
	}

	// A single piece of news names the task in the subject and joins the task's thread.
	olga.post(task(paint.ID)+"/comments", map[string]any{"body": "Samstag?"}).ok(t, 201, nil)
	m = one(t, tm.mails(t, 16*time.Minute), maxMail)
	if m.Subject != "„Gästezimmer: Streichen <b>fett</b>“ – Olga Meier hat kommentiert" {
		t.Errorf("subject %q", m.Subject)
	}
	if ref := m.Header.Get("References"); ref != fmt.Sprintf("<task-%d@bee.test>", paint.ID) {
		t.Errorf("References %q", ref)
	}
	contains(t, "text", m.Text, "es gibt eine Neuigkeit in BeeProject:", "Samstag?")

	// The same in English.
	max.patch("/me/settings", map[string]any{"locale": "en"}).ok(t, 200, nil)
	olga.post(task(paint.ID)+"/comments", map[string]any{"body": "Oder Sonntag?"}).ok(t, 201, nil)
	m = one(t, tm.mails(t, 16*time.Minute), maxMail)
	contains(t, "text", m.Text, "Oder Sonntag?", "Notification settings: http://bee.test/settings#notifications\n")
	contains(t, "html", m.HTML, `lang="en"`, `href="http://bee.test/settings#notifications"`)
}

func TestMailWhatIsLeftOut(t *testing.T) {
	tm := newMailTeam(t)
	olga, max, vera := tm.owner, tm.member, tm.viewer
	a := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID, Title: "Fliesen", StatusID: tm.p.Ready})
	path := fmt.Sprintf("/tasks/%d", a)
	max.put(path+"/watch", nil).ok(t, 200, nil)
	vera.put(path+"/watch", nil).ok(t, 200, nil)
	change := func(status int64) { t.Helper(); olga.patch(path, map[string]any{"status_id": status}).ok(t, 200, nil) }

	// Everything read: no mail at all.
	change(tm.p.InProgress)
	max.post("/notifications/read-all", nil).ok(t, 204, nil)
	vera.post("/notifications/read-all", nil).ok(t, 204, nil)
	tm.noMail(t, 16*time.Minute)

	// There and back again within the window is no news.
	change(tm.p.Ready)
	change(tm.p.InProgress)
	tm.noMail(t, 16*time.Minute)
	// Three steps are one line.
	change(tm.p.Ready)
	change(tm.p.Idea)
	change(tm.p.Done)
	got := tm.mails(t, 16*time.Minute)
	m := one(t, got, maxMail)
	contains(t, "text", m.Text, "Olga Meier hat den Status von „In Progress“ auf „Done“ gesetzt.")
	lacks(t, "text", m.Text, "Ready", "Idea")
	if m.Subject != "„Fliesen“ – Olga Meier hat den Status von „In Progress“ auf „Done“ gesetzt" {
		t.Errorf("subject %q", m.Subject)
	}

	// A kind that is switched off stays in the app; the master switch; "at once"; four hours.
	max.patch("/me/settings", map[string]any{"email_kinds": map[string]bool{"changed": false}}).ok(t, 200, nil)
	vera.patch("/me/settings", map[string]any{"email_enabled": false}).ok(t, 200, nil)
	olga.patch("/me/settings", map[string]any{"email_delay_minutes": 0}).ok(t, 200, nil)
	change(tm.p.Ready)
	olga.patch(path, map[string]any{"assignee_id": max.ID}).ok(t, 200, nil)
	max.post(path+"/comments", map[string]any{"body": "mache ich"}).ok(t, 201, nil) // Olga: "changed", at once
	got = tm.mails(t, time.Second)
	if len(got) != 1 {
		t.Fatalf("at once: mail to %d people", len(got))
	}
	contains(t, "text", one(t, got, olgaMail).Text, "Max hat kommentiert:", "mache ich")
	got = tm.mails(t, 16*time.Minute)
	if len(got) != 1 {
		t.Fatalf("after the window: mail to %d people", len(got))
	}
	m = one(t, got, maxMail)
	contains(t, "text", m.Text, "Olga Meier hat dir die Aufgabe zugewiesen.")
	lacks(t, "text", m.Text, "Status")
	if got := max.kinds(t); len(got) < 2 || got[1] != "changed" {
		t.Errorf("in the app: %v", got)
	}
	max.patch("/me/settings", map[string]any{"email_delay_minutes": 240, "email_kinds": map[string]bool{"changed": true}}).ok(t, 200, nil)
	change(tm.p.InProgress)
	tm.noMail(t, 239*time.Minute)
	one(t, tm.mails(t, 2*time.Minute), maxMail)

	// Out of the project before the window closes: nothing about it any more.
	vera.patch("/me/settings", map[string]any{"email_enabled": true}).ok(t, 200, nil)
	change(tm.p.Ready)
	dbtest.Exec(t, tm.db, `DELETE FROM project_members WHERE project_id = ? AND user_id = ?`, tm.p.ID, vera.ID)
	tm.forward(5 * time.Hour)
	tm.tick()
	for _, m := range tm.srv.Take() {
		if m.To[0] == veraMail {
			t.Error("mail about a project Vera has left")
		}
	}

	// A user without a usable address is skipped, and the queue goes on.
	dbtest.Exec(t, tm.db, `UPDATE users SET email = 'max@example.test\r\nBcc: eve@example.org' WHERE id = ?`, max.ID)
	change(tm.p.InProgress)
	tm.noMail(t, 5*time.Hour)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM notifications WHERE mail_at IS NULL`); n != 0 {
		t.Errorf("%d notifications still wait", n)
	}
}

func TestMailServerTrouble(t *testing.T) {
	tm := newMailTeam(t)
	olga, max := tm.owner, tm.member
	a := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID, Title: "Fliesen", AssigneeID: max.ID})
	path := fmt.Sprintf("/tasks/%d", a)
	max.put(path+"/watch", nil).ok(t, 200, nil)
	comment := func(body string) {
		t.Helper()
		olga.post(path+"/comments", map[string]any{"body": body}).ok(t, 201, nil)
	}
	state := func() string {
		var s string
		if err := tm.db.QueryRow(`SELECT state || ' ' || attempts FROM mail_outbox ORDER BY id DESC LIMIT 1`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// The server is busy: the same message is tried again later, and arrives once.
	comment("eins")
	tm.srv.RefuseData(451)
	tm.noMail(t, 16*time.Minute)
	if s := state(); s != "queued 1" {
		t.Errorf("after the first attempt: %s", s)
	}
	tm.srv.RefuseData(0)
	tm.noMail(t, 30*time.Second) // not before its time
	m := one(t, tm.mails(t, time.Minute), maxMail)
	contains(t, "text", m.Text, "eins")
	if s := state(); s != "sent 2" {
		t.Errorf("after the retry: %s", s)
	}
	tm.noMail(t, 24*time.Hour)

	// The server says no for good: given up at once, the text is not kept.
	comment("zwei")
	tm.srv.RefuseRecipients(550)
	tm.noMail(t, 16*time.Minute)
	if s := state(); s != "failed 1" {
		t.Errorf("after a refusal: %s", s)
	}
	tm.srv.RefuseRecipients(0)
	tm.noMail(t, 48*time.Hour)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM mail_outbox WHERE message IS NOT NULL`); n != 0 {
		t.Errorf("%d finished mails still hold their text", n)
	}

	// The server is gone for a day: tried with growing pauses, then given up; the app works throughout.
	comment("drei")
	tm.srv.Close()
	tm.noMail(t, 16*time.Minute)
	attempts := 1
	for i := 0; i < 200 && strings.HasPrefix(state(), "queued"); i++ {
		tm.forward(10 * time.Minute)
		tm.tick()
		olga.get(path).ok(t, 200, nil)
		max.get("/me/settings").ok(t, 200, nil)
	}
	if s := state(); s != "failed 8" {
		t.Errorf("after a day without a server: %s (attempts so far %d)", s, attempts)
	}
	if got := max.kinds(t); len(got) != 3 {
		t.Errorf("the notifications in the app: %v", got)
	}
}

// A restart loses nothing and repeats nothing: the queue's state is in the database.
func TestMailAcrossRestarts(t *testing.T) {
	tm := newMailTeam(t)
	olga, max := tm.owner, tm.member
	a := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID, Title: "Fliesen", AssigneeID: max.ID})
	path := fmt.Sprintf("/tasks/%d", a)
	restart := func() {
		svc := mail.New(tm.cfg, tm.store, slog.New(slog.NewTextHandler(io.Discard, nil)))
		svc.SetSender(&mail.SMTP{Host: tm.srv.Host, Port: tm.srv.Port, Timeout: 2 * time.Second})
		svc.SetClock(tm.now)
		tm.api.mail = svc
	}

	// In the middle of a window.
	olga.post(path+"/comments", map[string]any{"body": "vor dem Neustart"}).ok(t, 201, nil)
	tm.noMail(t, 10*time.Minute)
	restart()
	olga.post(path+"/comments", map[string]any{"body": "nach dem Neustart"}).ok(t, 201, nil)
	tm.noMail(t, 4*time.Minute)
	m := one(t, tm.mails(t, 2*time.Minute), maxMail)
	contains(t, "text", m.Text, "vor dem Neustart", "nach dem Neustart")
	restart()
	tm.noMail(t, time.Hour)

	// Between closing the window and delivering: the server did not answer, then the process died.
	olga.post(path+"/comments", map[string]any{"body": "unterwegs"}).ok(t, 201, nil)
	tm.srv.Silent(true)
	tm.noMail(t, 16*time.Minute)
	tm.srv.Silent(false)
	restart()
	m = one(t, tm.mails(t, 2*time.Minute), maxMail)
	contains(t, "text", m.Text, "unterwegs")
	id := m.Header.Get("Message-Id")
	restart()
	tm.noMail(t, 24*time.Hour)

	// The worst moment: the server took the message, and the process died before noting it. The
	// message goes out again, as the very same message.
	dbtest.Exec(t, tm.db, `UPDATE mail_outbox SET state = 'queued', next_attempt_at = created_at, message = ?
		WHERE id = (SELECT max(id) FROM mail_outbox)`, "Message-ID: "+id+"\r\nSubject: x\r\n\r\nx\r\n")
	restart()
	tm.tick()
	again := tm.srv.Take()
	if len(again) != 1 || !strings.Contains(string(again[0].Data), id) {
		t.Errorf("after the crash: %d messages", len(again))
	}
	tm.noMail(t, 24*time.Hour)
}

func TestUnsubscribe(t *testing.T) {
	tm := newMailTeam(t)
	olga, max := tm.owner, tm.member
	a := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID, Title: "Fliesen", AssigneeID: max.ID})
	path := fmt.Sprintf("/tasks/%d", a)
	olga.post(path+"/comments", map[string]any{"body": "hallo"}).ok(t, 201, nil)
	m := one(t, tm.mails(t, 16*time.Minute), maxMail)
	link := strings.Trim(m.Header.Get("List-Unsubscribe"), "<>")
	u, err := url.Parse(link)
	if err != nil || u.Path != "/api/v1/mail/unsubscribe" {
		t.Fatalf("link %q: %v", link, err)
	}
	target := u.Path + "?" + u.RawQuery
	token := u.Query().Get("token")
	contains(t, "text", m.Text, link)
	contains(t, "html", m.HTML, strings.ReplaceAll(link, "&", "&amp;"))

	// The link carries nothing of a session, and nothing but the token.
	if len(u.Query()) != 1 || strings.Contains(link, max.token) {
		t.Errorf("link %q", link)
	}
	nobody := tm.anonymous()
	settings := func() settingsJSON {
		var s settingsJSON
		max.get("/me/settings").ok(t, 200, &s)
		return s
	}
	noOrigin := map[string]string{"Origin": "", "Content-Type": "application/x-www-form-urlencoded"}

	// Looking changes nothing (mail scanners follow links): a page with a button.
	page := nobody.request("GET", target, nil, map[string]string{"Accept": "text/html"})
	page.ok(t, 200, nil)
	contains(t, "page", page.Body.String(), "Abbestellen", `method="post"`, `lang="de"`, `href="http://bee.test/settings#notifications"`)
	if page.Header().Get("Referrer-Policy") != "no-referrer" || page.Header().Get("Cache-Control") != "no-store" || page.Header().Get("Set-Cookie") != "" {
		t.Errorf("headers: %v", page.Header())
	}
	if !settings().EmailKinds["commented"] {
		t.Fatal("GET unsubscribed")
	}

	// A token that is not ours does nothing, whoever sends it.
	for _, bad := range []string{"", "x", token[:len(token)-2], strings.Replace(token, fmt.Sprintf("v1.%d.", max.ID), fmt.Sprintf("v1.%d.", olga.ID), 1),
		strings.Replace(token, ".bundle.", ".digest.", 1)} {
		nobody.request("POST", "/api/v1/mail/unsubscribe?token="+url.QueryEscape(bad), "List-Unsubscribe=One-Click", noOrigin).fail(t, 404, "not_found")
		olga.request("POST", "/api/v1/mail/unsubscribe?token="+url.QueryEscape(bad), nil, nil).fail(t, 404, "not_found")
	}
	if s := settings(); !s.EmailKinds["commented"] || !s.EmailEnabled {
		t.Fatalf("a bad token changed something: %+v", s)
	}
	// Other methods and other addresses under /api/ keep their rules.
	nobody.request("PUT", target, nil, noOrigin).fail(t, 403, "forbidden")
	nobody.request("POST", "/api/v1/mail/unsubscribe/x?token="+token, nil, noOrigin).fail(t, 403, "forbidden")
	nobody.request("POST", "/me/settings/test-mail", nil, noOrigin).fail(t, 403, "forbidden")

	// One click, as a mail program does it: no cookie, no origin. Olga being signed in elsewhere
	// does not make it hers.
	max.patch("/me/settings", map[string]any{"digest": "weekly", "email_delay_minutes": 60}).ok(t, 200, nil)
	olga.request("POST", target, "List-Unsubscribe=One-Click", noOrigin).ok(t, 200, nil)
	s := settings()
	for kind, on := range s.EmailKinds {
		if on {
			t.Errorf("%s still goes by mail", kind)
		}
	}
	if !s.EmailEnabled || s.Digest != "weekly" || s.EmailDelayMinutes != 60 {
		t.Errorf("unsubscribing changed more than the kind of mail: %+v", s)
	}
	var o settingsJSON
	olga.get("/me/settings").ok(t, 200, &o)
	if !o.EmailKinds["commented"] {
		t.Error("Olga was unsubscribed by Max's link")
	}
	nobody.request("POST", target, nil, noOrigin).ok(t, 200, nil) // twice is fine
	done := nobody.request("POST", target, nil, map[string]string{"Origin": "", "Accept": "text/html"})
	done.ok(t, 200, nil)
	contains(t, "page", done.Body.String(), "Erledigt")

	// No more bundles; the app still shows everything.
	olga.post(path+"/comments", map[string]any{"body": "noch da?"}).ok(t, 201, nil)
	tm.noMail(t, 2*time.Hour)
	if got := max.kinds(t); len(got) != 2 {
		t.Errorf("in the app: %v", got)
	}
}

func TestTestMail(t *testing.T) {
	tm := newMailTeam(t)
	max := tm.member
	var s settingsJSON
	max.get("/me/settings").ok(t, 200, &s)
	if s.MailAvailable == nil || !*s.MailAvailable {
		t.Errorf("mail_available: %+v", s)
	}
	max.patch("/me/settings", map[string]any{"locale": "en"}).ok(t, 200, nil)
	max.post("/me/settings/test-mail", nil).ok(t, 204, nil)
	got := tm.srv.Take()
	if len(got) != 1 || got[0].To[0] != maxMail {
		t.Fatalf("got %+v", got)
	}
	m := got[0].Parse(t)
	if m.Subject != "Test mail from BeeProject" || m.Header.Get("List-Unsubscribe") != "" {
		t.Errorf("subject %q, headers %v", m.Subject, m.Header)
	}
	contains(t, "text", m.Text, "Hello Max,", "Notification settings: http://bee.test/settings#notifications\n")
	contains(t, "html", m.HTML, `lang="en"`)

	// Not again right away; and a server that is down is said so, without its details.
	max.post("/me/settings/test-mail", nil).fail(t, 429, "conflict")
	tm.srv.Close()
	var logged bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logged, nil))
	def, own := slog.Default(), tm.api.log
	slog.SetDefault(log) // httpx logs there
	tm.api.log = log
	e := tm.owner.post("/me/settings/test-mail", nil).fail(t, 502, "mail_failed")
	slog.SetDefault(def)
	tm.api.log = own
	// One error, the request; and one warning that says why.
	if out := logged.String(); strings.Count(out, "level=ERROR") != 1 || strings.Count(out, "level=WARN") != 1 ||
		!strings.Contains(out, "mail: test mail failed") || !strings.Contains(out, tm.srv.Host) {
		t.Errorf("logged:\n%s", out)
	}
	if strings.Contains(e.Message, "127.0.0.1") {
		t.Errorf("message %q", e.Message)
	}
	tm.api.mail.SetSender(nil)
	tm.viewer.post("/me/settings/test-mail", nil).fail(t, 409, "conflict")
}

func TestSummary(t *testing.T) {
	tm := newMailTeam(t)
	olga, max, vera := tm.owner, tm.member, tm.viewer
	// The day of the summary, which is due an hour from now: between 23:00 and midnight that is tomorrow.
	day := func(n int) string { return tm.now().UTC().Add(time.Hour).AddDate(0, 0, n).Format("2006-01-02") }
	dbtest.Exec(t, tm.db, `UPDATE projects SET name = 'Umbau Dachgeschoss', target_date = ? WHERE id = ?`, day(12), tm.p.ID)
	task := func(spec dbtest.TaskSpec) int64 {
		spec.ProjectID = tm.p.ID
		return dbtest.Task(t, tm.db, spec)
	}
	stairs := task(dbtest.TaskSpec{Title: "Gästezimmer", StatusID: tm.p.InProgress, AssigneeID: max.ID})
	task(dbtest.TaskSpec{Title: "Vorhänge montieren", ParentID: stairs, StatusID: tm.p.Ready, DueDate: day(-2)}) // counts as Max's: the parent is his
	urgent := task(dbtest.TaskSpec{Title: "Wasser abstellen", StatusID: tm.p.Ready, AssigneeID: max.ID, Priority: dbtest.Prio(3)})
	screed := task(dbtest.TaskSpec{Title: "Estrich", StatusID: tm.p.Ready, AssigneeID: olga.ID})
	tiles := task(dbtest.TaskSpec{Title: "Fliesen legen", StatusID: tm.p.Ready, AssigneeID: max.ID, DueDate: day(1)})
	dbtest.Dependency(t, tm.db, tiles, screed)
	task(dbtest.TaskSpec{Title: "Lampen aussuchen", StatusID: tm.p.Ready})                                // nobody's
	task(dbtest.TaskSpec{Title: "Idee: Sauna", StatusID: tm.p.Idea, AssigneeID: max.ID, DueDate: day(0)}) // backlog, but due
	task(dbtest.TaskSpec{Title: "Fertig", StatusID: tm.p.Done, AssigneeID: max.ID, DueDate: day(-5)})     // done: not due
	task(dbtest.TaskSpec{Title: "Später", StatusID: tm.p.Ready, AssigneeID: max.ID, DueDate: day(30)})    // next, not due soon
	dbtest.Exec(t, tm.db, `INSERT INTO shopping_items (task_id, name, position, created_by, created_at, updated_at) VALUES (?, 'Fliesenkleber', 1, ?, ?, ?)`,
		tiles, olga.ID, dbtest.Now(), dbtest.Now())
	dbtest.Exec(t, tm.db, `INSERT INTO decisions (task_id, question, created_by, created_at, updated_at) VALUES (?, 'Welche Fliesen?', ?, ?, ?)`,
		tiles, olga.ID, dbtest.Now(), dbtest.Now())
	_ = urgent

	// Max wants a daily summary an hour from now. Choosing a time never sends one at once.
	clock := func(d time.Duration) string { return tm.now().UTC().Add(d).Format("15:04") }
	max.patch("/me/settings", map[string]any{"timezone": "UTC", "locale": "de", "digest": "daily", "digest_time": clock(time.Hour)}).ok(t, 200, nil)
	vera.patch("/me/settings", map[string]any{"timezone": "UTC", "digest": "daily", "digest_time": clock(time.Hour)}).ok(t, 200, nil)
	max.patch("/me/settings", map[string]any{"digest_time": clock(-time.Hour)}).ok(t, 200, nil) // an hour ago: tomorrow, then
	tm.noMail(t, time.Minute)
	max.patch("/me/settings", map[string]any{"digest_time": clock(time.Hour)}).ok(t, 200, nil)
	tm.noMail(t, 58*time.Minute)

	// Something happens on a task Max watches; he reads it in the app, and it is in the summary all the same.
	max.put(fmt.Sprintf("/tasks/%d/watch", stairs), nil).ok(t, 200, nil) // the fixture assigned it without the API
	olga.patch(fmt.Sprintf("/tasks/%d", stairs), map[string]any{"priority": "high"}).ok(t, 200, nil)
	olga.post(fmt.Sprintf("/tasks/%d/comments", stairs), map[string]any{"body": "wird Zeit"}).ok(t, 201, nil)
	max.post("/notifications/read-all", nil).ok(t, 204, nil)

	var preview struct {
		Empty               bool
		Subject, Text, HTML string
	}
	max.get("/me/settings/summary-preview?digest=daily").ok(t, 200, &preview)

	got := tm.mails(t, 3*time.Minute)
	if len(got) != 1 {
		t.Fatalf("summaries to %d people, want 1", len(got))
	}
	m := one(t, got, maxMail)
	if m.Subject != "Heute in BeeProject: 3 nächste Aufgaben, 3 fällig, 1 wartet" {
		t.Errorf("subject %q", m.Subject)
	}
	if preview.Empty || preview.Subject != m.Subject || !strings.Contains(preview.HTML, "Wasser abstellen") || !strings.Contains(preview.Text, "Wasser abstellen") {
		t.Errorf("preview: %q", preview.Subject)
	}
	contains(t, "text", m.Text,
		"Hallo Max,", "das steht heute an:", "UMBAU DACHGESCHOSS", "Noch 12 Tage bis zum",
		"Als Nächstes\n  • Wasser abstellen\n", // urgent first, as in the todo view
		"  • Gästezimmer: Vorhänge montieren\n    Seit 2 Tagen überfällig\n    http://bee.test/t/BEE-2",
		"  • Später\n    http://bee.test/t/",
		"Fällig\n  • Idee: Sauna\n    Heute fällig",
		"Wartet\n  • Fliesen legen\n    Wartet auf „Estrich“",
		"1 Aufgabe, die als Nächstes dran wäre, ist noch niemandem zugewiesen",
		"1 Artikel zu kaufen\n    http://bee.test/p/BEE/shopping", "1 offene Entscheidung\n    http://bee.test/p/BEE/decisions",
		"Zur Aufgabenliste: http://bee.test/p/BEE/todo",
		"NEU SEIT DER LETZTEN ZUSAMMENFASSUNG", "  • Gästezimmer\n    2 Neuigkeiten",
		"Einstellungen für Benachrichtigungen: http://bee.test/settings#notifications\n",
		"Zusammenfassung abbestellen: http://bee.test/api/v1/mail/unsubscribe?token=")
	lacks(t, "text", m.Text, "Fertig", "Lampen", "Estrich (", "@example.test")
	contains(t, "html", m.HTML, "Als Nächstes", "Gästezimmer: </span>Vorhänge montieren", `href="http://bee.test/p/BEE/todo"`, "Seit 2 Tagen überfällig",
		`href="http://bee.test/settings#notifications"`)
	if strings.Index(m.Text, "Wasser abstellen") > strings.Index(m.Text, "Vorhänge montieren") {
		t.Error("not in the order of the todo view")
	}
	// Vera has nothing to do and nothing new: no mail, and that is remembered too.
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM mail_outbox WHERE user_id = ? AND kind = 'digest' AND state = 'skipped'`, vera.ID); n != 1 {
		t.Errorf("Vera's empty summary: %d rows", n)
	}

	// Once per day, also across a restart and after hours.
	tm.noMail(t, time.Minute)
	tm.noMail(t, 10*time.Hour)
	// The next day: again, and the news of yesterday are not news any more.
	m = one(t, tm.mails(t, 14*time.Hour), maxMail)
	lacks(t, "text", m.Text, "NEU SEIT", "Neuigkeiten")
	contains(t, "text", m.Text, "Seit 3 Tagen überfällig", "Noch 11 Tage")

	// The server was down at the time: the summary comes late the same day, but not days later.
	tm.api.mail.SetSender(nil)
	tm.forward(26 * time.Hour) // a day without mail: decided as "nothing", like every day without a server
	tm.tick()
	tm.api.mail.SetSender(&mail.SMTP{Host: tm.srv.Host, Port: tm.srv.Port, Timeout: 2 * time.Second})
	tm.noMail(t, time.Minute)
	one(t, tm.mails(t, 24*time.Hour), maxMail)

	// The unsubscribe link of a summary ends the summary and nothing else.
	link := strings.Trim(m.Header.Get("List-Unsubscribe"), "<>")
	tm.anonymous().request("POST", strings.TrimPrefix(link, "http://bee.test"), nil, map[string]string{"Origin": ""}).ok(t, 200, nil)
	var s settingsJSON
	max.get("/me/settings").ok(t, 200, &s)
	if s.Digest != "off" || !s.EmailKinds["commented"] || !s.EmailEnabled {
		t.Errorf("after unsubscribing from the summary: %+v", s)
	}
	tm.noMail(t, 48*time.Hour)

	// Weekly, in English, with the master switch off: nothing; on again: one a week.
	max.patch("/me/settings", map[string]any{"locale": "en", "digest": "weekly", "digest_time": clock(time.Hour),
		"digest_weekday": isoDay(tm.now().UTC().Add(time.Hour)), "email_enabled": false}).ok(t, 200, nil)
	tm.noMail(t, 2*time.Hour)
	max.patch("/me/settings", map[string]any{"email_enabled": true}).ok(t, 200, nil)
	tm.noMail(t, 6*24*time.Hour)
	m = one(t, tm.mails(t, 24*time.Hour), maxMail)
	if !strings.HasPrefix(m.Subject, "Your week in BeeProject: 3 next tasks") {
		t.Errorf("subject %q", m.Subject)
	}
	contains(t, "text", m.Text, "Hello Max,", "Next\n", "Waiting\n  • Fliesen legen\n    Waits for “Estrich”", "days overdue", "Unsubscribe from the summary",
		"Notification settings: http://bee.test/settings#notifications\n")
	contains(t, "html", m.HTML, `lang="en"`, `href="http://bee.test/settings#notifications"`)
	tm.noMail(t, 6*24*time.Hour)
}

func isoDay(t time.Time) int {
	if d := int(t.Weekday()); d != 0 {
		return d
	}
	return 7
}
