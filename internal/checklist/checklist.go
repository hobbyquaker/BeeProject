// Package checklist counts the tick boxes of a markdown text ("- [ ] open", "- [x] done"), for the
// progress a task shows on its card (docs/api.md, TaskSummary).
//
// It has to find the boxes the page shows: the interface renders with markdown-it
// (web/src/lib/features/markdown/render.ts), and both are tested with testdata/cases.json. One
// difference is intended: a box in quoted text is shown, but does not count.
package checklist

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// box is the start of a checklist item; one without any text yet counts too.
var box = regexp.MustCompile(`^\s*\[([ xX])\](?:\s|$)`)

// The page shows HTML as text, so there are no parsers for it here: a list between two tags is a
// list. Only what decides whether an item starts with a box is parsed inside a line.
var markdown = parser.NewParser(
	parser.WithBlockParsers(
		util.Prioritized(parser.NewSetextHeadingParser(), 100),
		util.Prioritized(parser.NewThematicBreakParser(), 200),
		util.Prioritized(parser.NewListParser(), 300),
		util.Prioritized(parser.NewListItemParser(), 400),
		util.Prioritized(parser.NewCodeBlockParser(), 500),
		util.Prioritized(parser.NewATXHeadingParser(), 600),
		util.Prioritized(parser.NewFencedCodeBlockParser(), 700),
		util.Prioritized(parser.NewBlockquoteParser(), 800),
		util.Prioritized(parser.NewParagraphParser(), 1000),
	),
	parser.WithInlineParsers(
		util.Prioritized(parser.NewCodeSpanParser(), 100),
		util.Prioritized(parser.NewLinkParser(), 200),
	),
	parser.WithParagraphTransformers(
		util.Prioritized(parser.LinkReferenceParagraphTransformer, 100),
	),
)

// Count returns how many boxes the text has and how many of them are ticked. Boxes in code and in
// quoted text do not count.
func Count(source string) (total, done int) {
	if !mayHaveBoxes(source) {
		return 0, 0
	}
	src := normalize(source)
	eachBox(src, false, func(at int) {
		total++
		if src[at] != ' ' {
			done++
		}
	})
	return total, done
}

// Untick returns the text with every ticked box open again, those in quoted text included. A text
// without ticked boxes comes back as it is; in others the line ends become "\n".
func Untick(source string) string {
	if !mayHaveBoxes(source) {
		return source
	}
	src := normalize(source)
	out, changed := []byte(string(src)), false
	eachBox(src, true, func(at int) {
		if src[at] != ' ' {
			out[at], changed = ' ', true
		}
	})
	if !changed {
		return source
	}
	return string(out)
}

func mayHaveBoxes(source string) bool {
	return strings.Contains(source, "[ ]") || strings.Contains(source, "[x]") || strings.Contains(source, "[X]")
}

// normalize: a line may end with a lone CR for the page, but not for this parser.
func normalize(source string) []byte {
	return []byte(strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n"))
}

// eachBox calls found with the place of every box's mark in src: a space, x or X.
func eachBox(src []byte, quoted bool, found func(at int)) {
	_ = ast.Walk(markdown.Parse(text.NewReader(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindBlockquote:
			if !quoted {
				return ast.WalkSkipChildren, nil
			}
		case ast.KindListItem:
			if at := boxOf(n.FirstChild(), src); at >= 0 {
				found(at)
			}
		}
		return ast.WalkContinue, nil
	})
}

// boxOf returns where the mark of the box stands that a list item's first block starts with, or -1
// without a box.
func boxOf(n ast.Node, src []byte) int {
	if n == nil || (n.Kind() != ast.KindParagraph && n.Kind() != ast.KindTextBlock) || n.Lines().Len() == 0 {
		return -1
	}
	// "[x]" can also be a link, when the text defines an address for it.
	if first := n.FirstChild(); first == nil || first.Kind() != ast.KindText {
		return -1
	}
	line := n.Lines().At(0)
	m := box.FindSubmatchIndex(line.Value(src))
	if m == nil {
		return -1
	}
	return line.Start - line.Padding + m[2] // Value puts the padding in front of the line
}
