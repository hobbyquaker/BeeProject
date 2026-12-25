package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/auth"
	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

type calendarAnswer struct {
	Feed *store.CalendarFeed
	URL  string
}

// subscribe makes a link and returns its path in the form that testClient takes literally.
func subscribe(t *testing.T, c *testClient) string {
	t.Helper()
	var got calendarAnswer
	c.post("/me/calendar", nil).ok(t, 201, &got)
	path, ok := strings.CutPrefix(got.URL, testBaseURL)
	if !ok || !strings.HasPrefix(path, "/calendar/") || !strings.HasSuffix(path, ".ics") {
		t.Fatalf("url = %q", got.URL)
	}
	if got.Feed == nil || got.Feed.AllTasks || !got.Feed.Appointments || !got.Feed.TargetDates || got.Feed.LastUsedAt != nil {
		t.Fatalf("feed = %+v", got.Feed)
	}
	return "/" + path
}

type calendarEvent struct{ start, end, summary, description, url, uid, status string }

// fetch reads a feed without a session.
func fetch(t *testing.T, env *testEnv, path string) []calendarEvent {
	t.Helper()
	r := env.anonymous().get(path)
	if r.Code != 200 {
		t.Fatalf("GET feed: %d %s", r.Code, r.Body)
	}
	text := strings.ReplaceAll(r.Body.String(), "\r\n ", "")
	unescape := strings.NewReplacer(`\\`, `\`, `\,`, ",", `\;`, ";", `\n`, "\n")
	var list []calendarEvent
	for _, part := range strings.Split(text, "BEGIN:VEVENT\r\n")[1:] {
		p := map[string]string{}
		for _, line := range strings.Split(part, "\r\n") {
			name, value, _ := strings.Cut(line, ":")
			p[name] = unescape.Replace(value)
		}
		list = append(list, calendarEvent{p["DTSTART;VALUE=DATE"], p["DTEND;VALUE=DATE"], p["SUMMARY"], p["DESCRIPTION"], p["URL"], p["UID"], p["STATUS"]})
	}
	return list
}

func summaries(t *testing.T, env *testEnv, path string) []string {
	t.Helper()
	names := []string{}
	for _, e := range fetch(t, env, path) {
		names = append(names, e.summary)
	}
	return names
}

func wantSummaries(t *testing.T, env *testEnv, path string, want ...string) {
	t.Helper()
	got, want := summaries(t, env, path), slices.Clone(want)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("events %q\nwant   %q", got, want)
	}
}

func TestCalendarSettings(t *testing.T) {
	env := newTestEnv(t)
	olga, max := env.user("Olga"), env.user("Max")
	env.anonymous().get("/me/calendar").fail(t, 401, "unauthorized")
	env.anonymous().post("/me/calendar", nil).fail(t, 401, "unauthorized")
	olga.request("POST", "/me/calendar", nil, map[string]string{"Origin": "https://elsewhere.example"}).fail(t, 403, "forbidden")

	var got calendarAnswer
	olga.get("/me/calendar").ok(t, 200, &got)
	if got.Feed != nil || got.URL != "" {
		t.Fatalf("before: %+v", got)
	}
	olga.patch("/me/calendar", map[string]any{"all_tasks": true}).fail(t, 404, "not_found")

	first := subscribe(t, olga)
	token := strings.TrimSuffix(strings.TrimPrefix(first, "//calendar/"), ".ics")
	if len(token) != 43 {
		t.Errorf("the token has %d characters, want 43 (256 bits)", len(token))
	}
	// The link is told once: nothing that is stored or read later has it.
	r := olga.get("/me/calendar").ok(t, 200, &got)
	if strings.Contains(r.Body.String(), token) || got.URL != "" {
		t.Error("the link is told again")
	}
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM calendar_feeds WHERE instr(token_hash, ?) OR length(token_hash) <> 64`, token); n != 0 {
		t.Error("the token is stored")
	}

	olga.patch("/me/calendar", map[string]any{"all_tasks": nil}).fail(t, 422, "validation")
	olga.patch("/me/calendar", map[string]any{"all_tasks": true, "appointments": false}).ok(t, 200, &got)
	if !got.Feed.AllTasks || got.Feed.Appointments || !got.Feed.TargetDates {
		t.Errorf("after the patch: %+v", got.Feed)
	}
	fetch(t, env, first)
	olga.get("/me/calendar").ok(t, 200, &got)
	if got.Feed.LastUsedAt == nil {
		t.Error("the fetch was not noted")
	}

	// A new link replaces the old one and keeps what was chosen.
	var second calendarAnswer
	olga.post("/me/calendar", nil).ok(t, 201, &second)
	if !second.Feed.AllTasks || second.Feed.Appointments || second.Feed.LastUsedAt != nil {
		t.Errorf("the new link: %+v", second.Feed)
	}
	if code := env.anonymous().get(first).Code; code != 404 {
		t.Errorf("the replaced link answers %d", code)
	}
	path := "/" + strings.TrimPrefix(second.URL, testBaseURL)
	fetch(t, env, path)

	// Somebody else has nothing to do with it.
	max.get("/me/calendar").ok(t, 200, &got)
	if got.Feed != nil {
		t.Errorf("Max sees %+v", got.Feed)
	}
	max.delete("/me/calendar").ok(t, 204, nil)
	fetch(t, env, path)

	olga.delete("/me/calendar").ok(t, 204, nil)
	olga.delete("/me/calendar").ok(t, 204, nil)
	if code := env.anonymous().get(path).Code; code != 404 {
		t.Errorf("the ended link answers %d", code)
	}
}

func TestCalendarContents(t *testing.T) {
	env := newTestEnv(t)
	olga, max := env.user("Olga"), env.user("Max")
	bad := dbtest.Project(t, env.db, "BAD", olga.ID)
	dbtest.Member(t, env.db, bad.ID, max.ID, "member")
	dbtest.Exec(t, env.db, `UPDATE projects SET name = 'Bad, neu', target_date = '2027-06-12' WHERE id = ?`, bad.ID)
	other := dbtest.Project(t, env.db, "GEH", max.ID) // Olga is not in it
	dbtest.Exec(t, env.db, `UPDATE projects SET target_date = '2027-07-01' WHERE id = ?`, other.ID)
	dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: other.ID, Title: "Geheim", DueDate: "2027-01-01"})
	dbtest.Exec(t, env.db, `INSERT INTO user_settings (user_id, locale, timezone, updated_at) VALUES (?, 'de', 'Pacific/Auckland', ?)`, olga.ID, dbtest.Now())

	task := func(title, due string, parent int64, who ...int64) int64 {
		return dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: bad.ID, Title: title, DueDate: due, ParentID: parent, AssigneeIDs: who})
	}
	tiles := task("Fliesen", "2027-02-28", 0, olga.ID)
	task("Verfugen; dicht", "2027-03-02", tiles)
	task("Wer mag", "2027-03-03", 0)
	of := task("Von Max", "2027-03-04", 0, max.ID)
	task("Teil", "2027-03-05", of) // nobody's, but its parent is Max's
	task("Zu zweit", "2027-03-06", 0, max.ID, olga.ID)
	task("Ohne Datum", "", 0, olga.ID)

	path := subscribe(t, olga)
	mine := []string{"Fliesen", "Fliesen: Verfugen; dicht", "Wer mag", "Zu zweit", "Bad, neu (Zieltermin)"}
	wantSummaries(t, env, path, mine...)
	events := fetch(t, env, path)
	// The day is the day, also for somebody in New Zealand; the end is the day after.
	want := calendarEvent{start: "20270302", end: "20270303", summary: "Fliesen: Verfugen; dicht",
		description: "Projekt: Bad, neu\n" + testBaseURL + "/t/BAD-2", url: testBaseURL + "/t/BAD-2", uid: events[1].uid, status: "CONFIRMED"}
	if events[1] != want {
		t.Errorf("got  %+v\nwant %+v", events[1], want)
	}
	target := events[len(events)-1]
	if target.start != "20270612" || target.end != "20270613" || target.url != testBaseURL+"/p/BAD" || !strings.HasPrefix(target.description, "Zieltermin des Projekts") {
		t.Errorf("target: %+v", target)
	}

	olga.patch("/me/calendar", map[string]any{"all_tasks": true}).ok(t, 200, nil)
	wantSummaries(t, env, path, append([]string{"Von Max", "Von Max: Teil"}, mine...)...)
	olga.patch("/me/calendar", map[string]any{"all_tasks": false, "target_dates": false}).ok(t, 200, nil)
	mine = mine[:4]
	wantSummaries(t, env, path, mine...)

	// A task that moves keeps its identifier; one that is done leaves.
	olga.patch(taskPath(tiles), map[string]any{"title": "Fliesen legen", "due_date": "2027-02-20"}).ok(t, 200, nil)
	moved := fetch(t, env, path)
	if moved[0].uid != events[0].uid || moved[0].start != "20270220" || moved[1].summary != "Fliesen legen: Verfugen; dicht" {
		t.Errorf("after the move: %+v", moved)
	}
	dbtest.Exec(t, env.db, `UPDATE tasks SET status_id = (SELECT id FROM statuses WHERE project_id = ? AND category = 'done') WHERE title IN ('Fliesen legen', 'Verfugen; dicht')`, bad.ID)
	wantSummaries(t, env, path, "Wer mag", "Zu zweit")

	// An archived project is out of the way, and what one may see is asked for each time.
	dbtest.Exec(t, env.db, `UPDATE projects SET archived = 1 WHERE id = ?`, bad.ID)
	wantSummaries(t, env, path)
	if body := env.anonymous().get(path).Body.String(); !strings.Contains(body, "BEGIN:VTIMEZONE") {
		t.Errorf("an empty calendar needs a component: %s", body)
	}
	dbtest.Exec(t, env.db, `UPDATE projects SET archived = 0 WHERE id = ?`, bad.ID)
	wantSummaries(t, env, path, "Wer mag", "Zu zweit")
	dbtest.Exec(t, env.db, `DELETE FROM project_members WHERE project_id = ? AND user_id = ?`, bad.ID, olga.ID)
	wantSummaries(t, env, path)
	dbtest.Member(t, env.db, other.ID, olga.ID, "viewer")
	wantSummaries(t, env, path, "Geheim")
}

func TestCalendarNotNeeded(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BAD", olga.ID)
	host := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: "Boden"})
	vinyl := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: "Vinyl holen", DueDate: "2027-01-05"})
	addCommission(t, olga, vinyl, map[string]any{"title": "Beratung", "state": "quoted", "appointment_start": "2027-01-04"})
	addCommission(t, olga, vinyl, map[string]any{"title": "Lieferung", "state": "commissioned", "appointment_start": "2027-01-04"})
	var d store.Decision
	olga.post(taskPath(host, "/decisions"), map[string]any{"question": "Was?", "options": []map[string]any{{"title": "Vinyl"}, {"title": "Fliesen"}}}).ok(t, 201, &d)
	dependOn(t, olga, vinyl, d, 0)
	path := subscribe(t, olga)
	wantSummaries(t, env, path, "Vinyl holen", "Beratung (not booked yet)", "Lieferung")
	olga.post("/decisions/"+itoa(d.ID)+"/decide", map[string]any{"option_id": d.Options[1].ID}).ok(t, 200, nil)
	wantSummaries(t, env, path, "Lieferung") // ordered: they come unless somebody calls it off
	olga.post("/decisions/"+itoa(d.ID)+"/reopen", nil).ok(t, 200, nil)
	wantSummaries(t, env, path, "Vinyl holen", "Beratung (not booked yet)", "Lieferung")
}

func TestCalendarAppointments(t *testing.T) {
	env := newTestEnv(t)
	olga, max := env.user("Olga"), env.user("Max")
	p := dbtest.Project(t, env.db, "FEI", olga.ID)
	dbtest.Member(t, env.db, p.ID, max.ID, "member")
	parent := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: "Feier"})
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: "Raum", ParentID: parent, AssigneeIDs: []int64{max.ID}})
	var barn store.Contractor
	olga.post("/contractors", map[string]any{"name": "Weingut Rebental", "phone": "+49 30 5550100"}).ok(t, 201, &barn)
	booked := addCommission(t, olga, task, map[string]any{"title": "Scheune", "contractor_id": barn.ID, "state": "commissioned",
		"appointment_start": "2027-06-11", "appointment_end": "2027-06-13", "note": "Schlüssel unter dem Topf"})
	addCommission(t, olga, task, map[string]any{"state": "requested", "contractor_id": barn.ID, "appointment_start": "2027-03-01"})
	addCommission(t, olga, task, map[string]any{"title": "Abgesagt", "state": "rejected", "appointment_start": "2027-03-01"})
	addCommission(t, olga, task, map[string]any{"title": "Ohne Termin", "state": "commissioned"})
	addCommission(t, olga, task, map[string]any{"title": "Früher fertig", "state": "done", "appointment_start": "2099-03-01"})
	addCommission(t, olga, task, map[string]any{"title": "War schon", "state": "done", "appointment_start": "2025-03-01"})

	// Max has the task; the appointment concerns Olga as well.
	path := subscribe(t, olga)
	wantSummaries(t, env, path, "War schon", "Weingut Rebental: Scheune", "Weingut Rebental: Feier: Raum (not booked yet)")
	events := fetch(t, env, path)
	got := events[2]
	want := calendarEvent{start: "20270611", end: "20270614", summary: "Weingut Rebental: Scheune", uid: got.uid, status: "CONFIRMED",
		description: "Task: Feier: Raum\nProject: " + projectName(t, env, p.ID) + "\n" + testBaseURL + "/t/FEI-2", url: testBaseURL + "/t/FEI-2"}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if events[1].status != "TENTATIVE" {
		t.Errorf("not ordered yet: %+v", events[1])
	}
	olga.patch(commissionPath(booked.ID), map[string]any{"state": "rejected"}).ok(t, 200, nil)
	wantSummaries(t, env, path, "War schon", "Weingut Rebental: Feier: Raum (not booked yet)")
	olga.patch("/me/calendar", map[string]any{"appointments": false}).ok(t, 200, nil)
	wantSummaries(t, env, path)
}

// An appointment with a time is shown at that time on the clock of the calendar's owner.
func TestCalendarAppointmentTimes(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BAD", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: "Bad"})
	dbtest.Exec(t, env.db, `INSERT INTO user_settings (user_id, locale, timezone, updated_at) VALUES (?, 'de', 'Europe/Berlin', ?)`, olga.ID, dbtest.Now())
	path := subscribe(t, olga)
	add := func(title, start, end, from, to string) {
		in := map[string]any{"title": title, "state": "commissioned", "appointment_start": start}
		for k, v := range map[string]string{"appointment_end": end, "appointment_start_time": from, "appointment_end_time": to} {
			if v != "" {
				in[k] = v
			}
		}
		addCommission(t, olga, task, in)
	}
	add("Nachmittag", "2027-01-12", "", "14:00", "")
	add("Vormittag", "2027-01-12", "2027-01-12", "08:00", "12:00")
	add("Ganztags", "2027-01-12", "", "", "")
	add("Sommer", "2027-07-01", "", "00:30", "")
	add("Woche", "2027-08-02", "2027-08-06", "08:00", "")
	add("Feier", "2027-08-07", "2027-08-08", "18:00", "02:00")
	add("Umstellung", "2027-10-31", "", "02:15", "02:45")
	add("Lücke", "2027-03-28", "", "02:15", "02:45")

	body := strings.ReplaceAll(env.anonymous().get(path).Body.String(), "\r\n ", "")
	var got []string
	for _, part := range strings.Split(body, "BEGIN:VEVENT\r\n")[1:] {
		line := ""
		for _, l := range strings.Split(part, "\r\n") {
			for _, name := range []string{"DTSTART", "DTEND", "SUMMARY"} {
				if rest, ok := strings.CutPrefix(l, name); ok {
					line += strings.TrimPrefix(rest, ":") + " "
				}
			}
		}
		got = append(got, strings.TrimSpace(line))
	}
	want := []string{
		";VALUE=DATE:20270112 ;VALUE=DATE:20270113 Ganztags", // the whole day first
		"20270112T070000Z 20270112T110000Z Vormittag",
		"20270112T130000Z 20270112T140000Z Nachmittag", // nobody said how long: an hour
		"20270328T011500Z 20270328T014500Z Lücke",      // there is no 02:15 in that night
		"20270630T223000Z 20270630T233000Z Sommer",
		";VALUE=DATE:20270802 ;VALUE=DATE:20270807 Woche (ab 08:00 Uhr)", // until when is not known
		"20270807T160000Z 20270808T000000Z Feier",
		"20271031T011500Z 20271031T014500Z Umstellung", // 02:15 comes twice; either will do
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func projectName(t *testing.T, env *testEnv, id int64) (name string) {
	t.Helper()
	if err := env.db.QueryRow(`SELECT name FROM projects WHERE id = ?`, id).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

// The answers for a token that never was one, one that was replaced, one that was ended, one whose
// owner is gone and something that is no token at all are the same, byte for byte.
func TestCalendarTellsNothingAboutTokens(t *testing.T) {
	env := newTestEnv(t)
	olga, max, pia := env.user("Olga"), env.user("Max"), env.user("Pia")
	replaced, ended, orphaned := subscribe(t, olga), subscribe(t, max), subscribe(t, pia)
	subscribe(t, olga)
	max.delete("/me/calendar").ok(t, 204, nil)
	dbtest.Exec(t, env.db, `DELETE FROM users WHERE id = ?`, pia.ID)
	unknown := "//calendar/" + strings.Repeat("A", 43) + ".ics"
	want := env.anonymous().get(unknown)
	want.fail(t, 404, "not_found")
	for name, path := range map[string]string{"replaced": replaced, "ended": ended, "orphaned": orphaned, "malformed": "//calendar/x.ics",
		"no suffix": strings.TrimSuffix(replaced, ".ics"), "session token": "//calendar/" + olga.token + ".ics"} {
		got := env.anonymous().get(path)
		if got.Code != want.Code || got.Body.String() != want.Body.String() || !reflect.DeepEqual(got.Header(), want.Header()) {
			t.Errorf("%s: %d %v %s\nunknown: %d %v %s", name, got.Code, got.Header(), got.Body, want.Code, want.Header(), want.Body)
		}
	}
	// Being signed in changes nothing, and a feed's token opens nothing else.
	if got := olga.get(replaced); got.Code != 404 {
		t.Errorf("replaced link with a session: %d", got.Code)
	}
	live := strings.TrimSuffix(strings.TrimPrefix(subscribe(t, olga), "//calendar/"), ".ics")
	(&testClient{env: env, token: live}).get("/me").fail(t, 401, "unauthorized")
}

// The limit counts per link, and in the same way whether the link exists or not.
func TestCalendarLimit(t *testing.T) {
	env := newTestEnv(t)
	olga, max := env.user("Olga"), env.user("Max")
	live, other := subscribe(t, olga), subscribe(t, max)
	until := func(path string) (n int, last *testResponse) {
		for n = 1; n < 500; n++ {
			if last = env.anonymous().get(path); last.Code == 429 {
				return n, last
			}
		}
		t.Fatal("no limit")
		return
	}
	n, limited := until(live)
	m, unknown := until("//calendar/" + strings.Repeat("A", 43) + ".ics")
	if n < calendarBurst || m < calendarBurst {
		t.Errorf("limited after %d and %d requests", n, m)
	}
	if limited.Body.String() != unknown.Body.String() || !reflect.DeepEqual(limited.Header(), unknown.Header()) {
		t.Error("the limit tells whether the link exists")
	}
	if limited.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	fetch(t, env, other)

	var l calendarLimit
	now := time.Now()
	for range calendarBurst {
		if !l.allow("a", now) {
			t.Fatal("limited too early")
		}
	}
	if l.allow("a", now) || !l.allow("a", now.Add(calendarEvery)) || l.allow("a", now.Add(calendarEvery)) {
		t.Error("one more is possible after calendarEvery, and only one")
	}
	for i := range 5 * calendarLinks {
		l.allow(itoa(int64(i)), now)
	}
	if len(l.links) > calendarLinks {
		t.Errorf("%d links are remembered", len(l.links))
	}
}

func TestCalendarHeaders(t *testing.T) {
	env := newTestEnv(t)
	path := subscribe(t, env.user("Olga"))
	for _, method := range []string{"GET", "HEAD"} {
		r := env.anonymous().request(method, path, nil, nil)
		if r.Code != 200 {
			t.Errorf("%s: %d", method, r.Code)
		}
		for name, want := range map[string]string{
			"Content-Type":           "text/calendar; charset=utf-8",
			"Cache-Control":          "private, no-store",
			"Referrer-Policy":        "no-referrer",
			"X-Content-Type-Options": "nosniff",
			"Content-Disposition":    `inline; filename="beeproject.ics"`,
		} {
			if got := r.Header().Get(name); got != want {
				t.Errorf("%s %s = %q, want %q", method, name, got, want)
			}
		}
		if len(r.Result().Cookies()) != 0 {
			t.Error("a cookie")
		}
	}
	// Nothing changes through it.
	if r := env.anonymous().request("POST", path, nil, nil); r.Code < 400 {
		t.Errorf("POST: %d", r.Code)
	}
}

// Whatever is asked for and however it ends, no log line has the token.
func TestCalendarTokenIsNotLogged(t *testing.T) {
	env := newTestEnv(t)
	var logged bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(log)
	env.api = New(env.cfg, env.store, env.hub, auth.New(env.cfg, env.store, log), log, testFrontend)
	env.handler = env.api.Handler()
	path := subscribe(t, env.user("Olga"))
	token := strings.TrimSuffix(strings.TrimPrefix(path, "//calendar/"), ".ics")
	nobody := env.anonymous()
	fetch(t, env, path)
	for _, p := range []string{"//calendar/" + token, "//CALENDAR/" + token + ".ics", "//calendar/" + token + "/x", "///calendar/" + token + ".ics", "//%63alendar/" + token + ".ics"} {
		nobody.get(p)
	}
	nobody.request("POST", path, nil, nil)
	if n := strings.Count(logged.String(), "path=/calendar/…"); n < 3 {
		t.Errorf("the requests are not in the log at all (%d):\n%s", n, logged.String())
	}
	// An error of ours, and a panic.
	dbtest.Exec(t, env.db, `ALTER TABLE calendar_feeds RENAME TO gone`)
	if r := nobody.get(path); r.Code != 500 || strings.Contains(r.Body.String(), "gone") {
		t.Errorf("%d %s", r.Code, r.Body)
	}
	if !strings.Contains(logged.String(), "calendar feed failed") {
		t.Error("the failure is not logged")
	}
	w := httptest.NewRecorder()
	env.api.recoverer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("x") })).
		ServeHTTP(w, httptest.NewRequest("GET", testBaseURL+path[1:], nil))
	if !strings.Contains(logged.String(), "panic in handler") {
		t.Error("the panic is not logged")
	}
	if strings.Contains(logged.String(), token) {
		t.Errorf("the token is in the log:\n%s", logged.String())
	}
}
