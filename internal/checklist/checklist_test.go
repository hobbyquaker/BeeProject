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

func BenchmarkCount(b *testing.B) {
	text := strings.Repeat("Some words about what is to be done.\n\n- [ ] first **thing**\n- [x] second [thing](https://example.org)\n\n", 10)
	for b.Loop() {
		Count(text)
	}
}
