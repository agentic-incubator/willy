package brief

import (
	"context"
	"strings"
	"testing"

	"github.com/agentic-incubator/willy/internal/collect"
)

func TestClaudeRunsWithoutTools(t *testing.T) {
	args := strings.Join(Writer{}.Args(), "\x00")
	for _, want := range []string{"-p", "--tools\x00\x00", "--strict-mcp-config", "--no-session-persistence"} {
		if !strings.Contains(args, want) {
			t.Errorf("claude args missing %q", want)
		}
	}
}

func TestWriteStripsFencesAndSkipsEmptyDays(t *testing.T) {
	w := Writer{Exec: func(_ context.Context, stdin []byte, _ string, _ ...string) ([]byte, error) {
		if !strings.Contains(string(stdin), `"total_messages":1`) {
			t.Errorf("bundle not on stdin: %s", stdin)
		}
		return []byte("```markdown\n# WhatsApp brief\n```\n"), nil
	}}
	md, err := w.Write(context.Background(), collect.Bundle{TotalMessages: 1, WindowEnd: "2026-12-02T06:00:00Z"})
	if err != nil || md != "# WhatsApp brief\n" {
		t.Errorf("md = %q, err = %v", md, err)
	}
	empty, _ := Writer{}.Write(context.Background(), collect.Bundle{WindowEnd: "2026-12-02T06:00:00Z"})
	if !strings.Contains(empty, "No new messages") {
		t.Errorf("empty brief = %q", empty)
	}
}
