package wiki

import (
	"path"
	"regexp"
	"strings"
)

// The API speaks absolute URLs (/wiki/haus/heizung, /api/v1/wiki/media/x.png), the files hold
// relative ones (../haus/heizung.md, ../_media/x.png). Both directions run the same scanner, and
// a translation changes nothing but link targets, so a text survives the round trip unchanged.

const (
	pageURL  = "/wiki/"
	mediaURL = "/api/v1/wiki/media/"
	mediaDir = "_media"
)

var (
	pagePathPattern  = regexp.MustCompile(`^[a-z0-9]+(?:-+[a-z0-9]+)*(?:/[a-z0-9]+(?:-+[a-z0-9]+)*)*$`)
	mediaNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(?:\.[a-z0-9]{1,10})?$`)
	refDefPattern    = regexp.MustCompile(`^ {0,3}\[[^\]\n]+\]:[ \t]*`)
	tagPattern       = regexp.MustCompile(`^</?[a-zA-Z][^<>]*>`)
	attrPattern      = regexp.MustCompile(`\s(?:src|href)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	schemePattern    = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
)

// ValidPath reports whether p can be the path of a page.
func ValidPath(p string) bool { return pagePathPattern.MatchString(p) }

// splitTarget separates "?query#fragment" from a link target.
func splitTarget(dest string) (target, suffix string) {
	if i := strings.IndexAny(dest, "?#"); i >= 0 {
		return dest[:i], dest[i:]
	}
	return dest, ""
}

// pageTarget returns the page an application URL points to.
func pageTarget(dest string) (page, suffix string, ok bool) {
	target, suffix := splitTarget(dest)
	page, ok = strings.CutPrefix(target, pageURL)
	return page, suffix, ok && ValidPath(page)
}

// toFile translates the text of page p from the API's form to the one stored in the file.
func toFile(text, p string) string {
	folder := dirOf(p)
	return rewriteLinks(text, func(dest string) string {
		if page, suffix, ok := pageTarget(dest); ok {
			return relative(folder, page+".md") + suffix
		}
		target, suffix := splitTarget(dest)
		if name, ok := strings.CutPrefix(target, mediaURL); ok && mediaNamePattern.MatchString(name) {
			return relative(folder, mediaDir+"/"+name) + suffix
		}
		return dest
	}, nil)
}

// fromFile is the inverse of toFile.
func fromFile(text, p string) string {
	folder := dirOf(p)
	return rewriteLinks(text, func(dest string) string {
		target, suffix := splitTarget(dest)
		if target == "" || target[0] == '/' || schemePattern.MatchString(target) {
			return dest
		}
		full := path.Join(folder, target) // keeps a leading ../ that leaves the repository
		if name, ok := strings.CutPrefix(full, mediaDir+"/"); ok && mediaNamePattern.MatchString(name) {
			return mediaURL + name + suffix
		}
		if page, ok := strings.CutSuffix(full, ".md"); ok && ValidPath(page) {
			return pageURL + page + suffix
		}
		return dest
	}, nil)
}

// relative is the way from a folder to a file, both relative to the root.
func relative(folder, target string) string {
	from := strings.Split(folder, "/")
	if folder == "" {
		from = nil
	}
	to := strings.Split(target, "/")
	for len(from) > 0 && len(to) > 1 && from[0] == to[0] {
		from, to = from[1:], to[1:]
	}
	return strings.Repeat("../", len(from)) + strings.Join(to, "/")
}

// mapPages replaces the pages that a text (in the API's form) links to.
func mapPages(text string, fn func(page string) string) string {
	return rewriteLinks(text, func(dest string) string {
		if page, suffix, ok := pageTarget(dest); ok {
			return pageURL + fn(page) + suffix
		}
		return dest
	}, nil)
}

// linkedPages lists the pages a text (in the API's form) links to, each once.
func linkedPages(text string) []string {
	var list []string
	seen := map[string]bool{}
	mapPages(text, func(page string) string {
		if !seen[page] {
			seen[page] = true
			list = append(list, page)
		}
		return page
	})
	return list
}

// rewriteLinks passes every link target of a markdown text through dest: inline links and
// images, reference definitions, and src and href of HTML tags. Code is left alone. If title is
// not nil it is asked for the replacement of each [[Title]] or [[Title|label]].
func rewriteLinks(text string, dest func(string) string, title func(title, label string) (string, bool)) string {
	if !strings.ContainsAny(text, "[<") {
		return text
	}
	var out strings.Builder
	copied := 0
	replace := func(from, to int, by string) {
		if text[from:to] != by {
			out.WriteString(text[copied:from])
			out.WriteString(by)
			copied = to
		}
	}
	for _, c := range proseChunks(text) {
		scanInline(text[:c.to], c.from, func(from, to int) { replace(from, to, dest(text[from:to])) },
			func(from, to int) {
				if title == nil {
					return
				}
				name, label, _ := strings.Cut(text[from+2:to-2], "|")
				if by, ok := title(strings.TrimSpace(name), strings.TrimSpace(label)); ok {
					replace(from, to, by)
				}
			})
	}
	out.WriteString(text[copied:])
	return out.String()
}

type textRange struct{ from, to int }

// proseChunks returns the parts of a text outside of fenced code, split at blank lines (no
// inline construct continues over one).
func proseChunks(text string) []textRange {
	var chunks []textRange
	start := -1 // of the current chunk
	fence := "" // the opening fence we are in
	end := func(at int) {
		if start >= 0 {
			chunks = append(chunks, textRange{start, at})
			start = -1
		}
	}
	for pos := 0; pos < len(text); {
		next := len(text)
		if i := strings.IndexByte(text[pos:], '\n'); i >= 0 {
			next = pos + i + 1
		}
		line := text[pos:next]
		content := strings.TrimLeft(line, " \t>")
		switch {
		case fence != "":
			run := strings.TrimSpace(content)
			if len(run) >= len(fence) && strings.Trim(run, fence[:1]) == "" {
				fence = ""
			}
		case strings.TrimSpace(line) == "":
			end(pos)
		default:
			if f := openingFence(content); f != "" {
				end(pos)
				fence = f
			} else if start < 0 {
				start = pos
			}
		}
		pos = next
	}
	end(len(text))
	return chunks
}

var listMarker = regexp.MustCompile(`^(?:[-+*]|\d{1,9}[.)])[ \t]+`)

func openingFence(content string) string {
	for { // a fence may open right behind list markers
		m := listMarker.FindString(content)
		if m == "" {
			break
		}
		content = strings.TrimLeft(content[len(m):], " \t>")
	}
	for _, c := range []string{"`", "~"} {
		n := len(content) - len(strings.TrimLeft(content, c))
		if n >= 3 && (c == "~" || !strings.Contains(content[n:], "`")) {
			return content[:n]
		}
	}
	return ""
}

// scanInline finds the link targets and [[titles]] in text from pos on, in order.
func scanInline(text string, pos int, link, title func(from, to int)) {
	lineStart := true
	for pos < len(text) {
		if lineStart {
			lineStart = false
			if m := refDefPattern.FindString(text[pos:]); m != "" {
				from, to, next := target(text, pos+len(m), false)
				if from < to {
					link(from, to)
				}
				pos = next
				continue
			}
		}
		switch text[pos] {
		case '\n':
			lineStart = true
			pos++
		case '\\':
			pos += 2
		case '`':
			n := 1
			for pos+n < len(text) && text[pos+n] == '`' {
				n++
			}
			pos = skipCode(text, pos+n, n)
		case '[':
			if to, ok := titleLink(text, pos); ok {
				title(pos, to)
				pos = to
			} else {
				pos++
			}
		case ']':
			pos++
			if pos < len(text) && text[pos] == '(' {
				from, to, next := target(text, pos+1, true)
				if from < to {
					link(from, to)
				}
				pos = next
			}
		case '<':
			tag := tagPattern.FindString(text[pos:])
			if tag == "" {
				pos++
				continue
			}
			for _, m := range attrPattern.FindAllStringSubmatchIndex(tag, -1) {
				g := 2
				if m[g] < 0 {
					g = 4
				}
				if m[g] < m[g+1] {
					link(pos+m[g], pos+m[g+1])
				}
			}
			pos += len(tag)
		default:
			pos++
		}
	}
}

// skipCode returns the position behind the code span whose opening run of n backticks ends at
// pos; without a closing run the backticks are ordinary text.
func skipCode(text string, pos, n int) int {
	for i := pos; i < len(text); {
		if text[i] != '`' {
			i++
			continue
		}
		run := i
		for i < len(text) && text[i] == '`' {
			i++
		}
		if i-run == n {
			return i
		}
	}
	return pos
}

// target reads a link destination at pos. next is where scanning goes on.
func target(text string, pos int, inParens bool) (from, to, next int) {
	for pos < len(text) && (text[pos] == ' ' || text[pos] == '\t' || text[pos] == '\n') {
		pos++
	}
	if pos < len(text) && text[pos] == '<' {
		for i := pos + 1; i < len(text) && text[i] != '\n'; i++ {
			if text[i] == '>' {
				return pos + 1, i, i + 1
			}
		}
		return pos, pos, pos + 1
	}
	depth, i := 0, pos
loop:
	for ; i < len(text); i++ {
		switch c := text[i]; {
		case c <= ' ':
			break loop
		case c == '\\' && i+1 < len(text) && text[i+1] > ' ':
			i++
		case c == '(':
			depth++
		case c == ')':
			if depth == 0 && inParens {
				break loop
			}
			depth--
		}
	}
	return pos, i, i
}

// titleLink recognizes [[Title]] at pos and returns its end.
func titleLink(text string, pos int) (end int, ok bool) {
	if !strings.HasPrefix(text[pos:], "[[") || (pos > 0 && text[pos-1] == '!') {
		return 0, false
	}
	n := strings.IndexAny(text[pos+2:], "[]\n")
	if n < 1 || !strings.HasPrefix(text[pos+2+n:], "]]") {
		return 0, false
	}
	end = pos + 2 + n + 2
	if end < len(text) && (text[end] == '(' || text[end] == '[') {
		return 0, false // an ordinary link whose text is in brackets
	}
	return end, true
}

var (
	plainLink   = regexp.MustCompile(`!?\[([^\[\]]*)\]\([^()\s]*(?:\s+"[^"]*")?\)`)
	plainRefDef = regexp.MustCompile(`(?m)^ {0,3}\[[^\]\n]+\]:.*$`)
	plainTag    = regexp.MustCompile(`</?[a-zA-Z][^<>]*>`)
	plainMarks  = regexp.MustCompile("(?m)^[ \t]*(?:>[ \t]*|#{1,6}[ \t]+|[-+*][ \t]+(?:\\[[ xX]\\][ \t]+)?|[|:\\- \t]+$|[`~]{3,}.*$)+|[*`|\\\\]+|~~")
	controls    = regexp.MustCompile(`[\x00-\x1f\x7f\s]+`)
)

// plainText is what the full text search sees and quotes: the words without the markup.
func plainText(text string) string {
	text = plainRefDef.ReplaceAllString(text, " ")
	text = plainLink.ReplaceAllString(text, "$1")
	text = plainTag.ReplaceAllString(text, " ")
	text = plainMarks.ReplaceAllString(text, " ")
	return strings.TrimSpace(controls.ReplaceAllString(text, " "))
}
