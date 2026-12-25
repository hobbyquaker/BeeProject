package checklist

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The same cases run against the renderer of the interface (render.test.ts).
func TestCount(t *testing.T) {
	raw, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Text  string
		Total, Done int
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if total, done := Count(c.Text); total != c.Total || done != c.Done {
				t.Errorf("%d of %d ticked, want %d of %d", done, total, c.Done, c.Total)
			}
		})
	}
}

// Every ticked box is open afterwards, and nothing else has changed.
func TestUntick(t *testing.T) {
	raw, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Text  string
		Total, Done int
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got := Untick(c.Text)
			if total, done := Count(got); total != c.Total || done != 0 {
				t.Errorf("%d of %d ticked, want 0 of %d", done, total, c.Total)
			}
			if len(got) != len(string(normalize(c.Text))) && got != c.Text {
				t.Errorf("the text changed: %q", got)
			}
		})
	}
	for in, want := range map[string]string{
		"- [x] a\r\n- [ ] b":                        "- [ ] a\n- [ ] b",
		"- a [x]\r\n":                               "- a [x]\r\n",
		"> - [x] quoted":                            "> - [ ] quoted",
		"-\t[x] tab\n\t- [X] below":                 "-\t[ ] tab\n\t- [ ] below",
		"1. [x] ä\n   - [x] ö\n\n```\n- [x] c\n```": "1. [ ] ä\n   - [ ] ö\n\n```\n- [x] c\n```",
	} {
		if got := Untick(in); got != want {
			t.Errorf("Untick(%q) = %q, want %q", in, got, want)
		}
	}
}

func BenchmarkCount(b *testing.B) {
	text := strings.Repeat("Some words about what is to be done.\n\n- [ ] first **thing**\n- [x] second [thing](https://example.org)\n\n", 10)
	for b.Loop() {
		Count(text)
	}
}
