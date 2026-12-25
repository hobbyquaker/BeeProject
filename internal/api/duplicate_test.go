package api

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Duplicating a project (item 101).

type copiedProject struct {
	store.Project
	Statuses []store.Status
	Labels   []store.Label
}

type copiedTask struct {
	ID          int64
	Ref         string
	Title       string
	Description string
	StatusID    int64 `json:"status_id"`
	Priority    string
	Start       *string `json:"planned_start_date"`
	Due         *string `json:"due_date"`
	Started     *string `json:"started_at"`
	Completed   *string `json:"completed_at"`
	Assignees   []store.User
	LabelIDs    []int64 `json:"label_ids"`
	Parent      *struct{ Ref string }
	BlockedBy   []struct{ Ref string } `json:"blocked_by"`
	Options     []struct {
		Question, Option string
		Task             struct{ Ref string }
	} `json:"depends_on_options"`
	Whole []struct {
		Question string
		Task     struct{ Ref string }
	} `json:"depends_on_decisions"`
	Attachments []attachmentJSON
	WatchReason *string `json:"watch_reason"`
}

// describe writes down everything of a project that the API shows, tasks in the order of the board, so
// that a copy can be compared with what it should be.
func describe(t *testing.T, c *testClient, id int64) string {
	t.Helper()
	var p copiedProject
	c.get(fmt.Sprintf("/projects/%d", id)).ok(t, 200, &p)
	columns := map[int64]string{}
	var out strings.Builder
	str := func(s *string) string {
		if s == nil {
			return "-"
		}
		return *s
	}
	fmt.Fprintf(&out, "%s %q %q %s %s %s several=%v archived=%v\n", p.Key, p.Name, p.Description, p.Currency, str(p.Color), str(p.TargetDate), p.MultipleAssignees, p.Archived)
	for _, s := range p.Statuses {
		columns[s.ID] = s.Name
		fmt.Fprintf(&out, "column %s %s %s\n", s.Name, s.Category, s.Color)
	}
	for _, l := range p.Labels {
		fmt.Fprintf(&out, "label %s %s\n", l.Name, l.Color)
	}
	for _, m := range p.Members {
		fmt.Fprintf(&out, "member %s %s\n", m.User.Name, m.Role)
	}
	var list []struct{ ID int64 }
	c.get(fmt.Sprintf("/projects/%d/tasks?include_subtasks=true", id)).ok(t, 200, &list)
	for _, row := range list {
		var k copiedTask
		c.get(taskPath(row.ID)).ok(t, 200, &k)
		fmt.Fprintf(&out, "%s %s [%s] %s", k.Ref, k.Title, columns[k.StatusID], k.Priority)
		if k.Parent != nil {
			fmt.Fprintf(&out, " of %s", k.Parent.Ref)
		}
		if k.Start != nil || k.Due != nil {
			fmt.Fprintf(&out, " %s..%s", str(k.Start), str(k.Due))
		}
		if k.Started != nil || k.Completed != nil {
			out.WriteString(" begun")
		}
		for _, l := range p.Labels {
			if slices.Contains(k.LabelIDs, l.ID) {
				out.WriteString(" #" + l.Name)
			}
		}
		for _, u := range k.Assignees {
			out.WriteString(" @" + u.Name)
		}
		for _, b := range k.BlockedBy {
			out.WriteString(" after " + b.Ref)
		}
		for _, o := range k.Options {
			fmt.Fprintf(&out, " if %s %s=%s", o.Task.Ref, o.Question, o.Option)
		}
		for _, w := range k.Whole {
			fmt.Fprintf(&out, " awaits %s %s", w.Task.Ref, w.Question)
		}
		out.WriteString("\n")
		if k.Description != "" {
			fmt.Fprintf(&out, "  %q\n", k.Description)
		}
		var decisions []store.Decision
		c.get(taskPath(row.ID, "/decisions")).ok(t, 200, &decisions)
		for _, d := range decisions {
			fmt.Fprintf(&out, "  decision %s %q %s", d.Question, str(d.Context), d.State)
			for _, o := range d.Options {
				fmt.Fprintf(&out, " (%s %q", o.Title, str(o.Description))
				if o.PriceCents != nil {
					fmt.Fprintf(&out, " %d", *o.PriceCents)
				}
				out.WriteString(")")
			}
			if d.Rationale != nil || d.DecidedAt != nil || d.ChosenOptionID != nil {
				out.WriteString(" with an answer")
			}
			out.WriteString("\n")
		}
		var items []store.ShoppingItem
		c.get(taskPath(row.ID, "/shopping-items")).ok(t, 200, &items)
		for _, i := range items {
			fmt.Fprintf(&out, "  buy %d %s %s %s %q %s", i.Quantity, i.Name, str(i.URL), str(i.Vendor), str(i.Note), i.State)
			if i.UnitPriceCents != nil {
				fmt.Fprintf(&out, " %d", *i.UnitPriceCents)
			}
			out.WriteString("\n")
		}
		for _, a := range k.Attachments {
			fmt.Fprintf(&out, "  file %s\n", a.Filename)
		}
	}
	return out.String()
}

func sameText(t *testing.T, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(g), len(w)) {
		a, b := "", ""
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			t.Errorf("line %d\n got %s\nwant %s", i+1, a, b)
		}
	}
}

func (tm *team) picture(t *testing.T, name string, taskID int64) attachmentJSON {
	t.Helper()
	fields := map[string]string{}
	if taskID != 0 {
		fields["task_id"] = fmt.Sprint(taskID)
	}
	var a attachmentJSON
	tm.member.upload(tm.attachPath(), fields, name, append(slices.Clone(pngBytes), name...)).ok(t, 201, &a)
	return a
}

// party is a birthday that is over: everything done, decided and bought, and then archived.
func party(t *testing.T) *team {
	tm := newTeam(t)
	p := tm.p
	path := fmt.Sprintf("/projects/%d", p.ID)
	var red store.Label
	tm.member.post(path+"/labels", body{"name": "kitchen", "color": "#ff0000"}).ok(t, 201, &red)
	inText := tm.picture(t, "garden.png", 0)
	tm.owner.patch(path, body{"name": "Birthday 2025", "description": "- [x] ask the neighbours\n\n![g](" + inText.URL + ")",
		"color": "sage", "currency": "CHF", "target_date": "2025-06-14"}).ok(t, 200, nil)

	guests := tm.newTask(t, body{"title": "Guests", "status_id": p.Ready, "due_date": "2025-05-01"})
	gone := tm.newTask(t, body{"title": "Gone"})
	cake := tm.newTask(t, body{"title": "Cake", "priority": "high", "label_ids": []int64{red.ID}, "assignee_ids": []int64{tm.member.ID, tm.owner.ID},
		"planned_start_date": "2025-06-10", "due_date": "2025-06-13"})
	bake := tm.newTask(t, body{"title": "Bake", "parent_id": cake.ID, "due_date": "2025-06-13"})
	ice := tm.newTask(t, body{"title": "Ice", "parent_id": cake.ID})
	tm.member.delete(taskPath(gone.ID)).ok(t, 204, nil)
	photo := tm.picture(t, "cake.png", cake.ID)
	tm.picture(t, "receipt.png", cake.ID)
	tm.member.patch(taskPath(cake.ID), body{"description": fmt.Sprintf(
		"See BEE-1, not XBEE-1, BEE-2 or /BEE-1.\n\n- [x] flour\n- [ ] eggs\n\n![c](%s) ![again](%s)", photo.URL, photo.URL)}).ok(t, 200, nil)
	tm.member.post(taskPath(bake.ID, "/dependencies"), body{"blocked_by_id": guests.ID}).ok(t, 200, nil)
	tm.member.post(taskPath(cake.ID, "/comments"), body{"body": "yummy"}).ok(t, 201, nil)

	var kind store.Decision
	tm.member.post(taskPath(cake.ID, "/decisions"), body{"question": "Kind?", "context": "for BEE-1", "options": []body{
		{"title": "Chocolate", "description": "- [x] tried", "price_cents": 900}, {"title": "Fruit"}}}).ok(t, 201, &kind)
	dependOn(t, tm.member, ice.ID, kind, 1)
	awaitDecision(t, tm.member, bake.ID, kind)
	tm.member.post(decisionPath(kind.ID)+"/decide", body{"option_id": kind.Options[1].ID, "rationale": "it is summer"}).ok(t, 200, nil)
	item := addShoppingItem(t, tm.member, bake.ID, body{"name": "Flour", "url": "https://shop.example.org/f", "quantity": 2, "unit_price_cents": 150, "note": "for BEE-3"})
	tm.member.patch(shoppingItemPath(item.ID), body{"state": "bought"}).ok(t, 200, nil)
	tm.member.post(taskPath(guests.ID, "/commissions"), body{"title": "Clown", "quote_cents": 10000}).ok(t, 201, nil)

	// Another project that waits for this one, and is waited for.
	other := dbtest.Project(t, tm.db, "OTH", tm.member.ID)
	far := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: other.ID, Title: "Elsewhere"})
	dbtest.Dependency(t, tm.db, guests.ID, far)
	dbtest.Dependency(t, tm.db, far, cake.ID)

	for _, id := range []int64{bake.ID, ice.ID, guests.ID} {
		tm.member.patch(taskPath(id), body{"status_id": p.Done}).ok(t, 200, nil)
	}
	tm.owner.patch(path, body{"archived": true}).ok(t, 200, nil)
	return tm
}

func TestDuplicateProject(t *testing.T) {
	tm := party(t)
	source := fmt.Sprintf("/projects/%d", tm.p.ID)
	before := describe(t, tm.member, tm.p.ID)
	quiet := len(tm.owner.kinds(t))
	files := len(tm.files(t))
	owner, stranger := tm.owner.listen(), tm.stranger.listen()

	// A viewer may do it, and owns the copy.
	var p store.Project
	tm.viewer.post(source+"/duplicate", body{"key": "bday", "name": " Birthday 2026 ", "target_date": "2026-06-20"}).ok(t, 201, &p)
	if p.Role != store.RoleOwner || p.OpenTaskCount != 2 {
		t.Errorf("role %s, %d open", p.Role, p.OpenTaskCount)
	}
	if data := owner.expect(t, "project.updated"); data["project_id"] != float64(p.ID) {
		t.Errorf("event for %v", data)
	}
	owner.none(t)
	stranger.none(t)

	got := describe(t, tm.viewer, p.ID)
	var urls []string
	for _, line := range strings.Split(got, "\n") {
		for _, m := range strings.Split(line, "(/api/v1")[1:] {
			urls = append(urls, m[:strings.Index(m, ")")])
		}
	}
	if len(urls) != 3 || urls[0] == urls[1] || urls[1] != urls[2] {
		t.Fatalf("pictures %v", urls)
	}
	var columns strings.Builder
	for _, line := range strings.SplitAfter(before, "\n") {
		if strings.HasPrefix(line, "column ") {
			columns.WriteString(line)
		}
	}
	sameText(t, got, fmt.Sprintf(`BDAY "Birthday 2026" "- [ ] ask the neighbours\n\n![g](/api/v1%s)" CHF sage 2026-06-20 several=true archived=false
`+columns.String()+`label kitchen #ff0000
member Max member
member Olga Meier owner
member Vera owner
BDAY-2 Cake [Idea] high 2026-06-16..2026-06-19 #kitchen @Max @Olga Meier
  "See BDAY-1, not XBEE-1, BEE-2 or /BEE-1.\n\n- [ ] flour\n- [ ] eggs\n\n![c](/api/v1%s) ![again](/api/v1%s)"
  decision Kind? "for BDAY-1" open (Chocolate "- [ ] tried" 900) (Fruit "-")
  file cake.png
BDAY-1 Guests [Idea] medium -..2026-05-07
BDAY-3 Bake [Idea] medium of BDAY-2 -..2026-06-19 after BDAY-1 awaits BDAY-2 Kind?
  buy 2 Flour https://shop.example.org/f shop.example.org "for BDAY-2" open 150
BDAY-4 Ice [Idea] medium of BDAY-2 if BDAY-2 Kind?=Fruit
`, urls[0], urls[1], urls[2]))

	// The source is as it was, and the pictures of the copy outlive it.
	sameText(t, describe(t, tm.member, tm.p.ID), before)
	if n := len(tm.files(t)); n != files+2 {
		t.Errorf("%d files, want %d", n, files+2)
	}
	// Comments, bookings and what happened stay behind; nobody is told.
	for table, want := range map[string]int{"comments": 0, "commissions": 0, "activity": 4} {
		if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM `+table+` x JOIN tasks t ON t.id = x.task_id WHERE t.project_id = ?`, p.ID); n != want {
			t.Errorf("%d %s, want %d", n, table, want)
		}
	}
	if n := len(tm.owner.kinds(t)); n != quiet {
		t.Errorf("Olga was told: %v", tm.owner.kinds(t))
	}
	tm.owner.delete(source).ok(t, 204, nil)
	if err := tm.api.cleanUploads(ctx()); err != nil {
		t.Fatal(err)
	}
	for _, url := range urls[:2] {
		if got := tm.owner.get(url).ok(t, 200, nil).Body.String(); !strings.HasPrefix(got, string(pngBytes)) {
			t.Errorf("%s: %q", url, got)
		}
	}

	// The next task goes on counting.
	var next tk
	tm.viewer.post(fmt.Sprintf("/projects/%d/tasks", p.ID), body{"title": "Music"}).ok(t, 201, &next)
	if next.Ref != "BDAY-5" {
		t.Errorf("the next task is %s", next.Ref)
	}
}

func TestDuplicateParts(t *testing.T) {
	tm := party(t)
	path := fmt.Sprintf("/projects/%d/duplicate", tm.p.ID)
	n := 0
	duplicate := func(in body) string {
		t.Helper()
		n++
		in["key"], in["name"] = fmt.Sprintf("C%d", n), "Copy"
		var p store.Project
		tm.owner.post(path, in).ok(t, 201, &p)
		return describe(t, tm.owner, p.ID)
	}
	for _, c := range []struct {
		name     string
		in       body
		has, not []string
	}{
		{"no dates by default", body{}, []string{"Cake", "decision", "buy", "member Max"}, []string{"2025-", "2026-", ".."}},
		{"alone", body{"members": false}, []string{"member Olga Meier owner", "@Olga Meier", "Cake"}, []string{"Max", "Vera"}},
		{"no decisions", body{"decisions": false}, []string{"Cake", "after C3-1", "buy"}, []string{"decision", " if ", " awaits "}},
		{"no shopping", body{"shopping": false}, []string{"Cake", "decision"}, []string{"buy"}},
		{"no tasks", body{"tasks": false}, []string{"label kitchen", "column Idea", "ask the neighbours"}, []string{"Cake", "decision", "buy"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := duplicate(c.in)
			for _, s := range c.has {
				if !strings.Contains(got, s) {
					t.Errorf("without %q:\n%s", s, got)
				}
			}
			for _, s := range c.not {
				if strings.Contains(got, s) {
					t.Errorf("with %q:\n%s", s, got)
				}
			}
		})
	}
}

// A repeating task that was done twice is in the copy once, as the one that is up, and goes on from there (item 105).
func TestDuplicateRepeating(t *testing.T) {
	tm := newTeam(t)
	p := tm.p
	source := fmt.Sprintf("/projects/%d", p.ID)
	tm.owner.patch(source, body{"target_date": "2099-06-14"}).ok(t, 200, nil)

	rent := tm.newTask(t, body{"title": "Rent", "repeat": "month", "due_date": "2098-12-31"})
	look := tm.newTask(t, body{"title": "Look", "parent_id": rent.ID, "due_date": "2098-12-30"})
	pay := tm.newTask(t, body{"title": "Pay", "parent_id": rent.ID})
	tm.member.post(taskPath(pay.ID, "/dependencies"), body{"blocked_by_id": look.ID}).ok(t, 200, nil)
	addShoppingItem(t, tm.member, pay.ID, body{"name": "Stamps"})
	tm.member.post(taskPath(rent.ID, "/commissions"), body{"title": "Bank"}).ok(t, 201, nil)
	// What hangs on the first one: a question, and tasks that wait for it, its answer, the task and a subtask.
	how := addDecision(t, tm.member, rent.ID, "How?", "Cash", "Transfer")
	addDecision(t, tm.member, look.ID, "Where?", "Here", "There")
	after := tm.newTask(t, body{"title": "After", "description": "BEE-1, BEE-4"})
	tm.member.post(taskPath(after.ID, "/dependencies"), body{"blocked_by_id": rent.ID}).ok(t, 200, nil)
	tm.member.post(taskPath(after.ID, "/dependencies"), body{"blocked_by_id": pay.ID}).ok(t, 200, nil)
	dependOn(t, tm.member, after.ID, how, 1)
	awaitDecision(t, tm.member, after.ID, how)
	first := tm.newTask(t, body{"title": "First"})
	tm.member.post(taskPath(look.ID, "/dependencies"), body{"blocked_by_id": first.ID}).ok(t, 200, nil)
	tm.member.post(decisionPath(how.ID)+"/decide", body{"option_id": how.Options[1].ID}).ok(t, 200, nil)

	current := rent
	for range 2 {
		for _, sub := range tm.task(t, current.ID).Subtasks {
			tm.set(t, sub.ID, body{"status_id": p.Done})
		}
		current = tm.follower(t, current.ID)
	}
	if str(current.DueDate) != "2099-02-28" {
		t.Fatalf("the third is due on %s", str(current.DueDate))
	}
	// A repetition that has ended: the last one is part of the plan, although it is done.
	filter := tm.newTask(t, body{"title": "Filter", "repeat": "week", "due_date": "2099-01-05"})
	tm.set(t, filter.ID, body{"status_id": p.Done})
	tm.set(t, tm.follower(t, filter.ID).ID, body{"repeat": nil, "status_id": p.Done})
	// One that was opened again after the next one had been touched: both are to do.
	lawn := tm.newTask(t, body{"title": "Lawn", "repeat": "week", "due_date": "2099-01-05"})
	tm.set(t, lawn.ID, body{"status_id": p.Done})
	tm.set(t, tm.follower(t, lawn.ID).ID, body{"title": "Lawn again"})
	tm.set(t, lawn.ID, body{"status_id": p.Ready})
	// The next one became a part of the one before: it cannot stand for it.
	shed := tm.newTask(t, body{"title": "Shed", "repeat": "week", "due_date": "2099-01-05"})
	tm.set(t, shed.ID, body{"status_id": p.Done})
	inside := tm.follower(t, shed.ID)
	tm.set(t, inside.ID, body{"parent_id": shed.ID, "title": "Shelves"})
	tm.set(t, inside.ID, body{"status_id": p.Done})
	before := describe(t, tm.member, p.ID)

	duplicate := func(key string, target any) (int64, string) {
		t.Helper()
		var copied store.Project
		tm.member.post(source+"/duplicate", body{"key": key, "name": key, "target_date": target}).ok(t, 201, &copied)
		var tasks []string
		for _, line := range strings.SplitAfter(describe(t, tm.member, copied.ID), "\n") {
			if strings.HasPrefix(line, key+"-") || strings.HasPrefix(line, "  ") {
				tasks = append(tasks, strings.ReplaceAll(line, " [Idea] medium", ""))
			}
		}
		if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM tasks WHERE project_id = ? AND repeat_of IS NOT NULL`, copied.ID); n != 0 {
			t.Errorf("%s: %d follow another", key, n)
		}
		return copied.ID, strings.Join(tasks, "")
	}
	byTitle := func(project int64, title string) tk {
		t.Helper()
		var list []tk
		tm.member.get(fmt.Sprintf("/projects/%d/tasks", project)).ok(t, 200, &list)
		i := slices.IndexFunc(list, func(k tk) bool { return k.Title == title })
		if i < 0 {
			t.Fatalf("no %s in %s", title, names(list))
		}
		return tm.task(t, list[i].ID)
	}
	finish := func(k tk, status int64) tk {
		t.Helper()
		for _, sub := range k.Subtasks {
			tm.set(t, sub.ID, body{"status_id": status})
		}
		if len(k.Subtasks) == 0 {
			tm.set(t, k.ID, body{"status_id": status})
		}
		return tm.follower(t, k.ID)
	}
	doneIn := func(project int64) int64 {
		return int64(dbtest.Count(t, tm.db, `SELECT id FROM statuses WHERE project_id = ? AND category = 'done'`, project))
	}

	// A year later: the 28th stands for the 31st, as before.
	id, got := duplicate("YEAR", "2100-06-14")
	sameText(t, got, `YEAR-6 Filter -..2100-01-12
YEAR-9 Shed -..2100-01-05
YEAR-7 Lawn -..2100-01-05
YEAR-8 Lawn again -..2100-01-12
YEAR-3 Rent -..2100-02-28
YEAR-1 After
  "BEE-1, YEAR-1"
YEAR-2 First
YEAR-4 Look of YEAR-3 -..2100-02-27
YEAR-10 Shelves of YEAR-9 -..2100-01-12
YEAR-5 Pay of YEAR-3 after YEAR-4
  buy 1 Stamps - - "-" open
`)
	if a, b := byTitle(id, "Lawn"), byTitle(id, "Lawn again"); a.Repeat != nil || str(b.Repeat) != "week" {
		t.Errorf("lawn: %s, again: %s", str(a.Repeat), str(b.Repeat))
	}
	copied := byTitle(id, "Rent")
	if str(copied.Repeat) != "month" || copied.RepeatNext != nil {
		t.Errorf("copied: %+v", copied)
	}
	next := finish(copied, doneIn(id))
	if str(next.DueDate) != "2100-03-31" || str(next.Repeat) != "month" || names(next.Subtasks) != "Look Pay" {
		t.Errorf("next: %+v", next)
	}

	// Moved to another day, that day counts.
	id, _ = duplicate("WEEK", "2099-06-21")
	if copied = byTitle(id, "Rent"); str(copied.DueDate) != "2099-03-07" {
		t.Errorf("a week later: %s", str(copied.DueDate))
	}
	if next = finish(copied, doneIn(id)); str(next.DueDate) != "2099-04-07" {
		t.Errorf("next: %s", str(next.DueDate))
	}

	// Without dates it repeats from the day it is done.
	id, got = duplicate("NONE", nil)
	if strings.Contains(got, "..") || dbtest.Count(t, tm.db, `SELECT count(*) FROM tasks WHERE project_id = ? AND repeat_day IS NOT NULL`, id) != 0 {
		t.Errorf("with dates:\n%s", got)
	}
	again := byTitle(id, "Lawn again")
	if next = finish(again, doneIn(id)); str(next.DueDate) != dayFrom(7) {
		t.Errorf("next: %s", str(next.DueDate))
	}
	sameText(t, describe(t, tm.member, p.ID), before)
}

func TestDuplicateRefusals(t *testing.T) {
	tm := party(t)
	path := fmt.Sprintf("/projects/%d/duplicate", tm.p.ID)
	count := func() (n int) {
		for _, table := range []string{"projects", "statuses", "labels", "project_members", "tasks", "decisions", "shopping_items", "attachments", "activity", "task_watches"} {
			n += dbtest.Count(t, tm.db, `SELECT count(*) FROM `+table)
		}
		return n + len(tm.files(t))
	}
	before := count()
	tm.stranger.post(path, body{"key": "NEW", "name": "New"}).fail(t, 404, "not_found")
	tm.anonymous().post(path, body{"key": "NEW", "name": "New"}).fail(t, 401, "unauthorized")
	tm.owner.post(path, body{"key": "OTH", "name": "New"}).fail(t, 409, "conflict")
	for field, in := range map[string]body{
		"key":         {"key": "1", "name": "New"},
		"name":        {"key": "NEW", "name": " "},
		"target_date": {"key": "NEW", "name": "New", "target_date": "2026-02-30"},
	} {
		if e := tm.owner.post(path, in).fail(t, 422, "validation"); e.Fields[field] == "" {
			t.Errorf("%s: %v", field, e.Fields)
		}
	}

	// One picture is copied, the next fails: nothing stays, in the database and on the disk.
	var stored string
	if err := tm.db.QueryRow(`SELECT stored_name FROM attachments WHERE filename = 'cake.png'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tm.api.uploadPath(stored), tm.api.uploadPath(stored)+".bak"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(tm.api.uploadPath(stored), 0o750); err != nil {
		t.Fatal(err)
	}
	before++
	tap := tm.owner.listen()
	tm.owner.post(path, body{"key": "NEW", "name": "New"}).fail(t, 500, "internal")
	tap.none(t)
	if n := count(); n != before {
		t.Errorf("%d rows and files, want %d", n, before)
	}

	// A picture whose file is gone does not stand in the way.
	if err := os.Remove(tm.api.uploadPath(stored)); err != nil {
		t.Fatal(err)
	}
	tm.owner.post(path, body{"key": "NEW", "name": "New"}).ok(t, 201, nil)

	// Without a target date there is nothing to count from.
	tm.owner.patch(fmt.Sprintf("/projects/%d", tm.p.ID), body{"target_date": nil}).ok(t, 200, nil)
	if e := tm.owner.post(path, body{"key": "NEW2", "name": "New", "target_date": "2026-06-20"}).fail(t, 422, "validation"); e.Fields["target_date"] == "" {
		t.Errorf("fields %v", e.Fields)
	}
}
