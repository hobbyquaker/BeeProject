// Command generate writes internal/licenses/THIRD-PARTY-LICENSES.txt: the copyright notices and
// licence texts of everything that is in the binary and in the web interface.
//
//	go run ./internal/licenses/generate           write it (make licenses)
//	go run ./internal/licenses/generate -check    fail when the committed one is out of date (make check)
//
// It takes what is really shipped: the Go modules with a package linked into the release binary,
// and the npm packages the last frontend build put into the bundle (web/bundled-packages.ts). It
// fails when one of them has no licence file it recognises, or a licence that is not allowed
// (classify.go), so a new dependency does not slip in; what a person decided is in rules.go.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const output = "internal/licenses/THIRD-PARTY-LICENSES.txt"

// component is one thing that is shipped.
type component struct {
	name, version string
	kind          string // "Go module", "npm package", "font"
	source        string // where its source code can be had
	licenses      []string
	files         []file
}

type file struct{ name, text string }

func (c component) title() string {
	return strings.TrimSpace(c.name+" "+c.version) + " (" + c.kind + ")"
}

func main() {
	check := flag.Bool("check", false, "compare with the committed file instead of writing it")
	flag.Parse()
	if err := run(*check); err != nil {
		fmt.Fprintln(os.Stderr, "licenses:", err)
		os.Exit(1)
	}
}

func run(check bool) error {
	top, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return fmt.Errorf("go env GOMOD: %w", err)
	}
	root := filepath.Dir(strings.TrimSpace(string(top)))
	own, err := os.ReadFile(filepath.Join(root, "LICENSE"))
	if err != nil {
		return err
	}
	goParts, goErr := collectGo(root)
	npmParts, npmErr := collectNPM(filepath.Join(root, "web"))
	if err := joinErrors(goErr, npmErr); err != nil {
		return err
	}
	all := append(goParts, npmParts...)
	text := render(string(own), all)
	path := filepath.Join(root, output)
	old, _ := os.ReadFile(path)
	if check {
		if !bytes.Equal(old, []byte(text)) {
			return fmt.Errorf("%s does not fit the dependencies any more:\n%s\nRun `make licenses` and commit it", output, difference(string(old), text))
		}
		fmt.Printf("licenses: ok (%d components)\n", len(all))
		return nil
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Printf("licenses: %d components written to %s\n%s", len(all), output, summary(all))
	return nil
}

func joinErrors(errs ...error) error {
	var lines []string
	for _, err := range errs {
		if err != nil {
			lines = append(lines, err.Error())
		}
	}
	if lines == nil {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(lines, "\n"))
}

// The web interface reads the document too (web/src/routes/licenses): keep the marks of its form.
const (
	sectionRule = "================================================================================"
	textRule    = "--------------------------------------------------------------------------------"
)

func render(own string, all []component) string {
	type group struct {
		parts    []component
		licenses string
		text     string
	}
	slices.SortFunc(all, func(a, b component) int {
		if c := strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)); c != 0 {
			return c
		}
		return strings.Compare(a.title(), b.title())
	})
	var groups []*group
	byText := map[string]*group{}
	for _, c := range all {
		text := body(c.files)
		key := strings.Join(c.licenses, " AND ") + "\n" + strings.Join(strings.Fields(text), " ")
		g := byText[key]
		if g == nil {
			g = &group{licenses: strings.Join(c.licenses, " AND "), text: text}
			byText[key] = g
			groups = append(groups, g)
		}
		g.parts = append(g.parts, c)
	}

	var b strings.Builder
	b.WriteString(`BeeProject: licence and third-party notices

BeeProject is free software under the GNU Affero General Public License, version 3 only
(AGPL-3.0-only). Its text is the first one below.

The program and its web interface contain the third-party components named after it. Each stays under
its own licence; components with the same text share one entry. BeeProject changes none of them (the
build only joins and shortens the files of the web interface); their source code is at the address given.

Components by licence:
`)
	b.WriteString(summary(all))
	section := func(titles []string, licenses, text string) {
		b.WriteString("\n" + sectionRule + "\n" + strings.Join(titles, "\n") + "\nLicence: " + licenses + "\n" + textRule + "\n\n")
		b.WriteString(text)
	}
	section([]string{"BeeProject (this program)"}, "AGPL-3.0-only", tidy(own))
	for _, g := range groups {
		var titles []string
		for _, c := range g.parts {
			titles = append(titles, c.title(), "    "+c.source)
		}
		section(titles, g.licenses, g.text)
	}
	return b.String()
}

func summary(all []component) string {
	count := map[string]int{}
	for _, c := range all {
		count[strings.Join(c.licenses, " AND ")]++
	}
	var names []string
	for name := range count {
		names = append(names, name)
	}
	slices.Sort(names)
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintf(&b, "%5d  %s\n", count[name], name)
	}
	return b.String()
}

// body puts the files of a component one after another, with their names if there are several.
func body(files []file) string {
	if len(files) == 1 {
		return tidy(files[0].text)
	}
	var parts []string
	for _, f := range files {
		parts = append(parts, "["+f.name+"]\n\n"+tidy(f.text))
	}
	return strings.Join(parts, "\n")
}

var trailing = regexp.MustCompile(`[ \t]+\n`)

// tidy changes only white space at the ends of lines and of the text, and keeps the document's own
// rules unique.
func tidy(text string) string {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.NewReplacer("\r\n", "\n", "\f", "").Replace(text)
	text = trailing.ReplaceAllString(text+"\n", "\n")
	text = strings.ReplaceAll(text, "\n"+sectionRule+"\n", "\n"+sectionRule[1:]+"\n")
	return strings.Trim(text, "\n") + "\n"
}

// difference names the components that came, went or changed their version.
func difference(old, new string) string {
	titles := func(text string) []string {
		var out []string
		for _, line := range strings.Split(text, "\n") {
			if strings.HasSuffix(line, " ("+kindGo+")") || strings.HasSuffix(line, " ("+kindNPM+")") || strings.HasSuffix(line, " ("+kindFont+")") {
				out = append(out, line)
			}
		}
		return out
	}
	was, is := titles(old), titles(new)
	var lines []string
	for _, t := range was {
		if !slices.Contains(is, t) {
			lines = append(lines, "  - "+t)
		}
	}
	for _, t := range is {
		if !slices.Contains(was, t) {
			lines = append(lines, "  + "+t)
		}
	}
	if lines == nil {
		return "  the same components, but a text changed"
	}
	return strings.Join(lines, "\n")
}
