package mail

import (
	"bytes"
	"embed"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
	"unicode/utf8"
)

//go:embed templates/*
var templateFiles embed.FS

// The HTML templates escape every value (html/template): titles, names and comment excerpts are
// text, never markup. The text templates need no escaping.
var (
	htmlTemplates = htmltemplate.Must(htmltemplate.New("").Funcs(htmltemplate.FuncMap{
		"link": func(text, url string) Link { return Link{text, url} },
	}).ParseFS(templateFiles, "templates/layout.html"))
	textTemplates = texttemplate.Must(texttemplate.New("").Funcs(texttemplate.FuncMap{
		"upper":  strings.ToUpper,
		"rule":   func(s string) string { return strings.Repeat("-", min(utf8.RuneCountInString(s), 60)) },
		"wrap":   func(s string) string { return wrap(s, 76, "") },
		"indent": func(s string) string { return wrap(s, 74, "    ") },
		"quote":  func(s string) string { return wrap(s, 70, "      ") },
	}).ParseFS(templateFiles, "templates/text.tmpl"))
)

// wrap breaks text into lines of at most width characters; the lines after the first begin
// with indent.
func wrap(s string, width int, indent string) string {
	var b strings.Builder
	line := 0
	for i, word := range strings.Fields(s) {
		n := utf8.RuneCountInString(word)
		switch {
		case i == 0:
		case line+1+n > width:
			b.WriteString("\n" + indent)
			line = 0
		default:
			b.WriteString(" ")
			line++
		}
		b.WriteString(word)
		line += n
	}
	return b.String()
}

// render runs the named template (bundle, digest, test) in both forms.
func render(name string, view any) (text, html string, err error) {
	var t, h bytes.Buffer
	if err := textTemplates.ExecuteTemplate(&t, name, view); err != nil {
		return "", "", err
	}
	if err := htmlTemplates.ExecuteTemplate(&h, name, view); err != nil {
		return "", "", err
	}
	return strings.TrimSpace(t.String()) + "\n", h.String(), nil
}

// Page is a small stand-alone page (the unsubscribe page).
type Page struct {
	Lang, Title, Text, Detail string
	Button, Action            string // a form with one button that posts to Action; "" for none
	SettingsURL               string
	SettingsLabel             string
}

// RenderPage writes the page as HTML.
func RenderPage(p Page) ([]byte, error) {
	var b bytes.Buffer
	err := htmlTemplates.ExecuteTemplate(&b, "page", p)
	return b.Bytes(), err
}
