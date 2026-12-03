// Command fakewacli stands in for wacli in willy's install check. It serves the made-up test fixture
// (internal/collect/testdata/day.json) through wacli's JSON envelope, shifted so the newest message is
// an hour old, and logs every call so the check can prove willy never asks wacli to send anything.
//
// It is a test tool only: it is never shipped, and it has no network or WhatsApp access.
//
//	FAKEWACLI_FIXTURE  path to the fixture JSON (required for list commands)
//	FAKEWACLI_LOG      file to append each call's arguments to (optional)
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// Commands that would change something on WhatsApp. willy must never call them.
var writes = []string{"send", "react", "mark-read", "mark-unread", "archive", "pin", "mute", "join", "leave", "edit", "delete", "revoke", "forward", "vote", "presence"}

func main() {
	args := os.Args[1:]
	if p := os.Getenv("FAKEWACLI_LOG"); p != "" {
		if f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			fmt.Fprintln(f, strings.Join(args, " "))
			_ = f.Close()
		}
	}
	cmd := command(args)
	for _, w := range writes {
		for _, a := range cmd {
			if a == w {
				fmt.Fprintf(os.Stderr, "fakewacli: refused write command %q\n", strings.Join(cmd, " "))
				os.Exit(3)
			}
		}
	}
	readOnly := len(args) > 0 && args[0] == "--read-only"
	switch {
	case len(cmd) == 0, cmd[0] == "--version", cmd[0] == "version":
		fmt.Println("wacli 0.0.0-fake")
	case cmd[0] == "doctor":
		fmt.Print("AUTHENTICATED    true\nSESSION_REVOKED  false\nFTS5             true\nMESSAGES         12\n")
	case cmd[0] == "sync":
		// The background job: stay up briefly like a real sync would, then exit cleanly.
		time.Sleep(2 * time.Second)
	case !readOnly:
		fail("list commands must be read-only")
	case len(cmd) >= 2 && cmd[1] == "list":
		serve(cmd[0])
	default:
		fail("unsupported command " + strings.Join(cmd, " "))
	}
}

// command drops global flags (--read-only, --json, --store DIR) and returns the rest.
func command(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--read-only", "--json":
		case "--store":
			i++
		default:
			out = append(out, args[i])
		}
	}
	return out
}

type fixture struct {
	Chats    []json.RawMessage `json:"chats"`
	Groups   []json.RawMessage `json:"groups"`
	Messages []map[string]any  `json:"messages"`
}

func serve(what string) {
	b, err := os.ReadFile(os.Getenv("FAKEWACLI_FIXTURE"))
	if err != nil {
		fail("set FAKEWACLI_FIXTURE: " + err.Error())
	}
	var f fixture
	if err := json.Unmarshal(b, &f); err != nil {
		fail(err.Error())
	}
	var data any
	switch what {
	case "chats":
		data = f.Chats
	case "groups":
		data = f.Groups
	case "messages":
		data = map[string]any{"messages": shift(f.Messages), "page": map[string]any{"has_more": false}}
	default:
		fail("unknown list " + what)
	}
	out, _ := json.Marshal(map[string]any{"success": true, "data": data})
	fmt.Println(string(out))
}

// shift moves every timestamp so the newest message is an hour before now, keeping their spacing.
func shift(msgs []map[string]any) []map[string]any {
	var newest time.Time
	for _, m := range msgs {
		if t, err := time.Parse(time.RFC3339, fmt.Sprint(m["Timestamp"])); err == nil && t.After(newest) {
			newest = t
		}
	}
	d := time.Now().Add(-time.Hour).Sub(newest)
	for _, m := range msgs {
		if t, err := time.Parse(time.RFC3339, fmt.Sprint(m["Timestamp"])); err == nil {
			m["Timestamp"] = t.Add(d).Format(time.RFC3339)
		}
	}
	return msgs
}

func fail(msg string) {
	out, _ := json.Marshal(map[string]any{"success": false, "error": msg})
	fmt.Println(string(out))
	os.Exit(1)
}
