package mail

import (
	"context"
	"strings"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/store"
	"github.com/hobbyquaker/BeeProject/internal/todo"
)

// The summary: per project the reader's next tasks in the order of the todo view, what is due,
// what waits, and counts of what else is open; then what was new on watched tasks since the last
// summary. A summary with nothing in it is not sent.

// Limits per project (and for the news).
const (
	maxDigestNext    = 5
	maxDigestDue     = 8
	maxDigestWaiting = 5
	maxDigestNews    = 6
)

// DigestProject is a project's part of the summary.
type DigestProject struct {
	Name   string
	URL    string // its todo view
	Target string // "12 days to go until …", "" without a target date ahead

	Next        []TaskView
	NextMore    string
	Due         []TaskView
	DueMore     string
	Waiting     []TaskView
	WaitingMore string
	Also        []Link // unassigned work, shopping, decisions
}

// Link is a line that leads somewhere.
type Link struct{ Text, URL string }

// DigestView is everything the summary templates show.
type DigestView struct {
	Lang     string
	Subject  string
	Greeting string
	Intro    string
	Labels   struct{ Next, Due, Waiting, Also, News, Todo string }
	Projects []DigestProject
	News     []TaskView // Note: "3 updates"
	NewsMore string
	Footer   Footer
}

// buildDigest collects the summary for a user. weekly chooses the wording and how far ahead
// "due" looks; now is the moment it is made for, since the moment the last one was made.
// nil if there is nothing to report.
func (s *Service) buildDigest(ctx context.Context, q store.Queryer, st *store.Settings, weekly bool, now, since time.Time) (*DigestView, error) {
	l, k := langOf(st.Locale), links{s.baseURL}
	today := now.In(st.Location()).Format(store.DateFormat)
	day := func(n int) string { return now.In(st.Location()).AddDate(0, 0, n).Format(store.DateFormat) }
	horizon := day(1)
	if weekly {
		horizon = day(7)
	}
	daysBetween := func(a, b string) int {
		x, _ := time.Parse(store.DateFormat, a)
		y, _ := time.Parse(store.DateFormat, b)
		return int(y.Sub(x).Hours()/24 + 0.5)
	}
	dueNote := func(due string) (string, bool) {
		switch {
		case due < today:
			return l.n("digest.due.overdue", daysBetween(due, today)), true
		case due == today:
			return l.t("digest.due.today"), true
		case due == day(1):
			return l.t("digest.due.tomorrow"), false
		}
		d, _ := time.Parse(store.DateFormat, due)
		return l.t("digest.due.on", l.weekday(d), l.date(due)), false
	}

	v := &DigestView{Lang: l.code}
	v.Labels.Next, v.Labels.Due, v.Labels.Waiting = l.t("digest.next"), l.t("digest.due"), l.t("digest.waiting")
	v.Labels.Also, v.Labels.News, v.Labels.Todo = l.t("digest.also"), l.t("digest.news"), l.t("digest.todo")

	projects, err := s.store.Projects(ctx, q, st.UserID, false)
	if err != nil {
		return nil, err
	}
	var nNext, nDue, nWaiting int
	for _, p := range projects {
		ranking, err := s.store.TodoRanking(ctx, q, p.ID)
		if err != nil {
			return nil, err
		}
		turns, err := s.store.CommissionTurns(ctx, q, p.ID)
		if err != nil {
			return nil, err
		}
		// The ids of everything that may be shown, to load the tasks in one go.
		var ids, decisionIDs []int64
		for _, e := range ranking.Entries() {
			ids = append(ids, e.TaskID) // done ones too: an open subtask is named with its parent
			ids = append(ids, e.WaitingFor...)
			decisionIDs = append(decisionIDs, e.Decisions...)
		}
		decisions, err := s.store.DecisionsByID(ctx, q, decisionIDs)
		if err != nil {
			return nil, err
		}
		for _, d := range decisions {
			ids = append(ids, d.TaskID)
		}
		tasks, err := s.store.TaskSummariesFor(ctx, q, st.UserID, ids)
		if err != nil {
			return nil, err
		}
		view := func(t *store.TaskSummary) TaskView {
			tv := TaskView{Title: t.Title, Ref: t.Ref, URL: k.task(t.Ref)}
			if t.ParentID != nil {
				if parent := tasks[*t.ParentID]; parent != nil {
					tv.Parent = parent.Title
				}
			}
			return tv
		}
		name := func(t *store.TaskSummary) string {
			if t.Restricted {
				return t.Ref
			}
			return l.quote(view(t).Name())
		}

		dp := DigestProject{Name: p.Name, URL: k.todo(p.Key)}
		if p.TargetDate != nil && *p.TargetDate >= today {
			if n := daysBetween(today, *p.TargetDate); n == 0 {
				dp.Target = l.t("digest.target.today")
			} else {
				dp.Target = l.n("digest.target.future", n, l.date(*p.TargetDate))
			}
		}
		listed := map[int64]bool{}
		unassigned, nextCut, waitingCut := 0, 0, 0
		for _, e := range ranking.Entries() {
			t := tasks[e.TaskID]
			if !e.Listed || t == nil || t.ProjectID != p.ID {
				continue
			}
			mine := e.AssignedTo(st.UserID)
			switch {
			case e.State == todo.StateNext && turns[e.TaskID].Provider != nil:
				if !mine {
					continue
				}
				nWaiting++
				if len(dp.Waiting) == maxDigestWaiting {
					waitingCut++
					continue
				}
				tv, c := view(t), turns[e.TaskID].Provider
				who := l.t("digest.provider.anon")
				if c.Contractor != nil && c.Contractor.Name != "" {
					who = c.Contractor.Name
				}
				switch {
				case c.State == store.CommissionRequested && c.Contractor == nil:
					tv.Note = l.t("digest.provider.quotes")
				case c.State == store.CommissionRequested:
					tv.Note = l.t("digest.provider.quote", who)
				case c.AppointmentStart != nil:
					date := l.date(*c.AppointmentStart)
					if c.AppointmentStartTime != nil {
						date += ", " + l.t("time", *c.AppointmentStartTime)
					}
					tv.Note = l.t("digest.provider.date", who, date)
				default:
					tv.Note = l.t("digest.provider.booked", who)
				}
				tv.Note = upperFirst(tv.Note)
				dp.Waiting = append(dp.Waiting, tv)
				listed[t.ID] = true
			case e.State == todo.StateNext:
				if len(e.AssigneeIDs) == 0 {
					unassigned++
				}
				if !mine {
					continue
				}
				nNext++
				if len(dp.Next) == maxDigestNext {
					nextCut++
					continue
				}
				tv := view(t)
				if t.DueDate != nil && *t.DueDate <= horizon {
					tv.Note, tv.Hot = dueNote(*t.DueDate)
				}
				dp.Next = append(dp.Next, tv)
				listed[t.ID] = true
			case e.State == todo.StateBlocked:
				if !mine {
					continue
				}
				nWaiting++
				if len(dp.Waiting) == maxDigestWaiting {
					waitingCut++
					continue
				}
				tv := view(t)
				var waits []string // first the decisions: they can be taken right away
				for _, id := range e.Decisions {
					d := decisions[id]
					if d == nil || tasks[d.TaskID] == nil {
						continue
					}
					if h := tasks[d.TaskID]; h.Restricted {
						waits = append(waits, l.t("digest.decision.of", h.Ref))
					} else {
						waits = append(waits, l.t("digest.decision", l.quote(d.Question)))
					}
				}
				for _, id := range e.WaitingFor {
					if b := tasks[id]; b != nil {
						waits = append(waits, name(b))
					}
				}
				switch len(waits) {
				case 0:
				case 1:
					tv.Note = l.t("digest.waits.for", waits[0])
				default:
					tv.Note = l.n("digest.waits.for.more", len(waits)-1, waits[0])
				}
				tv.Note = upperFirst(tv.Note)
				dp.Waiting = append(dp.Waiting, tv)
				listed[t.ID] = true
			}
		}
		// Due: open tasks of the reader, or of nobody, that are not shown above already.
		dueCut := 0
		for _, e := range ranking.Entries() {
			t := tasks[e.TaskID]
			if t == nil || t.ProjectID != p.ID || e.State == todo.StateDone || e.State == todo.StateNotNeeded || t.DueDate == nil || *t.DueDate > horizon {
				continue
			}
			if !e.AssignedTo(st.UserID) && len(e.AssigneeIDs) > 0 {
				continue
			}
			nDue++
			if listed[t.ID] {
				continue
			}
			if len(dp.Due) == maxDigestDue {
				dueCut++
				continue
			}
			tv := view(t)
			tv.Note, tv.Hot = dueNote(*t.DueDate)
			if len(e.AssigneeIDs) == 0 {
				tv.Note += ", " + l.t("digest.nobody")
			}
			tv.Note = upperFirst(tv.Note)
			dp.Due = append(dp.Due, tv)
		}
		for i := range dp.Next {
			dp.Next[i].Note = upperFirst(dp.Next[i].Note)
		}
		if nextCut > 0 {
			dp.NextMore = l.n("digest.more", nextCut)
		}
		if dueCut > 0 {
			dp.DueMore = l.n("digest.more", dueCut)
		}
		if waitingCut > 0 {
			dp.WaitingMore = l.n("digest.more", waitingCut)
		}
		if len(dp.Next)+len(dp.Due)+len(dp.Waiting) == 0 {
			continue // counts alone are not worth a section
		}
		if unassigned > 0 {
			dp.Also = append(dp.Also, Link{l.n("digest.unassigned", unassigned), k.todo(p.Key)})
		}
		shopping, openDecisions, err := s.store.OpenCounts(ctx, q, p.ID)
		if err != nil {
			return nil, err
		}
		if shopping > 0 {
			dp.Also = append(dp.Also, Link{l.n("digest.shopping", shopping), k.project(p.Key) + "/shopping"})
		}
		if openDecisions > 0 {
			dp.Also = append(dp.Also, Link{l.n("digest.decisions", openDecisions), k.project(p.Key) + "/decisions"})
		}
		v.Projects = append(v.Projects, dp)
	}

	// What was new since the last summary, as counts per task.
	changes, err := s.store.NotifiedSince(ctx, q, st.UserID, since)
	if err != nil {
		return nil, err
	}
	nNews := 0
	if len(changes) > 0 {
		ids := make([]int64, len(changes))
		for i, c := range changes {
			ids[i] = c.TaskID
			nNews += c.Count
		}
		tasks, err := s.store.MailTasks(ctx, q, ids)
		if err != nil {
			return nil, err
		}
		cut := 0
		for _, c := range changes {
			t, ok := tasks[c.TaskID]
			if !ok {
				continue
			}
			if len(v.News) == maxDigestNews {
				cut++
				continue
			}
			v.News = append(v.News, TaskView{Parent: t.ParentTitle, Title: t.Title, Ref: t.Ref, URL: k.task(t.Ref),
				Note: l.n("digest.news.changes", c.Count)})
		}
		if cut > 0 {
			v.NewsMore = l.n("digest.more", cut)
		}
	}
	if len(v.Projects) == 0 && len(v.News) == 0 {
		return nil, nil
	}

	var counts []string
	if nNext > 0 {
		counts = append(counts, l.n("digest.count.next", nNext))
	}
	if nDue > 0 {
		counts = append(counts, l.n("digest.count.due", nDue))
	}
	if nWaiting > 0 {
		counts = append(counts, l.n("digest.count.waiting", nWaiting))
	}
	if nNews > 0 && len(counts) < 2 {
		counts = append(counts, l.n("digest.count.news", nNews))
	}
	kind := "daily"
	if weekly {
		kind = "weekly"
	}
	v.Subject = l.t("digest.subject."+kind, strings.Join(counts, ", "))
	v.Greeting = greeting(l, st.Name)
	if len(v.Projects) > 0 {
		v.Intro = l.t("digest.intro." + kind)
	}
	return v, nil
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}
