package collect

import (
	"strings"
	"time"

	"github.com/agentic-incubator/willy/internal/wacli"
)

// Filter says which chats a brief may read. Chats it leaves out are dropped before anything else happens, so
// their messages are never bundled, never sent to the model, and their voice notes are never downloaded.
type Filter struct {
	// Include, when not empty, limits the brief to chats whose name matches one of these.
	Include []string
	// Exclude leaves out chats whose name matches one of these. It wins over Include.
	Exclude []string
	// SkipArchived leaves out chats archived in WhatsApp.
	SkipArchived bool
	// SkipMuted leaves out chats that are muted right now.
	SkipMuted bool
}

// Active reports whether the filter leaves anything out.
func (f Filter) Active() bool {
	return len(f.Include) > 0 || len(f.Exclude) > 0 || f.SkipArchived || f.SkipMuted
}

// Apply returns the messages and chats that pass the filter, and how many chats with messages it left out.
// A name matches a pattern when they are equal ignoring case; "*" in a pattern stands for any text, so
// "*padel*" matches every chat with padel in its name. A group in a Community also matches on the
// Community's name, so one pattern can cover a whole Community.
func (f Filter) Apply(msgs []wacli.Message, chats []wacli.Chat, groups []wacli.Group, now time.Time) ([]wacli.Message, []wacli.Chat, int) {
	if !f.Active() {
		return msgs, chats, 0
	}
	chatInfo := map[string]wacli.Chat{}
	for _, c := range chats {
		chatInfo[c.JID] = c
	}
	groupInfo := map[string]wacli.Group{}
	for _, g := range groups {
		groupInfo[g.JID] = g
	}

	verdict := map[string]bool{} // chat JID -> kept
	keep := func(jid, msgChatName string) bool {
		if v, ok := verdict[jid]; ok {
			return v
		}
		v := f.allows(jid, msgChatName, chatInfo, groupInfo, now)
		verdict[jid] = v
		return v
	}

	var keptMsgs []wacli.Message
	leftOut := map[string]bool{}
	for _, m := range msgs {
		if keep(m.ChatJID, m.ChatName) {
			keptMsgs = append(keptMsgs, m)
		} else {
			leftOut[m.ChatJID] = true
		}
	}
	var keptChats []wacli.Chat
	for _, c := range chats {
		if keep(c.JID, "") {
			keptChats = append(keptChats, c)
		}
	}
	return keptMsgs, keptChats, len(leftOut)
}

func (f Filter) allows(jid, msgChatName string, chats map[string]wacli.Chat, groups map[string]wacli.Group, now time.Time) bool {
	info := chats[jid]
	if f.SkipArchived && info.Archived {
		return false
	}
	if f.SkipMuted && muted(info.MutedUntil, now) {
		return false
	}
	names := []string{chatName(wacli.Message{ChatJID: jid, ChatName: msgChatName}, info, groups)}
	if parent := groups[jid].LinkedParentJID; parent != "" {
		if n := groups[parent].Name; n != "" {
			names = append(names, n)
		}
	}
	if matchesAny(f.Exclude, names) {
		return false
	}
	return len(f.Include) == 0 || matchesAny(f.Include, names)
}

func matchesAny(patterns, names []string) bool {
	for _, p := range patterns {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		for _, n := range names {
			if wildcard(p, strings.ToLower(strings.TrimSpace(n))) {
				return true
			}
		}
	}
	return false
}

// wildcard matches s against a pattern in which "*" stands for any run of characters. Both are lower case.
func wildcard(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(s, p)
		if i < 0 {
			return false
		}
		s = s[i+len(p):]
	}
	return strings.HasSuffix(s, parts[len(parts)-1])
}

// muted reports whether a chat's "muted until" value is still in force. 0 means not muted and a negative
// value means muted with no end. Otherwise it is a Unix time, in seconds or (above 1e11) milliseconds.
func muted(until int64, now time.Time) bool {
	switch {
	case until == 0:
		return false
	case until < 0:
		return true
	case until > 1e11:
		until /= 1000
	}
	return until > now.Unix()
}
