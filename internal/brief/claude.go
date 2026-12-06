package brief

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/agentic-incubator/willy/internal/usage"
)

// ClaudeCode runs Claude Code headless on the user's own Claude sign-in (their subscription).
type ClaudeCode struct {
	Path  string // the claude binary; "claude" when empty
	Model string // optional: sonnet, opus, haiku or a full model name
	Exec  func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error)
}

// Args returns the claude command line, exposed for tests and `willy engine`. Tools, MCP servers and
// saved sessions are all off: Claude can only read stdin and answer with text. The answer comes back as
// one JSON object (--output-format json), which carries the token counts along with the text.
func (c ClaudeCode) Args(system, instruction string) []string {
	args := []string{
		"-p",
		"--tools", "",
		"--strict-mcp-config",
		"--no-session-persistence",
		"--output-format", "json",
		"--system-prompt", system,
	}
	if c.Model != "" {
		args = append(args, "--model", c.Model)
	}
	return append(args, strings.Replace(instruction, "below", "on stdin", 1))
}

// Complete implements Model.
func (c ClaudeCode) Complete(ctx context.Context, system, instruction, input string) (string, error) {
	out, _, err := c.CompleteMetered(ctx, system, instruction, input)
	return out, err
}

// CompleteMetered implements Metered.
func (c ClaudeCode) CompleteMetered(ctx context.Context, system, instruction, input string) (string, usage.Tokens, error) {
	ex := c.Exec
	if ex == nil {
		ex = runClaude
	}
	bin := c.Path
	if bin == "" {
		bin = "claude"
	}
	raw, err := ex(ctx, []byte(input), bin, c.Args(system, instruction)...)
	if err != nil {
		return "", usage.Tokens{}, err
	}
	res, ok := parseClaudeResult(raw)
	if !ok {
		// Not the JSON result (an older claude, or a stand-in): take the output as the answer and estimate.
		text := string(raw)
		return text, usage.Estimate(len(system)+len(instruction)+len(input), len(text)), nil
	}
	t := res.tokens()
	if res.IsError {
		return "", t, fmt.Errorf("claude: %s", strings.TrimSpace(res.Result))
	}
	return res.Result, t, nil
}

// Where implements Model.
func (c ClaudeCode) Where() string {
	return "Anthropic, through Claude Code and your Claude subscription"
}

// claudeResult is the part of `claude -p --output-format json` that willy reads.
type claudeResult struct {
	Type         string  `json:"type"`
	IsError      bool    `json:"is_error"`
	Result       string  `json:"result"`
	TotalCostUSD float64 `json:"total_cost_usd"`
	Usage        struct {
		InputTokens              int `json:"input_tokens"`
		OutputTokens             int `json:"output_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	} `json:"usage"`
	ModelUsage map[string]struct {
		OutputTokens int `json:"outputTokens"`
	} `json:"modelUsage"`
}

func parseClaudeResult(raw []byte) (claudeResult, bool) {
	var r claudeResult
	if err := json.Unmarshal(bytes.TrimSpace(raw), &r); err != nil || r.Type != "result" {
		return claudeResult{}, false
	}
	return r, true
}

func (r claudeResult) tokens() usage.Tokens {
	t := usage.Tokens{
		Input: r.Usage.InputTokens, Output: r.Usage.OutputTokens,
		CacheRead: r.Usage.CacheReadInputTokens, CacheWrite: r.Usage.CacheCreationInputTokens,
		CostUSD: r.TotalCostUSD,
	}
	// The model that really answered, which matters when the config leaves the choice to Claude Code.
	var names []string
	for n := range r.ModelUsage {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := r.ModelUsage[names[i]].OutputTokens, r.ModelUsage[names[j]].OutputTokens
		if a != b {
			return a > b
		}
		return names[i] < names[j]
	})
	if len(names) > 0 {
		t.Model = names[0]
	}
	return t
}

// runClaude runs claude from a fresh empty folder. Claude Code reads CLAUDE.md and AGENTS.md from the folder
// it starts in, so running it from wherever willy happened to be started (a project, say) would add that
// project's instructions to every brief: thousands of extra tokens, sitting next to other people's messages.
func runClaude(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "willy-claude-")
	if err != nil {
		return nil, fmt.Errorf("claude: making an empty folder to run in: %w", err)
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			// In JSON mode, claude explains a failure in its result rather than on stderr.
			if r, ok := parseClaudeResult(out); ok {
				msg = strings.TrimSpace(r.Result)
			}
		}
		if strings.Contains(strings.ToLower(msg+string(out)), "login") || strings.Contains(msg, "401") {
			msg += " (Claude Code isn't signed in for background runs: run `claude` once and sign in, or see `willy doctor`)"
		}
		return nil, fmt.Errorf("claude: %w: %s", err, msg)
	}
	return out, nil
}
