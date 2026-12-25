package mail

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/store"
)

func TestLastDigestTime(t *testing.T) {
	at := func(zone, s string) time.Time {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	const berlin = "Europe/Berlin"
	tests := []struct {
		name          string
		st            store.Settings
		now           string
		wantDue, want string // the moment, in the zone, and the period; "" for none
	}{
		{"before today's time", store.Settings{Digest: "daily", DigestTime: "07:00"}, "2027-01-12 06:59", "2027-01-11 07:00", "2027-01-11"},
		{"at the time", store.Settings{Digest: "daily", DigestTime: "07:00"}, "2027-01-12 07:00", "2027-01-12 07:00", "2027-01-12"},
		{"later that day", store.Settings{Digest: "daily", DigestTime: "07:00"}, "2027-01-12 23:10", "2027-01-12 07:00", "2027-01-12"},
		{"off", store.Settings{Digest: "off", DigestTime: "07:00"}, "2027-01-12 23:10", "", ""},
		{"broken time", store.Settings{Digest: "daily", DigestTime: "7 Uhr"}, "2027-01-12 23:10", "", ""},
		// 2027-01-12 is a Tuesday.
		{"weekly on its day", store.Settings{Digest: "weekly", DigestTime: "18:30", DigestWeekday: 2}, "2027-01-12 18:30", "2027-01-12 18:30", "2027-01-12"},
		{"weekly before its time", store.Settings{Digest: "weekly", DigestTime: "18:30", DigestWeekday: 2}, "2027-01-12 18:29", "2027-01-05 18:30", "2027-01-05"},
		{"weekly on Sunday", store.Settings{Digest: "weekly", DigestTime: "09:00", DigestWeekday: 7}, "2027-01-12 12:00", "2027-01-10 09:00", "2027-01-10"},
		// Daylight saving in Berlin: 2027-03-28 02:00 → 03:00, 2027-10-31 03:00 → 02:00.
		{"the day the clock jumps: 07:00 is 07:00", store.Settings{Digest: "daily", DigestTime: "07:00"}, "2027-03-28 07:00", "2027-03-28 07:00", "2027-03-28"},
		{"a time the jump skips comes right after it", store.Settings{Digest: "daily", DigestTime: "02:30"}, "2027-03-28 03:30", "2027-03-28 03:30", "2027-03-28"},
		{"a time that comes twice counts once", store.Settings{Digest: "daily", DigestTime: "02:30"}, "2027-10-31 05:00", "2027-10-31 02:30", "2027-10-31"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.st.Timezone = berlin
			due, period, ok := lastDigestTime(&tt.st, at(berlin, tt.now))
			if tt.want == "" {
				if ok {
					t.Errorf("due %v, want none", due)
				}
				return
			}
			if !ok || period != tt.want || !due.Equal(at(berlin, tt.wantDue)) {
				t.Errorf("due %v period %q ok %v, want %s %s", due, period, ok, tt.wantDue, tt.want)
			}
		})
	}

	// The hour that comes twice (02:00 to 03:00 on 2027-10-31): the period changes once that night,
	// whichever of the two 02:30 the time zone database takes, and never goes back.
	st := store.Settings{Digest: "daily", DigestTime: "02:30", Timezone: berlin}
	changes, last := 0, ""
	for now := time.Date(2027, 10, 30, 22, 0, 0, 0, time.UTC); now.Before(time.Date(2027, 10, 31, 4, 0, 0, 0, time.UTC)); now = now.Add(5 * time.Minute) {
		_, period, ok := lastDigestTime(&st, now)
		if !ok || period < last {
			t.Fatalf("at %v: period %q after %q", now, period, last)
		}
		if period != last {
			changes++
		}
		last = period
	}
	if changes != 2 || last != "2027-10-31" { // the first value, and one change
		t.Errorf("%d periods that night, the last %q", changes, last)
	}
	// 07:00 in Berlin is another moment for someone in New York.
	st = store.Settings{Digest: "daily", DigestTime: "07:00", Timezone: "America/New_York"}
	if due, period, _ := lastDigestTime(&st, at(berlin, "2027-01-12 12:59")); period != "2027-01-11" || due.UTC().Hour() != 12 {
		t.Errorf("New York: %v %s", due, period)
	}
	// An unknown zone falls back to UTC instead of failing.
	st = store.Settings{Digest: "daily", DigestTime: "07:00", Timezone: "Mars/Olympus"}
	if _, _, ok := lastDigestTime(&st, time.Now()); !ok {
		t.Error("unknown zone: no time")
	}
}

func item(id int64, kind, actor, activity string, data any) store.MailItem {
	raw, _ := json.Marshal(data)
	return store.MailItem{ID: id, Kind: kind, TaskID: 1, ActorName: actor, ActivityKind: activity, ActivityData: raw}
}

// Who does a task, in the reader's words: who came, who went, and nothing for those who stayed.
func TestAssigneeWords(t *testing.T) {
	d := &describer{l: langOf("de"), reader: "Olga"}
	for _, c := range []struct {
		from, to []string
		want     string
	}{
		{nil, []string{"Olga", "Pia"}, "Jonas hat dir die Aufgabe zugewiesen."},
		{[]string{"Olga"}, []string{"Olga", "Pia", "Max"}, "Jonas hat die Aufgabe Pia und Max zugewiesen."},
		{[]string{"Olga"}, []string{"Olga", "Jonas"}, "Jonas hat die Aufgabe übernommen."},
		{[]string{"Olga", "Jonas"}, []string{"Olga"}, "Jonas hat die Aufgabe abgegeben."},
		{[]string{"Olga", "Pia", "Max"}, []string{"Olga"}, "Jonas hat die Zuweisung an Pia und Max aufgehoben."},
	} {
		events := coalesce([]store.MailItem{item(1, "changed", "Jonas", "assignee_changed", map[string]any{"from": c.from, "to": c.to})})
		if len(events) != 1 {
			t.Fatalf("%v → %v: %d events", c.from, c.to, len(events))
		}
		if got := d.line(events[0]).Text; got != c.want {
			t.Errorf("%v → %v: %q, want %q", c.from, c.to, got, c.want)
		}
	}
	// Added and taken off again, or only another order: nothing.
	if events := coalesce([]store.MailItem{
		item(1, "changed", "Jonas", "assignee_changed", map[string]any{"from": []string{"Olga", "Max"}, "to": []string{"Olga", "Max", "Pia"}}),
		item(2, "changed", "Jonas", "assignee_changed", map[string]any{"from": []string{"Olga", "Max", "Pia"}, "to": []string{"Max", "Olga"}}),
	}); len(events) != 0 {
		t.Errorf("%d events for no change", len(events))
	}
}

// Every activity kind has words in both languages, and what happened several times is said once.
func TestBundleWords(t *testing.T) {
	change := func(from, to any) map[string]any { return map[string]any{"from": from, "to": to} }
	items := []store.MailItem{
		item(1, "changed", "Jonas", "title_changed", change("Alt", "Neu")),
		item(2, "changed", "Jonas", "status_changed", change("Bereit", "In Arbeit")),
		item(3, "changed", "Pia", "status_changed", change("In Arbeit", "Erledigt")),
		item(4, "changed", "Jonas", "assignee_changed", change([]string{}, []string{"Olga Meier"})),
		item(5, "changed", "Jonas", "due_date_changed", change("2027-01-10", nil)),
		item(6, "changed", "Jonas", "planned_start_changed", change("2027-01-01", "2027-01-05")),
		item(7, "changed", "Jonas", "parent_changed", change(nil, "BEE-3")),
		item(8, "changed", "Jonas", "dependency_added", map[string]any{"blocked_by": "BEE-4"}),
		item(9, "changed", "Jonas", "dependency_removed", map[string]any{"blocks": "XYZ-9"}),
		item(10, "changed", "Jonas", "subtask_added", map[string]any{"subtask": "BEE-7", "title": "Schleifen"}),
		item(11, "changed", "Pia", "subtask_added", map[string]any{"subtask": "BEE-8", "title": "Lackieren"}),
		item(12, "changed", "Jonas", "attachment_added", change(nil, "plan.pdf")),
		item(13, "changed", "Jonas", "shopping_item_added", map[string]any{"name": "Dübel"}),
		item(14, "changed", "Jonas", "shopping_item_added", map[string]any{"name": "Schrauben"}),
		item(15, "changed", "Jonas", "shopping_item_changed", map[string]any{"name": "Dübel", "changes": []any{map[string]any{"field": "state", "from": "open", "to": "ordered"}}}),
		item(16, "changed", "Jonas", "shopping_item_changed", map[string]any{"name": "Dübel", "changes": []any{map[string]any{"field": "state", "from": "ordered", "to": "bought"}}}),
		item(17, "changed", "Jonas", "shopping_item_changed", map[string]any{"name": "Lack", "changes": []any{map[string]any{"field": "quantity", "from": 1, "to": 2}}}),
		item(18, "changed", "Jonas", "shopping_item_changed", map[string]any{"name": "Lack", "changes": []any{map[string]any{"field": "quantity", "from": 2, "to": 1}}}),
		item(19, "changed", "Jonas", "decision_added", map[string]any{"question": "Fliesen oder Vinyl?"}),
		item(20, "changed", "Jonas", "decision_decided", map[string]any{"question": "Fliesen oder Vinyl?", "from": nil, "to": "Vinyl"}),
		item(21, "changed", "Jonas", "commission_added", map[string]any{"title": "", "contractor": "Maler Müller"}),
		item(22, "changed", "Jonas", "commission_changed", map[string]any{"title": "", "contractor": "Maler Müller", "changes": []any{
			map[string]any{"field": "state", "from": "quoted", "to": "commissioned"}, map[string]any{"field": "appointment_start", "from": nil, "to": "2027-02-01"}}}),
		item(23, "changed", "Jonas", "commission_moved", map[string]any{"title": "Gerüst", "contractor": nil, "to": "BEE-3"}),
		item(24, "changed", "Jonas", "description_changed", map[string]any{}),
		item(25, "changed", "Pia", "description_changed", map[string]any{}),
		item(26, "changed", "Jonas", "task_created", map[string]any{"title": "Neu"}),
		item(27, "unblocked", "Jonas", "", nil),
		item(28, "changed", "", "priority_changed", change("low", "urgent")),
		item(29, "changed", "Jonas", "label_added", map[string]any{"label": "innen"}), // a kind without words of its own
		item(30, "changed", "Pia Sommer", "assignee_changed", change([]string{"Olga Meier"}, []string{"Pia Sommer"})),
	}
	tasks := map[int64]store.MailTask{1: {ID: 1, Ref: "BEE-1", Title: "Neu", ProjectID: 1, ProjectKey: "BEE", ProjectName: "Bad"}}
	name := func(ref string) string {
		if ref == "XYZ-9" {
			return ref // not the reader's to see
		}
		return "„Gästezimmer“"
	}
	all := func(v *BundleView) string {
		var b strings.Builder
		for _, l := range v.Projects[0].Tasks[0].Lines {
			b.WriteString(l.Text + "\n")
		}
		return b.String() + v.Projects[0].Tasks[0].More
	}
	// One task at a time, so the limit of lines per task does not cut the list.
	lines := func(locale, reader string) string {
		var b strings.Builder
		followed := item(31, "changed", "Jonas", "status_changed", map[string]any{"from": "Bereit", "to": "In Arbeit", "automatic": true})
		for _, it := range append(slices.Clone(items), followed,
			item(36, "changed", "Jonas", "commission_changed", map[string]any{"title": "Dach", "contractor": nil, "changes": []any{
				map[string]any{"field": "appointment_start", "from": nil, "to": "2027-02-01"}, map[string]any{"field": "appointment_start_time", "from": nil, "to": "14:00"}}}),
			item(37, "changed", "Jonas", "commission_changed", map[string]any{"title": "Boden", "contractor": nil, "changes": []any{
				map[string]any{"field": "appointment_start_time", "from": "14:00", "to": "08:30"}}}),
			item(32, "changed", "Jonas", "option_dependency_added", map[string]any{"decision_of": "BEE-4", "question": "Fliesen oder Vinyl?", "option": "Fliesen"}),
			item(33, "changed", "Jonas", "option_dependency_removed", map[string]any{"decision_of": "XYZ-9", "question": nil, "option": nil}),
			item(34, "changed", "Jonas", "decision_dependency_added", map[string]any{"decision_of": "BEE-4", "question": "Welche Farbe?"}),
			item(35, "changed", "Jonas", "decision_dependency_removed", map[string]any{"decision_of": "XYZ-9", "question": nil})) {
			if v := buildBundle(langOf(locale), links{"http://bee.test"}, reader, []store.MailItem{it}, tasks, name); v != nil {
				b.WriteString(all(v) + "\n")
			}
		}
		return b.String()
	}
	de := lines("de", "Olga Meier")
	for _, want := range []string{
		"Jonas hat die Aufgabe umbenannt (vorher „Alt“).",
		"Jonas hat dir die Aufgabe zugewiesen.",
		"Jonas hat die Fälligkeit entfernt.",
		"Jonas hat den geplanten Beginn vom 01.01.2027 auf den 05.01.2027 verschoben.",
		"Jonas hat die Aufgabe zur Teilaufgabe von „Gästezimmer“ gemacht.",
		"Jonas hat festgelegt: Die Aufgabe wartet auf „Gästezimmer“.",
		"Jonas hat festgelegt: XYZ-9 wartet nicht mehr auf diese Aufgabe.",
		"Jonas hat festgelegt: Die Aufgabe ist nur nötig, wenn bei „Fliesen oder Vinyl?“ die Wahl auf „Fliesen“ fällt.",
		"Jonas hat festgelegt: Die Aufgabe hängt nicht mehr von einer Entscheidung in XYZ-9 ab.",
		"Jonas hat festgelegt: Die Aufgabe wartet auf die Entscheidung „Welche Farbe?“.",
		"Jonas hat festgelegt: Die Aufgabe wartet nicht mehr auf eine Entscheidung in XYZ-9.",
		"Jonas hat die Teilaufgabe „Schleifen“ hinzugefügt.",
		"Jonas hat „plan.pdf“ angehängt.",
		"Jonas hat „Dübel“ auf die Einkaufsliste gesetzt.",
		"Jonas hat „Dübel“ bestellt.",
		"Jonas hat „Lack“ auf der Einkaufsliste geändert.",
		"Jonas hat eine Entscheidung angelegt: „Fliesen oder Vinyl?“",
		"Jonas hat entschieden: „Fliesen oder Vinyl?“ → „Vinyl“.",
		"Jonas hat eine Beauftragung angelegt (Maler Müller).",
		"Jonas hat die Beauftragung (Maler Müller) auf „beauftragt“ gesetzt.",
		"Jonas hat den Termin der Beauftragung (Dach) auf den 01.02.2027, 14:00 Uhr gelegt.",
		"Jonas hat den Termin der Beauftragung (Boden) auf 08:30 Uhr gelegt.",
		"Jonas hat die Beauftragung (Gerüst) zu „Gästezimmer“ verschoben.",
		"Jonas hat die Beschreibung geändert.",
		"Jonas hat die Aufgabe angelegt.",
		"Nichts blockiert die Aufgabe mehr: du kannst loslegen.",
		"Jemand hat die Priorität von Niedrig auf Dringend gesetzt.",
		"Jonas hat die Aufgabe geändert.",
		"Pia Sommer hat die Aufgabe übernommen.",
		"Der Status hat mit den Teilaufgaben von „Bereit“ auf „In Arbeit“ gewechselt.",
	} {
		if !strings.Contains(de, want+"\n") {
			t.Errorf("German lacks %q", want)
		}
	}
	en := lines("en", "Somebody Else")
	for _, want := range []string{
		"Jonas renamed the task (it was “Alt”).",
		"Jonas assigned the task to Olga Meier.",
		"Jonas moved the planned start from 1 Jan 2027 to 5 Jan 2027.",
		"Jonas noted that the task waits for „Gästezimmer“.",
		"Jonas ordered “Dübel”.",
		"Jonas set the booking (Maler Müller) to “booked”.",
		"Jonas set the appointment of the booking (Dach) to 1 Feb 2027, 14:00.",
		"Jonas set the time of the appointment of the booking (Boden) to 08:30.",
		"Nothing blocks the task any more: you can start.",
		"Someone changed the priority from low to urgent.",
		"The task went from “Bereit” to “In Arbeit” with its subtasks.",
	} {
		if !strings.Contains(en, want+"\n") {
			t.Errorf("English lacks %q", want)
		}
	}
	for _, text := range []string{de, en} {
		if strings.Contains(text, "%!") || strings.Contains(text, "  ") || strings.Contains(text, " .") {
			t.Errorf("a format went wrong:\n%s", text)
		}
	}

	// All in one window: folded, and cut with a count.
	v := buildBundle(langOf("de"), links{"http://bee.test"}, "Olga Meier", items, tasks, name)
	got := all(v)
	for _, want := range []string{
		"Jonas und Pia haben den Status von „Bereit“ auf „Erledigt“ gesetzt.",
		"und 16 weitere Änderungen",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the folded mail lacks %q:\n%s", want, got)
		}
	}
	if len(v.Projects[0].Tasks[0].Lines) != maxTaskLines || v.Count != 22 || v.Subject != "„Neu“ – 22 Neuigkeiten" {
		t.Errorf("%d lines, count %d, subject %q", len(v.Projects[0].Tasks[0].Lines), v.Count, v.Subject)
	}
	// Folding what belongs together.
	fold := func(pick ...int) string {
		var sel []store.MailItem
		for _, i := range pick {
			sel = append(sel, items[i-1])
		}
		if v := buildBundle(langOf("de"), links{"http://bee.test"}, "Olga Meier", sel, tasks, name); v != nil {
			return all(v)
		}
		return ""
	}
	if got := fold(10, 11); got != "Jonas und Pia haben 2 Teilaufgaben hinzugefügt: „Schleifen“ und „Lackieren“.\n" {
		t.Errorf("subtasks: %q", got)
	}
	if got := fold(13, 14); got != "Jonas hat „Dübel“ und „Schrauben“ auf die Einkaufsliste gesetzt.\n" {
		t.Errorf("shopping: %q", got)
	}
	if got := fold(15, 16); got != "Jonas hat „Dübel“ gekauft.\n" {
		t.Errorf("ordered and bought: %q", got)
	}
	if got := fold(17, 18); got != "" {
		t.Errorf("changed and changed back: %q", got)
	}
	if got := fold(24, 25); got != "Jonas und Pia haben die Beschreibung geändert.\n" {
		t.Errorf("description: %q", got)
	}
}

func TestBundleLimits(t *testing.T) {
	var items []store.MailItem
	tasks := map[int64]store.MailTask{}
	for i := int64(1); i <= 40; i++ {
		it := item(i, "assigned", "Jonas", "", nil)
		it.TaskID = i
		items = append(items, it)
		tasks[i] = store.MailTask{ID: i, Ref: "BEE-" + string(rune('0'+i%10)), Title: "Aufgabe", ProjectID: 1 + i%2, ProjectKey: "BEE", ProjectName: "Bad"}
	}
	v := buildBundle(langOf("de"), links{"http://bee.test"}, "Olga", items, tasks, func(ref string) string { return ref })
	n := 0
	for _, p := range v.Projects {
		n += len(p.Tasks)
	}
	if n != maxBundleTasks || v.More != "… und 15 weitere Aufgaben mit Neuigkeiten." {
		t.Errorf("%d tasks, more %q", n, v.More)
	}
	// The newest first.
	if v.Projects[0].Tasks[0].URL != "http://bee.test/t/BEE-0" {
		t.Errorf("first task %+v", v.Projects[0].Tasks[0])
	}
	text, html, err := render("bundle", v)
	if err != nil || !strings.Contains(text, "… und 15 weitere Aufgaben") || !strings.Contains(html, "… und 15 weitere Aufgaben") {
		t.Errorf("render: %v", err)
	}
}

func TestExcerpt(t *testing.T) {
	l := langOf("de")
	for in, want := range map[string]string{
		"Die **Farbe** ist `da`":                                           "Die Farbe ist da",
		"# Titel\n\n- [ ] eins\n- zwei\n\n> Zitat":                         "Titel eins zwei Zitat",
		"![](/api/v1/attachments/3/raw) siehe [hier](https://example.org)": "[Bild] siehe hier",
		"![Skizze](x.png)":                                                 "[Skizze]",
		"<img src=x onerror=alert(1)> hallo":                               "hallo",
		"```go\nfmt.Println()\n```":                                        "fmt.Println()",
		"   ":                                                              "",
	} {
		if got := l.excerpt(in, 280); got != want {
			t.Errorf("excerpt(%q) = %q, want %q", in, got, want)
		}
	}
	long := l.excerpt(strings.Repeat("Wort ", 200), 50)
	if len([]rune(long)) > 52 || !strings.HasSuffix(long, " …") {
		t.Errorf("long: %q", long)
	}
}
