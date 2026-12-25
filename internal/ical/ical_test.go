package ical

import (
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestEncode(t *testing.T) {
	changed := time.Date(2027, 1, 5, 23, 30, 0, 0, time.FixedZone("CET", 3600))
	got := string(Calendar{Name: "BeeProject", Refresh: time.Hour, Events: []Event{
		{UID: "a", Changed: changed, First: day("2027-02-28"), Last: day("2027-02-28"), Summary: "Bad: Fliesen, weiß; 20\\30", Description: "Projekt: Bad\nhttps://bee.example.org/t/BAD-1", URL: "https://bee.example.org/t/BAD-1"},
		{UID: "b", Changed: changed, First: day("2027-12-30"), Last: day("2028-01-02"), Summary: "x", Tentative: true},
		{UID: "c", Changed: changed, First: day("9999-12-31"), Last: day("9999-12-31"), Summary: "x"},
	}}.Encode())
	want := strings.ReplaceAll(`BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//BeeProject//BeeProject//EN
CALSCALE:GREGORIAN
NAME:BeeProject
X-WR-CALNAME:BeeProject
REFRESH-INTERVAL;VALUE=DURATION:PT60M
X-PUBLISHED-TTL:PT60M
BEGIN:VEVENT
UID:a
DTSTAMP:20270105T223000Z
DTSTART;VALUE=DATE:20270228
DTEND;VALUE=DATE:20270301
SUMMARY:Bad: Fliesen\, weiß\; 20\\30
DESCRIPTION:Projekt: Bad\nhttps://bee.example.org/t/BAD-1
URL:https://bee.example.org/t/BAD-1
STATUS:CONFIRMED
TRANSP:TRANSPARENT
END:VEVENT
BEGIN:VEVENT
UID:b
DTSTAMP:20270105T223000Z
DTSTART;VALUE=DATE:20271230
DTEND;VALUE=DATE:20280103
SUMMARY:x
STATUS:TENTATIVE
TRANSP:TRANSPARENT
END:VEVENT
BEGIN:VEVENT
UID:c
DTSTAMP:20270105T223000Z
DTSTART;VALUE=DATE:99991231
SUMMARY:x
STATUS:CONFIRMED
TRANSP:TRANSPARENT
END:VEVENT
END:VCALENDAR
`, "\n", "\r\n")
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// An event with a time is in UTC, whatever zone its moments come in; without an end it has none.
func TestEncodeTimed(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	summer := time.Date(2027, 7, 12, 14, 0, 0, 0, berlin)
	winter := time.Date(2027, 1, 1, 0, 30, 0, 0, berlin)
	got := string(Calendar{Name: "x", Events: []Event{
		{UID: "a", Changed: summer, First: day("2027-07-12"), Last: day("2027-07-12"), Start: summer, End: summer.Add(90 * time.Minute)},
		{UID: "b", Changed: summer, Start: winter, End: winter},
	}}.Encode())
	for _, want := range []string{"\r\nDTSTART:20270712T120000Z\r\nDTEND:20270712T133000Z\r\n", "\r\nDTSTART:20261231T233000Z\r\nSUMMARY:"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in\n%s", want, got)
		}
	}
	if strings.Contains(got, "VALUE=DATE") || strings.Contains(got, "VTIMEZONE") {
		t.Errorf("got\n%s", got)
	}
}

// Nothing in a title may end its line or start a property of its own, and nothing gets lost.
func TestTextAndFolding(t *testing.T) {
	for _, tc := range []struct{ name, in, out string }{
		{"line breaks", "a\r\nEND:VEVENT\rb\nc", `a\nEND:VEVENT\nb\nc`},
		{"controls", "a\x00b\x1bc\u0085d\te", "abcd\te"},
		{"not UTF-8", "a\xffb", "a\uFFFDb"},
		{"long", strings.Repeat("Straße, ", 40), strings.Repeat(`Straße\, `, 40)},
		{"emoji", strings.Repeat("🐝", 100), strings.Repeat("🐝", 100)},
		{"exactly full", strings.Repeat("x", 75-len("SUMMARY:")), strings.Repeat("x", 75-len("SUMMARY:"))},
		{"blanks at the fold", strings.Repeat(" ", 200), strings.Repeat(" ", 200)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var w writer
			w.text("SUMMARY", tc.in)
			raw := w.buf.String()
			body, ok := strings.CutSuffix(raw, "\r\n")
			if !ok {
				t.Fatal("no CRLF at the end")
			}
			for i, line := range strings.Split(body, "\r\n") {
				if len(line) > 75 || !utf8.ValidString(line) || strings.ContainsAny(line, "\r\n") || i > 0 && line[0] != ' ' {
					t.Errorf("line %d is wrong: %q", i, line)
				}
			}
			if got := strings.ReplaceAll(body, "\r\n ", ""); got != "SUMMARY:"+tc.out {
				t.Errorf("got %q", got)
			}
			if tc.name == "exactly full" && strings.Contains(body, "\r\n") {
				t.Error("folded without need")
			}
		})
	}
}

// RFC 5545, 3.6: at least one component. Nothing planned must not look like a broken calendar.
func TestEmpty(t *testing.T) {
	got := string(Calendar{Name: "x"}.Encode())
	if !strings.Contains(got, "BEGIN:VTIMEZONE\r\n") || strings.Contains(got, "VEVENT") || strings.Contains(got, "REFRESH") {
		t.Errorf("got %s", got)
	}
}

func TestUID(t *testing.T) {
	a := UID([]byte("key"), "task", 1)
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-8[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(a) {
		t.Errorf("not a UUID: %s", a)
	}
	if a != UID([]byte("key"), "task", 1) {
		t.Error("not stable")
	}
	for _, other := range []string{UID([]byte("key"), "task", 2), UID([]byte("key"), "target", 1), UID([]byte("other"), "task", 1)} {
		if other == a {
			t.Error("not unique")
		}
	}
}
