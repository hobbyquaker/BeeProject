package wiki

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestSlugify(t *testing.T) {
	for title, want := range map[string]string{
		"Heizung":                     "heizung",
		"Küche & Bäder":               "kueche-und-baeder",
		"Straße 12a":                  "strasse-12a",
		"  Crème brûlée! ":            "creme-brulee",
		"Omas Käse-Spätzle (schnell)": "omas-kaese-spaetzle-schnell",
		"Ku\u0308che":                 "kueche", // decomposed, as macOS sends it
		"日本":                          "page",
		"---":                         "page",
		strings.Repeat("lang ", 40):   strings.TrimSuffix(strings.Repeat("lang-", 12), "-"),
		strings.Repeat("x", 300):      strings.Repeat("x", 60),
	} {
		if got := Slugify(title); got != want || !ValidPath(got) {
			t.Errorf("Slugify(%q) = %q, want %q", title, got, want)
		}
	}
	if got := uniqueSlug("history", func(s string) bool { return s == "history-2" }); got != "history-3" {
		t.Errorf("uniqueSlug = %q", got)
	}
}

func TestPageFile(t *testing.T) {
	for _, c := range [][2]string{
		{"Heizung", "Text"}, {"C# *und* `mehr` [x] <b> a_b \\ #", "# Kopf\n\nText"}, {"Leer", ""}, {"Code", "    eingerückt\n\nEnde"},
	} {
		title, body := parseFile(renderFile(c[0], c[1]), "x")
		if title != c[0] || body != c[1] {
			t.Errorf("round trip of %q: %q, %q", c, title, body)
		}
	}
	if got := string(renderFile("Haus", "Text")); got != "# Haus\n\nText\n" {
		t.Errorf("file = %q", got)
	}
	title, body := parseFile([]byte("no heading\r\nhere\r\n"), "haus/alte-heizung")
	if title != "Alte heizung" || body != "no heading\nhere" {
		t.Errorf("foreign file: %q, %q", title, body)
	}
}

func TestLinksInFiles(t *testing.T) {
	const page = "haus/heizung/wartung"
	for _, c := range [][2]string{ // API, file
		{"[a](/wiki/haus/heizung)", "[a](../heizung.md)"},
		{"[a](/wiki/haus/heizung/wartung/x)", "[a](wartung/x.md)"},
		{"[a](/wiki/garten#beete \"Titel\") b", "[a](../../garten.md#beete \"Titel\") b"},
		{"![k](/api/v1/wiki/media/kessel-12.png)", "![k](../../_media/kessel-12.png)"},
		{"[![k](/api/v1/wiki/media/k.png)](/wiki/haus)", "[![k](../../_media/k.png)](../../haus.md)"},
		{"[a]\n\n[a]: /wiki/garten", "[a]\n\n[a]: ../../garten.md"},
		{"[a](</wiki/garten>)", "[a](<../../garten.md>)"},
		{`<img src="/api/v1/wiki/media/k.png" width="300">`, `<img src="../../_media/k.png" width="300">`},
		{"> - [a](/wiki/garten)", "> - [a](../../garten.md)"},
	} {
		if got := toFile(c[0], page); got != c[1] {
			t.Errorf("toFile(%q) = %q, want %q", c[0], got, c[1])
		}
		if got := fromFile(c[1], page); got != c[0] {
			t.Errorf("fromFile(%q) = %q, want %q", c[1], got, c[0])
		}
	}
	for _, same := range []string{
		"`[a](/wiki/garten)`", "```\n[a](/wiki/garten)\n```", "- ~~~\n  [a](/wiki/garten)\n  ~~~\n", "``a ` [a](/wiki/garten)``",
		"[a](https://example.org/wiki/garten)", "[a](/wiki/Nicht Gültig)", "\\[a\\](/wiki", "[a](/wiki/)", "[a](#x)", "[a](mailto:x@y.md)",
		"/wiki/garten", "[a](", "[", "`", "]: ", "<img", "[x]:",
	} {
		if got := toFile(same, page); got != same {
			t.Errorf("toFile changed %q to %q", same, got)
		}
	}
}

// Whatever a user types: storing and loading must not change it.
func TestLinksRoundTrip(t *testing.T) {
	parts := []string{"[", "]", "(", ")", "`", "```", "\n", "\n\n", " ", "\\", "<", ">", "!", "[a](/wiki/haus)", "/wiki/haus", "/wiki/haus/x#y",
		"[a](/api/v1/wiki/media/k.png)", "[[Haus]]", "[r]: ", `<a href="/wiki/haus">`, "~~~", "- ", "> ", "    ", "Wörter", "|", "\""}
	rnd := rand.New(rand.NewSource(1))
	for range 30000 {
		var b strings.Builder
		for range rnd.Intn(12) {
			b.WriteString(parts[rnd.Intn(len(parts))])
		}
		text := normalizeText(b.String())
		for _, p := range []string{"a", "haus/x", "a/b/c"} {
			if got := fromFile(toFile(text, p), p); got != text {
				t.Fatalf("page %s: %q became %q", p, text, got)
			}
		}
		if got := rewriteLinks(text, func(s string) string { return s }, nil); got != text {
			t.Fatalf("%q became %q", text, got)
		}
		plainText(text)
	}
}

func TestMerge(t *testing.T) {
	const base = "a\nb\nc\nd\ne"
	for _, c := range []struct {
		name, ours, theirs, want string
		ok                       bool
	}{
		{"different places", "A\nb\nc\nd\ne", "a\nb\nc\nd\nE", "A\nb\nc\nd\nE", true},
		{"insert and delete", "a\nx\nb\nc\nd\ne", "a\nb\nc\ne", "a\nx\nb\nc\ne", true},
		{"same change", "a\nX\nc\nd\ne", "a\nX\nc\nd\nE", "a\nX\nc\nd\nE", true},
		{"same line", "a\nX\nc\nd\ne", "a\nY\nc\nd\ne", "", false},
		{"touching lines", "a\nX\nc\nd\ne", "a\nb\nY\nd\ne", "", false},
		{"both append", base + "\nx", base + "\ny", "", false},
		{"delete against edit", "a\ne", "a\nb\nC\nd\ne", "", false},
		{"one side only", base, "new", "new", true},
		{"deleted everything against edit", "", "a\nb\nc\nd\nE", "", false},
	} {
		got, ok := merge3(base, c.ours, c.theirs)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: %q %v", c.name, got, ok)
		}
		got, ok = merge3(base, c.theirs, c.ours)
		if got != c.want || ok != c.ok {
			t.Errorf("%s, swapped: %q %v", c.name, got, ok)
		}
	}
}

func TestDiffLines(t *testing.T) {
	rnd := rand.New(rand.NewSource(2))
	text := func() []string {
		var l []string
		for range rnd.Intn(12) {
			l = append(l, string(rune('a'+rnd.Intn(4))))
		}
		return l
	}
	for range 20000 {
		a, b := text(), text()
		hunks, ok := diffLines(a, b)
		if !ok {
			t.Fatal("gave up")
		}
		var got []string
		pos, last := 0, -1
		for _, h := range hunks {
			if h.from <= last {
				t.Fatalf("%v → %v: hunks touch: %v", a, b, hunks)
			}
			got = append(append(got, a[pos:h.from]...), b[h.newFrom:h.newTo]...)
			pos, last = h.to, h.to
		}
		got = append(got, a[pos:]...)
		if !sameLines(got, b) {
			t.Fatalf("%v → %v: got %v by %v", a, b, got, hunks)
		}
	}
}

func TestArrange(t *testing.T) {
	got := arrange([]string{"a", "b", "c", "d"}, "c\nzz\n\na\nc\n")
	if !reflect.DeepEqual(got, []string{"c", "a", "b", "d"}) {
		t.Error(got)
	}
}

func TestPlainText(t *testing.T) {
	got := plainText("## Kessel\n\n- [ ] **Druck** prüfen, siehe [Anleitung](/wiki/a) ![Bild](/x.png)\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n```yaml\nx: 1\n```\n<b>fett</b>")
	if want := "Kessel Druck prüfen, siehe Anleitung Bild a b 1 2 x: 1 fett"; got != want {
		t.Errorf("got %q", got)
	}
}

func TestMessage(t *testing.T) {
	m := newMessage("Neue Therme\nMoved: a -> b", `Rename "a" to "b"`)
	m.moved = []pathMove{{from: "x/a", to: "x/b"}}
	got := parseMessage(m.String())
	if got.subject != "Neue Therme Moved: a -> b" || got.automatic || !reflect.DeepEqual(got.moved, m.moved) {
		t.Errorf("%+v from %q", got, m.String())
	}
	if got := parseMessage(newMessage("", "Edit x").String()); !got.automatic || got.subject != "Edit x" {
		t.Errorf("%+v", got)
	}
}
