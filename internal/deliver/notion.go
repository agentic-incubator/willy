package deliver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/agentic-incubator/willy/internal/config"
	"github.com/agentic-incubator/willy/internal/render"
	"github.com/agentic-incubator/willy/internal/secret"
)

const notionVersion = "2022-06-28"

// NotionAPI is the Notion API base URL; tests point it at a local server.
var NotionAPI = "https://api.notion.com/v1"

var notionIDRE = regexp.MustCompile(`([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)

// sendNotion creates a page for the brief under the configured parent page.
func sendNotion(ctx context.Context, n config.Notion, b Brief) (string, error) {
	parent := notionIDRE.FindString(strings.ToLower(n.ParentPage))
	if parent == "" {
		return "", fmt.Errorf("notion.parent_page must be a Notion page link or ID")
	}
	token, err := secret.Get(secret.NotionToken)
	if err != nil {
		return "", err
	}
	blocks := NotionBlocks(b.Markdown)
	first := blocks
	if len(first) > 100 { // Notion takes at most 100 children per request
		first = first[:100]
	}
	body := map[string]any{
		"parent":     map[string]string{"page_id": parent},
		"properties": map[string]any{"title": map[string]any{"title": richText(render.Title(b.Markdown))}},
		"children":   first,
	}
	var created struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := notionCall(ctx, token, http.MethodPost, "/pages", body, &created); err != nil {
		return "", err
	}
	for i := 100; i < len(blocks); i += 100 {
		end := i + 100
		if end > len(blocks) {
			end = len(blocks)
		}
		if err := notionCall(ctx, token, http.MethodPatch, "/blocks/"+created.ID+"/children", map[string]any{"children": blocks[i:end]}, nil); err != nil {
			return created.URL, err
		}
	}
	return created.URL, nil
}

func notionCall(ctx context.Context, token, method, path string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, NotionAPI+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Notion-Version", notionVersion)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		var e struct{ Message string }
		_ = json.Unmarshal(data, &e)
		return fmt.Errorf("notion: %s: %s (is the page shared with your willy integration?)", resp.Status, e.Message)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// NotionBlocks converts the brief's Markdown to Notion blocks.
func NotionBlocks(md string) []map[string]any {
	var out []map[string]any
	for _, bl := range render.Parse(md) {
		t := map[string]string{"h1": "heading_1", "h2": "heading_2", "h3": "heading_3", "bullet": "bulleted_list_item", "number": "numbered_list_item", "para": "paragraph"}[bl.Kind]
		if bl.Kind == "h1" {
			continue // the page title already says it
		}
		out = append(out, map[string]any{"object": "block", "type": t, t: map[string]any{"rich_text": richText(bl.Text)}})
	}
	return out
}

var inlineRE = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)|\*\*([^*]+)\*\*|\*([^*]+)\*`)

// richText converts inline Markdown (links, bold, italics) to Notion rich text, 2000 characters per run.
func richText(s string) []map[string]any {
	var runs []map[string]any
	add := func(text, link string, bold, italic bool) {
		for len(text) > 0 {
			chunk := text
			if len(chunk) > 1900 {
				chunk = chunk[:1900]
			}
			text = text[len(chunk):]
			t := map[string]any{"content": chunk}
			if link != "" {
				t["link"] = map[string]string{"url": link}
			}
			runs = append(runs, map[string]any{"type": "text", "text": t, "annotations": map[string]bool{"bold": bold, "italic": italic}})
		}
	}
	last := 0
	for _, m := range inlineRE.FindAllStringSubmatchIndex(s, -1) {
		add(s[last:m[0]], "", false, false)
		switch {
		case m[2] >= 0:
			add(s[m[2]:m[3]], s[m[4]:m[5]], false, false)
		case m[6] >= 0:
			add(s[m[6]:m[7]], "", true, false)
		case m[8] >= 0:
			add(s[m[8]:m[9]], "", false, true)
		}
		last = m[1]
	}
	add(s[last:], "", false, false)
	return runs
}
