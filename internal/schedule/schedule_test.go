package schedule

import (
	"path/filepath"
	"strings"
	"testing"
)

func plan() Plan {
	return Plan{Willy: "/opt/homebrew/bin/willy", Wacli: "/opt/homebrew/bin/wacli", MaxDBSize: "4GB", Hour: 6, Minute: 5, PATH: "/opt/homebrew/bin:/usr/bin", LogDir: "/tmp/willy logs"}
}

func TestLaunchd(t *testing.T) {
	p := plan()
	s := p.launchd(syncLabel, p.SyncArgs(), true)
	for _, want := range []string{"<string>dev.willy.sync</string>", "<string>sync</string>", "<string>--follow</string>", "<string>--presence-mode</string>", "<string>quiet</string>", "<key>KeepAlive</key><true/>", "<string>" + filepath.Join("/tmp/willy logs", "dev.willy.sync.log") + "</string>"} {
		if !strings.Contains(s, want) {
			t.Errorf("sync plist missing %q", want)
		}
	}
	b := p.launchd(briefLabel, p.BriefArgs(), false)
	if !strings.Contains(b, "<key>Hour</key><integer>6</integer><key>Minute</key><integer>5</integer>") {
		t.Errorf("brief plist time wrong:\n%s", b)
	}
	if strings.Contains(b, "KeepAlive") {
		t.Error("brief job must not be kept alive")
	}
}

func TestSystemd(t *testing.T) {
	p := plan()
	if !strings.Contains(p.systemdTimer(), "OnCalendar=*-*-* 06:05:00\nPersistent=true") {
		t.Error("timer wrong")
	}
	if !strings.Contains(p.systemdSync(), "ExecStart=/opt/homebrew/bin/wacli sync --follow --presence-mode quiet --max-db-size 4GB") {
		t.Errorf("sync unit wrong:\n%s", p.systemdSync())
	}
}

func TestNeverSends(t *testing.T) {
	p := plan()
	for _, a := range append(p.SyncArgs(), p.BriefArgs()...) {
		if a == "send" {
			t.Fatal("a scheduled job must never send messages")
		}
	}
}

func TestTaskXML(t *testing.T) {
	p := plan()
	p.Wacli = `C:\Program Files\wacli\wacli.exe`
	s := p.taskXML(p.SyncArgs(), `PC\Sam & Co`, true)
	for _, want := range []string{
		`<UserId>PC\Sam &amp; Co</UserId>`,
		"<LogonTrigger>",
		"<LogonType>InteractiveToken</LogonType>",
		"<RunLevel>LeastPrivilege</RunLevel>",
		"<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>",
		"<RestartOnFailure>",
		`<Command>C:\Program Files\wacli\wacli.exe</Command>`,
		"<Arguments>sync --follow --presence-mode quiet --max-db-size 4GB</Arguments>",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("sync task missing %q:\n%s", want, s)
		}
	}
	b := p.taskXML(p.BriefArgs(), `PC\sam`, false)
	for _, want := range []string{
		"<StartBoundary>2026-01-01T06:05:00</StartBoundary>",
		"<DaysInterval>1</DaysInterval>",
		"<StartWhenAvailable>true</StartWhenAvailable>",
		"<Arguments>run --scheduled</Arguments>",
	} {
		if !strings.Contains(b, want) {
			t.Errorf("brief task missing %q:\n%s", want, b)
		}
	}
	if strings.Contains(b, "LogonTrigger") || strings.Contains(b, "RestartOnFailure") {
		t.Error("brief task must only run daily, once")
	}
}

func TestUTF16LE(t *testing.T) {
	got := utf16LE("a\nb")
	want := []byte{0xFF, 0xFE, 'a', 0, '\r', 0, '\n', 0, 'b', 0}
	if string(got) != string(want) {
		t.Errorf("utf16LE = %v, want %v", got, want)
	}
}
