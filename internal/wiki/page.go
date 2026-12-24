package wiki

import (
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	orderFile   = ".order"
	maxSlug     = 60
	maxPath     = 600 // bytes; keeps clones usable on common file systems
	maxTitle    = 200 // characters
	defaultSlug = "page"
)

// reservedSlugs cannot be page names: the API uses them behind a page's path.
var reservedSlugs = map[string]bool{"history": true, "diff": true, "move": true, "restore": true}

// renderFile builds a page file: the title as the heading, then the text (in the file's form).
func renderFile(title, body string) []byte {
	s := "# " + escapeTitle(title) + "\n"
	if body != "" {
		s += "\n" + body + "\n"
	}
	return []byte(s)
}

// parseFile is the inverse of renderFile. It also reads files that someone else wrote: without
// a heading in the first line, the title comes from the file's name.
func parseFile(content []byte, p string) (title, body string) {
	text := normalizeText(string(content))
	first, rest, _ := strings.Cut(text, "\n")
	if heading, ok := strings.CutPrefix(first, "# "); ok {
		if title = unescapeTitle(strings.TrimSpace(heading)); title != "" {
			return title, normalizeText(rest)
		}
	}
	words := strings.ReplaceAll(p[strings.LastIndexByte(p, '/')+1:], "-", " ")
	r, n := utf8.DecodeRuneInString(words)
	return string(unicode.ToUpper(r)) + words[n:], text
}

// normalizeText is the canonical form of a text: LF line ends, no blank lines around it.
func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimRight(s, " \t\r\n")
	for {
		line, rest, found := strings.Cut(s, "\n")
		if !found || strings.TrimSpace(line) != "" {
			return s
		}
		s = rest
	}
}

// NormalizeTitle makes a title a single line without surrounding or doubled white space.
func NormalizeTitle(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}

const titleSpecials = "\\`*_[]<>&~#"

// escapeTitle keeps a title from being read as markup.
func escapeTitle(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(titleSpecials, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func unescapeTitle(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte(titleSpecials, s[i+1]) >= 0 {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

var transliterate = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "æ", "ae", "ø", "oe", "å", "aa",
	"œ", "oe", "ł", "l", "đ", "d", "&", " und ")

// Slugify derives the name of a page in URLs and in the repository from its title.
func Slugify(title string) string {
	s := transliterate.Replace(strings.ToLower(norm.NFC.String(title)))
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r), r == '\'', r == '’': // accents, apostrophes
		default:
			b.WriteByte('-')
		}
	}
	words := strings.FieldsFunc(b.String(), func(r rune) bool { return r == '-' })
	slug := ""
	for _, w := range words {
		if slug == "" {
			slug = w[:min(len(w), maxSlug)]
		} else if len(slug)+1+len(w) <= maxSlug {
			slug += "-" + w
		} else {
			break
		}
	}
	if slug == "" {
		return defaultSlug
	}
	return slug
}

// uniqueSlug returns slug, or slug-2, slug-3 …: the first that is not taken.
func uniqueSlug(slug string, taken func(string) bool) string {
	for n := 1; ; n++ {
		s := slug
		if n > 1 {
			s += "-" + strconv.Itoa(n)
		}
		if !reservedSlugs[s] && !taken(s) {
			return s
		}
	}
}

func join(parent, slug string) string {
	if parent == "" {
		return slug
	}
	return parent + "/" + slug
}

func slugOf(p string) string { return p[strings.LastIndexByte(p, '/')+1:] }

// inSubtree reports whether p is root or below it.
func inSubtree(p, root string) bool { return p == root || strings.HasPrefix(p, root+"/") }

// pageOf returns the page a file of the repository holds.
func pageOf(name string) (string, bool) {
	p, ok := strings.CutSuffix(name, ".md")
	return p, ok && ValidPath(p)
}

// pages lists the paths of all pages of a snapshot, sorted.
func (s snapshot) pages() []string {
	var list []string
	for name := range s {
		if p, ok := pageOf(name); ok {
			list = append(list, p)
		}
	}
	sort.Strings(list)
	return list
}

func (s snapshot) hasPage(p string) bool { _, ok := s[p+".md"]; return ok }

// parentPage returns the nearest page above p that exists, "" for the top level.
func parentPage(p string, exists func(string) bool) string {
	for p = dirOf(p); p != ""; p = dirOf(p) {
		if exists(p) {
			return p
		}
	}
	return ""
}

// arrange sorts the names of sibling pages by an order file's content; those it does not
// mention follow by name.
func arrange(slugs []string, order string) []string {
	rank := map[string]int{}
	for i, line := range strings.Split(order, "\n") {
		if name := strings.TrimSpace(line); name != "" {
			if _, dup := rank[name]; !dup {
				rank[name] = i
			}
		}
	}
	out := append([]string(nil), slugs...)
	sort.Slice(out, func(i, j int) bool {
		a, aok := rank[out[i]]
		b, bok := rank[out[j]]
		if aok != bok {
			return aok
		}
		if aok && a != b {
			return a < b
		}
		return out[i] < out[j]
	})
	return out
}
