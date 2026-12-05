// Package brief asks a language model to write the brief from a bundle.
//
// The model only ever reads text and answers with text. It gets no tools, no MCP servers and no saved
// session, whichever engine runs it:
//
//   - ClaudeCode runs `claude -p` headless on the user's own Claude sign-in, with tools switched off.
//   - API calls a chat-completions endpoint (LM Studio, Ollama, llama.cpp, OpenAI, xAI, Gemini, Anthropic,
//     OpenRouter, ...). A plain completion request has no tools to switch off: willy never sends any.
//
// Small local models have small context windows, so Writer can split a big day into parts, have each
// part written on its own, and join the parts into one brief without another model call.
package brief

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/agentic-incubator/willy/internal/collect"
)

//go:embed prompt.md
var SystemPrompt string

//go:embed part.md
var partPrompt string

// Model writes text from a system prompt, an instruction and an input. Implementations must give the model
// no tools: it can only read and answer.
type Model interface {
	Complete(ctx context.Context, system, instruction, input string) (string, error)
	// Where says, in plain words, who reads the messages: "this computer (http://localhost:11434/v1)".
	Where() string
}

// Writer turns a bundle into a Markdown brief.
type Writer struct {
	Model Model
	// ContextTokens is the model's context window. 0 means big enough for any day (the frontier models).
	// When the bundle won't fit, the day is written in parts.
	ContextTokens int
	Timeout       time.Duration
	// Progress, when set, is told about each part.
	Progress func(format string, a ...any)
}

const wholeInstruction = "Write today's brief from the JSON bundle below."

// Write returns the brief as Markdown.
func (w Writer) Write(ctx context.Context, b collect.Bundle) (string, error) {
	if b.TotalMessages == 0 {
		return emptyBrief(b), nil
	}
	if w.Model == nil {
		return "", errors.New("no model configured")
	}
	timeout := w.Timeout
	if timeout == 0 {
		timeout = 20 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	parts := Split(b, w.budget())
	if len(parts) == 1 {
		payload, err := json.Marshal(parts[0])
		if err != nil {
			return "", err
		}
		out, err := w.Model.Complete(ctx, SystemPrompt, wholeInstruction, string(payload))
		if err != nil {
			return "", err
		}
		return finish(out)
	}
	var written []string
	for i, p := range parts {
		if w.Progress != nil {
			w.Progress("writing part %d of %d", i+1, len(parts))
		}
		payload, err := json.Marshal(p)
		if err != nil {
			return "", err
		}
		instr := fmt.Sprintf("This is part %d of %d of today's bundle. Write the sections for these chats only.", i+1, len(parts))
		out, err := w.Model.Complete(ctx, SystemPrompt+"\n"+partPrompt, instr, string(payload))
		if err != nil {
			return "", fmt.Errorf("part %d of %d: %w", i+1, len(parts), err)
		}
		written = append(written, clean(out))
	}
	return finish(Join(b, written))
}

// budget is how many bytes of bundle JSON one request may carry, or 0 for no limit.
func (w Writer) budget() int {
	if w.ContextTokens <= 0 {
		return 0
	}
	// About 3 bytes per token for JSON with names and mixed scripts (a cautious guess). Keep 40% of the
	// window for the prompt and the answer.
	b := w.ContextTokens*3*6/10 - len(SystemPrompt) - len(partPrompt)
	if b < 1000 {
		b = 1000
	}
	return b
}

var thinkRE = regexp.MustCompile(`(?s)<think>.*?</think>`)

// clean strips what models wrap around Markdown: reasoning blocks and code fences.
func clean(out string) string {
	md := thinkRE.ReplaceAllString(out, "")
	md = strings.TrimSpace(md)
	md = strings.TrimPrefix(md, "```markdown")
	md = strings.TrimPrefix(md, "```md")
	md = strings.TrimPrefix(md, "```")
	md = strings.TrimSuffix(md, "```")
	return strings.TrimSpace(md)
}

func finish(out string) (string, error) {
	md := clean(out)
	if md == "" {
		return "", errors.New("the model returned an empty brief")
	}
	return md + "\n", nil
}

func emptyBrief(b collect.Bundle) string {
	end, _ := time.Parse(time.RFC3339, b.WindowEnd)
	return fmt.Sprintf("# WhatsApp brief, %s\n\nNo new messages in the last day.\n", end.Format("Monday 2 January"))
}
