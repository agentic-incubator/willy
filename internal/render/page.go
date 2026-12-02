package render

import (
	"bytes"
	_ "embed"
	"html/template"
)

//go:embed page.html
var pageTemplate string

var page = template.Must(template.New("page").Parse(pageTemplate))

// Page renders a full HTML document. Email clients get the same page; its styles are inline-friendly.
func Page(md string) (string, error) {
	var buf bytes.Buffer
	err := page.Execute(&buf, struct {
		Title string
		Body  template.HTML
	}{Title(md), template.HTML(HTMLBody(md))}) //nolint:gosec // G203: HTMLBody escapes all message text
	return buf.String(), err
}
