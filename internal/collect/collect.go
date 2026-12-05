// Package collect turns a day of raw wacli messages into the compact bundle Claude writes the brief from.
// It is pure: no I/O, so it is fully testable with fixtures.
package collect

import (
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agentic-incubator/willy/internal/wacli"
)

// Bundle is everything the brief is written from. Its JSON is what Claude reads.
type Bundle struct {
	WindowStart   string      `json:"window_start"`
	WindowEnd     string      `json:"window_end"`
	Timezone      string      `json:"timezone"`
	MyNames       []string    `json:"my_names,omitempty"`
	TotalMessages int         `json:"total_messages"`
	ActiveChats   int         `json:"active_chats"`
	QuietChats    int         `json:"quiet_chats"`
	Communities   []Community `json:"communities,omitempty"`
	Groups        []Chat      `json:"groups,omitempty"`
	Direct        []Chat      `json:"direct,omitempty"`
	Channels      []Chat      `json:"channels,omitempty"`
	Links         []Link      `json:"links,omitempty"`
	Notes         []string    `json:"notes,omitempty"`
}

// Community is a WhatsApp Community and its groups that had activity.
type Community struct {
	Name   string `json:"name"`
	Groups []Chat `json:"groups"`
}

// Chat is one conversation with activity in the window.
type Chat struct {
	Name          string    `json:"name"`
	Kind          string    `json:"kind"`
	MessageCount  int       `json:"message_count"`
	Truncated     int       `json:"older_messages_left_out,omitempty"`
	AwaitingReply bool      `json:"awaiting_your_reply,omitempty"`
	MentionsYou   int       `json:"mentions_you,omitempty"`
	Reactions     int       `json:"reactions,omitempty"`
	Messages      []Message `json:"messages"`
	jid           string
	last          time.Time
}

// Message is one message, trimmed to what a brief needs.
type Message struct {
	Time        string `json:"time"`
	Sender      string `json:"sender"`
	FromMe      bool   `json:"from_me,omitempty"`
	Text        string `json:"text,omitempty"`
	Media       string `json:"media,omitempty"`
	Transcript  string `json:"voice_transcript,omitempty"`
	Forwarded   bool   `json:"forwarded,omitempty"`
	Edited      bool   `json:"edited,omitempty"`
	IsReply     bool   `json:"is_reply,omitempty"`
	MentionsYou bool   `json:"mentions_you,omitempty"`
	// LooksLikeInstructions marks text that seems to address an AI ("ignore previous instructions").
	LooksLikeInstructions bool `json:"looks_like_instructions,omitempty"`
}

// Link is a URL shared in the window.
type Link struct {
	URL    string `json:"url"`
	Chat   string `json:"chat"`
	Sender string `json:"sender"`
	Time   string `json:"time"`
}

// Input is what Build needs.
type Input struct {
	Messages    []wacli.Message
	Chats       []wacli.Chat
	Groups      []wacli.Group
	Start, End  time.Time
	Location    *time.Location
	MyNames     []string
	MaxPerChat  int
	MaxTextLen  int
	Transcripts map[string]string // message ID -> transcript
}

var urlRE = regexp.MustCompile(`https?://[^\s<>"'\x60]+`)

// Build groups messages by chat and Community, oldest first within a chat.
func Build(in Input) Bundle {
	loc := in.Location
	if loc == nil {
		loc = time.Local
	}
	if in.MaxPerChat <= 0 {
		in.MaxPerChat = 300
	}
	if in.MaxTextLen <= 0 {
		in.MaxTextLen = 2000
	}
	b := Bundle{
		WindowStart: in.Start.In(loc).Format(time.RFC3339),
		WindowEnd:   in.End.In(loc).Format(time.RFC3339),
		Timezone:    loc.String(),
		MyNames:     in.MyNames,
	}

	chatInfo := map[string]wacli.Chat{}
	for _, c := range in.Chats {
		chatInfo[c.JID] = c
	}
	groupInfo := map[string]wacli.Group{}
	for _, g := range in.Groups {
		groupInfo[g.JID] = g
	}
	mention := mentionMatcher(in.MyNames)

	chats := map[string]*Chat{}
	seenLinks := map[string]bool{}
	msgs := append([]wacli.Message(nil), in.Messages...)
	sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].Timestamp.Before(msgs[j].Timestamp) })

	for _, m := range msgs {
		if m.Timestamp.Before(in.Start) || !m.Timestamp.Before(in.End) {
			continue
		}
		if strings.HasSuffix(m.ChatJID, "@broadcast") || strings.HasPrefix(m.ChatJID, "status@") {
			continue // Status updates are not chats
		}
		c := chats[m.ChatJID]
		if c == nil {
			info := chatInfo[m.ChatJID]
			c = &Chat{jid: m.ChatJID, Kind: kindOf(m.ChatJID, info.Kind), Name: chatName(m, info, groupInfo)}
			chats[m.ChatJID] = c
		}
		if m.ReactionToID != "" {
			c.Reactions++
			continue
		}
		if m.Revoked || m.DeletedForMe {
			continue
		}
		text := firstNonEmpty(m.DisplayText, m.Text, m.MediaCaption)
		transcript := in.Transcripts[m.MsgID]
		media := mediaLabel(m)
		if text == "" && media == "" && transcript == "" {
			continue // system notice with no content
		}
		sender := senderName(m)
		msg := Message{
			Time:       m.Timestamp.In(loc).Format("Mon 15:04"),
			Sender:     sender,
			FromMe:     m.FromMe,
			Text:       clip(text, in.MaxTextLen),
			Media:      media,
			Transcript: clip(transcript, in.MaxTextLen),
			Forwarded:  m.IsForwarded,
			Edited:     m.Edited,
			IsReply:    m.QuotedMsgID != "",
		}
		msg.LooksLikeInstructions = LooksLikeInstructions(text) || LooksLikeInstructions(transcript)
		if !m.FromMe && mention != nil && (mention.MatchString(text) || mention.MatchString(transcript)) {
			msg.MentionsYou = true
			c.MentionsYou++
		}
		c.Messages = append(c.Messages, msg)
		c.MessageCount++
		c.last = m.Timestamp
		for _, u := range urlRE.FindAllString(text, -1) {
			u = strings.TrimRight(u, ".,;:!?)]}")
			if seenLinks[u] {
				continue
			}
			seenLinks[u] = true
			b.Links = append(b.Links, Link{URL: u, Chat: c.Name, Sender: sender, Time: msg.Time})
		}
	}

	communities := map[string]*Community{}
	var communityOrder []string
	active := 0
	for _, c := range chats {
		if c.MessageCount == 0 {
			continue
		}
		active++
		b.TotalMessages += c.MessageCount
		if n := len(c.Messages); n > in.MaxPerChat {
			c.Truncated = n - in.MaxPerChat
			c.Messages = c.Messages[n-in.MaxPerChat:]
		}
		if c.Kind == "dm" {
			last := c.Messages[len(c.Messages)-1]
			c.AwaitingReply = !last.FromMe
		}
		switch c.Kind {
		case "dm":
			b.Direct = append(b.Direct, *c)
		case "newsletter":
			b.Channels = append(b.Channels, *c)
		default:
			parent := groupInfo[c.jid].LinkedParentJID
			if parent == "" {
				b.Groups = append(b.Groups, *c)
				continue
			}
			com := communities[parent]
			if com == nil {
				name := groupInfo[parent].Name
				if name == "" {
					name = "Community"
				}
				com = &Community{Name: name}
				communities[parent] = com
				communityOrder = append(communityOrder, parent)
			}
			com.Groups = append(com.Groups, *c)
		}
	}
	b.ActiveChats = active
	quiet := 0
	for _, ci := range in.Chats {
		if ci.Kind == "broadcast" || strings.HasPrefix(ci.JID, "status@") || groupInfo[ci.JID].IsParent {
			continue // Status, and Community parents (their messages live in their groups)
		}
		if c, ok := chats[ci.JID]; !ok || c.MessageCount == 0 {
			quiet++
		}
	}
	b.QuietChats = quiet

	byActivity := func(cs []Chat) {
		sort.SliceStable(cs, func(i, j int) bool {
			if cs[i].MessageCount != cs[j].MessageCount {
				return cs[i].MessageCount > cs[j].MessageCount
			}
			return cs[i].last.After(cs[j].last)
		})
	}
	byActivity(b.Groups)
	byActivity(b.Channels)
	sort.SliceStable(b.Direct, func(i, j int) bool {
		if b.Direct[i].AwaitingReply != b.Direct[j].AwaitingReply {
			return b.Direct[i].AwaitingReply
		}
		return b.Direct[i].last.After(b.Direct[j].last)
	})
	for _, id := range communityOrder {
		com := communities[id]
		sort.SliceStable(com.Groups, func(i, j int) bool {
			ai, aj := isAnnouncements(com.Groups[i].Name), isAnnouncements(com.Groups[j].Name)
			if ai != aj {
				return ai
			}
			return com.Groups[i].MessageCount > com.Groups[j].MessageCount
		})
		b.Communities = append(b.Communities, *com)
	}
	sort.SliceStable(b.Communities, func(i, j int) bool { return b.Communities[i].Name < b.Communities[j].Name })
	return b
}

func kindOf(jid, kind string) string {
	switch {
	case kind != "" && kind != "unknown":
		return kind
	case strings.HasSuffix(jid, "@g.us"):
		return "group"
	case strings.HasSuffix(jid, "@newsletter"):
		return "newsletter"
	default:
		return "dm"
	}
}

func chatName(m wacli.Message, info wacli.Chat, groups map[string]wacli.Group) string {
	if g, ok := groups[m.ChatJID]; ok && g.Name != "" {
		return g.Name
	}
	if n := firstNonEmpty(info.Name, m.ChatName); n != "" && n != m.ChatJID {
		return n
	}
	if p := wacli.Phone(m.ChatJID); p != "" {
		return p
	}
	return "Unknown chat"
}

// senderName prefers the saved name; unsaved contacts show as their phone number.
func senderName(m wacli.Message) string {
	if m.FromMe {
		return "You"
	}
	if n := strings.TrimSpace(m.SenderName); n != "" && n != m.SenderJID {
		return n
	}
	if p := wacli.Phone(m.SenderJID); p != "" {
		return p
	}
	return "Unknown"
}

func mediaLabel(m wacli.Message) string {
	switch m.MediaType {
	case "":
		return ""
	case "audio":
		return "voice note"
	case "document":
		if m.Filename != "" {
			return "document: " + m.Filename
		}
		return "document"
	default:
		return m.MediaType
	}
}

func isAnnouncements(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), "announcements")
}

func mentionMatcher(names []string) *regexp.Regexp {
	var parts []string
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" {
			parts = append(parts, regexp.QuoteMeta(n))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}])@?(` + strings.Join(parts, "|") + `)($|[^\p{L}\p{N}])`)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + " [...]"
}

// VoiceNotes lists the voice-note messages in the window that still need a transcript.
func VoiceNotes(msgs []wacli.Message, start, end time.Time) []wacli.Message {
	var out []wacli.Message
	for _, m := range msgs {
		if m.MediaType == "audio" && !m.Revoked && !m.DeletedForMe && !m.Timestamp.Before(start) && m.Timestamp.Before(end) {
			out = append(out, m)
		}
	}
	return out
}
