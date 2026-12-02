// Package brief asks Claude Code to write the brief from a bundle.
//
// It runs `claude -p` headless on the user's own Claude sign-in (their subscription), with no tools, no MCP
// servers and no saved session: Claude can only read the bundle on stdin and answer with Markdown.
package brief

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/agentic-incubator/willy/internal/collect"
)

//go:embed prompt.md
var SystemPrompt string

// Writer runs Claude Code.
type Writer struct {
	Claude  string
	Model   string
	Timeout time.Duration
	Exec    func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error)
}

// Args returns the claude command line, exposed for tests and `willy run --dry-run`.
func (w Writer) Args() []string {
	args := []string{
		"-p",
		"--tools", "",
		"--strict-mcp-config",
		"--no-session-persistence",
		"--output-format", "text",
		"--system-prompt", SystemPrompt,
	}
	if w.Model != "" {
		args = append(args, "--model", w.Model)
	}
	return append(args, "Write today's brief from the JSON bundle on stdin.")
}

// Write returns the brief as Markdown.
func (w Writer) Write(ctx context.Context, b collect.Bundle) (string, error) {
	if b.TotalMessages == 0 {
		return emptyBrief(b), nil
	}
	payload, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	timeout := w.Timeout
	if timeout == 0 {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ex := w.Exec
	if ex == nil {
		ex = run
	}
	bin := w.Claude
	if bin == "" {
		bin = "claude"
	}
	out, err := ex(ctx, payload, bin, w.Args()...)
	if err != nil {
		return "", err
	}
	md := strings.TrimSpace(string(out))
	md = strings.TrimPrefix(md, "```markdown")
	md = strings.TrimPrefix(md, "```")
	md = strings.TrimSuffix(md, "```")
	md = strings.TrimSpace(md)
	if md == "" {
		return "", errors.New("claude returned an empty brief")
	}
	return md + "\n", nil
}

func run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if strings.Contains(strings.ToLower(msg+string(out)), "login") || strings.Contains(msg, "401") {
			msg += " (Claude Code isn't signed in for background runs: run `claude` once and sign in, or see `willy doctor`)"
		}
		return nil, fmt.Errorf("claude: %w: %s", err, msg)
	}
	return out, nil
}

func emptyBrief(b collect.Bundle) string {
	end, _ := time.Parse(time.RFC3339, b.WindowEnd)
	return fmt.Sprintf("# WhatsApp brief, %s\n\nNo new messages in the last day.\n", end.Format("Monday 2 January"))
}
