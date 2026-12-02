package deliver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agentic-incubator/willy/internal/config"
)

const md = "# WhatsApp brief, Wednesday 2 December\n\n## Needs you\n\n- **Jo** in *Book Swap*: bring [the list](https://example.com/l).\n"

func testBrief() Brief {
	return Brief{Markdown: md, Date: time.Date(2026, 12, 2, 6, 0, 0, 0, time.UTC), Stats: map[string]int{"messages": 3, "chats": 2}}
}

func TestFilesAndObsidian(t *testing.T) {
	dir := t.TempDir()
	c := config.Default()
	c.Brief.OutputDir = dir
	c.Brief.Formats = []string{"markdown", "html", "obsidian"}
	c.Obsidian.Vault = filepath.Join(dir, "vault")
	for _, r := range All(context.Background(), c, testBrief()) {
		if r.Err != nil {
			t.Fatalf("%s: %v", r.Format, r.Err)
		}
	}
	for _, p := range []string{"2026-12-02.md", "2026-12-02.html", "vault/Daily Briefs/2026-12-02.md"} {
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil {
			t.Fatal(err)
		}
		if p == "vault/Daily Briefs/2026-12-02.md" && !strings.HasPrefix(string(b), "---\ndate: 2026-12-02\n") {
			t.Errorf("obsidian frontmatter missing:\n%s", b)
		}
	}
}

func TestEmailMessage(t *testing.T) {
	msg, err := buildEmail("me@example.com", "me@example.com", testBrief())
	if err != nil {
		t.Fatal(err)
	}
	s := string(msg)
	for _, want := range []string{"Subject: WhatsApp brief, Wednesday 2 December", "multipart/alternative", "text/plain", "text/html"} {
		if !strings.Contains(s, want) {
			t.Errorf("email missing %q", want)
		}
	}
}

func TestNotion(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" || r.URL.Path != "/pages" {
			http.Error(w, `{"message":"bad"}`, 400)
			return
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = w.Write([]byte(`{"id":"p1","url":"https://notion.so/p1"}`))
	}))
	defer srv.Close()
	NotionAPI = srv.URL
	t.Setenv("WILLY_NOTION_TOKEN", "tok")
	url, err := sendNotion(context.Background(), config.Notion{ParentPage: "https://www.notion.so/Briefs-0123456789abcdef0123456789abcdef"}, testBrief())
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://notion.so/p1" {
		t.Errorf("url = %q", url)
	}
	parent := got["parent"].(map[string]any)["page_id"]
	if parent != "0123456789abcdef0123456789abcdef" {
		t.Errorf("parent = %v", parent)
	}
	children := got["children"].([]any)
	if len(children) != 2 {
		t.Errorf("children = %d, want 2 (h2 + bullet)", len(children))
	}
}
