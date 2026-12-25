package mail

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// The words of the mails, in German and English (D-9). Everything a mail says comes from here
// or from the data; the templates hold layout only.

type lang struct {
	code  string
	words map[string]string
}

func langOf(locale string) *lang {
	if locale == "de" {
		return &lang{"de", german}
	}
	return &lang{"en", english}
}

// t returns the words for a key, formatted with args.
func (l *lang) t(key string, args ...any) string {
	format, ok := l.words[key]
	if !ok {
		format = english[key]
	}
	if len(args) == 0 || !strings.Contains(format, "%") {
		return format
	}
	return fmt.Sprintf(format, args...)
}

// n picks the singular (key+".1") or plural (key+".n") form for a count and formats it with the
// count followed by args.
func (l *lang) n(key string, count int, args ...any) string {
	form := ".n"
	if count == 1 {
		form = ".1"
	}
	return l.t(key+form, append([]any{count}, args...)...)
}

// quote puts a title in the language's quotation marks.
func (l *lang) quote(s string) string {
	if l.code == "de" {
		return "„" + s + "“"
	}
	return "“" + s + "”"
}

// list joins names: "A", "A and B", "A, B and C".
func (l *lang) list(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " " + l.t("and") + " " + items[len(items)-1]
}

// date writes a stored date (YYYY-MM-DD) the way people do; anything else comes back as it is.
func (l *lang) date(s string) string {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		return s
	}
	if l.code == "de" {
		return d.Format("02.01.2006")
	}
	return d.Format("2 Jan 2006")
}

// weekday names a date's day of the week, short.
func (l *lang) weekday(d time.Time) string {
	if l.code == "de" {
		return [...]string{"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"}[d.Weekday()]
	}
	return d.Format("Mon")
}

// who writes the actors of a line and, in German, the verb form that goes with them: the
// formats say "%[1]s %[2]s …" for "Jonas hat …" and "Jonas und Pia haben …".
func (l *lang) who(actors []string) (names, has string) {
	if len(actors) == 0 {
		return l.t("someone"), l.t("has.1")
	}
	if len(actors) == 1 {
		return actors[0], l.t("has.1")
	}
	return l.list(actors), l.t("has.n")
}

var german = map[string]string{
	"and": "und", "someone": "Jemand", "has.1": "hat", "has.n": "haben",
	"hello":      "Hallo %s,",
	"hello.anon": "Hallo,",

	// Bundles.
	"bundle.subject.one":      "%s – %s",
	"bundle.subject.task.1":   "%[2]s – %[1]d Neuigkeit",
	"bundle.subject.task.n":   "%[2]s – %[1]d Neuigkeiten",
	"bundle.subject.project":  "%d Neuigkeiten in %s",
	"bundle.subject.projects": "%d Neuigkeiten in %d Projekten",
	"bundle.intro.1":          "es gibt eine Neuigkeit in BeeProject:",
	"bundle.intro.n":          "es gibt %d Neuigkeiten in BeeProject:",
	"bundle.more.lines.1":     "und %d weitere Änderung",
	"bundle.more.lines.n":     "und %d weitere Änderungen",
	"bundle.more.tasks.1":     "… und %d weitere Aufgabe mit Neuigkeiten.",
	"bundle.more.tasks.n":     "… und %d weitere Aufgaben mit Neuigkeiten.",
	"bundle.more.link":        "Alle Benachrichtigungen ansehen",
	"bundle.why":              "Du bekommst diese Mail, weil du diese Aufgaben beobachtest oder an ihnen beteiligt bist. Was du in BeeProject schon gelesen hast, kommt nicht mehr per Mail.",
	"open":                    "In BeeProject öffnen",
	"open.task":               "Aufgabe öffnen",
	"settings":                "Einstellungen für Benachrichtigungen",
	"unsubscribe.bundle":      "Diese Mails abbestellen",
	"unsubscribe.digest":      "Zusammenfassung abbestellen",

	// What happened on a task: %[1]s who, %[2]s "hat"/"haben".
	"n.assigned":            "%[1]s %[2]s dir die Aufgabe zugewiesen.",
	"n.mentioned":           "%[1]s %[2]s dich erwähnt.",
	"n.mentioned.comment":   "%[1]s %[2]s dich in einem Kommentar erwähnt:",
	"n.mentioned.text":      "%[1]s %[2]s dich in der Beschreibung erwähnt.",
	"n.commented":           "%[1]s %[2]s kommentiert:",
	"n.commented.gone":      "%[1]s %[2]s kommentiert.",
	"n.unblocked":           "Nichts blockiert die Aufgabe mehr: du kannst loslegen.",
	"n.changed":             "%[1]s %[2]s die Aufgabe geändert.",
	"a.task_created":        "%[1]s %[2]s die Aufgabe angelegt.",
	"a.title_changed":       "%[1]s %[2]s die Aufgabe umbenannt (vorher %[3]s).",
	"a.description_changed": "%[1]s %[2]s die Beschreibung geändert.",
	"a.status_followed":     "Der Status hat mit den Teilaufgaben von %[1]s auf %[2]s gewechselt.",
	"a.status_changed":      "%[1]s %[2]s den Status von %[3]s auf %[4]s gesetzt.",
	"a.priority_changed":    "%[1]s %[2]s die Priorität von %[3]s auf %[4]s gesetzt.",
	"a.assignee.to":         "%[1]s %[2]s die Aufgabe %[4]s zugewiesen.",
	"a.assignee.you":        "%[1]s %[2]s dir die Aufgabe zugewiesen.",
	"a.assignee.self":       "%[1]s %[2]s die Aufgabe übernommen.",
	"a.assignee.none":       "%[1]s %[2]s die Zuweisung an %[3]s aufgehoben.",
	"a.assignee.left":       "%[1]s %[2]s die Aufgabe abgegeben.",
	"a.due.set":             "%[1]s %[2]s die Fälligkeit auf den %[4]s gesetzt.",
	"a.due.moved":           "%[1]s %[2]s die Fälligkeit vom %[3]s auf den %[4]s verschoben.",
	"a.due.none":            "%[1]s %[2]s die Fälligkeit entfernt.",
	"a.start.set":           "%[1]s %[2]s den geplanten Beginn auf den %[4]s gesetzt.",
	"a.start.moved":         "%[1]s %[2]s den geplanten Beginn vom %[3]s auf den %[4]s verschoben.",
	"a.start.none":          "%[1]s %[2]s den geplanten Beginn entfernt.",
	"a.parent.set":          "%[1]s %[2]s die Aufgabe zur Teilaufgabe von %[4]s gemacht.",
	"a.parent.none":         "%[1]s %[2]s die Aufgabe eigenständig gemacht (vorher Teilaufgabe von %[3]s).",
	"a.dep.added.waits":     "%[1]s %[2]s festgelegt: Die Aufgabe wartet auf %[3]s.",
	"a.optdep.added":        "%[1]s %[2]s festgelegt: Die Aufgabe ist nur nötig, wenn bei %[3]s die Wahl auf %[4]s fällt.",
	"a.optdep.added.ref":    "%[1]s %[2]s festgelegt: Die Aufgabe hängt von einer Entscheidung in %[3]s ab.",
	"a.optdep.removed":      "%[1]s %[2]s festgelegt: Die Aufgabe hängt nicht mehr davon ab, ob bei %[3]s die Wahl auf %[4]s fällt.",
	"a.optdep.removed.ref":  "%[1]s %[2]s festgelegt: Die Aufgabe hängt nicht mehr von einer Entscheidung in %[3]s ab.",
	"a.decdep.added":        "%[1]s %[2]s festgelegt: Die Aufgabe wartet auf die Entscheidung %[3]s.",
	"a.decdep.added.ref":    "%[1]s %[2]s festgelegt: Die Aufgabe wartet auf eine Entscheidung in %[3]s.",
	"a.decdep.removed":      "%[1]s %[2]s festgelegt: Die Aufgabe wartet nicht mehr auf die Entscheidung %[3]s.",
	"a.decdep.removed.ref":  "%[1]s %[2]s festgelegt: Die Aufgabe wartet nicht mehr auf eine Entscheidung in %[3]s.",
	"a.dep.added.blocks":    "%[1]s %[2]s festgelegt: %[3]s wartet auf diese Aufgabe.",
	"a.dep.removed.waits":   "%[1]s %[2]s festgelegt: Die Aufgabe wartet nicht mehr auf %[3]s.",
	"a.dep.removed.blocks":  "%[1]s %[2]s festgelegt: %[3]s wartet nicht mehr auf diese Aufgabe.",
	"a.subtask_added":       "%[1]s %[2]s die Teilaufgabe %[3]s hinzugefügt.",
	"a.subtasks_added":      "%[1]s %[2]s %[4]d Teilaufgaben hinzugefügt: %[3]s.",
	"a.attachment_added":    "%[1]s %[2]s %[3]s angehängt.",
	"a.shopping.added":      "%[1]s %[2]s %[3]s auf die Einkaufsliste gesetzt.",
	"a.shopping.removed":    "%[1]s %[2]s %[3]s von der Einkaufsliste gestrichen.",
	"a.shopping.bought":     "%[1]s %[2]s %[3]s gekauft.",
	"a.shopping.ordered":    "%[1]s %[2]s %[3]s bestellt.",
	"a.shopping.open":       "%[1]s %[2]s %[3]s wieder auf „offen“ gesetzt.",
	"a.shopping.changed":    "%[1]s %[2]s %[3]s auf der Einkaufsliste geändert.",
	"a.decision.added":      "%[1]s %[2]s eine Entscheidung angelegt: %[3]s",
	"a.decision.decided":    "%[1]s %[2]s entschieden: %[3]s → %[4]s.",
	"a.decision.reopened":   "%[1]s %[2]s die Entscheidung %[3]s wieder geöffnet.",
	"a.decision.removed":    "%[1]s %[2]s die Entscheidung %[3]s gelöscht.",
	"a.commission.added":    "%[1]s %[2]s eine Beauftragung angelegt%[3]s.",
	"a.commission.removed":  "%[1]s %[2]s die Beauftragung%[3]s gelöscht.",
	"a.commission.changed":  "%[1]s %[2]s die Beauftragung%[3]s geändert.",
	"a.commission.state":    "%[1]s %[2]s die Beauftragung%[3]s auf „%[4]s“ gesetzt.",
	"a.commission.date":     "%[1]s %[2]s den Termin der Beauftragung%[3]s auf den %[4]s gelegt.",
	"a.commission.time":     "%[1]s %[2]s den Termin der Beauftragung%[3]s auf %[4]s gelegt.",
	"a.commission.payment":  "%[1]s %[2]s eine Zahlung zur Beauftragung%[3]s eingetragen.",
	"a.commission.moved.to": "%[1]s %[2]s die Beauftragung%[3]s zu %[4]s verschoben.",
	"a.commission.moved.in": "%[1]s %[2]s die Beauftragung%[3]s von %[4]s hierher verschoben.",
	"commission.label":      " (%s)",
	"time":                  "%s Uhr",

	"priority.low": "Niedrig", "priority.medium": "Mittel", "priority.high": "Hoch", "priority.urgent": "Dringend",
	"commission.planned": "geplant", "commission.requested": "Angebot angefragt", "commission.quoted": "Angebot erhalten",
	"commission.commissioned": "beauftragt", "commission.done": "erledigt", "commission.rejected": "abgelehnt",
	"image": "Bild",

	// The summary.
	"digest.subject.daily":    "Heute in BeeProject: %s",
	"digest.subject.weekly":   "Deine Woche in BeeProject: %s",
	"digest.count.next.1":     "%d nächste Aufgabe",
	"digest.count.next.n":     "%d nächste Aufgaben",
	"digest.count.due.1":      "%d fällig",
	"digest.count.due.n":      "%d fällig",
	"digest.count.waiting.1":  "%d wartet",
	"digest.count.waiting.n":  "%d warten",
	"digest.count.news.1":     "%d Neuigkeit",
	"digest.count.news.n":     "%d Neuigkeiten",
	"digest.intro.daily":      "das steht heute an:",
	"digest.intro.weekly":     "das steht diese Woche an:",
	"digest.next":             "Als Nächstes",
	"digest.due":              "Fällig",
	"digest.waiting":          "Wartet",
	"digest.also":             "Außerdem",
	"digest.news":             "Neu seit der letzten Zusammenfassung",
	"digest.news.changes.1":   "%d Neuigkeit",
	"digest.news.changes.n":   "%d Neuigkeiten",
	"digest.more.1":           "… und %d weitere",
	"digest.more.n":           "… und %d weitere",
	"digest.unassigned.1":     "%d Aufgabe, die als Nächstes dran wäre, ist noch niemandem zugewiesen",
	"digest.unassigned.n":     "%d Aufgaben, die als Nächstes dran wären, sind noch niemandem zugewiesen",
	"digest.shopping.1":       "%d Artikel zu kaufen",
	"digest.shopping.n":       "%d Artikel zu kaufen",
	"digest.decisions.1":      "%d offene Entscheidung",
	"digest.decisions.n":      "%d offene Entscheidungen",
	"digest.target.future.1":  "Noch %d Tag bis zum %s",
	"digest.target.future.n":  "Noch %d Tage bis zum %s",
	"digest.target.today":     "Heute ist der große Tag",
	"digest.due.overdue.1":    "seit %d Tag überfällig",
	"digest.due.overdue.n":    "seit %d Tagen überfällig",
	"digest.due.today":        "heute fällig",
	"digest.due.tomorrow":     "morgen fällig",
	"digest.due.on":           "fällig am %s, %s",
	"digest.nobody":           "niemandem zugewiesen",
	"digest.waits.for":        "wartet auf %s",
	"digest.decision":         "die Entscheidung %s",
	"digest.decision.of":      "eine Entscheidung in %s",
	"digest.waits.for.more.1": "wartet auf %[2]s und %[1]d weitere Sache",
	"digest.waits.for.more.n": "wartet auf %[2]s und %[1]d weitere Dinge",
	"digest.provider.date":    "%s kommt am %s",
	"digest.provider.booked":  "%s ist beauftragt, Termin offen",
	"digest.provider.quote":   "Angebot angefragt bei %s",
	"digest.provider.quotes":  "Angebote angefragt",
	"digest.provider.anon":    "der Dienstleister",
	"digest.todo":             "Zur Aufgabenliste",
	"digest.why.daily":        "Du bekommst diese Zusammenfassung jeden Tag, weil du sie in deinen Einstellungen eingeschaltet hast.",
	"digest.why.weekly":       "Du bekommst diese Zusammenfassung einmal pro Woche, weil du sie in deinen Einstellungen eingeschaltet hast.",

	// The test message to a phone.
	"push.test.title": "Es klappt",
	"push.test.body":  "So sieht es aus, wenn BeeProject dir Bescheid gibt.",

	// The test mail and the unsubscribe page.
	"test.subject":         "Testmail von BeeProject",
	"test.body":            "diese Mail zeigt, dass BeeProject dir Mails schicken kann. Benachrichtigungen und die Zusammenfassung kommen an diese Adresse.",
	"unsub.title":          "Mails abbestellen",
	"unsub.ask.bundle":     "Möchtest du keine Mails mehr über Neuigkeiten zu deinen Aufgaben bekommen?",
	"unsub.ask.digest":     "Möchtest du die Zusammenfassung nicht mehr bekommen?",
	"unsub.button":         "Abbestellen",
	"unsub.done.bundle":    "Erledigt: Du bekommst keine Mails mehr über Neuigkeiten zu deinen Aufgaben. In BeeProject siehst du sie weiterhin.",
	"unsub.done.digest":    "Erledigt: Du bekommst keine Zusammenfassung mehr.",
	"unsub.back":           "Du kannst das jederzeit in den Einstellungen wieder einschalten.",
	"unsub.invalid":        "Dieser Link ist nicht gültig.",
	"unsub.invalid.detail": "Du kannst die Mails in BeeProject in deinen Einstellungen abbestellen.",
}

var english = map[string]string{
	"and": "and", "someone": "Someone", "has.1": "", "has.n": "",
	"hello":      "Hello %s,",
	"hello.anon": "Hello,",

	"bundle.subject.one":      "%s – %s",
	"bundle.subject.task.1":   "%[2]s – %[1]d update",
	"bundle.subject.task.n":   "%[2]s – %[1]d updates",
	"bundle.subject.project":  "%d updates in %s",
	"bundle.subject.projects": "%d updates in %d projects",
	"bundle.intro.1":          "there is one update in BeeProject:",
	"bundle.intro.n":          "there are %d updates in BeeProject:",
	"bundle.more.lines.1":     "and %d more change",
	"bundle.more.lines.n":     "and %d more changes",
	"bundle.more.tasks.1":     "… and %d more task with updates.",
	"bundle.more.tasks.n":     "… and %d more tasks with updates.",
	"bundle.more.link":        "See all notifications",
	"bundle.why":              "You get this mail because you watch these tasks or take part in them. What you have already read in BeeProject is not mailed.",
	"open":                    "Open BeeProject",
	"open.task":               "Open the task",
	"settings":                "Notification settings",
	"unsubscribe.bundle":      "Unsubscribe from these mails",
	"unsubscribe.digest":      "Unsubscribe from the summary",

	"n.assigned":            "%[1]s assigned the task to you.",
	"n.mentioned":           "%[1]s mentioned you.",
	"n.mentioned.comment":   "%[1]s mentioned you in a comment:",
	"n.mentioned.text":      "%[1]s mentioned you in the description.",
	"n.commented":           "%[1]s commented:",
	"n.commented.gone":      "%[1]s commented.",
	"n.unblocked":           "Nothing blocks the task any more: you can start.",
	"n.changed":             "%[1]s changed the task.",
	"a.task_created":        "%[1]s created the task.",
	"a.title_changed":       "%[1]s renamed the task (it was %[3]s).",
	"a.description_changed": "%[1]s changed the description.",
	"a.status_followed":     "The task went from %[1]s to %[2]s with its subtasks.",
	"a.status_changed":      "%[1]s moved the task from %[3]s to %[4]s.",
	"a.priority_changed":    "%[1]s changed the priority from %[3]s to %[4]s.",
	"a.assignee.to":         "%[1]s assigned the task to %[4]s.",
	"a.assignee.you":        "%[1]s assigned the task to you.",
	"a.assignee.self":       "%[1]s took the task.",
	"a.assignee.none":       "%[1]s unassigned %[3]s.",
	"a.assignee.left":       "%[1]s is no longer on the task.",
	"a.due.set":             "%[1]s set the due date to %[4]s.",
	"a.due.moved":           "%[1]s moved the due date from %[3]s to %[4]s.",
	"a.due.none":            "%[1]s removed the due date.",
	"a.start.set":           "%[1]s set the planned start to %[4]s.",
	"a.start.moved":         "%[1]s moved the planned start from %[3]s to %[4]s.",
	"a.start.none":          "%[1]s removed the planned start.",
	"a.parent.set":          "%[1]s made the task a subtask of %[4]s.",
	"a.parent.none":         "%[1]s made the task stand on its own (it was a subtask of %[3]s).",
	"a.dep.added.waits":     "%[1]s noted that the task waits for %[3]s.",
	"a.optdep.added":        "%[1]s noted that the task is only needed if %[4]s is chosen for %[3]s.",
	"a.optdep.added.ref":    "%[1]s noted that the task depends on a decision in %[3]s.",
	"a.optdep.removed":      "%[1]s noted that the task no longer depends on %[4]s being chosen for %[3]s.",
	"a.optdep.removed.ref":  "%[1]s noted that the task no longer depends on a decision in %[3]s.",
	"a.decdep.added":        "%[1]s noted that the task waits for the decision %[3]s.",
	"a.decdep.added.ref":    "%[1]s noted that the task waits for a decision in %[3]s.",
	"a.decdep.removed":      "%[1]s noted that the task no longer waits for the decision %[3]s.",
	"a.decdep.removed.ref":  "%[1]s noted that the task no longer waits for a decision in %[3]s.",
	"a.dep.added.blocks":    "%[1]s noted that %[3]s waits for this task.",
	"a.dep.removed.waits":   "%[1]s noted that the task no longer waits for %[3]s.",
	"a.dep.removed.blocks":  "%[1]s noted that %[3]s no longer waits for this task.",
	"a.subtask_added":       "%[1]s added the subtask %[3]s.",
	"a.subtasks_added":      "%[1]s added %[4]d subtasks: %[3]s.",
	"a.attachment_added":    "%[1]s attached %[3]s.",
	"a.shopping.added":      "%[1]s put %[3]s on the shopping list.",
	"a.shopping.removed":    "%[1]s took %[3]s off the shopping list.",
	"a.shopping.bought":     "%[1]s bought %[3]s.",
	"a.shopping.ordered":    "%[1]s ordered %[3]s.",
	"a.shopping.open":       "%[1]s set %[3]s back to “open”.",
	"a.shopping.changed":    "%[1]s changed %[3]s on the shopping list.",
	"a.decision.added":      "%[1]s added a decision: %[3]s",
	"a.decision.decided":    "%[1]s decided: %[3]s → %[4]s.",
	"a.decision.reopened":   "%[1]s reopened the decision %[3]s.",
	"a.decision.removed":    "%[1]s deleted the decision %[3]s.",
	"a.commission.added":    "%[1]s added a booking%[3]s.",
	"a.commission.removed":  "%[1]s deleted the booking%[3]s.",
	"a.commission.changed":  "%[1]s changed the booking%[3]s.",
	"a.commission.state":    "%[1]s set the booking%[3]s to “%[4]s”.",
	"a.commission.date":     "%[1]s set the appointment of the booking%[3]s to %[4]s.",
	"a.commission.time":     "%[1]s set the time of the appointment of the booking%[3]s to %[4]s.",
	"a.commission.payment":  "%[1]s recorded a payment for the booking%[3]s.",
	"a.commission.moved.to": "%[1]s moved the booking%[3]s to %[4]s.",
	"a.commission.moved.in": "%[1]s moved the booking%[3]s here from %[4]s.",
	"commission.label":      " (%s)",
	"time":                  "%s",

	"priority.low": "low", "priority.medium": "medium", "priority.high": "high", "priority.urgent": "urgent",
	"commission.planned": "planned", "commission.requested": "quote requested", "commission.quoted": "quote received",
	"commission.commissioned": "booked", "commission.done": "done", "commission.rejected": "declined",
	"image": "image",

	"digest.subject.daily":    "Today in BeeProject: %s",
	"digest.subject.weekly":   "Your week in BeeProject: %s",
	"digest.count.next.1":     "%d next task",
	"digest.count.next.n":     "%d next tasks",
	"digest.count.due.1":      "%d due",
	"digest.count.due.n":      "%d due",
	"digest.count.waiting.1":  "%d waiting",
	"digest.count.waiting.n":  "%d waiting",
	"digest.count.news.1":     "%d update",
	"digest.count.news.n":     "%d updates",
	"digest.intro.daily":      "here is what is up today:",
	"digest.intro.weekly":     "here is what is up this week:",
	"digest.next":             "Next",
	"digest.due":              "Due",
	"digest.waiting":          "Waiting",
	"digest.also":             "Also",
	"digest.news":             "New since the last summary",
	"digest.news.changes.1":   "%d update",
	"digest.news.changes.n":   "%d updates",
	"digest.more.1":           "… and %d more",
	"digest.more.n":           "… and %d more",
	"digest.unassigned.1":     "%d task that is up next has nobody assigned",
	"digest.unassigned.n":     "%d tasks that are up next have nobody assigned",
	"digest.shopping.1":       "%d item to buy",
	"digest.shopping.n":       "%d items to buy",
	"digest.decisions.1":      "%d open decision",
	"digest.decisions.n":      "%d open decisions",
	"digest.target.future.1":  "%d day to go until %s",
	"digest.target.future.n":  "%d days to go until %s",
	"digest.target.today":     "Today is the big day",
	"digest.due.overdue.1":    "%d day overdue",
	"digest.due.overdue.n":    "%d days overdue",
	"digest.due.today":        "due today",
	"digest.due.tomorrow":     "due tomorrow",
	"digest.due.on":           "due %s, %s",
	"digest.nobody":           "nobody assigned",
	"digest.waits.for":        "waits for %s",
	"digest.decision":         "the decision %s",
	"digest.decision.of":      "a decision in %s",
	"digest.waits.for.more.1": "waits for %[2]s and %[1]d more thing",
	"digest.waits.for.more.n": "waits for %[2]s and %[1]d more things",
	"digest.provider.date":    "%s comes on %s",
	"digest.provider.booked":  "%s is booked, no date yet",
	"digest.provider.quote":   "quote requested from %s",
	"digest.provider.quotes":  "quotes requested",
	"digest.provider.anon":    "the provider",
	"digest.todo":             "Open the todo list",
	"digest.why.daily":        "You get this summary every day because you switched it on in your settings.",
	"digest.why.weekly":       "You get this summary once a week because you switched it on in your settings.",

	"push.test.title": "It works",
	"push.test.body":  "This is what it looks like when BeeProject lets you know.",

	"test.subject":         "Test mail from BeeProject",
	"test.body":            "this mail shows that BeeProject can send you mail. Notifications and the summary go to this address.",
	"unsub.title":          "Unsubscribe",
	"unsub.ask.bundle":     "Do you want to stop getting mails about updates on your tasks?",
	"unsub.ask.digest":     "Do you want to stop getting the summary?",
	"unsub.button":         "Unsubscribe",
	"unsub.done.bundle":    "Done: you will get no more mails about updates on your tasks. You still see them in BeeProject.",
	"unsub.done.digest":    "Done: you will get no more summaries.",
	"unsub.back":           "You can switch it on again in your settings at any time.",
	"unsub.invalid":        "This link is not valid.",
	"unsub.invalid.detail": "You can unsubscribe in your settings in BeeProject.",
}

var (
	mdImage    = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	mdLink     = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	mdFence    = regexp.MustCompile("(?m)^\\s*(```|~~~).*$")
	mdLead     = regexp.MustCompile(`(?m)^\s{0,3}(#{1,6}\s+|>\s?|[-*+]\s+(\[[ xX]\]\s+)?|\d+[.)]\s+)`)
	mdEmphasis = regexp.MustCompile("(\\*\\*|__|~~|`)")
	htmlTag    = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
)

// excerpt turns markdown into a short plain text for a mail: the words stay, the markup goes,
// at most max characters. The result is text; the templates escape it like any other.
func (l *lang) excerpt(markdown string, max int) string {
	s := mdImage.ReplaceAllStringFunc(markdown, func(m string) string {
		if alt := mdImage.FindStringSubmatch(m)[1]; alt != "" {
			return "[" + alt + "]"
		}
		return "[" + l.t("image") + "]"
	})
	s = mdLink.ReplaceAllString(s, "$1")
	s = mdFence.ReplaceAllString(s, "")
	s = mdLead.ReplaceAllString(s, "")
	s = mdEmphasis.ReplaceAllString(s, "")
	s = htmlTag.ReplaceAllString(s, "")
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > max {
		r := []rune(s)[:max]
		// Cut at a word if one ends near by.
		if i := strings.LastIndexByte(string(r), ' '); i > len(string(r))*2/3 {
			r = []rune(string(r)[:i])
		}
		s = strings.TrimRight(string(r), " ,;:") + " …"
	}
	return s
}
