package store

import "testing"

func TestNextDate(t *testing.T) {
	for _, c := range []struct {
		name, interval, from string
		day                  int
		done, want           string
		keep                 int
	}{
		{"a week", "week", "2027-01-04", 0, "2027-01-04", "2027-01-11", 0},
		{"two weeks, over the new year", "2_weeks", "2026-12-28", 0, "2026-12-28", "2027-01-11", 0},
		{"three months", "3_months", "2026-11-15", 0, "2026-11-15", "2027-02-15", 0},
		{"six months", "6_months", "2027-08-01", 0, "2027-08-01", "2028-02-01", 0},
		{"a year", "year", "2027-03-01", 0, "2027-03-01", "2028-03-01", 0},

		{"done early", "month", "2027-02-10", 0, "2027-01-20", "2027-03-10", 0},
		{"a day late: the weekday stays", "week", "2027-01-04", 0, "2027-01-05", "2027-01-11", 0},
		{"late: the day of the month stays", "month", "2027-01-01", 0, "2027-01-03", "2027-02-01", 0},
		{"done on the next date", "week", "2027-01-04", 0, "2027-01-11", "2027-01-18", 0},
		{"much too late: what has gone by is skipped", "month", "2027-01-31", 0, "2027-04-02", "2027-04-30", 31},
		{"years late", "year", "2020-05-05", 0, "2027-05-05", "2028-05-05", 0},

		{"the 31st in a short month", "month", "2027-01-31", 0, "2027-01-31", "2027-02-28", 31},
		{"and back to the 31st", "month", "2027-02-28", 31, "2027-02-28", "2027-03-31", 0},
		{"the 28th stays the 28th", "month", "2027-02-28", 0, "2027-02-28", "2027-03-28", 0},
		{"the 30th in February", "month", "2027-01-30", 0, "2027-01-30", "2027-02-28", 30},
		{"in a leap year", "month", "2028-01-31", 0, "2028-01-31", "2028-02-29", 31},
		{"half a year from the 31st", "6_months", "2027-08-31", 0, "2027-08-31", "2028-02-29", 31},
		{"29 February", "year", "2028-02-29", 0, "2028-02-29", "2029-02-28", 29},
		{"29 February, three years on", "year", "2031-02-28", 29, "2031-02-28", "2032-02-29", 0},
	} {
		next, keep, ok := nextDate(c.interval, c.from, c.day, c.done)
		kept := 0
		if keep != nil {
			kept = *keep
		}
		if !ok || next != c.want || kept != c.keep {
			t.Errorf("%s: %s, meaning the %d (%v), want %s, meaning the %d", c.name, next, kept, ok, c.want, c.keep)
		}
	}
	for _, c := range [][2]string{{"year", "9999-06-01"}, {"day", "2027-01-01"}, {"week", "soon"}} {
		if next, _, ok := nextDate(c[0], c[1], 0, "2027-01-01"); ok {
			t.Errorf("%v: %s", c, next)
		}
	}
}
