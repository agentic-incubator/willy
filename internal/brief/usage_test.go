package brief

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/agentic-incubator/willy/internal/usage"
)

// claudeJSON is the shape of `claude -p --output-format json` with made-up numbers.
func claudeJSON(result string, isError bool) []byte {
	return []byte(fmt.Sprintf(`{"type":"result","subtype":"success","is_error":%v,"result":%q,"total_cost_usd":0.0446,
		"usage":{"input_tokens":2,"output_tokens":4,"cache_creation_input_tokens":1104,"cache_read_input_tokens":50},
		"modelUsage":{"claude-small":{"outputTokens":1},"claude-big":{"outputTokens":3}}}`, isError, result))
}

func claudeWith(out []byte, err error) ClaudeCode {
	return ClaudeCode{Exec: func(context.Context, []byte, string, ...string) ([]byte, error) { return out, err }}
}

func TestClaudeReportsTokens(t *testing.T) {
	text, tok, err := claudeWith(claudeJSON("# Brief", false), nil).CompleteMetered(context.Background(), "sys", "do it", "{}")
	if err != nil || text != "# Brief" {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	if tok.Input != 2 || tok.Output != 4 || tok.CacheWrite != 1104 || tok.CacheRead != 50 || tok.In() != 1156 {
		t.Errorf("tokens = %+v", tok)
	}
	if tok.Estimated {
		t.Error("reported counts are not estimates")
	}
	if tok.Model != "claude-big" {
		t.Errorf("model = %q, want the one that wrote the most", tok.Model)
	}
	if tok.CostUSD != 0.0446 {
		t.Errorf("cost = %v", tok.CostUSD)
	}
}

// Claude Code reports "you've hit your limit" as a result, not as an error code. It must not become a brief.
func TestClaudeErrorResultIsAnError(t *testing.T) {
	text, _, err := claudeWith(claudeJSON("You've hit your usage limit", true), nil).CompleteMetered(context.Background(), "s", "i", "x")
	if err == nil || text != "" || !strings.Contains(err.Error(), "hit your usage limit") {
		t.Errorf("text = %q, err = %v; want the limit message as an error", text, err)
	}
}

func TestClaudePlainTextIsEstimated(t *testing.T) {
	plain := strings.Repeat("a", 300)
	text, tok, err := claudeWith([]byte(plain), nil).CompleteMetered(context.Background(), "", "", strings.Repeat("b", 900))
	if err != nil || text != plain {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	if !tok.Estimated || tok.Input != 300 || tok.Output != 100 {
		t.Errorf("tokens = %+v, want an estimate of 300 in and 100 out", tok)
	}
}

func TestClaudeStillRunsWithoutTools(t *testing.T) {
	args := strings.Join(ClaudeCode{}.Args(SystemPrompt, wholeInstruction), "\x00")
	if !strings.Contains(args, "--output-format\x00json") {
		t.Errorf("claude should answer in JSON so the tokens can be read: %q", args)
	}
	for _, bad := range []string{"--allowedTools", "--mcp-config", "--dangerously", "--permission-mode"} {
		if strings.Contains(args, bad) {
			t.Errorf("claude args must not contain %q", bad)
		}
	}
}

func TestAPIReportsTokensWhenTheServerDoes(t *testing.T) {
	srv := fakeServer(t, func(chatRequest) (int, string) {
		return 200, `{"choices":[{"message":{"role":"assistant","content":"# Brief"},"finish_reason":"stop"}],"usage":{"prompt_tokens":812,"completion_tokens":96,"total_tokens":908}}`
	})
	defer srv.Close()
	text, tok, err := API{BaseURL: srv.URL + "/v1", Model: "tiny-model", Key: "k"}.CompleteMetered(context.Background(), "s", "i", "x")
	if err != nil || text != "# Brief" {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	if tok.Input != 812 || tok.Output != 96 || tok.Estimated || tok.Model != "tiny-model" {
		t.Errorf("tokens = %+v", tok)
	}
}

func TestAPIEstimatesWhenTheServerLeavesUsageOut(t *testing.T) {
	srv := fakeServer(t, func(chatRequest) (int, string) { return 200, answer(strings.Repeat("w", 60), "stop") })
	defer srv.Close()
	_, tok, err := API{BaseURL: srv.URL + "/v1", Model: "tiny-model", Key: "k"}.CompleteMetered(context.Background(), "ss", "ii", strings.Repeat("x", 296))
	if err != nil {
		t.Fatal(err)
	}
	if !tok.Estimated || tok.Input != 100 || tok.Output != 20 {
		t.Errorf("tokens = %+v, want an estimate of 100 in and 20 out", tok)
	}
}

func TestAPIStillSendsNothingExtra(t *testing.T) {
	// Asking for usage must not mean adding request fields: TestAPIRequestHasNoTools lists the allowed ones.
	body, err := API{Model: "m"}.Request("s", "i", "x")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "stream_options") || strings.Contains(string(body), "usage") {
		t.Errorf("request has extra fields: %s", body)
	}
}

type plainModel struct{ fail bool }

func (c plainModel) Complete(_ context.Context, system, instruction, input string) (string, error) {
	if c.fail {
		return "", errors.New("down")
	}
	return strings.Repeat("o", 30), nil
}
func (plainModel) Where() string { return "nowhere" }

type reportingModel struct{ plainModel }

func (reportingModel) CompleteMetered(context.Context, string, string, string) (string, usage.Tokens, error) {
	return "ok", usage.Tokens{Input: 10, Output: 2, CostUSD: 0.01, Model: "m1"}, nil
}

func TestMeterAddsUpCalls(t *testing.T) {
	m := &Meter{Model: reportingModel{}}
	for i := 0; i < 3; i++ {
		if out, err := m.Complete(context.Background(), "s", "i", "x"); err != nil || out != "ok" {
			t.Fatalf("Complete = %q, %v", out, err)
		}
	}
	tok, calls, _ := m.Totals()
	if calls != 3 || tok.Input != 30 || tok.Output != 6 || tok.Model != "m1" || tok.Estimated {
		t.Errorf("calls = %d, tokens = %+v", calls, tok)
	}
	if m.Where() != "nowhere" {
		t.Errorf("Where = %q", m.Where())
	}
}

func TestMeterEstimatesForModelsThatCantReport(t *testing.T) {
	m := &Meter{Model: plainModel{}}
	if _, err := m.Complete(context.Background(), "aaa", "bbb", "ccc"); err != nil {
		t.Fatal(err)
	}
	tok, calls, _ := m.Totals()
	if calls != 1 || !tok.Estimated || tok.Input != 3 || tok.Output != 10 {
		t.Errorf("calls = %d, tokens = %+v", calls, tok)
	}
}

func TestMeterCountsFailedCallsAndPassesTheError(t *testing.T) {
	m := &Meter{Model: plainModel{fail: true}}
	if _, err := m.Complete(context.Background(), "s", "i", "x"); err == nil {
		t.Fatal("the error should pass through")
	}
	if _, calls, _ := m.Totals(); calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
}

// Claude Code reads CLAUDE.md from the folder it starts in. willy must start it somewhere empty, never in
// the folder willy was run from.
func TestClaudeRunsFromAnEmptyFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as a stand-in for claude")
	}
	here := t.TempDir()
	if err := os.WriteFile(filepath.Join(here, "CLAUDE.md"), []byte("made-up project instructions"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(here)
	fake := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\npwd\nls -A | wc -l\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil { //nolint:gosec // G306: a stand-in for the claude program has to be executable
		t.Fatal(err)
	}
	out, err := runClaude(context.Background(), nil, fake)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Fields(string(out))
	if len(lines) != 2 {
		t.Fatalf("output = %q", out)
	}
	if lines[1] != "0" {
		t.Errorf("claude started in a folder with %s entries, want an empty one", lines[1])
	}
	if got, _ := filepath.EvalSymlinks(lines[0]); got == mustEval(t, here) {
		t.Errorf("claude started in %s, the folder willy was run from", lines[0])
	}
	if _, err := os.Stat(lines[0]); err == nil {
		t.Errorf("the empty folder %s was not cleaned up", lines[0])
	}
}

func mustEval(t *testing.T, p string) string {
	t.Helper()
	got, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
