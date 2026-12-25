// Package seed fills an empty instance with realistic private-life data, for development, the
// end-to-end tests, screenshots and performance checks: a bathroom renovation, a garden, a wedding,
// a few wiki pages and three users with pictures. With Options.LargeTasks it adds a project of a
// few hundred tasks.
//
// Everything is created through the real HTTP handler, in process, as the three users: so the data
// obeys every rule of the API and has the activity log, positions and wiki commits a real instance
// would have. Only at the end a few timestamps are moved into the past (backdate), because nobody
// can do through the API what takes weeks in real life.
package seed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/api"
	"github.com/hobbyquaker/BeeProject/internal/auth"
	"github.com/hobbyquaker/BeeProject/internal/config"
	"github.com/hobbyquaker/BeeProject/internal/db"
	"github.com/hobbyquaker/BeeProject/internal/events"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Options says what to seed.
type Options struct {
	// Force seeds although the database already has projects (the seed's own project keys must
	// still be free).
	Force bool
	// LargeTasks adds a project with about this many tasks and subtasks; 0: none.
	LargeTasks int
	// Now is the day the dates are relative to; zero: today.
	Now time.Time
}

// ErrNotEmpty is returned when the database has projects and Options.Force is not set.
var ErrNotEmpty = errors.New("the database already has projects; seeding would mix demo data into them (use --force to do it anyway)")

// The users of the seed. They are users of the dev login: sign in with the e-mail address.
var people = auth.DemoUsers

// Result says what was created.
type Result struct {
	Users, Projects, Tasks, WikiPages int
}

// Run seeds the instance in cfg.DataDir. The server must not be running on that directory.
func Run(ctx context.Context, cfg *config.Config, log *slog.Logger, opts Options) (*Result, error) {
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	// The seed never talks to anything outside: no mirror, no identity provider.
	c := *cfg
	c.WikiRemoteURL, c.WikiRemoteToken, c.WikiRemoteSSHKey = "", "", ""
	c.DevAuth = false
	c.SMTPHost = "" // and no mail server
	cfg = &c

	database, err := db.Open(ctx, cfg.DBPath())
	if err != nil {
		return nil, err
	}
	defer database.Close()
	var projects int
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM projects`).Scan(&projects); err != nil {
		return nil, err
	}
	if projects > 0 && !opts.Force {
		return nil, ErrNotEmpty
	}

	hub := events.NewHub()
	defer hub.Close()
	st := store.New(database, hub)
	app := api.New(cfg, st, hub, auth.New(cfg, st, log), log, nil)
	s := &seeder{ctx: ctx, cfg: cfg, store: st, handler: app.Handler(), now: opts.Now, res: &Result{}}

	if err := s.run(opts); err != nil {
		return nil, err
	}
	if err := backdate(ctx, st, s.projects); err != nil {
		return nil, fmt.Errorf("backdate: %w", err)
	}
	// Nobody did any of this just now: the notifications of the demo data are not news to mail.
	if err := st.SkipWaitingMail(ctx); err != nil {
		return nil, err
	}
	return s.res, nil
}

type seeder struct {
	ctx     context.Context
	cfg     *config.Config
	store   *store.Store
	handler http.Handler
	now     time.Time
	res     *Result
	err     error
	// projects are the ids of the projects this run created: backdate touches nothing else.
	projects []int64
}

// actor is one of the users, with a session.
type actor struct {
	s     *seeder
	ID    int64
	token string
}

type obj = map[string]any

// day returns the date n days from the seed's day.
func (s *seeder) day(n int) string { return s.now.AddDate(0, 0, n).Format("2006-01-02") }

func (s *seeder) user(name, email string) *actor {
	if s.err != nil {
		return &actor{s: s}
	}
	u, err := s.store.UpsertUser(s.ctx, s.store.DB(), store.Identity{Issuer: auth.DevIssuer, Subject: email, Name: name, Email: email})
	if err == nil {
		var token string
		if token, err = s.store.CreateSession(s.ctx, u.ID, time.Hour); err == nil {
			s.res.Users++
			return &actor{s: s, ID: u.ID, token: token}
		}
	}
	s.err = fmt.Errorf("user %s: %w", name, err)
	return &actor{s: s}
}

// do sends a request as the actor and decodes the answer. The first failure is remembered and
// turns every later call into a no-op, so the data can be written down without error handling.
func (a *actor) do(method, path string, body any) obj {
	out := obj{}
	a.send(method, path, body, "", &out)
	return out
}

func (a *actor) list(path string) []obj {
	var out []obj
	a.send(http.MethodGet, path, nil, "", &out)
	return out
}

func (a *actor) post(path string, body any) obj  { return a.do(http.MethodPost, path, body) }
func (a *actor) patch(path string, body any) obj { return a.do(http.MethodPatch, path, body) }
func (a *actor) put(path string, body any) obj   { return a.do(http.MethodPut, path, body) }

// upload sends a multipart request with a file (and fields before it).
func (a *actor) upload(method, path, filename string, content []byte, fields map[string]string) obj {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		w.WriteField(k, v) //nolint:errcheck // a bytes.Buffer does not fail
	}
	part, _ := w.CreateFormFile("file", filename)
	part.Write(content) //nolint:errcheck
	w.Close()
	out := obj{}
	a.send(method, path, &buf, w.FormDataContentType(), &out)
	return out
}

func (a *actor) send(method, path string, body any, contentType string, out any) {
	s := a.s
	if s.err != nil {
		return
	}
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case io.Reader:
		reader = b
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			s.err = err
			return
		}
		reader, contentType = bytes.NewReader(raw), "application/json"
	}
	req := httptest.NewRequest(method, api.Prefix+path, reader).WithContext(s.ctx)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Origin", s.cfg.BaseURL)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: a.token})
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code >= 300 {
		s.err = fmt.Errorf("%s %s: %d %s", method, path, rec.Code, strings.TrimSpace(rec.Body.String()))
		return
	}
	if rec.Body.Len() > 0 && out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			s.err = fmt.Errorf("%s %s: %w", method, path, err)
		}
	}
}

func id(o obj) int64 {
	f, _ := o["id"].(float64)
	return int64(f)
}

// project is a created project with its statuses by category.
type project struct {
	s      *seeder
	owner  *actor
	ID     int64
	status map[string]int64 // backlog (the first: ideas), refine, ready, active, done
	labels map[string]int64
}

func (s *seeder) project(owner *actor, key, name, description string, extra obj, members map[*actor]string) *project {
	body := obj{"key": key, "name": name, "description": description, "locale": "de"}
	for k, v := range extra {
		body[k] = v
	}
	created := owner.post("/projects", body)
	p := &project{s: s, owner: owner, ID: id(created), status: map[string]int64{}, labels: map[string]int64{}}
	for m, role := range members {
		owner.put(fmt.Sprintf("/projects/%d/members/%d", p.ID, m.ID), obj{"role": role})
	}
	detail := owner.do(http.MethodGet, fmt.Sprintf("/projects/%d", p.ID), nil)
	statuses, _ := detail["statuses"].([]any)
	for _, raw := range statuses {
		st, _ := raw.(obj)
		category, _ := st["category"].(string)
		if category == "backlog" {
			if _, seen := p.status["backlog"]; seen {
				category = "refine"
			}
		}
		if _, seen := p.status[category]; !seen {
			p.status[category] = id(st)
		}
	}
	s.res.Projects++
	if p.ID != 0 {
		s.projects = append(s.projects, p.ID)
	}
	return p
}

func (p *project) label(name, color string) {
	p.labels[name] = id(p.owner.post(fmt.Sprintf("/projects/%d/labels", p.ID), obj{"name": name, "color": color}))
}

// task creates a task as by; fields are the API's, with "status" (a key of project.status) and
// "labels" (names) translated.
func (p *project) task(by *actor, title, status string, fields obj) int64 {
	body := obj{"title": title, "status_id": p.status[status]}
	for k, v := range fields {
		switch k {
		case "labels":
			ids := []int64{}
			for _, name := range v.([]string) {
				ids = append(ids, p.labels[name])
			}
			body["label_ids"] = ids
		default:
			body[k] = v
		}
	}
	p.s.res.Tasks++
	return id(by.post(fmt.Sprintf("/projects/%d/tasks", p.ID), body))
}

func (a *actor) blockedBy(task, blocker int64) {
	a.post(fmt.Sprintf("/tasks/%d/dependencies", task), obj{"blocked_by_id": blocker})
}

// onlyIf makes a task depend on one of the given options of a decision.
func (a *actor) onlyIf(task int64, options ...int64) {
	for _, o := range options {
		a.post(fmt.Sprintf("/tasks/%d/option-dependencies", task), obj{"option_id": o})
	}
}

// waitsFor makes a task wait for a decision, whatever is chosen; it may be on the task itself.
func (a *actor) waitsFor(task, decision int64) {
	a.post(fmt.Sprintf("/tasks/%d/decision-dependencies", task), obj{"decision_id": decision})
}

func (a *actor) comment(task int64, body string) {
	a.post(fmt.Sprintf("/tasks/%d/comments", task), obj{"body": body})
}

func (a *actor) buy(task int64, name string, quantity int, cents any, state, url string) {
	body := obj{"name": name, "quantity": quantity, "state": state}
	if cents != nil {
		body["unit_price_cents"] = cents
	}
	if url != "" {
		body["url"] = url
	}
	a.post(fmt.Sprintf("/tasks/%d/shopping-items", task), body)
}

func (a *actor) contractor(name, trade string, more obj) int64 {
	body := obj{"name": name, "trade": trade}
	for k, v := range more {
		body[k] = v
	}
	return id(a.post("/contractors", body))
}

func (a *actor) booking(task int64, title string, contractor int64, state string, more obj) int64 {
	body := obj{"title": title, "state": state}
	if contractor != 0 {
		body["contractor_id"] = contractor
	}
	for k, v := range more {
		body[k] = v
	}
	return id(a.post(fmt.Sprintf("/tasks/%d/commissions", task), body))
}

func (a *actor) pay(booking int64, cents int, date, note string) {
	a.post(fmt.Sprintf("/commissions/%d/payments", booking), obj{"amount_cents": cents, "date": date, "note": note})
}

type option struct {
	Title, Description string
	Cents              any
}

// decision creates a decision and returns its id and the ids of its options.
func (a *actor) decision(task int64, question, context string, options ...option) (int64, []int64) {
	opts := []obj{}
	for _, o := range options {
		opt := obj{"title": o.Title}
		if o.Description != "" {
			opt["description"] = o.Description
		}
		if o.Cents != nil {
			opt["price_cents"] = o.Cents
		}
		opts = append(opts, opt)
	}
	body := obj{"question": question, "options": opts}
	if context != "" {
		body["context"] = context
	}
	d := a.post(fmt.Sprintf("/tasks/%d/decisions", task), body)
	var ids []int64
	list, _ := d["options"].([]any)
	for _, raw := range list {
		o, _ := raw.(obj)
		ids = append(ids, id(o))
	}
	return id(d), ids
}

func (a *actor) wikiPage(parent, title, body string) string {
	p := a.post("/wiki/pages", obj{"parent_path": parent, "title": title, "body": body})
	a.s.res.WikiPages++
	path, _ := p["path"].(string)
	return path
}

func (s *seeder) run(opts Options) error {
	olga := s.user(people[0].Name, people[0].Email)
	jonas := s.user(people[1].Name, people[1].Email)
	pia := s.user(people[2].Name, people[2].Email)
	for i, a := range []*actor{olga, jonas, pia} {
		a.upload(http.MethodPut, "/me/avatar", "portrait.png", portrait(i), nil)
	}

	s.bathroom(olga, jonas, pia)
	s.garden(olga, jonas)
	s.wedding(olga, jonas, pia)
	s.wiki(olga, jonas)
	if opts.LargeTasks > 0 {
		s.large(olga, jonas, pia, opts.LargeTasks)
	}
	return s.err
}

func (s *seeder) bathroom(olga, jonas, pia *actor) {
	p := s.project(olga, "BAD", "Bad renovieren",
		"Das Bad im Obergeschoss: raus mit den braunen Fliesen von 1984, rein mit einer bodengleichen Dusche.\n\n"+
			"- Budget: **12.000 €**\n- Fertig bis zum Besuch der Schwiegereltern\n- Maße und Leitungen stehen im Wiki unter [Bad OG](/wiki/haus/bad-og)",
		obj{"target_date": s.day(75)}, map[*actor]string{jonas: "member", pia: "member"})
	p.label("Sanitär", "#3b82f6")
	p.label("Elektrik", "#f59e0b")
	p.label("Fliesen", "#14b8a6")
	p.label("Selbermachen", "#22c55e")
	p.label("Handwerker", "#a855f7")

	demo := p.task(olga, "Alte Fliesen und Wanne raus", "done", obj{"priority": "high", "assignee_ids": []int64{jonas.ID, olga.ID},
		"labels": []string{"Selbermachen"}, "planned_start_date": s.day(-24), "due_date": s.day(-16),
		"description": "Alles muss raus bis auf den Estrich.\n\n- [x] Wasser abstellen und Wanne abklemmen\n- [x] Wandfliesen abschlagen\n- [x] Bodenfliesen stemmen\n- [x] Container bestellen (3 m³)\n\n> Staubschutz an der Tür nicht vergessen, der Staub zieht sonst durchs ganze Haus."})
	plumbing := p.task(olga, "Rohinstallation Sanitär", "active", obj{"priority": "high", "assignee_id": olga.ID,
		"labels": []string{"Sanitär", "Handwerker"}, "planned_start_date": s.day(-9), "due_date": s.day(6),
		"description": "Neue Leitungen für Dusche, Waschtisch und WC. Die Dusche wird **bodengleich**, der Ablauf muss dafür in den Estrich.\n\n| Anschluss | Höhe | Bemerkung |\n|---|---|---|\n| Waschtisch | 55 cm | Kalt und warm |\n| WC | Vorwandelement | 112 cm Bauhöhe |\n| Dusche | Unterputz-Thermostat | 110 cm |\n\nFragen an den Installateur sammeln wir in den Kommentaren."})
	electric := p.task(jonas, "Elektrik: Leitungen und Dosen", "active", obj{"priority": "medium", "assignee_id": jonas.ID,
		"labels": []string{"Elektrik", "Handwerker"}, "planned_start_date": s.day(-5), "due_date": s.day(8),
		"description": "Zwei Steckdosen am Waschtisch, Anschluss für den Spiegelschrank, Lüfter mit Nachlauf, Handtuchheizkörper."})
	plaster := p.task(olga, "Wände verputzen und abdichten", "ready", obj{"priority": "medium", "assignee_ids": []int64{jonas.ID, olga.ID},
		"labels": []string{"Selbermachen"}, "planned_start_date": s.day(9), "due_date": s.day(16),
		"description": "Erst Putz, dann im Duschbereich die Dichtschlämme in zwei Lagen. Dichtband in alle Ecken."})
	tiles := p.task(olga, "Fliesen legen", "ready", obj{"priority": "high", "labels": []string{"Fliesen", "Handwerker"},
		"planned_start_date": s.day(18), "due_date": s.day(30),
		"description": "Boden und Wände bis 1,20 m, in der Dusche raumhoch. Rund **14 m²** Wand und **7 m²** Boden."})
	fixtures := p.task(olga, "Sanitärobjekte montieren", "refine", obj{"priority": "medium", "labels": []string{"Sanitär"},
		"planned_start_date": s.day(32), "due_date": s.day(38)})
	paint := p.task(jonas, "Decke und Wände streichen", "ready", obj{"priority": "low", "assignee_id": jonas.ID,
		"labels": []string{"Selbermachen"}, "planned_start_date": s.day(31), "due_date": s.day(34),
		"description": "Feuchtraumfarbe, zwei Anstriche."})
	p.task(pia, "Spiegelschrank mit Licht aussuchen", "backlog", obj{"priority": "low",
		"description": "Mindestens 80 cm breit, Steckdose innen wäre schön."})
	door := p.task(olga, "Neue Tür einbauen", "backlog", obj{"priority": "low"})
	towel := p.task(jonas, "Handtuchheizkörper anschließen", "refine", obj{"priority": "medium", "labels": []string{"Elektrik"}})

	// Subtasks.
	for i, title := range []string{"Vorwandelement fürs WC stellen", "Duschablauf in den Estrich setzen", "Leitungen abdrücken lassen"} {
		status := []string{"done", "active", "ready"}[i]
		p.task(olga, title, status, obj{"parent_id": plumbing, "assignee_id": []int64{jonas.ID, olga.ID, olga.ID}[i]})
	}
	for _, title := range []string{"Boden fliesen", "Wände fliesen", "Verfugen und Silikon"} {
		p.task(olga, title, "ready", obj{"parent_id": tiles})
	}
	p.task(olga, "Waschtisch und Armatur", "refine", obj{"parent_id": fixtures})
	p.task(olga, "WC und Drückerplatte", "refine", obj{"parent_id": fixtures})
	p.task(olga, "Duschwand aus Glas", "refine", obj{"parent_id": fixtures})

	// What waits for what.
	olga.blockedBy(plumbing, demo)
	olga.blockedBy(electric, demo)
	olga.blockedBy(plaster, plumbing)
	olga.blockedBy(plaster, electric)
	olga.blockedBy(tiles, plaster)
	olga.blockedBy(fixtures, tiles)
	olga.blockedBy(paint, plaster)
	olga.blockedBy(towel, tiles)
	olga.blockedBy(door, paint)

	// Service providers, quotes and a deposit.
	huber := olga.contractor("Huber Haustechnik", "Installateur", obj{"contact_person": "Stefan Huber", "phone": "0456 555 01 23",
		"email": "info@huber-haustechnik.example", "website": "https://huber-haustechnik.example", "address": "Gartenstraße 12, 54321 Beispielstadt"})
	wasser := olga.contractor("Wasser & Wärme Kaiser", "Installateur", obj{"phone": "0456 555 04 56"})
	elektro := olga.contractor("Elektro Brandt", "Elektriker", obj{"contact_person": "Mira Brandt", "phone": "0456 555 07 89",
		"note": "Hat 2024 schon den Zählerschrank erneuert."})
	fliesen := olga.contractor("Fliesen Aydin", "Fliesenleger", obj{"contact_person": "Cem Aydin", "phone": "0456 555 02 34", "website": "https://fliesen-aydin.example"})
	keramik := olga.contractor("Keramikwerk Süd", "Fliesenleger", nil)

	b := olga.booking(plumbing, "Rohinstallation", huber, "commissioned", obj{"quote_cents": 286000,
		"appointment_start": s.day(-2), "appointment_end": s.day(4), "note": "Angebot vom Vor-Ort-Termin, inkl. Material. Abschlag bei Auftrag, Rest nach Abnahme."})
	olga.pay(b, 90000, s.day(-8), "Anzahlung")
	olga.booking(plumbing, "Rohinstallation", wasser, "rejected", obj{"quote_cents": 334000, "note": "Hätte erst in acht Wochen Zeit."})
	olga.booking(electric, "Elektroinstallation Bad", elektro, "commissioned", obj{"quote_cents": 118000,
		"appointment_start": s.day(5), "appointment_start_time": "08:00", "appointment_end_time": "12:00"})
	olga.booking(tiles, "Fliesenarbeiten", fliesen, "quoted", obj{"quote_cents": 312000, "note": "Verlegung im Drittelverband, Material stellen wir."})
	olga.booking(tiles, "Fliesenarbeiten", keramik, "requested", obj{"note": "Angebot bis Freitag zugesagt."})
	olga.booking(fixtures, "Duschwand nach Maß", 0, "planned", nil)

	// Shopping.
	olga.buy(tiles, "Bodenfliese Feinsteinzeug 60×60, Betongrau", 8, 5490, "ordered", "https://www.hornbach.de/p/feinsteinzeug-betongrau/1234567/")
	olga.buy(tiles, "Wandfliese 30×60, weiß matt", 16, 2890, "open", "https://www.bauhaus.info/wandfliesen/weiss-matt/p/2345678")
	olga.buy(tiles, "Flexkleber S1, 25 kg", 5, 2395, "open", "")
	olga.buy(tiles, "Fugenmörtel silbergrau, 5 kg", 2, 1499, "open", "")
	olga.buy(tiles, "Fliesenkreuze 2 mm", 1, 399, "bought", "")
	jonas.buy(plaster, "Dichtschlämme 15 kg", 1, 4999, "open", "https://www.amazon.de/dp/B00EXAMPLE1")
	jonas.buy(plaster, "Dichtband 10 m", 2, 1290, "open", "https://www.amazon.de/dp/B00EXAMPLE2")
	jonas.buy(plaster, "Kalk-Zement-Putz 30 kg", 4, 899, "bought", "")
	jonas.buy(paint, "Feuchtraumfarbe weiß 5 l", 1, 3995, "open", "")
	olga.buy(fixtures, "Waschtisch 80 cm mit Unterschrank", 1, 44900, "open", "https://www.reuter.de/waschtisch-80/p/3456789")
	olga.buy(fixtures, "Wand-WC spülrandlos", 1, 23900, "open", "")
	olga.buy(fixtures, "Regendusche mit Thermostat", 1, nil, "open", "")

	// Decisions.
	wall, _ := olga.decision(tiles, "Welche Fliesen kommen an die Wand?", "Der Boden steht fest (Betongrau 60×60). Die Wand sollte dazu passen und das kleine Bad nicht noch kleiner machen.",
		option{"Weiß matt, 30×60", "Zeitlos, lässt den Raum größer wirken. Fugen fallen kaum auf.", 46240},
		option{"Salbeigrün glänzend, 10×30", "Der Hingucker aus dem Fliesenstudio. Viel mehr Fugen, mehr Verlegeaufwand.", 91800},
		option{"Großformat 120×60 in Betonoptik", "Fast fugenlos, aber Zuschnitt um die Nische wird heikel.", 128000})
	olga.waitsFor(paint, wall) // whatever they choose, the paint has to go with it
	d, opts := olga.decision(plumbing, "Dusche bodengleich oder mit flacher Wanne?", "",
		option{"Bodengleich gefliest", "Braucht Gefälle im Estrich und sorgfältige Abdichtung.", 68000},
		option{"Flache Duschwanne 3 cm", "Schneller und sicher dicht.", 42000})
	// A decision that is taken: one way goes on, the other is not needed any more.
	screed := p.task(olga, "Gefälleestrich in der Dusche anlegen", "ready", obj{"priority": "high", "assignee_id": olga.ID,
		"labels": []string{"Sanitär"}, "planned_start_date": s.day(5), "due_date": s.day(8)})
	tray := p.task(olga, "Duschwanne und Wannenträger bestellen", "ready", obj{"priority": "medium", "labels": []string{"Sanitär"},
		"due_date": s.day(5)})
	if len(opts) > 0 {
		olga.onlyIf(screed, opts[0])
		olga.onlyIf(tray, opts[1])
		olga.blockedBy(plaster, screed)
		olga.buy(tray, "Duschwanne 90×90, 3 cm flach", 1, 28900, "open", "")
		olga.post(fmt.Sprintf("/decisions/%d/decide", d), obj{"option_id": opts[0], "rationale": "Barrierefrei ist uns die Mehrarbeit wert, und Huber macht das Gefälle gleich mit."})
	}
	olga.decision(fixtures, "Waschtisch: ein großes Becken oder zwei kleine?", "",
		option{"Ein Becken, 80 cm", "", 44900}, option{"Doppelwaschtisch, 120 cm", "Passt nur, wenn der Heizkörper wandert.", 79900})

	// Talk, with a picture.
	att := olga.upload(http.MethodPost, fmt.Sprintf("/projects/%d/attachments", p.ID), "grundriss-bad.png", floorPlan(), map[string]string{"task_id": fmt.Sprint(plumbing)})
	olga.comment(plumbing, fmt.Sprintf("Herr Huber war da und hat alles aufgemessen. So sollen die Anschlüsse liegen:\n\n![grundriss-bad.png](/api/v1/attachments/%d/raw)\n\nDer Ablauf der Dusche kommt in die Ecke am Fenster.", id(att)))
	jonas.comment(plumbing, "Passt. Das Vorwandelement steht schon, @Olga schaust du morgen, ob die Höhe für dich stimmt?")
	olga.comment(plumbing, "Mach ich. Wichtig: **vor** dem Verputzen abdrücken lassen, sonst suchen wir später das Leck hinter den Fliesen.")
	jonas.comment(demo, "Container ist abgeholt, 2,4 Tonnen Schutt. Nie wieder.")
	pia.comment(tiles, "Ich habe im Fliesenstudio Muster mitgenommen, die liegen bei euch im Flur.")
}

func (s *seeder) garden(olga, jonas *actor) {
	p := s.project(jonas, "GARTEN", "Garten 2027",
		"Was dieses Jahr im Garten passieren soll: ein Hochbeet, endlich eine Bewässerung und das Gartenhaus braucht Farbe.",
		nil, map[*actor]string{olga: "member"})
	p.label("Gemüse", "#22c55e")
	p.label("Bauen", "#f97316")
	p.label("Pflege", "#0ea5e9")

	bed := p.task(jonas, "Hochbeet bauen", "active", obj{"priority": "high", "assignee_id": jonas.ID, "labels": []string{"Bauen", "Gemüse"},
		"planned_start_date": s.day(-4), "due_date": s.day(10),
		"description": "2,00 × 1,00 × 0,80 m aus Lärche, innen mit Noppenfolie.\n\n1. Pfosten setzen\n2. Bretter verschrauben\n3. Wühlmausgitter auf den Boden\n4. Befüllen: Äste, Häcksel, Kompost, Erde"})
	p.task(jonas, "Holz zuschneiden", "done", obj{"parent_id": bed, "assignee_id": jonas.ID})
	p.task(jonas, "Rahmen verschrauben", "active", obj{"parent_id": bed, "assignee_id": jonas.ID})
	p.task(jonas, "Folie und Gitter einlegen", "ready", obj{"parent_id": bed})
	fill := p.task(olga, "Hochbeet befüllen und bepflanzen", "ready", obj{"priority": "medium", "assignee_ids": []int64{olga.ID, jonas.ID}, "labels": []string{"Gemüse"},
		"planned_start_date": s.day(11), "due_date": s.day(18)})
	water := p.task(jonas, "Bewässerung verlegen", "refine", obj{"priority": "medium", "labels": []string{"Bauen"},
		"planned_start_date": s.day(20), "due_date": s.day(34)})
	shed := p.task(olga, "Gartenhaus streichen", "ready", obj{"priority": "low", "assignee_id": olga.ID, "labels": []string{"Pflege"}, "due_date": s.day(45)})
	p.task(olga, "Rasen vertikutieren und nachsäen", "ready", obj{"priority": "medium", "labels": []string{"Pflege"}, "due_date": s.day(14), "repeat": "year"})
	p.task(jonas, "Kompost umsetzen", "done", obj{"priority": "low", "assignee_id": jonas.ID, "labels": []string{"Pflege"}})
	p.task(olga, "Obstbäume schneiden", "done", obj{"priority": "medium", "assignee_id": olga.ID, "labels": []string{"Pflege"}})
	p.task(olga, "Teich? Vielleicht nächstes Jahr", "backlog", obj{"priority": "low"})
	jonas.blockedBy(fill, bed)
	jonas.blockedBy(water, bed)

	jonas.buy(bed, "Lärchenbretter 200×20×3 cm", 12, 1450, "bought", "")
	jonas.buy(bed, "Edelstahlschrauben 5×80, 200 Stück", 1, 2490, "bought", "https://www.amazon.de/dp/B00EXAMPLE3")
	jonas.buy(bed, "Noppenfolie 1×10 m", 1, 1899, "ordered", "https://www.amazon.de/dp/B00EXAMPLE4")
	jonas.buy(bed, "Wühlmausgitter 1×5 m", 1, 1599, "open", "")
	olga.buy(fill, "Hochbeeterde 40 l", 12, 699, "open", "")
	olga.buy(fill, "Tomaten- und Salatpflanzen", 1, nil, "open", "")
	olga.buy(shed, "Holzlasur schwedenrot 2,5 l", 2, 3495, "open", "")

	way, ways := jonas.decision(water, "Welche Bewässerung?", "Das Hochbeet und die Beete am Zaun sollen im Urlaub versorgt sein.",
		option{"Tropfschlauch mit Zeitschaltuhr", "Einfach, sparsam, reicht für die Beete.", 8900},
		option{"Versenkregner mit Steuergerät", "Deckt auch den Rasen ab, aber Gräben ziehen.", 42000},
		option{"Weiter mit der Gießkanne", "Kostet nichts außer den Nachbarn im Urlaub.", 0})
	// An open decision: the task itself waits for it, and what comes next depends on what is chosen.
	jonas.waitsFor(water, way)
	drip := p.task(jonas, "Tropfschlauch in die Beete legen", "ready", obj{"priority": "medium", "assignee_id": jonas.ID, "labels": []string{"Gemüse"}, "due_date": s.day(30)})
	trench := p.task(jonas, "Gräben für die Regner ziehen", "ready", obj{"priority": "medium", "labels": []string{"Bauen"}, "due_date": s.day(28)})
	control := p.task(jonas, "Steuergerät montieren", "ready", obj{"priority": "low", "labels": []string{"Bauen"}, "due_date": s.day(34)})
	if len(ways) > 0 {
		jonas.onlyIf(drip, ways[0])
		jonas.onlyIf(trench, ways[1])
		jonas.onlyIf(control, ways[1])
		jonas.blockedBy(control, trench)
	}
	olga.comment(bed, "Die Lärche riecht großartig. Reichen die zwölf Bretter, oder brauchen wir für die Stirnseiten noch welche?")
	jonas.comment(bed, "Reicht genau, wenn ich mich nicht versäge.")
}

func (s *seeder) wedding(olga, jonas, pia *actor) {
	p := s.project(pia, "HOCH", "Hochzeit Pia & Tom",
		"Unser großer Tag in der Scheune am Rebental. Rund **80 Gäste**, freie Trauung im Hof, danach Essen und Tanz.",
		obj{"target_date": s.day(170)}, map[*actor]string{olga: "member", jonas: "member"})
	p.label("Location", "#a855f7")
	p.label("Essen", "#f97316")
	p.label("Gäste", "#ec4899")
	p.label("Deko", "#14b8a6")
	p.label("Musik", "#3b82f6")

	venue := p.task(pia, "Location buchen", "done", obj{"priority": "urgent", "assignee_id": pia.ID, "labels": []string{"Location"},
		"description": "Die Scheune am Weingut Rebental, mit Hof für die Trauung und Zimmern für die Familie."})
	catering := p.task(pia, "Caterer auswählen", "active", obj{"priority": "high", "assignee_id": pia.ID, "labels": []string{"Essen"},
		"planned_start_date": s.day(-10), "due_date": s.day(12),
		"description": "Drei Gänge oder Buffet, dazu etwas für die Kinder und zwei vegane Gäste. Probeessen vereinbaren!"})
	guests := p.task(pia, "Gästeliste festlegen", "active", obj{"priority": "high", "assignee_ids": []int64{olga.ID, pia.ID, jonas.ID}, "labels": []string{"Gäste"},
		"due_date": s.day(7), "description": "Die Liste steht im Wiki: [Gästeliste](/wiki/hochzeit/gaesteliste)."})
	invites := p.task(pia, "Einladungen verschicken", "ready", obj{"priority": "high", "labels": []string{"Gäste"},
		"planned_start_date": s.day(10), "due_date": s.day(28)})
	p.task(pia, "Karten gestalten", "ready", obj{"parent_id": invites, "assignee_id": olga.ID})
	p.task(pia, "Drucken lassen", "ready", obj{"parent_id": invites})
	p.task(pia, "Adressen sammeln", "active", obj{"parent_id": invites, "assignee_id": pia.ID})
	photo := p.task(pia, "Fotografin buchen", "ready", obj{"priority": "medium", "assignee_id": pia.ID, "due_date": s.day(21)})
	music := p.task(jonas, "Musik: Band oder DJ?", "refine", obj{"priority": "medium", "assignee_id": jonas.ID, "labels": []string{"Musik"}, "due_date": s.day(40)})
	deco := p.task(olga, "Deko und Blumen", "refine", obj{"priority": "low", "assignee_id": olga.ID, "labels": []string{"Deko"},
		"planned_start_date": s.day(100), "due_date": s.day(165)})
	seating := p.task(pia, "Sitzordnung", "backlog", obj{"priority": "medium", "labels": []string{"Gäste"}, "due_date": s.day(150)})
	p.task(pia, "Trauredner finden", "ready", obj{"priority": "high", "due_date": s.day(30)})
	p.task(jonas, "Shuttle für die Gäste organisieren", "backlog", obj{"priority": "low"})
	p.task(pia, "Ringe aussuchen", "done", obj{"priority": "medium", "assignee_id": pia.ID})
	pia.blockedBy(invites, guests)
	pia.blockedBy(seating, invites)
	pia.blockedBy(catering, venue)
	pia.blockedBy(deco, venue)

	rebental := pia.contractor("Weingut Rebental", "Location", obj{"contact_person": "Familie Roth", "phone": "04567 555 010", "website": "https://weingut-rebental.example"})
	tafel := pia.contractor("Tafelfreuden Catering", "Caterer", obj{"contact_person": "Lena Vogt", "email": "anfrage@tafelfreuden.example"})
	loewen := pia.contractor("Gasthaus Löwen", "Caterer", obj{"phone": "04567 555 020"})
	foto := pia.contractor("Lichtblick Fotografie", "Fotografin", obj{"contact_person": "Hanna Lichtblick", "website": "https://lichtblick-foto.example"})

	b := pia.booking(venue, "Scheune mit Hof", rebental, "commissioned", obj{"quote_cents": 190000,
		"appointment_start": s.day(169), "appointment_end": s.day(171),
		"appointment_start_time": "14:00", "appointment_end_time": "12:00", "note": "Freitag Aufbau, Sonntag bis 12 Uhr geräumt. Restzahlung vier Wochen vorher."})
	pia.pay(b, 50000, s.day(-20), "Anzahlung")
	pia.booking(catering, "Hochzeitsessen", tafel, "quoted", obj{"quote_cents": 416000, "note": "Menü, 52 € pro Person inkl. Personal."})
	pia.booking(catering, "Hochzeitsessen", loewen, "quoted", obj{"quote_cents": 389000, "note": "Buffet, Getränke extra."})
	pia.booking(photo, "Reportage ganzer Tag", foto, "requested", obj{"appointment_start": s.day(170)})

	pia.decision(catering, "Welcher Caterer?", "Beide haben Zeit. Das Probeessen bei Tafelfreuden war sehr gut, der Löwen ist günstiger und kennt die Scheune.",
		option{"Tafelfreuden: Menü in drei Gängen", "Am Platz serviert, festlicher, dauert länger.", 416000},
		option{"Gasthaus Löwen: Buffet", "Lockerer, jeder findet etwas, Getränke kommen dazu.", 389000})
	_, acts := jonas.decision(music, "Band oder DJ?", "",
		option{"Die Band von Toms Cousin", "Fünf Leute, spielen bis Mitternacht, danach Playlist.", 180000},
		option{"DJ mit Lichtanlage", "Bis zum Schluss, kann alles spielen.", 95000},
		option{"Beides: Band zum Essen, DJ zum Tanzen", "", 240000})
	stage := p.task(jonas, "Bühne und Strom für die Band klären", "ready", obj{"priority": "medium", "assignee_id": jonas.ID, "labels": []string{"Musik"}, "due_date": s.day(60)})
	wishes := p.task(pia, "Musikwünsche für den DJ sammeln", "ready", obj{"priority": "low", "assignee_id": pia.ID, "labels": []string{"Musik"}, "due_date": s.day(120)})
	if len(acts) > 0 {
		jonas.onlyIf(stage, acts[0], acts[2])
		pia.onlyIf(wishes, acts[1], acts[2])
	}
	olga.buy(deco, "Lichterketten warmweiß, 20 m", 4, 1899, "open", "https://www.amazon.de/dp/B00EXAMPLE5")
	olga.buy(deco, "Tischläufer Leinen, 5 m", 8, 1299, "open", "")
	olga.buy(deco, "Kerzengläser, 24er-Set", 3, 2199, "ordered", "https://www.amazon.de/dp/B00EXAMPLE6")
	pia.buy(invites, "Einladungskarten mit Umschlag", 60, 189, "open", "")
	pia.buy(invites, "Briefmarken", 60, 95, "open", "")
	olga.comment(guests, "Stand heute 83 mit Kindern. Die Kollegen von Tom fehlen noch.")
	pia.comment(catering, "Probeessen bei Tafelfreuden ist gebucht, wer kommt mit?")
}

func (s *seeder) wiki(olga, jonas *actor) {
	haus := olga.wikiPage("", "Haus", "Alles, was man über das Haus wissen muss und sonst sucht.")
	olga.wikiPage(haus, "Bad OG", "Maße und Leitungen des Bads im Obergeschoss, für die Renovierung (BAD-2).\n\n"+
		"| Wand | Länge | Besonderheit |\n|---|---|---|\n| Fenster | 2,10 m | Brüstung 95 cm |\n| Tür | 2,10 m | Öffnung 76 cm |\n| Dusche | 3,35 m | Fallrohr in der Ecke |\n| Waschtisch | 3,35 m | Vorwand 20 cm |\n\n"+
		"## Leitungen\n\nKalt- und Warmwasser kommen aus dem Schacht neben dem Fallrohr. Die alte Zirkulationsleitung ist stillgelegt.")
	jonas.wikiPage(haus, "Heizung", "Gasbrennwerttherme im Keller, Baujahr 2016.\n\n- Wartung: jedes Jahr im September, Huber Haustechnik\n- Fülldruck: 1,5 bar\n- Fußbodenheizung nur im Erdgeschoss\n\n"+
		"## Entlüften\n\n1. Pumpe aus\n2. Oben anfangen\n3. Druck prüfen und nachfüllen")
	olga.wikiPage(haus, "Farben und Materialien", "Damit beim Ausbessern der Ton stimmt.\n\n| Raum | Farbe | Hersteller |\n|---|---|---|\n| Wohnzimmer | Kieselgrau, matt | Alpina |\n| Flur | Reinweiß | Caparol |\n| Gartenhaus | Schwedenrot, Lasur | Osmo |")
	jonas.wikiPage(haus, "Zählerstände", "| Datum | Strom (kWh) | Gas (m³) | Wasser (m³) |\n|---|---|---|---|\n| 01.01. | 48 213 | 12 904 | 1 532 |\n| 01.07. | 49 870 | 13 310 | 1 589 |")
	hochzeit := olga.wikiPage("", "Hochzeit", "Notizen zur Hochzeit von Pia und Tom, das Projekt dazu ist HOCH.")
	olga.wikiPage(hochzeit, "Gästeliste", "- Familie Sommer (6)\n- Familie Meier (4)\n- Freunde aus dem Studium (12)\n- Toms Kollegen (noch offen)")
	olga.wikiPage("", "Rezepte", "## Omas Apfelkuchen\n\n- 250 g Mehl\n- 125 g Butter\n- 1 kg Boskop\n\nBei 180 °C etwa 50 Minuten.")
}

// large adds a project of about n tasks and subtasks, for performance checks.
func (s *seeder) large(olga, jonas, pia *actor, n int) {
	p := s.project(olga, "GROSS", "Hausbau (großes Projekt)",
		"Ein Projekt mit sehr vielen Aufgaben, um die Ansichten unter Last zu prüfen.", obj{"target_date": s.day(300)},
		map[*actor]string{jonas: "member", pia: "member"})
	for i, name := range []string{"Rohbau", "Dach", "Fenster", "Elektrik", "Sanitär", "Innenausbau", "Außenanlage"} {
		p.label(name, []string{"#78716c", "#ef4444", "#0ea5e9", "#f59e0b", "#3b82f6", "#22c55e", "#84cc16"}[i])
	}
	labels := []string{"Rohbau", "Dach", "Fenster", "Elektrik", "Sanitär", "Innenausbau", "Außenanlage"}
	statuses := []string{"done", "done", "done", "active", "ready", "ready", "refine", "backlog"}
	priorities := []string{"medium", "high", "medium", "low", "medium", "urgent", "medium", "low"}
	people := []*actor{olga, jonas, pia}
	verbs := []string{"planen", "ausschreiben", "vorbereiten", "ausführen", "abnehmen", "dokumentieren"}
	things := []string{"Bodenplatte", "Kellerwände", "Decke EG", "Dachstuhl", "Eindeckung", "Fenster EG", "Fenster OG", "Haustür",
		"Zählerschrank", "Leitungen EG", "Leitungen OG", "Heizung", "Estrich", "Innenputz", "Treppe", "Bodenbeläge", "Terrasse", "Zufahrt", "Zaun", "Carport"}
	var tops []int64
	created := 0
	for i := 0; created < n; i++ {
		// A pseudo-random but fixed mix.
		k := (i*7 + i/3) % 97
		status := statuses[k%len(statuses)]
		fields := obj{"priority": priorities[(k/2)%len(priorities)], "labels": []string{labels[i%len(labels)]},
			"description": fmt.Sprintf("Arbeitspaket %d. Abhängigkeiten und Termine sind erfunden.", i+1)}
		if k%4 != 0 {
			fields["assignee_id"] = people[k%3].ID
		}
		if k%3 != 0 {
			start := -60 + (i*5)%330
			fields["planned_start_date"], fields["due_date"] = s.day(start), s.day(start+3+k%20)
		}
		title := fmt.Sprintf("%s %s", things[i%len(things)], verbs[(i/len(things))%len(verbs)])
		if i >= len(things)*len(verbs) {
			title = fmt.Sprintf("%s (%d)", title, i/(len(things)*len(verbs))+1)
		}
		top := p.task(people[i%3], title, status, fields)
		created++
		// Every fifth task has subtasks.
		if i%5 == 2 {
			for j := 0; j < 3 && created < n; j++ {
				sub := "ready"
				if status == "done" || (status == "active" && j == 0) {
					sub = "done"
				}
				p.task(people[j%3], fmt.Sprintf("Schritt %d", j+1), sub, obj{"parent_id": top})
				created++
			}
		}
		// Chains and a few fan-ins: a task waits for an earlier one.
		if len(tops) > 0 && i%3 != 0 {
			olga.blockedBy(top, tops[len(tops)-1-(k%min(len(tops), 6))])
		}
		tops = append(tops, top)
		if i%11 == 5 {
			people[i%3].buy(top, fmt.Sprintf("Material für %s", things[i%len(things)]), 1+k%9, 990+k*37, []string{"open", "ordered", "bought"}[k%3], "")
		}
		if i%17 == 3 {
			people[i%3].comment(top, "Termin mit der Bauleitung abgestimmt.")
		}
	}
}

// backdate moves what happened "just now" in the seeded projects into the past, so that the
// timeline, the activity and "created … ago" look like projects that have been running for a few
// weeks. The offsets depend on the ids only.
func backdate(ctx context.Context, st *store.Store, projects []int64) error {
	const shift = `strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ', %s, '-' || (%s) || ' days')`
	col := func(c, days string) string { return fmt.Sprintf(shift, c, days) }
	const newer = `min(5, (SELECT count(*) FROM comments c WHERE c.task_id = comments.task_id AND c.id > comments.id))`
	const ofProject = ` IN (SELECT id FROM tasks WHERE project_id = ?)`
	for _, project := range projects {
		for _, q := range []string{
			`UPDATE tasks SET created_at = ` + col("created_at", "26 + id % 9") + `,
				started_at = CASE WHEN completed_at IS NOT NULL THEN ` + col("started_at", "12 + id % 9") + ` ELSE ` + col("started_at", "2 + id % 7") + ` END,
				completed_at = ` + col("completed_at", "3 + id % 6") + ` WHERE project_id = ?`,
			`UPDATE activity SET created_at = ` + col("created_at", "26 + task_id % 9") + ` WHERE kind = 'task_created' AND task_id` + ofProject,
			// The talk on a task: the last comment is from today, the ones before from the days before.
			`UPDATE comments SET created_at = ` + col("created_at", newer) + `, updated_at = ` + col("updated_at", newer) + ` WHERE task_id` + ofProject,
		} {
			if _, err := st.DB().ExecContext(ctx, q, project); err != nil {
				return err
			}
		}
	}
	return nil
}
