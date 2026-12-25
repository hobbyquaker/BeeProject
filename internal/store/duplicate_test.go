package store

import "testing"

// Which day of the month a repeating task is meant for, once its date has moved.
func TestMovedDay(t *testing.T) {
	for _, c := range []struct {
		name, date, target string // the target date was 2027-06-15
		day                int
		want               int
	}{
		{"the 31st, a year on", "2027-02-28", "2028-06-14", 31, 31},
		{"the 31st, into a leap year", "2027-02-28", "2028-06-15", 31, 31},
		{"the 31st, on 30 April", "2027-02-28", "2027-08-15", 31, 31},
		{"the 31st, back on a 31st", "2027-02-28", "2027-07-16", 31, 0},
		{"a week on", "2027-02-28", "2027-06-22", 31, 0},
		{"29 February, a year on", "2027-02-28", "2028-06-14", 29, 29},
		{"29 February, on one", "2027-02-28", "2028-06-15", 29, 0},
		{"29 February itself, a year on", "2028-02-29", "2028-06-14", 0, 29},
		{"the 31st itself, on the last day of a shorter month", "2027-03-31", "2027-07-15", 0, 31},
		{"the 28th is the 28th", "2027-02-28", "2028-06-14", 0, 0},
		{"any day", "2027-05-10", "2028-06-15", 0, 0},
	} {
		d := &duplication{in: DuplicateProject{TargetDate: &c.target}, days: daysBetween("2027-06-15", c.target)}
		var day *int
		if c.day != 0 {
			day = &c.day
		}
		got := 0
		if p := d.movedDay(&c.date, day); p != nil {
			got = *p
		}
		if got != c.want {
			t.Errorf("%s: %s, meaning the %d, want %d", c.name, *d.moved(&c.date), got, c.want)
		}
	}
	if d := (&duplication{}).movedDay(new("2027-01-31"), nil); d != nil {
		t.Errorf("without dates: %d", *d)
	}
}
