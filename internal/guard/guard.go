// Package guard is willy's second line against prompt injection: text in a message that tries to give
// the model instructions.
//
// The first line is that the model has no tools, so a planted instruction can't make it do anything but
// write. What's left is a misleading brief. guard checks the written brief in plain Go, where no message
// can talk its way past it:
//
//   - Links: every link in the brief must be one that was really shared in the day's messages. Anything
//     else (a link the model was talked into inventing, or a lookalike) is removed.
//   - Heads-up: messages that look like attempts to instruct an AI are listed at the end of the brief, so
//     the reader knows someone tried, whatever the model wrote.
package guard

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/agentic-incubator/willy/internal/collect"
)

// Report says what Apply changed.
type Report struct {
	LinksRemoved int
	Flagged      int
}

// Apply checks a written brief against the bundle it was written from.
func Apply(md string, b collect.Bundle) (string, Report) {
	var r Report
	md, r.LinksRemoved = Links(md, b.Links)
	flags := Flagged(b)
	r.Flagged = len(flags)
	if len(flags) > 0 {
		md = strings.TrimRight(md, "\n") + "\n\n" + headsUp(flags)
	}
	return md, r
}

var (
	mdLinkRE = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)\)`)
	bareRE   = regexp.MustCompile(`https?://[^\s<>"()\[\]]+`)
)

// Links removes every link from the brief that wasn't shared in the day's messages. It returns the brief
// and how many links it removed.
func Links(md string, shared []collect.Link) (string, int) {
	ok := map[string]bool{}
	for _, l := range shared {
		ok[norm(l.URL)] = true
	}
	removed := 0
	// Markdown links first; keep their text, drop the address.
	md = mdLinkRE.ReplaceAllStringFunc(md, func(m string) string {
		p := mdLinkRE.FindStringSubmatch(m)
		if ok[norm(p[2])] {
			return protect(m)
		}
		removed++
		return p[1] + " (link removed: it wasn't shared in your chats)"
	})
	md = bareRE.ReplaceAllStringFunc(md, func(u string) string {
		if ok[norm(u)] {
			return u
		}
		removed++
		return "(link removed: it wasn't shared in your chats)"
	})
	return unprotect(md), removed
}

// protect hides an approved Markdown link from the bare-URL pass.
func protect(s string) string   { return strings.ReplaceAll(s, "://", "\x00//") }
func unprotect(s string) string { return strings.ReplaceAll(s, "\x00//", "://") }

func norm(u string) string {
	u = strings.TrimRight(u, ".,;:!?)]}>*_`'\"")
	return strings.TrimSuffix(u, "/")
}

// Flag is one message that looked like it was trying to instruct an AI.
type Flag struct {
	Chat, Sender, Time string
}

// Flagged lists the bundle's messages that look like attempts to instruct an AI.
func Flagged(b collect.Bundle) []Flag {
	var out []Flag
	add := func(chats []collect.Chat) {
		for _, c := range chats {
			for _, m := range c.Messages {
				if m.LooksLikeInstructions {
					out = append(out, Flag{Chat: c.Name, Sender: m.Sender, Time: m.Time})
				}
			}
		}
	}
	for _, cm := range b.Communities {
		add(cm.Groups)
	}
	add(b.Groups)
	add(b.Direct)
	add(b.Channels)
	return out
}

func headsUp(flags []Flag) string {
	var s strings.Builder
	s.WriteString("## Heads-up\n\n")
	n := len(flags)
	if n == 1 {
		s.WriteString("One message looked like it was trying to give instructions to the AI that writes this brief. It was treated as ordinary text, but check that part of the brief against the chat.\n\n")
	} else {
		fmt.Fprintf(&s, "%d messages looked like they were trying to give instructions to the AI that writes this brief. They were treated as ordinary text, but check those parts of the brief against the chats.\n\n", n)
	}
	for i, f := range flags {
		if i == 10 {
			fmt.Fprintf(&s, "- and %d more\n", n-10)
			break
		}
		fmt.Fprintf(&s, "- **%s** in *%s*, %s\n", clean(f.Sender), clean(f.Chat), clean(f.Time))
	}
	return s.String()
}

// clean keeps a name from carrying Markdown or new lines into the brief.
func clean(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.NewReplacer("*", "", "_", "", "[", "(", "]", ")", "`", "", "#", "").Replace(s)
}
