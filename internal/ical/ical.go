// Package ical writes a calendar as iCalendar (RFC 5545), for programs that subscribe to it.
//
// Most events last whole days. A DATE value has no time zone, "12 January" is that day wherever the
// reader is (RFC 5545, 3.3.4 and 3.6.1), so nobody's zone can move an event to the day before.
//
// An event with a time of day is written in UTC (3.3.5, form 2), and the reader's program shows it on
// its own clock. That needs no VTIMEZONE, which only recurring events cannot do without. A "floating"
// time (form 1) has no zone, and programs differ in which one they take it for.
package ical

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ContentType is the media type of what Encode returns.
const ContentType = "text/calendar; charset=utf-8"

// Calendar is a published calendar.
type Calendar struct {
	Name    string
	Refresh time.Duration // how often to look again, in whole minutes: a wish, not every program heeds it
	Events  []Event
}

// Event is something that lasts whole days, or from one time of day to another.
type Event struct {
	UID         string
	Changed     time.Time // when what it shows last changed
	First, Last time.Time // the days, both included; only the date counts
	Start, End  time.Time // the moments, for an event with a time: then First and Last do not count
	Summary     string
	Description string
	URL         string
	Tentative   bool // not fixed yet
}

// UID makes the identifier of an event from what it is about: always the same for the same thing, so
// that a program updates its event instead of adding another. RFC 7986 (5.3) wants a UUID, and nothing in
// it that tells the host or the user: this one is a keyed hash in the form of a UUID (version 8).
func UID(key []byte, kind string, id int64) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("beeproject calendar\n" + kind + "\n" + strconv.FormatInt(id, 10)))
	b := mac.Sum(nil)[:16]
	b[6] = b[6]&0x0f | 0x80
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Encode writes the calendar.
func (c Calendar) Encode() []byte {
	var w writer
	w.line("BEGIN:VCALENDAR")
	w.line("VERSION:2.0")
	w.line("PRODID:-//BeeProject//BeeProject//EN")
	w.line("CALSCALE:GREGORIAN")
	// The name and the interval twice: as RFC 7986 has them, and as the programs knew them before.
	w.text("NAME", c.Name)
	w.text("X-WR-CALNAME", c.Name)
	if m := int(c.Refresh / time.Minute); m > 0 {
		w.line(fmt.Sprintf("REFRESH-INTERVAL;VALUE=DURATION:PT%dM", m))
		w.line(fmt.Sprintf("X-PUBLISHED-TTL:PT%dM", m))
	}
	if len(c.Events) == 0 {
		// A calendar has at least one component (RFC 5545, 3.6). A time zone is one that shows nothing.
		w.line("BEGIN:VTIMEZONE")
		w.line("TZID:UTC")
		w.line("BEGIN:STANDARD")
		w.line("DTSTART:19700101T000000")
		w.line("TZOFFSETFROM:+0000")
		w.line("TZOFFSETTO:+0000")
		w.line("END:STANDARD")
		w.line("END:VTIMEZONE")
	}
	for _, e := range c.Events {
		w.line("BEGIN:VEVENT")
		w.line("UID:" + e.UID)
		// Without a METHOD, DTSTAMP is the time of the last change (RFC 5545, 3.8.7.2).
		w.line("DTSTAMP:" + utc(e.Changed))
		if !e.Start.IsZero() {
			w.line("DTSTART:" + utc(e.Start))
			if e.End.After(e.Start) { // it must be (3.8.2.2)
				w.line("DTEND:" + utc(e.End))
			}
		} else {
			w.line("DTSTART;VALUE=DATE:" + e.First.Format("20060102"))
			// The end is the day after the last one: DTEND is not part of the event any more.
			if end := e.Last.AddDate(0, 0, 1); end.Year() <= 9999 {
				w.line("DTEND;VALUE=DATE:" + end.Format("20060102"))
			}
		}
		w.text("SUMMARY", e.Summary)
		if e.Description != "" {
			w.text("DESCRIPTION", e.Description)
		}
		if e.URL != "" {
			w.line("URL:" + e.URL)
		}
		if e.Tentative {
			w.line("STATUS:TENTATIVE")
		} else {
			w.line("STATUS:CONFIRMED")
		}
		// Something is due that day, or somebody comes: whether that keeps the reader busy, only they know.
		w.line("TRANSP:TRANSPARENT")
		w.line("END:VEVENT")
	}
	w.line("END:VCALENDAR")
	return w.buf.Bytes()
}

func utc(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

type writer struct{ buf bytes.Buffer }

// text writes a property of the type TEXT.
func (w *writer) text(name, value string) { w.line(name + ":" + escape(value)) }

// maxLine is the length of a line in bytes, without its end.
const maxLine = 75

// line writes a content line with CRLF, folded where it is too long, and never within a character.
func (w *writer) line(s string) {
	room := maxLine
	for len(s) > room {
		cut := room
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		w.buf.WriteString(s[:cut])
		w.buf.WriteString("\r\n ")
		s, room = s[cut:], maxLine-1 // the blank counts
	}
	w.buf.WriteString(s)
	w.buf.WriteString("\r\n")
}

var escaper = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`)

// escape makes a TEXT value of any string: nothing in a title can end the line or the property.
func escape(s string) string {
	s = escaper.Replace(strings.ToValidUTF8(s, "\uFFFD"))
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\t' {
			return -1
		}
		return r
	}, s)
}
