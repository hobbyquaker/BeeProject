// Package mentions finds @name mentions in markdown. It is pure: the caller passes the people
// who can be mentioned (the members of a project) and gets back who is.
//
//	ids := mentions.Find(body, people)               // everyone mentioned
//	ids := mentions.Added(oldText, newText, people)  // after an edit: only those who are new
package mentions

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Person is someone who can be mentioned.
type Person struct {
	ID   int64
	Name string // the display name, "Olga Meier"
}

// Find returns the ids of the people mentioned in the text, each once, in order of appearance.
//
// A mention is an @ followed by a person's full name ("@Olga Meier"), or by the first word of
// it ("@Olga") if no other person has the same first word. Case does not matter, and the
// longest fitting name wins. People with the same full name are all mentioned by it.
// An @ inside a word (an e-mail address), in a URL path, after a backslash or in markdown code
// is not a mention, and neither is a name that goes on ("@Olgas", "@olga.meier").
func Find(text string, people []Person) []int64 {
	if !strings.Contains(text, "@") {
		return nil
	}
	names := namesOf(people)
	text = blankCode(text)
	var found []int64
	seen := map[int64]bool{}
	for i := 0; i < len(text); i++ {
		if text[i] != '@' || !startsMention(text[:i]) {
			continue
		}
		rest := text[i+1:]
		var ids []int64
		longest := 0
		for _, n := range names {
			if size := matchName(rest, n.runes); size > longest {
				longest, ids = size, n.ids
			}
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				found = append(found, id)
			}
		}
	}
	return found
}

// Added returns the people mentioned in newText but not in oldText.
func Added(oldText, newText string, people []Person) []int64 {
	before := map[int64]bool{}
	for _, id := range Find(oldText, people) {
		before[id] = true
	}
	var added []int64
	for _, id := range Find(newText, people) {
		if !before[id] {
			added = append(added, id)
		}
	}
	return added
}

type name struct {
	runes []rune // lower case, single spaces
	ids   []int64
}

// namesOf lists the names that can follow an @: all full names, and the first words that are
// unambiguous. A full name takes precedence over the same first word of someone else.
func namesOf(people []Person) []name {
	full, first := map[string][]int64{}, map[string][]int64{}
	for _, p := range people {
		words := strings.Fields(strings.Map(unicode.ToLower, p.Name))
		if len(words) == 0 {
			continue
		}
		key := strings.Join(words, " ")
		full[key] = append(full[key], p.ID)
		first[words[0]] = append(first[words[0]], p.ID)
	}
	var names []name
	for key, ids := range full {
		names = append(names, name{[]rune(key), ids})
	}
	for key, ids := range first {
		if _, isFull := full[key]; !isFull && len(ids) == 1 {
			names = append(names, name{[]rune(key), ids})
		}
	}
	return names
}

func isWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_'
}

// startsMention reports whether an @ after this text can start a mention.
func startsMention(before string) bool {
	if before == "" {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(before)
	return !isWord(r) && !strings.ContainsRune(`.+-/\@`, r)
}

// matchName returns the length in bytes of the name at the start of the text, 0 if it is not there.
func matchName(text string, name []rune) int {
	pos := 0
	for _, want := range name {
		r, size := utf8.DecodeRuneInString(text[pos:])
		if size == 0 {
			return 0
		}
		if want == ' ' {
			if r == '\n' || r == '\r' || !unicode.IsSpace(r) {
				return 0
			}
		} else if unicode.ToLower(r) != want {
			return 0
		}
		pos += size
	}
	next, size := utf8.DecodeRuneInString(text[pos:])
	if size == 0 {
		return pos
	}
	if isWord(next) {
		return 0
	}
	if next == '.' || next == '-' || next == '@' {
		if after, n := utf8.DecodeRuneInString(text[pos+size:]); n > 0 && isWord(after) {
			return 0 // the name goes on: olga.meier, Olga-Marie, olga@example.org
		}
	}
	return pos
}

// blankCode replaces fenced code blocks and inline code by spaces.
func blankCode(text string) string {
	if !strings.Contains(text, "`") && !strings.Contains(text, "~~~") {
		return text
	}
	var out, paragraph strings.Builder
	flush := func() {
		out.WriteString(blankSpans(paragraph.String()))
		paragraph.Reset()
	}
	var fence string // the opening fence while inside a block
	for _, line := range strings.SplitAfter(text, "\n") {
		content := strings.TrimSpace(strings.TrimLeft(line, " \t>"))
		marker := fenceOf(content)
		switch {
		case fence != "":
			if len(marker) >= len(fence) && marker[0] == fence[0] && marker == content {
				fence = ""
			}
			out.WriteByte('\n')
		case marker != "":
			flush()
			fence = marker
			out.WriteByte('\n')
		case content == "":
			flush()
			out.WriteString(line)
		default:
			paragraph.WriteString(line)
		}
	}
	flush()
	return out.String()
}

// fenceOf returns the run of at least three ` or ~ that opens (or closes) a code block.
func fenceOf(line string) string {
	if line == "" || (line[0] != '`' && line[0] != '~') {
		return ""
	}
	n := len(line) - len(strings.TrimLeft(line, line[:1]))
	if n < 3 || (line[0] == '`' && strings.Contains(line[n:], "`")) {
		return ""
	}
	return line[:n]
}

// blankSpans replaces the inline code of one paragraph: a run of backticks up to the next run
// of the same length. A run without a partner is plain text.
func blankSpans(s string) string {
	type run struct{ start, end int }
	var runs []run
	last := map[int]int{} // run length → index of the last such run
	for i := 0; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		start := i
		for i < len(s) && s[i] == '`' {
			i++
		}
		last[i-start] = len(runs)
		runs = append(runs, run{start, i})
	}
	if len(runs) < 2 {
		return s
	}
	var out strings.Builder
	pos := 0
	for i := 0; i < len(runs); i++ {
		length := runs[i].end - runs[i].start
		if last[length] <= i {
			continue
		}
		j := i + 1
		for runs[j].end-runs[j].start != length {
			j++
		}
		out.WriteString(s[pos:runs[i].start])
		out.WriteByte(' ')
		pos, i = runs[j].end, j
	}
	out.WriteString(s[pos:])
	return out.String()
}
