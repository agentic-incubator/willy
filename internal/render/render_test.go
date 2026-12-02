package render

import (
	"strings"
	"testing"
)

const sample = `# WhatsApp brief, Wednesday 2 December

12 messages in 4 chats.

## Needs you

- **+15550001111** in *1:1*: asked whether the bike is still for sale.
- **Jo** in *Book Swap*: wants you to bring the list.

## Groups

**Book Swap**
- Swap moved to Saturday. See [the list](https://example.com/books/list).
  - Pat agreed
1. First
2. Second

Visit https://example.com/x. <script>alert(1)</script>
`

func TestHTMLBody(t *testing.T) {
	h := HTMLBody(sample)
	for _, want := range []string{
		"<h1>WhatsApp brief, Wednesday 2 December</h1>",
		"<h2>Needs you</h2>",
		"<strong>+15550001111</strong> in <em>1:1</em>",
		`<a href="https://example.com/books/list">the list</a>`,
		`<a href="https://example.com/x">https://example.com/x</a>.`,
		"<ol>",
		"&lt;script&gt;",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q in:\n%s", want, h)
		}
	}
	if strings.Contains(h, "<script>") {
		t.Error("unescaped script tag")
	}
	if strings.Count(h, "<ul>") != strings.Count(h, "</ul>") || strings.Count(h, "<ol>") != strings.Count(h, "</ol>") {
		t.Errorf("unbalanced lists:\n%s", h)
	}
}

func TestPageAndTitle(t *testing.T) {
	p, err := Page(sample)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, "<title>WhatsApp brief, Wednesday 2 December</title>") {
		t.Error("title missing")
	}
	if !strings.Contains(p, "prefers-color-scheme: dark") {
		t.Error("dark mode styles missing")
	}
}
