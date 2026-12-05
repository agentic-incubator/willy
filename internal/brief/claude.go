package brief

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// ClaudeCode runs Claude Code headless on the user's own Claude sign-in (their subscription).
type ClaudeCode struct {
	Path  string // the claude binary; "claude" when empty
	Model string // optional: sonnet, opus, haiku or a full model name
	Exec  func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error)
}

// Args returns the claude command line, exposed for tests and `willy engine`. Tools, MCP servers and
// saved sessions are all off: Claude can only read stdin and answer with text.
func (c ClaudeCode) Args(system, instruction string) []string {
	args := []string{
		"-p",
		"--tools", "",
		"--strict-mcp-config",
		"--no-session-persistence",
		"--output-format", "text",
		"--system-prompt", system,
	}
	if c.Model != "" {
		args = append(args, "--model", c.Model)
	}
	return append(args, strings.Replace(instruction, "below", "on stdin", 1))
}

// Complete implements Model.
func (c ClaudeCode) Complete(ctx context.Context, system, instruction, input string) (string, error) {
	ex := c.Exec
	if ex == nil {
		ex = runClaude
	}
	bin := c.Path
	if bin == "" {
		bin = "claude"
	}
	out, err := ex(ctx, []byte(input), bin, c.Args(system, instruction)...)
	return string(out), err
}

// Where implements Model.
func (c ClaudeCode) Where() string {
	return "Anthropic, through Claude Code and your Claude subscription"
}

func runClaude(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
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
