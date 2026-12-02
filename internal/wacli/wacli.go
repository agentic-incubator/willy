// Package wacli reads WhatsApp data from wacli's local store through its JSON CLI.
//
// Every read runs as `wacli --read-only --json ...`. The only command here that is not read-only is
// DownloadMedia, which fetches a voice note's audio; it never sends anything to a chat.
package wacli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Message mirrors the fields willy uses from wacli's message JSON.
type Message struct {
	ChatJID       string
	ChatName      string
	MsgID         string
	SenderJID     string
	SenderName    string
	Timestamp     time.Time
	FromMe        bool
	Text          string
	DisplayText   string
	QuotedMsgID   string `json:"quoted_msg_id,omitempty"`
	IsForwarded   bool
	ReactionToID  string
	ReactionEmoji string
	MediaType     string
	MediaCaption  string
	Filename      string
	MimeType      string
	LocalPath     string
	Edited        bool
	Revoked       bool
	DeletedForMe  bool
}

// Chat mirrors wacli's chat JSON.
type Chat struct {
	JID         string    `json:"jid"`
	Kind        string    `json:"kind"` // dm, group, newsletter, broadcast, unknown
	Name        string    `json:"name"`
	LastMessage time.Time `json:"last_message_ts"`
	Archived    bool      `json:"archived"`
	MutedUntil  int64     `json:"muted_until"`
	Unread      bool      `json:"unread"`
	UnreadCount int       `json:"unread_count"`
}

// Group mirrors wacli's group JSON, including Community structure.
type Group struct {
	JID             string
	Name            string
	IsParent        bool   // a Community
	LinkedParentJID string // the Community this group belongs to
}

// Runner runs wacli. Tests replace Exec.
type Runner struct {
	Path  string
	Store string
	Exec  func(ctx context.Context, name string, args ...string) ([]byte, error)
}

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   json.RawMessage `json:"error"`
}

func defaultExec(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(string(out))
		}
		return out, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, msg)
	}
	return out, nil
}

func (r Runner) run(ctx context.Context, readOnly bool, args ...string) (json.RawMessage, error) {
	full := []string{"--json"}
	if readOnly {
		full = append([]string{"--read-only"}, full...)
	}
	if r.Store != "" {
		full = append(full, "--store", r.Store)
	}
	full = append(full, args...)
	ex := r.Exec
	if ex == nil {
		ex = defaultExec
	}
	path := r.Path
	if path == "" {
		path = "wacli"
	}
	out, err := ex(ctx, path, full...)
	if err != nil && len(out) == 0 {
		return nil, err
	}
	var env envelope
	if jerr := json.Unmarshal(out, &env); jerr != nil {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("wacli returned something that isn't JSON: %w", jerr)
	}
	if !env.Success {
		return nil, fmt.Errorf("wacli %s failed: %s", strings.Join(args, " "), string(env.Error))
	}
	return env.Data, nil
}

// Messages returns every stored message with after <= time < before, oldest first, following cursors.
func (r Runner) Messages(ctx context.Context, after, before time.Time) ([]Message, error) {
	var all []Message
	cursor := ""
	for page := 0; page < 1000; page++ {
		args := []string{"messages", "list", "--after", after.Format(time.RFC3339), "--before", before.Format(time.RFC3339), "--asc", "--limit", "500"}
		if cursor != "" {
			args = append(args, "--cursor", cursor)
		}
		data, err := r.run(ctx, true, args...)
		if err != nil {
			return nil, err
		}
		var d struct {
			Messages []Message `json:"messages"`
			Page     struct {
				HasMore    bool    `json:"has_more"`
				NextCursor *string `json:"next_cursor"`
			} `json:"page"`
		}
		if len(data) > 0 && string(data) != "null" {
			if err := json.Unmarshal(data, &d); err != nil {
				return nil, fmt.Errorf("reading messages: %w", err)
			}
		}
		all = append(all, d.Messages...)
		if !d.Page.HasMore || d.Page.NextCursor == nil || *d.Page.NextCursor == "" {
			return all, nil
		}
		cursor = *d.Page.NextCursor
	}
	return all, errors.New("too many pages of messages; stopping")
}

// Chats returns every known chat.
func (r Runner) Chats(ctx context.Context) ([]Chat, error) {
	data, err := r.run(ctx, true, "chats", "list", "--limit", "100000")
	if err != nil {
		return nil, err
	}
	var chats []Chat
	return chats, decodeList(data, "chats", &chats)
}

// Groups returns joined groups and Communities.
func (r Runner) Groups(ctx context.Context) ([]Group, error) {
	data, err := r.run(ctx, true, "groups", "list", "--limit", "100000")
	if err != nil {
		return nil, err
	}
	var groups []Group
	return groups, decodeList(data, "groups", &groups)
}

// DownloadMedia saves one message's media to dir and returns the file path. Not read-only: it fetches
// the file from WhatsApp's media servers, but it sends nothing to any chat.
func (r Runner) DownloadMedia(ctx context.Context, chatJID, msgID, dir string) (string, error) {
	data, err := r.run(ctx, false, "media", "download", "--chat", chatJID, "--id", msgID, "--output", dir)
	if err != nil {
		return "", err
	}
	var d map[string]any
	if err := json.Unmarshal(data, &d); err != nil {
		return "", err
	}
	for _, k := range []string{"path", "Path", "output", "file"} {
		if s, ok := d[k].(string); ok && s != "" {
			return s, nil
		}
	}
	return "", fmt.Errorf("wacli did not say where it saved the media")
}

// Status is the subset of `wacli doctor` willy reports on.
type Status struct {
	Authenticated  bool
	SessionRevoked bool
	FTS5           bool
	Messages       int
	Raw            string
}

// Doctor runs `wacli --read-only doctor` and parses its table.
func (r Runner) Doctor(ctx context.Context) (Status, error) {
	ex := r.Exec
	if ex == nil {
		ex = defaultExec
	}
	args := []string{"--read-only"}
	if r.Store != "" {
		args = append(args, "--store", r.Store)
	}
	args = append(args, "doctor")
	path := r.Path
	if path == "" {
		path = "wacli"
	}
	out, err := ex(ctx, path, args...)
	s := Status{Raw: string(out)}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "AUTHENTICATED":
			s.Authenticated = f[1] == "true"
		case "SESSION_REVOKED":
			s.SessionRevoked = f[1] == "true"
		case "FTS5":
			s.FTS5 = f[1] == "true"
		case "MESSAGES":
			s.Messages, _ = strconv.Atoi(f[1])
		}
	}
	return s, err
}

// decodeList accepts either a bare JSON array or an object holding one under key.
func decodeList(data json.RawMessage, key string, v any) error {
	t := bytes.TrimSpace(data)
	if len(t) == 0 || string(t) == "null" {
		return nil
	}
	if t[0] == '[' {
		return json.Unmarshal(t, v)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(t, &obj); err != nil {
		return err
	}
	if inner, ok := obj[key]; ok {
		return decodeList(inner, key, v)
	}
	return nil
}

// Phone turns a WhatsApp JID into a phone number ("+15551234567"), or "" when the JID has none.
func Phone(jid string) string {
	user, server, ok := strings.Cut(jid, "@")
	if !ok || server != "s.whatsapp.net" {
		return ""
	}
	user, _, _ = strings.Cut(user, ":") // device suffix
	user, _, _ = strings.Cut(user, ".")
	if user == "" {
		return ""
	}
	for _, c := range user {
		if c < '0' || c > '9' {
			return ""
		}
	}
	return "+" + user
}
