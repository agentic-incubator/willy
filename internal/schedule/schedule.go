// Package schedule installs willy's two background jobs: the WhatsApp sync, and the daily brief.
//
//   - macOS: launchd agents in ~/Library/LaunchAgents (dev.willy.sync, dev.willy.brief).
//   - Linux: systemd user units in ~/.config/systemd/user (willy-sync.service, willy-brief.timer).
//   - Windows: Task Scheduler tasks (willy-sync at logon, willy-brief daily).
//
// Missed briefs run when the computer wakes: launchd runs a missed calendar job on wake, and the systemd
// timer is Persistent. Jobs run only while the user is signed in, as the user.
package schedule

import (
	"bytes"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const (
	syncLabel  = "dev.willy.sync"
	briefLabel = "dev.willy.brief"
)

// Plan describes the jobs to install.
type Plan struct {
	Willy     string // absolute path to the willy binary
	Wacli     string // absolute path to wacli
	Store     string // wacli store, or "" for its default
	MaxDBSize string
	Hour      int
	Minute    int
	PATH      string // PATH the jobs run with, so they find claude, ffmpeg and whisper
	LogDir    string
}

// File is one file the plan writes.
type File struct {
	Path    string
	Content string
}

// SyncArgs is the long-running wacli sync command.
func (p Plan) SyncArgs() []string {
	args := []string{p.Wacli}
	if p.Store != "" {
		args = append(args, "--store", p.Store)
	}
	// quiet: don't tell WhatsApp this device is active, so the phone keeps ringing for new messages.
	args = append(args, "sync", "--follow", "--presence-mode", "quiet")
	if p.MaxDBSize != "" {
		args = append(args, "--max-db-size", p.MaxDBSize)
	}
	return args
}

// BriefArgs is the daily brief command.
func (p Plan) BriefArgs() []string { return []string{p.Willy, "run", "--scheduled"} }

// Files returns what Install writes on this OS.
func (p Plan) Files() ([]File, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	switch runtime.GOOS {
	case "darwin":
		dir := filepath.Join(home, "Library", "LaunchAgents")
		return []File{
			{filepath.Join(dir, syncLabel+".plist"), p.launchd(syncLabel, p.SyncArgs(), true)},
			{filepath.Join(dir, briefLabel+".plist"), p.launchd(briefLabel, p.BriefArgs(), false)},
		}, nil
	case "linux":
		dir := filepath.Join(home, ".config", "systemd", "user")
		return []File{
			{filepath.Join(dir, "willy-sync.service"), p.systemdSync()},
			{filepath.Join(dir, "willy-brief.service"), p.systemdBrief()},
			{filepath.Join(dir, "willy-brief.timer"), p.systemdTimer()},
		}, nil
	default:
		return nil, nil // Windows uses schtasks commands, not files
	}
}

// Commands returns the commands Install runs after writing files.
func (p Plan) Commands() [][]string {
	switch runtime.GOOS {
	case "darwin":
		uid := strconv.Itoa(os.Getuid())
		home, _ := os.UserHomeDir()
		dir := filepath.Join(home, "Library", "LaunchAgents")
		var cmds [][]string
		for _, l := range []string{syncLabel, briefLabel} {
			cmds = append(cmds,
				[]string{"launchctl", "bootout", "gui/" + uid + "/" + l}, // ignore "not loaded"
				[]string{"launchctl", "bootstrap", "gui/" + uid, filepath.Join(dir, l+".plist")})
		}
		return cmds
	case "linux":
		return [][]string{
			{"systemctl", "--user", "daemon-reload"},
			{"systemctl", "--user", "enable", "--now", "willy-sync.service"},
			{"systemctl", "--user", "enable", "--now", "willy-brief.timer"},
		}
	case "windows":
		at := fmt.Sprintf("%02d:%02d", p.Hour, p.Minute)
		return [][]string{
			{"schtasks", "/Create", "/F", "/TN", "willy-sync", "/SC", "ONLOGON", "/TR", quoteWin(p.SyncArgs())},
			{"schtasks", "/Create", "/F", "/TN", "willy-brief", "/SC", "DAILY", "/ST", at, "/TR", quoteWin(p.BriefArgs())},
		}
	}
	return nil
}

// UninstallCommands removes the jobs.
func UninstallCommands() [][]string {
	switch runtime.GOOS {
	case "darwin":
		uid := strconv.Itoa(os.Getuid())
		return [][]string{{"launchctl", "bootout", "gui/" + uid + "/" + syncLabel}, {"launchctl", "bootout", "gui/" + uid + "/" + briefLabel}}
	case "linux":
		return [][]string{{"systemctl", "--user", "disable", "--now", "willy-brief.timer"}, {"systemctl", "--user", "disable", "--now", "willy-sync.service"}}
	case "windows":
		return [][]string{{"schtasks", "/Delete", "/F", "/TN", "willy-brief"}, {"schtasks", "/Delete", "/F", "/TN", "willy-sync"}}
	}
	return nil
}

// Install writes the files and runs the commands. A failed `launchctl bootout` (job not loaded) is fine.
func (p Plan) Install() error {
	files, err := p.Files()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.LogDir, 0o700); err != nil {
		return err
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f.Path), 0o755); err != nil { //nolint:gosec // G301: ~/Library/LaunchAgents and systemd unit dirs are normally 0755
			return err
		}
		if err := os.WriteFile(f.Path, []byte(f.Content), 0o644); err != nil { //nolint:gosec // G306: launchd and systemd expect readable job files; they hold no secrets
			return err
		}
	}
	for _, c := range p.Commands() {
		out, err := exec.Command(c[0], c[1:]...).CombinedOutput()
		if err != nil && (len(c) < 2 || c[1] != "bootout") { // bootout fails harmlessly when no job is loaded
			return fmt.Errorf("%s: %w: %s", strings.Join(c, " "), err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// Uninstall removes the jobs and their files.
func Uninstall() error {
	for _, c := range UninstallCommands() {
		_ = exec.Command(c[0], c[1:]...).Run()
	}
	files, err := Plan{}.Files()
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := os.Remove(f.Path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (p Plan) launchd(label string, args []string, keepAlive bool) string {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>` + label + `</string>
  <key>ProgramArguments</key>
  <array>
`)
	for _, a := range args {
		b.WriteString("    <string>" + html.EscapeString(a) + "</string>\n")
	}
	b.WriteString("  </array>\n")
	b.WriteString("  <key>EnvironmentVariables</key>\n  <dict><key>PATH</key><string>" + html.EscapeString(p.PATH) + "</string></dict>\n")
	if keepAlive {
		b.WriteString("  <key>RunAtLoad</key><true/>\n  <key>KeepAlive</key><true/>\n  <key>ThrottleInterval</key><integer>60</integer>\n")
	} else {
		fmt.Fprintf(&b, "  <key>StartCalendarInterval</key>\n  <dict><key>Hour</key><integer>%d</integer><key>Minute</key><integer>%d</integer></dict>\n", p.Hour, p.Minute)
	}
	b.WriteString("  <key>ProcessType</key><string>Background</string>\n")
	b.WriteString("  <key>StandardOutPath</key><string>" + html.EscapeString(filepath.Join(p.LogDir, label+".log")) + "</string>\n")
	b.WriteString("  <key>StandardErrorPath</key><string>" + html.EscapeString(filepath.Join(p.LogDir, label+".log")) + "</string>\n")
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

func (p Plan) systemdSync() string {
	return `[Unit]
Description=willy: keep the local WhatsApp copy in sync (wacli, read-only use)

[Service]
ExecStart=` + quoteSystemd(p.SyncArgs()) + `
Environment=PATH=` + p.PATH + `
Restart=always
RestartSec=60

[Install]
WantedBy=default.target
`
}

func (p Plan) systemdBrief() string {
	return `[Unit]
Description=willy: write the daily WhatsApp brief

[Service]
Type=oneshot
ExecStart=` + quoteSystemd(p.BriefArgs()) + `
Environment=PATH=` + p.PATH + `
`
}

func (p Plan) systemdTimer() string {
	return fmt.Sprintf(`[Unit]
Description=willy: daily WhatsApp brief at %02d:%02d

[Timer]
OnCalendar=*-*-* %02d:%02d:00
Persistent=true

[Install]
WantedBy=timers.target
`, p.Hour, p.Minute, p.Hour, p.Minute)
}

func quoteSystemd(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, " \t\"'\\") {
			a = `"` + strings.ReplaceAll(strings.ReplaceAll(a, `\`, `\\`), `"`, `\"`) + `"`
		}
		q[i] = a
	}
	return strings.Join(q, " ")
}

func quoteWin(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, " \t") {
			a = `"` + a + `"`
		}
		q[i] = a
	}
	return strings.Join(q, " ")
}
