package collect

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agentic-incubator/willy/internal/wacli"
)

// Fixture data is made up. Never put real messages in this repo.
func loadFixture(t *testing.T) Input {
	t.Helper()
	raw, err := os.ReadFile("testdata/day.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Messages []wacli.Message `json:"messages"`
		Chats    []wacli.Chat    `json:"chats"`
		Groups   []wacli.Group   `json:"groups"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("America/Los_Angeles")
	end := time.Date(2026, 12, 2, 6, 0, 0, 0, loc)
	return Input{
		Messages: f.Messages, Chats: f.Chats, Groups: f.Groups,
		Start: end.Add(-24 * time.Hour), End: end, Location: loc,
		MyNames:     []string{"Sam"},
		Transcripts: map[string]string{"v1": "Running ten minutes late, start without me."},
	}
}

func TestBuildGroupsByKindAndCommunity(t *testing.T) {
	b := Build(loadFixture(t))

	if b.TotalMessages != 8 {
		t.Errorf("TotalMessages = %d, want 8", b.TotalMessages)
	}
	if len(b.Communities) != 1 || b.Communities[0].Name != "Garden Club" {
		t.Fatalf("communities = %+v", b.Communities)
	}
	if got := b.Communities[0].Groups[0].Name; got != "Announcements" {
		t.Errorf("first community group = %q, want Announcements", got)
	}
	if len(b.Groups) != 1 || b.Groups[0].Name != "Book Swap" {
		t.Errorf("groups = %+v", b.Groups)
	}
	if len(b.Channels) != 1 || b.Channels[0].Name != "City News" {
		t.Errorf("channels = %+v", b.Channels)
	}
	if b.QuietChats != 1 {
		t.Errorf("QuietChats = %d, want 1", b.QuietChats)
	}
}

func TestDirectChatsAwaitingReplyComeFirst(t *testing.T) {
	b := Build(loadFixture(t))
	if len(b.Direct) != 2 {
		t.Fatalf("direct = %+v", b.Direct)
	}
	first := b.Direct[0]
	if !first.AwaitingReply || first.Name != "+15550001111" {
		t.Errorf("first direct chat = %+v, want the unsaved contact awaiting a reply", first)
	}
	if b.Direct[1].AwaitingReply {
		t.Errorf("second direct chat should not await a reply: %+v", b.Direct[1])
	}
}

func TestUnsavedContactsShowAsPhoneNumbers(t *testing.T) {
	b := Build(loadFixture(t))
	for _, m := range b.Direct[0].Messages {
		if m.Sender != "+15550001111" {
			t.Errorf("sender = %q, want phone number", m.Sender)
		}
	}
}

func TestMentionsLinksVoiceAndReactions(t *testing.T) {
	b := Build(loadFixture(t))
	book := b.Groups[0]
	if book.MentionsYou != 1 {
		t.Errorf("MentionsYou = %d, want 1", book.MentionsYou)
	}
	if book.Reactions != 1 {
		t.Errorf("Reactions = %d, want 1", book.Reactions)
	}
	if len(b.Links) != 1 || b.Links[0].URL != "https://example.com/books/list" {
		t.Errorf("links = %+v", b.Links)
	}
	var found bool
	for _, c := range b.Communities[0].Groups {
		for _, m := range c.Messages {
			if m.Media == "voice note" && strings.HasPrefix(m.Transcript, "Running ten minutes late") {
				found = true
			}
		}
	}
	if !found {
		t.Error("voice note transcript missing")
	}
}

func TestOutsideWindowAndDeletedAreDropped(t *testing.T) {
	b := Build(loadFixture(t))
	raw, _ := json.Marshal(b)
	for _, s := range []string{"yesterday's news", "oops wrong chat", "status update"} {
		if strings.Contains(string(raw), s) {
			t.Errorf("bundle should not contain %q", s)
		}
	}
}

func TestTruncation(t *testing.T) {
	in := loadFixture(t)
	in.MaxPerChat = 1
	b := Build(in)
	if b.Groups[0].Truncated != 1 || len(b.Groups[0].Messages) != 1 {
		t.Errorf("truncation: %+v", b.Groups[0])
	}
}

func TestPhone(t *testing.T) {
	cases := map[string]string{
		"15551234567@s.whatsapp.net":    "+15551234567",
		"15551234567:12@s.whatsapp.net": "+15551234567",
		"123456@lid":                    "",
		"1203630@g.us":                  "",
	}
	for in, want := range cases {
		if got := wacli.Phone(in); got != want {
			t.Errorf("Phone(%q) = %q, want %q", in, got, want)
		}
	}
}
