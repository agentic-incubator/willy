// Command willy writes a daily brief of your WhatsApp with a language model: Claude Code by default, or a
// model on this computer (LM Studio, Ollama, llama.cpp) or another provider's API. It only ever reads WhatsApp.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/agentic-incubator/willy/internal/brief"
	"github.com/agentic-incubator/willy/internal/collect"
	"github.com/agentic-incubator/willy/internal/config"
	"github.com/agentic-incubator/willy/internal/deliver"
	"github.com/agentic-incubator/willy/internal/guard"
	"github.com/agentic-incubator/willy/internal/schedule"
	"github.com/agentic-incubator/willy/internal/secret"
	"github.com/agentic-incubator/willy/internal/usage"
	"github.com/agentic-incubator/willy/internal/voice"
	"github.com/agentic-incubator/willy/internal/wacli"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = "dev"

const helpText = `willy: a daily brief of your WhatsApp, written by the model you choose. Read-only.

Usage:
  willy run [--now] [--dry-run] [--hours N] [--formats a,b]   collect, write and deliver a brief
  willy collect [--now] [--hours N]                            print the day's bundle as JSON (no model)
  willy config show | path | set <key> <value> | email <gmail|icloud|outlook|fastmail>
  willy secret set|delete <email-password|notion-token|NAME-api-key>
  willy engine show | list | use <preset> [model] | models | test
                                                               choose who writes the brief (see willy engine list)
  willy usage [--by day|week|month|year] [--last N] [--json]   tokens used by your briefs: today, this week, ... all time
  willy schedule install | uninstall | show
  willy model download [base|base.en|small|small.en]          fetch a whisper.cpp model for voice notes
  willy doctor                                                 check everything
  willy version

Setup for novices: run /willy-setup in Claude Code.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, helpText)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = cmdRun(ctx, os.Args[2:], false)
	case "collect":
		err = cmdRun(ctx, os.Args[2:], true)
	case "config":
		err = cmdConfig(os.Args[2:])
	case "secret":
		err = cmdSecret(os.Args[2:])
	case "schedule":
		err = cmdSchedule(os.Args[2:])
	case "model":
		err = cmdModel(ctx, os.Args[2:])
	case "engine":
		err = cmdEngine(ctx, os.Args[2:])
	case "usage":
		err = cmdUsage(os.Args[2:])
	case "doctor":
		err = cmdDoctor(ctx)
	case "version", "--version", "-v":
		fmt.Println("willy", version)
	case "help", "--help", "-h":
		fmt.Print(helpText)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], helpText)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "willy:", err)
		os.Exit(1)
	}
}

func cmdRun(ctx context.Context, args []string, collectOnly bool) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	now := fs.Bool("now", false, "end the window now (default for manual runs)")
	scheduled := fs.Bool("scheduled", false, "end the window at today's brief time (used by the daily job)")
	dry := fs.Bool("dry-run", false, "write the brief to the output folder only; deliver nowhere else")
	hours := fs.Int("hours", 0, "window length in hours (default from config)")
	formats := fs.String("formats", "", "comma-separated formats for this run only")
	if err := fs.Parse(args); err != nil {
		return err
	}
	_ = now
	c, err := config.Load()
	if err != nil {
		return err
	}
	if *hours > 0 {
		c.Brief.WindowHours = *hours
	}
	if *formats != "" {
		if err := c.Set("brief.formats", *formats); err != nil {
			return err
		}
	}
	end := time.Now()
	if *scheduled {
		h, m, _ := config.ParseClock(c.Brief.Time)
		end = lastOccurrence(end, h, m)
	}
	start := end.Add(-time.Duration(c.Brief.WindowHours) * time.Hour)

	w := wacli.Runner{Path: c.Wacli.Path, Store: config.Expand(c.Wacli.Store)}
	logf("reading WhatsApp from %s to %s", start.Format("Mon 15:04"), end.Format("Mon 15:04"))
	msgs, err := w.Messages(ctx, start, end)
	if err != nil {
		return fmt.Errorf("reading messages: %w", err)
	}
	chats, err := w.Chats(ctx)
	if err != nil {
		return fmt.Errorf("reading chats: %w", err)
	}
	groups, err := w.Groups(ctx)
	if err != nil {
		return fmt.Errorf("reading groups: %w", err)
	}
	filter := collect.Filter{
		Include: c.Brief.IncludeChats, Exclude: c.Brief.ExcludeChats,
		SkipArchived: c.Brief.SkipArchived, SkipMuted: c.Brief.SkipMuted,
	}
	left := 0
	if filter.Active() {
		msgs, chats, left = filter.Apply(msgs, chats, groups, end)
		if left > 0 {
			logf("left out %d chat(s) that had messages, because of your include/exclude, archived and muted settings", left)
		}
		if left > 0 && len(msgs) == 0 {
			logf("those settings left out every chat that had messages: check `willy config show`")
		}
	}
	in := collect.Input{
		Messages: msgs, Chats: chats, Groups: groups, Start: start, End: end, Location: time.Local,
		MyNames: c.Brief.MyNames, MaxPerChat: c.Brief.MaxPerChat,
		Transcripts: transcribe(ctx, c, w, collect.VoiceNotes(msgs, start, end)),
	}
	b := collect.Build(in)
	logf("%d messages in %d chats (%d quiet)", b.TotalMessages, b.ActiveChats, b.QuietChats)
	if collectOnly {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(b)
	}

	writer, err := newWriter(c)
	if err != nil {
		return err
	}
	logf("writing the brief: %s", writer.Model.Where())
	meter := &brief.Meter{Model: writer.Model}
	writer.Model = meter
	md, err := writer.Write(ctx, b)
	recordUsage(c, usage.KindBrief, end, b, len(in.Transcripts), left, meter, err == nil)
	if err != nil {
		return err
	}
	md, rep := guard.Apply(md, b)
	if rep.LinksRemoved > 0 {
		logf("removed %d link(s) from the brief that weren't shared in your chats", rep.LinksRemoved)
	}
	if rep.Flagged > 0 {
		logf("%d message(s) looked like instructions to the AI; listed under Heads-up", rep.Flagged)
	}
	out := deliver.Brief{Markdown: md, Date: end, Stats: map[string]int{"messages": b.TotalMessages, "chats": b.ActiveChats}}
	if *dry {
		c.Brief.Formats = []string{config.FormatMarkdown}
	}
	failed := 0
	for _, r := range deliver.All(ctx, c, out) {
		if r.Err != nil {
			failed++
			logf("%s: FAILED: %v", r.Format, r.Err)
			continue
		}
		logf("%s: %s", r.Format, r.Where)
	}
	saveState(end, failed)
	if failed > 0 {
		return fmt.Errorf("%d of %d deliveries failed", failed, len(c.Brief.Formats))
	}
	return nil
}

// lastOccurrence returns the most recent hh:mm at or before t.
func lastOccurrence(t time.Time, hour, minute int) time.Time {
	at := time.Date(t.Year(), t.Month(), t.Day(), hour, minute, 0, 0, t.Location())
	if at.After(t) {
		at = at.AddDate(0, 0, -1)
	}
	return at
}

func transcribe(ctx context.Context, c config.Config, w wacli.Runner, notes []wacli.Message) map[string]string {
	out := map[string]string{}
	if !c.Voice.Enabled || len(notes) == 0 {
		return out
	}
	t := voice.Transcriber{FFmpeg: c.Voice.FFmpeg, Whisper: c.Voice.Whisper, Model: config.Expand(c.Voice.Model), Language: c.Voice.Language}
	if err := t.Available(); err != nil {
		logf("voice notes: skipping transcription (%v)", err)
		return out
	}
	tmp, err := os.MkdirTemp("", "willy-media-")
	if err != nil {
		return out
	}
	defer os.RemoveAll(tmp)
	for _, m := range notes {
		path := m.LocalPath
		if path == "" && c.Voice.Download {
			path, err = w.DownloadMedia(ctx, m.ChatJID, m.MsgID, tmp)
			if err != nil {
				logf("voice note %s: download failed: %v", m.MsgID, err)
				continue
			}
		}
		if path == "" {
			continue
		}
		text, err := t.Transcribe(ctx, path)
		if err != nil {
			logf("voice note %s: %v", m.MsgID, err)
			continue
		}
		out[m.MsgID] = text
	}
	logf("voice notes: transcribed %d of %d", len(out), len(notes))
	return out
}

func cmdConfig(args []string) error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		args = []string{"show"}
	}
	switch args[0] {
	case "show":
		p, _ := config.Path()
		fmt.Println("#", p)
		b, _ := json.MarshalIndent(c, "", "  ")
		fmt.Println(string(b))
		return nil
	case "path":
		p, err := config.Path()
		fmt.Println(p)
		return err
	case "set":
		if len(args) != 3 {
			return errors.New("usage: willy config set <key> <value>")
		}
		if err := c.Set(args[1], args[2]); err != nil {
			return err
		}
		return config.Save(c)
	case "email":
		if len(args) != 2 {
			return errors.New("usage: willy config email <gmail|icloud|outlook|fastmail>")
		}
		p, ok := config.EmailPresets[args[1]]
		if !ok {
			return fmt.Errorf("unknown email provider %q", args[1])
		}
		c.Email.SMTPHost, c.Email.SMTPPort = p.SMTPHost, p.SMTPPort
		return config.Save(c)
	}
	return fmt.Errorf("unknown config command %q", args[0])
}

func cmdSecret(args []string) error {
	if len(args) != 2 || !secret.Known(args[1]) {
		return fmt.Errorf("usage: willy secret set|delete <%s|%s|NAME-api-key>", secret.EmailPassword, secret.NotionToken)
	}
	switch args[0] {
	case "set":
		fmt.Fprintf(os.Stderr, "Paste the %s and press Enter (it won't be shown): ", args[1])
		v, err := readHidden()
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		if v == "" {
			return errors.New("nothing entered")
		}
		if err := secret.Set(args[1], v); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Saved to your keychain.")
		return nil
	case "delete":
		return secret.Delete(args[1])
	}
	return fmt.Errorf("unknown secret command %q", args[0])
}

func readHidden() (string, error) {
	if runtime.GOOS != "windows" {
		if err := exec.Command("stty", "-F", "/dev/tty", "-echo").Run(); err == nil {
			defer func() { _ = exec.Command("stty", "-F", "/dev/tty", "echo").Run() }()
		} else if err := sttyBSD("-echo"); err == nil {
			defer func() { _ = sttyBSD("echo") }()
		}
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func sttyBSD(arg string) error {
	cmd := exec.Command("stty", arg)
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

func cmdSchedule(args []string) error {
	if len(args) == 0 {
		args = []string{"show"}
	}
	c, err := config.Load()
	if err != nil {
		return err
	}
	switch args[0] {
	case "uninstall":
		return schedule.Uninstall()
	case "install", "show":
		self, err := os.Executable()
		if err != nil {
			return err
		}
		self, _ = filepath.EvalSymlinks(self)
		wacliPath, err := exec.LookPath(c.Wacli.Path)
		if err != nil {
			return fmt.Errorf("wacli not found: %w", err)
		}
		h, m, _ := config.ParseClock(c.Brief.Time)
		home, _ := os.UserHomeDir()
		logDir := filepath.Join(home, ".local", "state", "willy", "logs")
		if runtime.GOOS == "darwin" {
			logDir = filepath.Join(home, "Library", "Logs", "willy")
		}
		p := schedule.Plan{Willy: self, Wacli: wacliPath, Store: config.Expand(c.Wacli.Store), MaxDBSize: c.Wacli.MaxDBSize, Hour: h, Minute: m, PATH: os.Getenv("PATH"), LogDir: logDir}
		if args[0] == "show" {
			files, err := p.Files()
			if err != nil {
				return err
			}
			for _, f := range files {
				fmt.Printf("== %s\n%s\n", f.Path, f.Content)
			}
			for _, cmd := range p.Commands() {
				fmt.Println("$", strings.Join(cmd, " "))
			}
			return nil
		}
		if err := p.Install(); err != nil {
			return err
		}
		fmt.Printf("Scheduled: WhatsApp sync (always on) and the brief daily at %02d:%02d. Logs: %s\n", h, m, logDir)
		return nil
	}
	return fmt.Errorf("unknown schedule command %q", args[0])
}

var models = map[string]string{
	"base":     "ggml-base.bin",
	"base.en":  "ggml-base.en.bin",
	"small":    "ggml-small.bin",
	"small.en": "ggml-small.en.bin",
}

func cmdModel(ctx context.Context, args []string) error {
	if len(args) < 1 || args[0] != "download" {
		return errors.New("usage: willy model download [base|base.en|small|small.en]")
	}
	name := "base"
	if len(args) > 1 {
		name = args[1]
	}
	file, ok := models[name]
	if !ok {
		return fmt.Errorf("unknown model %q", name)
	}
	c, err := config.Load()
	if err != nil {
		return err
	}
	dest := filepath.Join(filepath.Dir(config.Expand(c.Voice.Model)), file)
	url := "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/" + file
	logf("downloading %s", url)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	f, err := os.Create(dest + ".part")
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(dest+".part", dest); err != nil {
		return err
	}
	c.Voice.Model = dest
	if err := config.Save(c); err != nil {
		return err
	}
	logf("saved %s", dest)
	return nil
}

type state struct {
	LastBrief  time.Time `json:"last_brief"`
	LastFailed int       `json:"last_failed_deliveries"`
}

func statePath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "willy", "state.json")
}

func saveState(end time.Time, failed int) {
	p := statePath()
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	b, _ := json.Marshal(state{LastBrief: end, LastFailed: failed})
	_ = os.WriteFile(p, b, 0o600)
}

func cmdDoctor(ctx context.Context) error {
	c, cerr := config.Load()
	problems := 0
	check := func(ok bool, label, detail string) {
		mark := "ok  "
		if !ok {
			mark = "FIX "
			problems++
		}
		fmt.Printf("%s %-22s %s\n", mark, label, detail)
	}
	p, _ := config.Path()
	check(cerr == nil, "config", p+errText(cerr))

	w := wacli.Runner{Path: c.Wacli.Path, Store: config.Expand(c.Wacli.Store)}
	if _, err := exec.LookPath(c.Wacli.Path); err != nil {
		check(false, "wacli", "not installed (run /willy-setup)")
	} else {
		st, err := w.Doctor(ctx)
		check(err == nil && st.Authenticated && !st.SessionRevoked, "WhatsApp linked", fmt.Sprintf("authenticated=%v revoked=%v%s", st.Authenticated, st.SessionRevoked, errText(err)))
		check(st.Messages > 0, "messages stored", fmt.Sprint(st.Messages))
		check(st.FTS5, "wacli search index", fmt.Sprintf("fts5=%v", st.FTS5))
	}
	ok, detail := engineCheck(ctx, c)
	check(ok, "brief engine", detail)
	if c.Voice.Enabled {
		t := voice.Transcriber{FFmpeg: c.Voice.FFmpeg, Whisper: c.Voice.Whisper, Model: config.Expand(c.Voice.Model)}
		err := t.Available()
		check(err == nil, "voice transcription", "ffmpeg + whisper.cpp + model"+errText(err))
	}
	formats := append([]string(nil), c.Brief.Formats...)
	sort.Strings(formats)
	check(len(formats) > 0, "brief formats", strings.Join(formats, ", "))
	for _, f := range formats {
		switch f {
		case config.FormatEmail:
			_, err := secret.Get(secret.EmailPassword)
			check(c.Email.To != "" && c.Email.SMTPHost != "" && err == nil, "email", c.Email.To+errText(err))
		case config.FormatNotion:
			_, err := secret.Get(secret.NotionToken)
			check(c.Notion.ParentPage != "" && err == nil, "notion", c.Notion.ParentPage+errText(err))
		case config.FormatObsidian:
			_, err := os.Stat(config.Expand(c.Obsidian.Vault))
			check(c.Obsidian.Vault != "" && err == nil, "obsidian vault", c.Obsidian.Vault+errText(err))
		}
	}
	var s state
	if b, err := os.ReadFile(statePath()); err == nil && json.Unmarshal(b, &s) == nil {
		age := time.Since(s.LastBrief)
		check(age < 36*time.Hour && s.LastFailed == 0, "last brief", fmt.Sprintf("%s (%d failed deliveries)", s.LastBrief.Format("Mon 2 Jan 15:04"), s.LastFailed))
	} else {
		check(true, "last brief", "none yet")
	}
	if problems > 0 {
		return fmt.Errorf("%d thing(s) to fix", problems)
	}
	fmt.Println("Everything looks good.")
	return nil
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return " (" + err.Error() + ")"
}

func logf(format string, a ...any) {
	fmt.Fprintf(os.Stderr, time.Now().Format("15:04:05")+" "+format+"\n", a...)
}
