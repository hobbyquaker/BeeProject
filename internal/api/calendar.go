package api

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/ical"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// The calendar subscription (item 99; docs/api.md, Calendar).
func (a *API) registerCalendarRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /me/calendar", a.getCalendar)
	a.route(mux, "POST /me/calendar", a.newCalendar)
	a.route(mux, "PATCH /me/calendar", a.patchCalendar)
	a.route(mux, "DELETE /me/calendar", a.deleteCalendar)
}

// calendarPath is where the feeds are. What follows it is a secret: see logPath.
const calendarPath = "/calendar/"

type calendarBody struct {
	Feed *store.CalendarFeed `json:"feed"`          // null: no link
	URL  string              `json:"url,omitempty"` // only in the answer that made the link
}

func (a *API) getCalendar(w http.ResponseWriter, r *http.Request) error {
	f, err := a.store.CalendarFeedOf(r.Context(), currentUser(r).ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, calendarBody{Feed: f})
	return nil
}

func (a *API) newCalendar(w http.ResponseWriter, r *http.Request) error {
	token, f, err := a.store.NewCalendarFeed(r.Context(), currentUser(r).ID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, calendarBody{Feed: f, URL: a.cfg.BaseURL + calendarPath + token + ".ics"})
	return nil
}

func (a *API) patchCalendar(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		AllTasks     httpx.Optional[bool] `json:"all_tasks"`
		Appointments httpx.Optional[bool] `json:"appointments"`
		TargetDates  httpx.Optional[bool] `json:"target_dates"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	v.Check(!in.AllTasks.Null, "all_tasks", "must not be null")
	v.Check(!in.Appointments.Null, "appointments", "must not be null")
	v.Check(!in.TargetDates.Null, "target_dates", "must not be null")
	if err := v.Err(); err != nil {
		return err
	}
	f, err := a.store.UpdateCalendarFeed(r.Context(), currentUser(r).ID, in.AllTasks.Ptr(), in.Appointments.Ptr(), in.TargetDates.Ptr())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, calendarBody{Feed: f})
	return nil
}

func (a *API) deleteCalendar(w http.ResponseWriter, r *http.Request) error {
	if err := a.store.DeleteCalendarFeed(r.Context(), currentUser(r).ID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleCalendar serves GET /calendar/{token}.ics.
//
// It works without a session, because a calendar program has none: the token is the whole
// authority, and all it can do is read these dates. Cookies are ignored. Every failure that has to
// do with the token is the same answer, so nobody learns whether a link exists or once did; the limit
// counts before the token is looked up, for the same reason. The token is in the path, so nothing here
// may log it: the request log leaves it out (logPath), and errors are logged without the path.
func (a *API) handleCalendar(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	token, ok := strings.CutSuffix(r.PathValue("file"), ".ics")
	if !ok || !store.ValidCalendarToken(token) {
		httpx.WriteError(w, r, httpx.NotFound("not found"))
		return
	}
	if !a.calendarLimit.allow(token, time.Now()) {
		h.Set("Retry-After", "60")
		httpx.WriteError(w, r, &httpx.Error{Status: http.StatusTooManyRequests, Code: httpx.CodeConflict, Message: "too many requests; try again in a minute"})
		return
	}
	body, err := a.calendar(r, token)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, r, httpx.NotFound("not found"))
		return
	}
	if err != nil {
		if r.Context().Err() == nil {
			a.log.Error("calendar feed failed", "err", err)
		}
		// Not through WriteError, which logs the path.
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]any{"error": &httpx.Error{Code: httpx.CodeInternal, Message: "internal error"}})
		return
	}
	h.Set("Content-Type", ical.ContentType)
	h.Set("Content-Disposition", `inline; filename="beeproject.ics"`) // else a download is named after the token
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.Write(body) //nolint:errcheck // the client went away
}

// calendarRefresh is how often a calendar is asked to look again.
const calendarRefresh = time.Hour

type calendarText struct{ target, targetOf, project, task, open, from string }

var calendarTexts = map[string]calendarText{
	"en": {"Target date", "Target date of the project", "Project", "Task", "not booked yet", "from %s"},
	"de": {"Zieltermin", "Zieltermin des Projekts", "Projekt", "Aufgabe", "noch nicht beauftragt", "ab %s Uhr"},
}

// calendar builds the feed behind a token from what its owner may see right now.
func (a *API) calendar(r *http.Request, token string) ([]byte, error) {
	ctx, q := r.Context(), a.store.DB()
	feed, err := a.store.CalendarFeedByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	settings, err := a.store.UserSettings(ctx, q, feed.UserID)
	if err != nil {
		return nil, err
	}
	// The key of the instance; a label of its own in the hash keeps this use apart from the mails'.
	key, err := a.store.InstanceSecret(ctx, "mail_token_key")
	if err != nil {
		return nil, errors.New("the instance has no key") // not "not found"
	}
	l, ok := calendarTexts[settings.Locale]
	if !ok {
		l = calendarTexts["en"]
	}
	cal := ical.Calendar{Name: "BeeProject", Refresh: calendarRefresh}
	add := func(e ical.Event, kind string, id int64, changed store.Time, first, last, link string) {
		var err1, err2 error
		e.First, err1 = time.Parse(store.DateFormat, first)
		e.Last, err2 = time.Parse(store.DateFormat, last)
		if err1 != nil || err2 != nil {
			return // the API stores no such date
		}
		e.UID, e.Changed, e.URL = ical.UID(key, kind, id), changed.Time, a.cfg.BaseURL+link
		// Also in the text: not every calendar shows the URL of an event.
		e.Description += "\n" + e.URL
		cal.Events = append(cal.Events, e)
	}

	tasks, err := a.store.CalendarTasks(ctx, q, feed.UserID, feed.AllTasks)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		add(ical.Event{Summary: calendarTitle(t), Description: l.project + ": " + t.ProjectName},
			"task", t.ID, t.ChangedAt, t.DueDate, t.DueDate, "/t/"+t.Ref)
	}
	if feed.Appointments {
		list, err := a.store.CalendarAppointments(ctx, q, feed.UserID)
		if err != nil {
			return nil, err
		}
		for _, c := range list {
			e := ical.Event{Summary: c.Title, Tentative: !c.Fixed,
				Description: l.task + ": " + calendarTitle(c.Task) + "\n" + l.project + ": " + c.Task.ProjectName}
			if e.Summary == "" {
				e.Summary = calendarTitle(c.Task)
			}
			if c.Contractor != "" {
				e.Summary = c.Contractor + ": " + e.Summary
			}
			if e.Start, e.End = appointmentTimes(c, settings.Location()); c.StartTime != "" && e.Start.IsZero() {
				e.Summary += " (" + fmt.Sprintf(l.from, c.StartTime) + ")"
			}
			if !c.Fixed {
				e.Summary += " (" + l.open + ")"
			}
			add(e, "appointment", c.ID, c.ChangedAt, c.Start, c.End, "/t/"+c.Task.Ref)
		}
	}
	if feed.TargetDates {
		list, err := a.store.CalendarProjects(ctx, q, feed.UserID)
		if err != nil {
			return nil, err
		}
		for _, p := range list {
			add(ical.Event{Summary: p.Name + " (" + l.target + ")", Description: l.targetOf},
				"target", p.ID, p.ChangedAt, p.TargetDate, p.TargetDate, "/p/"+p.Key)
		}
	}
	return cal.Encode(), nil
}

// appointmentLength is how long an appointment takes in the calendar when nobody said until when.
const appointmentLength = time.Hour

// appointmentTimes says from when to when an appointment is, on the clock of that zone: the person's own, so
// that their calendar shows the time that BeeProject shows them. Zero for one that fills whole days: without
// a time, or over several days with only the hour they come on the first.
func appointmentTimes(c store.CalendarAppointment, zone *time.Location) (start, end time.Time) {
	if c.StartTime == "" || c.EndTime == "" && c.End != c.Start {
		return
	}
	const layout = store.DateFormat + " 15:04"
	start, err := time.ParseInLocation(layout, c.Start+" "+c.StartTime, zone)
	if err != nil {
		return time.Time{}, time.Time{} // the API stores no such time
	}
	if c.EndTime != "" {
		end, err = time.ParseInLocation(layout, c.End+" "+c.EndTime, zone)
	}
	if err != nil || !end.After(start) { // also in the night in which the clocks change
		end = start.Add(appointmentLength)
	}
	return start, end
}

// calendarTitle names a task as it is named wherever it stands alone.
func calendarTitle(t store.CalendarTask) string {
	if t.ParentTitle != "" {
		return t.ParentTitle + ": " + t.Title
	}
	return t.Title
}

var secretPath = regexp.MustCompile(`(?i)(calendar/).+`)

// logPath is the path of a request as it may stand in a log: without the secret of a calendar link,
// however the path is written.
func logPath(r *http.Request) string {
	return secretPath.ReplaceAllString(r.URL.Path, "${1}…")
}

// How often one link may be fetched: several devices of a person share it, and each looks about
// once an hour.
const (
	calendarBurst = 30
	calendarEvery = 2 * time.Second // one more after this long
	calendarLinks = 1024            // how many links are remembered
)

// calendarLimit counts the requests per link, whether the link exists or not. Its zero value is ready.
type calendarLimit struct {
	mu    sync.Mutex
	links map[string]calendarBucket
}

type calendarBucket struct {
	used float64
	at   time.Time
}

func (l *calendarLimit) allow(token string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	left := func(b calendarBucket) float64 {
		return max(0, b.used-float64(now.Sub(b.at))/float64(calendarEvery))
	}
	b, known := l.links[token]
	if !known && len(l.links) >= calendarLinks {
		for k, v := range l.links {
			if left(v) == 0 {
				delete(l.links, k)
			}
		}
		if len(l.links) >= calendarLinks {
			clear(l.links) // somebody makes tokens up: forget them rather than grow
		}
	}
	if l.links == nil {
		l.links = map[string]calendarBucket{}
	}
	used := left(b)
	if used+1 > calendarBurst {
		return false
	}
	l.links[token] = calendarBucket{used + 1, now}
	return true
}
