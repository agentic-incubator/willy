package brief

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentic-incubator/willy/internal/collect"
)

func TestClaudeRunsWithoutTools(t *testing.T) {
	args := strings.Join(ClaudeCode{}.Args(SystemPrompt, wholeInstruction), "\x00")
	for _, want := range []string{"-p", "--tools\x00\x00", "--strict-mcp-config", "--no-session-persistence"} {
		if !strings.Contains(args, want) {
			t.Errorf("claude args missing %q", want)
		}
	}
	if !strings.HasSuffix(args, "on stdin.") {
		t.Errorf("claude should be told the bundle is on stdin: %q", args[len(args)-60:])
	}
}

// The API request must never offer the model anything to call.
func TestAPIRequestHasNoTools(t *testing.T) {
	body, err := API{Model: "m"}.Request("sys", "do it", "{}")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	for k := range got {
		switch k {
		case "model", "messages", "temperature", "stream":
		default:
			t.Errorf("unexpected request field %q: the model must only read and answer", k)
		}
	}
	if got["stream"] != false {
		t.Errorf("stream = %v", got["stream"])
	}
}

func fakeServer(t *testing.T, handle func(req chatRequest) (int, string)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, `{"data":[{"id":"tiny-model"},{"id":"models/other"}]}`)
		case "/v1/chat/completions":
			var req chatRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("bad request: %v", err)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer k" {
				t.Errorf("Authorization = %q", got)
			}
			code, body := handle(req)
			w.WriteHeader(code)
			fmt.Fprint(w, body)
		default:
			http.NotFound(w, r)
		}
	}))
}

func answer(content, finish string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "finish_reason": finish}}})
	return string(b)
}

func TestAPIWritesTheBrief(t *testing.T) {
	srv := fakeServer(t, func(req chatRequest) (int, string) {
		if req.Model != "tiny-model" || len(req.Messages) != 2 || req.Messages[0].Role != "system" {
			t.Errorf("request = %+v", req)
		}
		if !strings.Contains(req.Messages[1].Content, `"total_messages":1`) {
			t.Errorf("bundle missing from the user message")
		}
		return 200, answer("<think>planning...</think>\n```markdown\n# WhatsApp brief\n```", "stop")
	})
	defer srv.Close()
	a := API{BaseURL: srv.URL + "/v1", Model: "tiny-model", Key: "k"}
	md, err := Writer{Model: a}.Write(context.Background(), collect.Bundle{TotalMessages: 1, WindowEnd: "2026-12-02T06:00:00Z"})
	if err != nil || md != "# WhatsApp brief\n" {
		t.Errorf("md = %q, err = %v", md, err)
	}
	ids, err := a.Models(context.Background())
	if err != nil || strings.Join(ids, ",") != "tiny-model,other" {
		t.Errorf("models = %v, %v", ids, err)
	}
}

func TestAPIErrorsSayWhatToDo(t *testing.T) {
	cases := []struct {
		code int
		body string
		want string
	}{
		{401, `{"error":{"message":"bad key"}}`, "willy secret set"},
		{404, `{}`, "willy engine models"},
		{200, answer("# half a bri", "length"), "ran out of room"},
		{200, `{"choices":[]}`, "no answer"},
		{500, `boom`, "boom"},
	}
	for _, tc := range cases {
		srv := fakeServer(t, func(chatRequest) (int, string) { return tc.code, tc.body })
		_, err := API{BaseURL: srv.URL + "/v1", Model: "m", Key: "k"}.Complete(context.Background(), "s", "i", "x")
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%d %s: err = %v, want %q", tc.code, tc.body, err, tc.want)
		}
	}
	_, err := API{BaseURL: "http://127.0.0.1:1/v1", Model: "m"}.Complete(context.Background(), "s", "i", "x")
	if err == nil || !strings.Contains(err.Error(), "is the model server") {
		t.Errorf("refused local server: err = %v", err)
	}
}

func TestWhere(t *testing.T) {
	if w := (API{BaseURL: "http://localhost:11434/v1"}).Where(); !strings.HasPrefix(w, "this computer") {
		t.Errorf("local Where = %q", w)
	}
	if w := (API{BaseURL: "https://api.x.ai/v1"}).Where(); !strings.HasPrefix(w, "api.x.ai") {
		t.Errorf("cloud Where = %q", w)
	}
}

type countingModel struct {
	calls  int
	inputs []string
}

func (m *countingModel) Complete(_ context.Context, system, instruction, input string) (string, error) {
	m.calls++
	m.inputs = append(m.inputs, input)
	var b collect.Bundle
	_ = json.Unmarshal([]byte(input), &b)
	var names []string
	for _, c := range b.Groups {
		names = append(names, "**"+c.Name+"**")
	}
	return "# a title the part shouldn't write\n\n## Groups\n\n" + strings.Join(names, "\n") + "\n\n## Needs you\n\n- part " + fmt.Sprint(m.calls), nil
}

func (m *countingModel) Where() string { return "test" }

func bigBundle(chats, msgs int) collect.Bundle {
	b := collect.Bundle{WindowStart: "2026-12-01T06:00:00Z", WindowEnd: "2026-12-02T06:00:00Z", Timezone: "UTC", QuietChats: 2}
	for i := 0; i < chats; i++ {
		c := collect.Chat{Name: fmt.Sprintf("Group %02d", i), Kind: "group", MessageCount: msgs}
		for j := 0; j < msgs; j++ {
			c.Messages = append(c.Messages, collect.Message{Time: "10:00", Sender: "Ana", Text: strings.Repeat("words ", 20)})
		}
		b.Groups = append(b.Groups, c)
		b.Links = append(b.Links, collect.Link{URL: "https://example.org/" + c.Name, Chat: c.Name})
		b.TotalMessages += msgs
		b.ActiveChats++
	}
	return b
}

func TestWriterSplitsBigDaysAndJoinsTheParts(t *testing.T) {
	m := &countingModel{}
	w := Writer{Model: m, ContextTokens: 8192}
	md, err := w.Write(context.Background(), bigBundle(20, 20))
	if err != nil {
		t.Fatal(err)
	}
	if m.calls < 2 {
		t.Fatalf("expected the day in parts, got %d call(s)", m.calls)
	}
	for _, in := range m.inputs {
		if len(in) > w.budget() {
			t.Errorf("a part is %d bytes, over the %d budget", len(in), w.budget())
		}
	}
	if strings.Count(md, "# WhatsApp brief") != 1 || strings.Contains(md, "shouldn't write") {
		t.Errorf("one title expected:\n%s", md)
	}
	if strings.Index(md, "## Needs you") > strings.Index(md, "## Groups") {
		t.Errorf("sections out of order:\n%s", md)
	}
	if strings.Count(md, "## Groups") != 1 || strings.Count(md, "**Group ") != 20 {
		t.Errorf("every group once under one heading:\n%s", md)
	}
	if !strings.Contains(md, "400 messages in 20 chats") || !strings.Contains(md, "*2 other chats were quiet.*") {
		t.Errorf("totals or quiet line missing:\n%s", md)
	}
}

func TestSplitKeepsChatsWholeAndTrimsHugeOnes(t *testing.T) {
	b := bigBundle(6, 10)
	if parts := Split(b, 0); len(parts) != 1 {
		t.Errorf("no limit should mean one part")
	}
	parts := Split(b, size(b)/3)
	seen := 0
	for _, p := range parts {
		if size(p) > size(b)/3 {
			t.Errorf("part over the limit")
		}
		for _, c := range p.Groups {
			seen++
			if len(c.Messages) != 10 {
				t.Errorf("%s split across parts", c.Name)
			}
			if len(p.Links) == 0 {
				t.Errorf("links should travel with their chat")
			}
		}
	}
	if seen != 6 {
		t.Errorf("saw %d chats, want 6", seen)
	}

	huge := bigBundle(1, 200)
	parts = Split(huge, 3000)
	if len(parts) != 1 {
		t.Fatalf("one chat should stay one part, got %d", len(parts))
	}
	c := parts[0].Groups[0]
	if c.Truncated == 0 || len(c.Messages)+c.Truncated != 200 || size(parts[0]) > 3000 {
		t.Errorf("huge chat: kept %d, left out %d, size %d", len(c.Messages), c.Truncated, size(parts[0]))
	}
}

func TestSplitKeepsCommunitiesTogether(t *testing.T) {
	b := bigBundle(0, 0)
	for i := 0; i < 2; i++ {
		cm := collect.Community{Name: fmt.Sprintf("Community %d", i)}
		for j := 0; j < 3; j++ {
			cm.Groups = append(cm.Groups, collect.Chat{Name: fmt.Sprintf("C%d group %d", i, j), Messages: []collect.Message{{Text: strings.Repeat("x", 300)}}})
		}
		b.Communities = append(b.Communities, cm)
	}
	parts := Split(b, size(b)/2+200)
	n := 0
	for _, p := range parts {
		for _, cm := range p.Communities {
			n += len(cm.Groups)
			for _, g := range cm.Groups {
				if !strings.HasPrefix(g.Name, "C"+cm.Name[len(cm.Name)-1:]) {
					t.Errorf("%s filed under %s", g.Name, cm.Name)
				}
			}
		}
	}
	if n != 6 {
		t.Errorf("saw %d community groups, want 6", n)
	}
}

func TestWriteStripsFencesAndSkipsEmptyDays(t *testing.T) {
	c := ClaudeCode{Exec: func(_ context.Context, stdin []byte, _ string, _ ...string) ([]byte, error) {
		if !strings.Contains(string(stdin), `"total_messages":1`) {
			t.Errorf("bundle not on stdin: %s", stdin)
		}
		return []byte("```markdown\n# WhatsApp brief\n```\n"), nil
	}}
	md, err := Writer{Model: c}.Write(context.Background(), collect.Bundle{TotalMessages: 1, WindowEnd: "2026-12-02T06:00:00Z"})
	if err != nil || md != "# WhatsApp brief\n" {
		t.Errorf("md = %q, err = %v", md, err)
	}
	empty, _ := Writer{}.Write(context.Background(), collect.Bundle{WindowEnd: "2026-12-02T06:00:00Z"})
	if !strings.Contains(empty, "No new messages") {
		t.Errorf("empty brief = %q", empty)
	}
}
