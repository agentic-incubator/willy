package brief

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/agentic-incubator/willy/internal/config"
	"github.com/agentic-incubator/willy/internal/usage"
)

// API calls an OpenAI-style chat-completions endpoint: LM Studio, Ollama and llama.cpp on this computer,
// or a cloud provider (OpenAI, xAI, Gemini, Anthropic, OpenRouter, ...).
//
// The request carries only the system prompt and the user message. It never includes tools, functions,
// response plugins or web search, so the model can only answer with text.
type API struct {
	BaseURL string // ends in /v1 (or the provider's equivalent), without /chat/completions
	Model   string
	Key     string // optional bearer token; local servers need none
	Client  *http.Client
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatRequest is the whole request body. It deliberately has no field for tools.
type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	Stream      bool          `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	// Usage is what the server says it counted. Some local servers leave it out.
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Request returns the JSON body Complete sends, exposed for tests.
func (a API) Request(system, instruction, input string) ([]byte, error) {
	return json.Marshal(chatRequest{
		Model: a.Model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: instruction + "\n\n" + input},
		},
		Temperature: 0.3,
	})
}

// Complete implements Model.
func (a API) Complete(ctx context.Context, system, instruction, input string) (string, error) {
	out, _, err := a.CompleteMetered(ctx, system, instruction, input)
	return out, err
}

// CompleteMetered implements Metered. The token counts are the server's own when it sends them, and an
// estimate (marked as one) when it doesn't.
func (a API) CompleteMetered(ctx context.Context, system, instruction, input string) (string, usage.Tokens, error) {
	body, err := a.Request(system, instruction, input)
	if err != nil {
		return "", usage.Tokens{}, err
	}
	var r chatResponse
	if err := a.do(ctx, http.MethodPost, "/chat/completions", body, &r); err != nil {
		return "", usage.Tokens{}, err
	}
	if r.Error != nil {
		return "", usage.Tokens{}, fmt.Errorf("%s: %s", a.host(), r.Error.Message)
	}
	if len(r.Choices) == 0 {
		return "", usage.Tokens{}, fmt.Errorf("%s returned no answer", a.host())
	}
	ch := r.Choices[0]
	var t usage.Tokens
	if r.Usage != nil && (r.Usage.PromptTokens > 0 || r.Usage.CompletionTokens > 0) {
		t = usage.Tokens{Input: r.Usage.PromptTokens, Output: r.Usage.CompletionTokens}
	} else {
		t = usage.Estimate(len(system)+len(instruction)+len(input), len(ch.Message.Content))
	}
	t.Model = a.Model
	if ch.FinishReason == "length" {
		return "", t, fmt.Errorf("%s stopped before the brief was finished: the model ran out of room. Lower engine.context_tokens so the day is written in smaller parts, or give the model a bigger context window", a.host())
	}
	return ch.Message.Content, t, nil
}

// Models lists the models the server offers (GET /models).
func (a API) Models(ctx context.Context) ([]string, error) {
	var r struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := a.do(ctx, http.MethodGet, "/models", nil, &r); err != nil {
		return nil, err
	}
	var ids []string
	for _, m := range r.Data {
		ids = append(ids, strings.TrimPrefix(m.ID, "models/"))
	}
	return ids, nil
}

// Where implements Model.
func (a API) Where() string {
	if config.IsLocalURL(a.BaseURL) {
		return "this computer (" + a.BaseURL + ")"
	}
	return a.host() + " (" + a.BaseURL + ")"
}

func (a API) host() string {
	if u, err := url.Parse(a.BaseURL); err == nil && u.Host != "" {
		return u.Host
	}
	return a.BaseURL
}

func (a API) do(ctx context.Context, method, path string, body []byte, out any) error {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(a.BaseURL, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if a.Key != "" {
		req.Header.Set("Authorization", "Bearer "+a.Key)
	}
	client := a.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		if config.IsLocalURL(a.BaseURL) && isDial(err) {
			return fmt.Errorf("nothing is answering at %s: is the model server (LM Studio, Ollama, llama.cpp) running? (%w)", a.BaseURL, err)
		}
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%s refused the API key (%s): check it with `willy secret set <name>-api-key`", a.host(), resp.Status)
	case resp.StatusCode == http.StatusNotFound && path == "/chat/completions":
		return fmt.Errorf("%s has no model %q, or the address is wrong (%s): see `willy engine models`", a.host(), a.Model, resp.Status)
	case resp.StatusCode >= 300:
		return fmt.Errorf("%s answered %s: %s", a.host(), resp.Status, snippet(data))
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s sent something that isn't a chat-completions answer: %w", a.host(), err)
	}
	return nil
}

func isDial(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial"
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}
