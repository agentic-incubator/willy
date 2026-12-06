package collect

import (
	"testing"
	"time"
)

// Fixture data is made up (see testdata/day.json).

func names(b Bundle) map[string]bool {
	out := map[string]bool{}
	for _, c := range b.Groups {
		out[c.Name] = true
	}
	for _, c := range b.Direct {
		out[c.Name] = true
	}
	for _, c := range b.Channels {
		out[c.Name] = true
	}
	for _, com := range b.Communities {
		for _, c := range com.Groups {
			out[c.Name] = true
		}
	}
	return out
}

func filtered(t *testing.T, f Filter, mutate func(*Input)) (Input, Bundle, int) {
	t.Helper()
	in := loadFixture(t)
	if mutate != nil {
		mutate(&in)
	}
	var left int
	in.Messages, in.Chats, left = f.Apply(in.Messages, in.Chats, in.Groups, in.End)
	return in, Build(in), left
}

func TestEmptyFilterChangesNothing(t *testing.T) {
	in := loadFixture(t)
	msgs, chats, left := Filter{}.Apply(in.Messages, in.Chats, in.Groups, in.End)
	if len(msgs) != len(in.Messages) || len(chats) != len(in.Chats) || left != 0 {
		t.Errorf("empty filter changed things: %d/%d messages, %d/%d chats, %d left out", len(msgs), len(in.Messages), len(chats), len(in.Chats), left)
	}
}

func TestExcludeByNameAndWildcard(t *testing.T) {
	_, b, left := filtered(t, Filter{Exclude: []string{"book swap", "  CITY*  "}}, nil)
	got := names(b)
	if got["Book Swap"] || got["City News"] {
		t.Errorf("excluded chats are still in the bundle: %v", got)
	}
	if !got["Alex Rivera"] || !got["Announcements"] {
		t.Errorf("other chats went missing: %v", got)
	}
	if left != 2 {
		t.Errorf("left out %d chats, want 2", left)
	}
}

func TestExcludedChatsAreNotCountedAsQuiet(t *testing.T) {
	before := Build(loadFixture(t))
	_, after, _ := filtered(t, Filter{Exclude: []string{"Old Reunion"}}, nil)
	if before.QuietChats != 1 || after.QuietChats != 0 {
		t.Errorf("quiet chats before = %d (want 1), after = %d (want 0)", before.QuietChats, after.QuietChats)
	}
}

func TestIncludeOnlyKeepsMatches(t *testing.T) {
	_, b, _ := filtered(t, Filter{Include: []string{"Alex Rivera", "Book*"}}, nil)
	got := names(b)
	if len(got) != 2 || !got["Alex Rivera"] || !got["Book Swap"] {
		t.Errorf("chats = %v, want only Alex Rivera and Book Swap", got)
	}
}

func TestExcludeBeatsInclude(t *testing.T) {
	_, b, _ := filtered(t, Filter{Include: []string{"Book Swap"}, Exclude: []string{"book swap"}}, nil)
	if b.TotalMessages != 0 {
		t.Errorf("TotalMessages = %d, want 0", b.TotalMessages)
	}
}

func TestCommunityNameCoversItsGroups(t *testing.T) {
	_, b, _ := filtered(t, Filter{Exclude: []string{"Garden Club"}}, nil)
	if len(b.Communities) != 0 {
		t.Errorf("Community groups are still in the bundle: %+v", b.Communities)
	}
	_, b, _ = filtered(t, Filter{Include: []string{"Garden Club"}}, nil)
	if len(b.Communities) != 1 || len(b.Groups) != 0 || len(b.Direct) != 0 {
		t.Errorf("including a Community should keep only its groups: %+v", b)
	}
}

func TestExcludedVoiceNotesAreNotDownloaded(t *testing.T) {
	in := loadFixture(t)
	if got := len(VoiceNotes(in.Messages, in.Start, in.End)); got != 1 {
		t.Fatalf("fixture has %d voice notes, want 1", got)
	}
	in, _, _ = filtered(t, Filter{Exclude: []string{"Seed Exchange"}}, nil)
	if got := len(VoiceNotes(in.Messages, in.Start, in.End)); got != 0 {
		t.Errorf("a voice note from an excluded chat would still be downloaded (%d)", got)
	}
}

func TestSkipArchived(t *testing.T) {
	_, b, left := filtered(t, Filter{SkipArchived: true}, func(in *Input) {
		for i := range in.Chats {
			if in.Chats[i].Name == "Book Swap" {
				in.Chats[i].Archived = true
			}
		}
	})
	if names(b)["Book Swap"] || left != 1 {
		t.Errorf("archived chat kept (left out %d): %v", left, names(b))
	}
	_, b, _ = filtered(t, Filter{}, func(in *Input) { in.Chats[2].Archived = true })
	if !names(b)["Book Swap"] {
		t.Error("archived chats must be kept unless SkipArchived is on")
	}
}

func TestSkipMuted(t *testing.T) {
	in := loadFixture(t)
	now := in.End
	cases := []struct {
		name  string
		until int64
		want  bool // muted
	}{
		{"not muted", 0, false},
		{"muted forever", -1, true},
		{"muted until later (seconds)", now.Add(time.Hour).Unix(), true},
		{"muted until later (milliseconds)", now.Add(time.Hour).UnixMilli(), true},
		{"mute ran out (seconds)", now.Add(-time.Hour).Unix(), false},
		{"mute ran out (milliseconds)", now.Add(-time.Hour).UnixMilli(), false},
	}
	for _, c := range cases {
		if got := muted(c.until, now); got != c.want {
			t.Errorf("%s: muted = %v, want %v", c.name, got, c.want)
		}
	}

	_, b, left := filtered(t, Filter{SkipMuted: true}, func(in *Input) {
		for i := range in.Chats {
			switch in.Chats[i].Name {
			case "City News":
				in.Chats[i].MutedUntil = -1
			case "Book Swap":
				in.Chats[i].MutedUntil = in.End.Add(-time.Hour).Unix() // ran out
			}
		}
	})
	got := names(b)
	if got["City News"] || !got["Book Swap"] || left != 1 {
		t.Errorf("left out %d, chats = %v; want only City News left out", left, got)
	}
}

func TestWildcard(t *testing.T) {
	cases := []struct {
		pattern, s string
		want       bool
	}{
		{"padel", "padel", true},
		{"padel", "padel club", false},
		{"*padel*", "tuesday padel crew", true},
		{"padel*", "tuesday padel", false},
		{"*padel", "tuesday padel", true},
		{"a*b*c", "a--b--c", true},
		{"a*b*c", "a--c--b", false},
		{"a*a", "a", false},
		{"*", "anything", true},
	}
	for _, c := range cases {
		if got := wildcard(c.pattern, c.s); got != c.want {
			t.Errorf("wildcard(%q, %q) = %v, want %v", c.pattern, c.s, got, c.want)
		}
	}
}
