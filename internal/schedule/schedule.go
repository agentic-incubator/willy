// Package schedule installs willy's two background jobs: the WhatsApp sync, and the daily brief.
//
//   - macOS: launchd agents in ~/Library/LaunchAgents (dev.willy.sync, dev.willy.brief).
//   - Linux: systemd user units in ~/.config/systemd/user (willy-sync.service, willy-brief.timer).
//   - Windows: Task Scheduler tasks (willy-sync at sign-in, willy-brief daily), created from task files in
//     %AppData%\willy\tasks so they can catch up after sleep and need no admin rights.
//
// Missed briefs run when the computer wakes: launchd runs a missed calendar job on wake, the systemd
// timer is Persistent, and the Windows task has StartWhenAvailable. Jobs run only while the user is
// signed in, as the user.
package schedule

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf16"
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
	UTF16   bool // write as UTF-16LE with a byte order mark (Windows task files)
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
			{filepath.Join(dir, syncLabel+".plist"), p.launchd(syncLabel, p.SyncArgs(), true), false},
			{filepath.Join(dir, briefLabel+".plist"), p.launchd(briefLabel, p.BriefArgs(), false), false},
		}, nil
	case "linux":
		dir := filepath.Join(home, ".config", "systemd", "user")
		return []File{
			{filepath.Join(dir, "willy-sync.service"), p.systemdSync(), false},
			{filepath.Join(dir, "willy-brief.service"), p.systemdBrief(), false},
			{filepath.Join(dir, "willy-brief.timer"), p.systemdTimer(), false},
		}, nil
	case "windows":
		dir, err := taskDir()
		if err != nil {
			return nil, err
		}
		user := winUser()
		return []File{
			{filepath.Join(dir, "willy-sync.xml"), p.taskXML(p.SyncArgs(), user, true), true},
			{filepath.Join(dir, "willy-brief.xml"), p.taskXML(p.BriefArgs(), user, false), true},
		}, nil
	default:
		return nil, nil
	}
}

func taskDir() (string, error) {
	dir, err := os.UserConfigDir() // %AppData% on Windows
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "willy", "tasks"), nil
}

// winUser is the signed-in account as DOMAIN\name, which ties the tasks to this user only.
func winUser() string {
	u := os.Getenv("USERNAME")
	if d := os.Getenv("USERDOMAIN"); d != "" {
		u = d + `\` + u
	}
	return u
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
		dir, _ := taskDir()
		return [][]string{
			{"schtasks", "/Create", "/F", "/TN", "willy-sync", "/XML", filepath.Join(dir, "willy-sync.xml")},
			{"schtasks", "/Create", "/F", "/TN", "willy-brief", "/XML", filepath.Join(dir, "willy-brief.xml")},
			{"schtasks", "/Run", "/TN", "willy-sync"}, // start syncing now, not only at the next sign-in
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
		return [][]string{{"schtasks", "/End", "/TN", "willy-sync"}, {"schtasks", "/Delete", "/F", "/TN", "willy-brief"}, {"schtasks", "/Delete", "/F", "/TN", "willy-sync"}}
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
		data := []byte(f.Content)
		if f.UTF16 {
			data = utf16LE(f.Content)
		}
		if err := os.WriteFile(f.Path, data, 0o644); err != nil { //nolint:gosec // G306: launchd and systemd expect readable job files; they hold no secrets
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

// taskXML is a Task Scheduler definition that runs as the signed-in user, without admin rights.
// StartWhenAvailable runs a brief that was missed while the PC was asleep or off.
func (p Plan) taskXML(args []string, user string, sync bool) string {
	esc := html.EscapeString
	var trigger, limit, restart string
	if sync {
		trigger = "    <LogonTrigger>\n      <Enabled>true</Enabled>\n      <UserId>" + esc(user) + "</UserId>\n    </LogonTrigger>\n"
		limit = "PT0S" // runs for as long as the user is signed in
		restart = "    <RestartOnFailure>\n      <Interval>PT1M</Interval>\n      <Count>999</Count>\n    </RestartOnFailure>\n"
	} else {
		trigger = fmt.Sprintf("    <CalendarTrigger>\n      <StartBoundary>2026-01-01T%02d:%02d:00</StartBoundary>\n      <Enabled>true</Enabled>\n      <ScheduleByDay>\n        <DaysInterval>1</DaysInterval>\n      </ScheduleByDay>\n    </CalendarTrigger>\n", p.Hour, p.Minute)
		limit = "PT2H"
	}
	desc := "willy: write the daily WhatsApp brief"
	if sync {
		desc = "willy: keep the local WhatsApp copy in sync (wacli, read-only use)"
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>` + esc(desc) + `</Description>
  </RegistrationInfo>
  <Triggers>
` + trigger + `  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>` + esc(user) + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <Enabled>true</Enabled>
    <ExecutionTimeLimit>` + limit + `</ExecutionTimeLimit>
` + restart + `  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + esc(args[0]) + `</Command>
      <Arguments>` + esc(quoteWin(args[1:])) + `</Arguments>
    </Exec>
  </Actions>
</Task>
`
}

// utf16LE encodes s as UTF-16LE with a byte order mark, the encoding schtasks /XML reads reliably.
func utf16LE(s string) []byte {
	u := utf16.Encode([]rune(strings.ReplaceAll(s, "\n", "\r\n")))
	b := make([]byte, 2+2*len(u))
	b[0], b[1] = 0xFF, 0xFE
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2+2*i:], c)
	}
	return b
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
