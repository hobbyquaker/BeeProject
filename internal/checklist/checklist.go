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
	if !strings.Contains(source, "[ ]") && !strings.Contains(source, "[x]") && !strings.Contains(source, "[X]") {
		return 0, 0
	}
	// A line may end with a lone CR for the page, but not for this parser.
	src := []byte(strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n"))
	_ = ast.Walk(markdown.Parse(text.NewReader(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindBlockquote:
			return ast.WalkSkipChildren, nil
		case ast.KindListItem:
			if m := boxOf(n.FirstChild(), src); m != 0 {
				total++
				if m != ' ' {
					done++
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return total, done
}

// boxOf returns what stands in the box a list item's first block starts with, or 0 without a box.
func boxOf(n ast.Node, src []byte) byte {
	if n == nil || (n.Kind() != ast.KindParagraph && n.Kind() != ast.KindTextBlock) || n.Lines().Len() == 0 {
		return 0
	}
	// "[x]" can also be a link, when the text defines an address for it.
	if first := n.FirstChild(); first == nil || first.Kind() != ast.KindText {
		return 0
	}
	line := n.Lines().At(0)
	m := box.FindSubmatch(line.Value(src))
	if m == nil {
		return 0
	}
	return m[1][0]
}
