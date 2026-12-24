package mentions

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var people = []Person{
	{1, "Olga Meier"}, {2, "Max"}, {3, "Max Müller"}, {4, "Käte  Öz"}, {5, "Anna Alt"}, {6, "Anna Neu"},
	{7, "Sam Same"}, {8, "Sam Same"}, {9, ""}, {10, "Eva-Maria Kurz"},
}

func TestFind(t *testing.T) {
	tests := []struct {
		name, text string
		want       []int64
	}{
		{"none", "nothing here", nil},
		{"full name", "Hi @Olga Meier, look", []int64{1}},
		{"first name", "@olga?", []int64{1}},
		{"case and umlauts", "@KÄTE ÖZ and @käte", []int64{4}},
		{"full name beats a shared first name", "@Max", []int64{2}},
		{"longest wins", "@Max Müller", []int64{3}},
		{"longer name goes on", "@Max Müllerin", []int64{2}},
		{"ambiguous first name", "@Anna", nil},
		{"ambiguity resolved", "@Anna Neu", []int64{6}},
		{"same full name", "@Sam Same", []int64{7, 8}},
		{"order, once each", "@Max @Olga @Max", []int64{2, 1}},
		{"punctuation", "(@Olga) *@Max*: @Käte.", []int64{1, 2, 4}},
		{"end of sentence", "Ask @Olga. Then go.", []int64{1}},
		{"hyphenated", "@Eva-Maria", []int64{10}},
		{"name goes on", "@Olgas @olga.meier @Max-Peter @max_2 @max@example.org", nil},
		{"e-mail", "mail foo@olga or a.@max", nil},
		{"url", "https://social.example/@olga", nil},
		{"escaped", `\@olga`, nil},
		{"line break in the name", "@Max\nMüller", []int64{2}},
		{"unknown and bare", "@nobody @ @@olga", nil},
		{"inline code", "`@olga` and ``a ` @max`` @Käte", []int64{4}},
		{"lone backtick", "it`s @olga", []int64{1}},
		{"code does not span paragraphs", "a ` b\n\n@olga ` c", []int64{1}},
		{"fence", "```js\n@olga\n```\n@max", []int64{2}},
		{"fence with shorter fence inside", "````\n```\n@olga\n````\n@max", []int64{2}},
		{"tilde fence", "~~~\n@olga\n```\n@max\n~~~", nil},
		{"open fence", "```\n@olga", nil},
		{"quoted fence", "> ```\n> @olga\n> ```\n> @max", []int64{2}},
		{"invalid utf-8", "\xff@olga\xff", []int64{1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Find(tt.text, people); !slices.Equal(got, tt.want) {
				t.Errorf("Find(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
	if got := Find("@olga", nil); got != nil {
		t.Errorf("without people: %v", got)
	}
}

func TestAdded(t *testing.T) {
	if got := Added("@olga", "@olga @max", people); !slices.Equal(got, []int64{2}) {
		t.Errorf("got %v", got)
	}
	if got := Added("@olga @max", "@max", people); got != nil {
		t.Errorf("got %v", got)
	}
}

// Text comes from users: no input may take more than linear time.
func TestFindIsFast(t *testing.T) {
	var runs strings.Builder
	for i := 1; runs.Len() < 1<<20; i++ {
		runs.WriteString(strings.Repeat("`", i) + " ")
	}
	start := time.Now()
	Find("@"+runs.String(), people)
	Find("@"+strings.Repeat("`@olga ", 1<<17), people)
	Find(strings.Repeat("@", 1<<20), people)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %s", d)
	}
}
