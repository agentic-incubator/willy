// Package render turns the brief's Markdown into a styled, self-contained HTML page.
//
// It supports the small Markdown subset the brief uses: headings, bullet and numbered lists (one level of
// nesting), paragraphs, bold, italics, inline code, links and bare URLs. Everything else is escaped.
package render

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

// Block is one parsed Markdown block, shared with the Notion renderer.
type Block struct {
	Kind  string // h1, h2, h3, bullet, number, para
	Text  string // raw inline Markdown
	Level int    // list nesting, 0 or 1
}

var (
	numberRE = regexp.MustCompile(`^\d+[.)]\s+`)
)

// Parse splits Markdown into blocks.
func Parse(md string) []Block {
	var blocks []Block
	var para []string
	flush := func() {
		if len(para) > 0 {
			blocks = append(blocks, Block{Kind: "para", Text: strings.Join(para, " ")})
			para = nil
		}
	}
	for _, raw := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
		line := strings.TrimSpace(raw)
		level := 0
		if indent >= 2 {
			level = 1
		}
		switch {
		case line == "":
			flush()
		case strings.HasPrefix(line, "### "):
			flush()
			blocks = append(blocks, Block{Kind: "h3", Text: line[4:]})
		case strings.HasPrefix(line, "## "):
			flush()
			blocks = append(blocks, Block{Kind: "h2", Text: line[3:]})
		case strings.HasPrefix(line, "# "):
			flush()
			blocks = append(blocks, Block{Kind: "h1", Text: line[2:]})
		case strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* "):
			flush()
			blocks = append(blocks, Block{Kind: "bullet", Text: line[2:], Level: level})
		case numberRE.MatchString(line):
			flush()
			blocks = append(blocks, Block{Kind: "number", Text: numberRE.ReplaceAllString(line, ""), Level: level})
		default:
			para = append(para, line)
		}
	}
	flush()
	return blocks
}

var (
	linkRE   = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)`)
	boldRE   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	italicRE = regexp.MustCompile(`(^|[^*\w])[*_]([^*_]+)[*_]`)
	codeRE   = regexp.MustCompile("`([^`]+)`")
	bareRE   = regexp.MustCompile(`(^|[\s(])(https?://[^\s<>"]+[^\s<>".,;:!?)])`)
)

// Inline converts inline Markdown to safe HTML.
func Inline(s string) string {
	// Pull links and code out first so their contents aren't reformatted, then escape everything else.
	var stash []string
	keep := func(h string) string {
		stash = append(stash, h)
		return "\x00" + strconv.Itoa(len(stash)-1) + "\x00"
	}
	s = codeRE.ReplaceAllStringFunc(s, func(m string) string {
		return keep("<code>" + html.EscapeString(codeRE.FindStringSubmatch(m)[1]) + "</code>")
	})
	s = linkRE.ReplaceAllStringFunc(s, func(m string) string {
		p := linkRE.FindStringSubmatch(m)
		return keep(`<a href="` + html.EscapeString(p[2]) + `">` + html.EscapeString(p[1]) + `</a>`)
	})
	s = bareRE.ReplaceAllStringFunc(s, func(m string) string {
		p := bareRE.FindStringSubmatch(m)
		return p[1] + keep(`<a href="`+html.EscapeString(p[2])+`">`+html.EscapeString(p[2])+`</a>`)
	})
	s = html.EscapeString(s)
	s = boldRE.ReplaceAllString(s, "<strong>$1</strong>")
	s = italicRE.ReplaceAllString(s, "$1<em>$2</em>")
	for i, h := range stash {
		s = strings.Replace(s, "\x00"+strconv.Itoa(i)+"\x00", h, 1)
	}
	return s
}

// HTMLBody renders blocks as HTML (no page wrapper).
func HTMLBody(md string) string {
	var b strings.Builder
	open := []string{} // stack of open list tags
	closeTo := func(depth int) {
		for len(open) > depth {
			b.WriteString("</li></" + open[len(open)-1] + ">\n")
			open = open[:len(open)-1]
		}
	}
	for _, bl := range Parse(md) {
		switch bl.Kind {
		case "bullet", "number":
			tag := "ul"
			if bl.Kind == "number" {
				tag = "ol"
			}
			depth := bl.Level + 1
			if len(open) > depth {
				closeTo(depth)
			}
			if len(open) == depth && open[depth-1] != tag {
				closeTo(depth - 1)
			}
			if len(open) == depth {
				b.WriteString("</li>\n<li>")
			} else {
				for len(open) < depth {
					b.WriteString("<" + tag + ">\n<li>")
					open = append(open, tag)
				}
			}
			b.WriteString(Inline(bl.Text))
		default:
			closeTo(0)
			tag := map[string]string{"h1": "h1", "h2": "h2", "h3": "h3", "para": "p"}[bl.Kind]
			b.WriteString("<" + tag + ">" + Inline(bl.Text) + "</" + tag + ">\n")
		}
	}
	closeTo(0)
	return b.String()
}

// Title returns the first heading's plain text.
func Title(md string) string {
	for _, bl := range Parse(md) {
		if bl.Kind == "h1" {
			return Plain(bl.Text)
		}
	}
	return "WhatsApp brief"
}

// Plain strips inline Markdown.
func Plain(s string) string {
	s = linkRE.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("**", "", "`", "").Replace(s)
	s = italicRE.ReplaceAllString(s, "$1$2")
	return s
}
