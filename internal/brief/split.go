package brief

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/agentic-incubator/willy/internal/collect"
)

// Split cuts a bundle into parts whose JSON fits in limit bytes, keeping each chat whole where it can and
// Communities together where they fit. A chat too big for one part keeps its newest messages. limit 0
// means no limit: the bundle comes back as the only part.
func Split(b collect.Bundle, limit int) []collect.Bundle {
	if limit <= 0 || size(b) <= limit {
		return []collect.Bundle{b}
	}
	head := b
	head.Communities, head.Groups, head.Direct, head.Channels, head.Links, head.Notes = nil, nil, nil, nil, nil, nil

	// One unit per chat, in the order the brief lists them.
	type unit struct {
		community string
		section   string // groups, direct, channels; "" for a Community's group
		chat      collect.Chat
	}
	var units []unit
	for _, cm := range b.Communities {
		for _, g := range cm.Groups {
			units = append(units, unit{community: cm.Name, chat: g})
		}
	}
	for _, c := range b.Groups {
		units = append(units, unit{section: "groups", chat: c})
	}
	for _, c := range b.Direct {
		units = append(units, unit{section: "direct", chat: c})
	}
	for _, c := range b.Channels {
		units = append(units, unit{section: "channels", chat: c})
	}

	add := func(p *collect.Bundle, u unit) {
		switch u.section {
		case "groups":
			p.Groups = append(p.Groups, u.chat)
		case "direct":
			p.Direct = append(p.Direct, u.chat)
		case "channels":
			p.Channels = append(p.Channels, u.chat)
		default:
			n := len(p.Communities)
			if n == 0 || p.Communities[n-1].Name != u.community {
				p.Communities = append(p.Communities, collect.Community{Name: u.community})
				n++
			}
			p.Communities[n-1].Groups = append(p.Communities[n-1].Groups, u.chat)
		}
		for _, l := range b.Links {
			if l.Chat == u.chat.Name {
				p.Links = append(p.Links, l)
			}
		}
	}

	var parts []collect.Bundle
	cur := head
	cur.Notes = b.Notes
	empty := true
	for _, u := range units {
		try := cur
		try.Communities = cloneCommunities(cur.Communities)
		add(&try, u)
		if size(try) <= limit {
			cur, empty = try, false
			continue
		}
		if !empty {
			parts = append(parts, cur)
			cur = head
		}
		alone := cur
		alone.Communities = nil
		add(&alone, u)
		for size(alone) > limit && trimOldest(&alone) {
		}
		cur, empty = alone, false
	}
	if !empty {
		parts = append(parts, cur)
	}
	return parts
}

// trimOldest drops the oldest message of the part's only chat. It reports false when nothing is left to drop.
func trimOldest(p *collect.Bundle) bool {
	var c *collect.Chat
	switch {
	case len(p.Communities) > 0:
		c = &p.Communities[0].Groups[0]
	case len(p.Groups) > 0:
		c = &p.Groups[0]
	case len(p.Direct) > 0:
		c = &p.Direct[0]
	case len(p.Channels) > 0:
		c = &p.Channels[0]
	}
	if c == nil || len(c.Messages) <= 1 {
		return false
	}
	c.Messages = c.Messages[1:]
	c.Truncated++
	return true
}

func cloneCommunities(cs []collect.Community) []collect.Community {
	out := make([]collect.Community, len(cs))
	for i, c := range cs {
		out[i] = collect.Community{Name: c.Name, Groups: append([]collect.Chat(nil), c.Groups...)}
	}
	return out
}

func size(b collect.Bundle) int {
	j, _ := json.Marshal(b)
	return len(j)
}

// sections in the order the brief uses.
var sectionOrder = []string{"Needs you", "Dates and deadlines", "Communities", "Groups", "1:1 chats", "Channels", "Links shared"}

// Join puts briefs written in parts back together: one title, one totals line, each section once with the
// parts' items in order, and the quiet-chats line. It needs no model.
func Join(b collect.Bundle, parts []string) string {
	bodies := map[string][]string{}
	var extra []string // headings a model invented, kept in first-seen order
	for _, p := range parts {
		name, body := "", []string{}
		flush := func() {
			text := strings.TrimSpace(strings.Join(body, "\n"))
			if name == "" || text == "" {
				return
			}
			if _, ok := bodies[name]; !ok && !known(name) {
				extra = append(extra, name)
			}
			bodies[name] = append(bodies[name], text)
		}
		for _, line := range strings.Split(p, "\n") {
			switch {
			case strings.HasPrefix(line, "## "):
				flush()
				name, body = strings.TrimSpace(strings.TrimPrefix(line, "## ")), nil
			case strings.HasPrefix(line, "# "), (strings.HasPrefix(line, "_") || strings.HasPrefix(line, "*")) && strings.Contains(line, " quiet."):
				// a title or quiet line the part wrote anyway
			default:
				body = append(body, line)
			}
		}
		flush()
	}

	var out strings.Builder
	start, _ := time.Parse(time.RFC3339, b.WindowStart)
	end, _ := time.Parse(time.RFC3339, b.WindowEnd)
	fmt.Fprintf(&out, "# WhatsApp brief, %s\n\n", end.Format("Monday 2 January"))
	tz := b.Timezone
	if tz == "" || tz == "Local" {
		tz = end.Local().Format("MST")
	}
	fmt.Fprintf(&out, "%d messages in %d chats, %s to %s (%s).\n", b.TotalMessages, b.ActiveChats, start.Format("Mon 15:04"), end.Format("Mon 15:04"), tz)
	for _, name := range append(append([]string(nil), sectionOrder...), extra...) {
		if len(bodies[name]) == 0 {
			continue
		}
		fmt.Fprintf(&out, "\n## %s\n\n%s\n", name, strings.Join(bodies[name], "\n\n"))
	}
	switch {
	case b.QuietChats == 1:
		out.WriteString("\n*1 other chat was quiet.*\n")
	case b.QuietChats > 1:
		fmt.Fprintf(&out, "\n*%d other chats were quiet.*\n", b.QuietChats)
	}
	return out.String()
}

func known(name string) bool {
	for _, s := range sectionOrder {
		if s == name {
			return true
		}
	}
	return false
}
