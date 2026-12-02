// Package deliver sends a finished brief to each format the user chose.
package deliver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/agentic-incubator/willy/internal/config"
	"github.com/agentic-incubator/willy/internal/render"
)

// Result says where one delivery went.
type Result struct {
	Format string
	Where  string
	Err    error
}

// Brief is one finished brief.
type Brief struct {
	Markdown string
	Date     time.Time // the window's end
	Stats    map[string]int
}

// All delivers to every configured format and keeps going past a failure.
func All(ctx context.Context, c config.Config, b Brief) []Result {
	var results []Result
	for _, f := range c.Brief.Formats {
		where, err := One(ctx, c, f, b)
		results = append(results, Result{Format: f, Where: where, Err: err})
	}
	return results
}

// One delivers to a single format.
func One(ctx context.Context, c config.Config, format string, b Brief) (string, error) {
	name := b.Date.Format("2006-01-02")
	switch format {
	case config.FormatMarkdown:
		return writeFile(filepath.Join(config.Expand(c.Brief.OutputDir), name+".md"), b.Markdown)
	case config.FormatHTML:
		page, err := render.Page(b.Markdown)
		if err != nil {
			return "", err
		}
		return writeFile(filepath.Join(config.Expand(c.Brief.OutputDir), name+".html"), page)
	case config.FormatObsidian:
		if c.Obsidian.Vault == "" {
			return "", fmt.Errorf("obsidian.vault is not set")
		}
		return writeFile(filepath.Join(config.Expand(c.Obsidian.Vault), c.Obsidian.Folder, name+".md"), obsidianNote(b))
	case config.FormatEmail:
		return sendEmail(ctx, c.Email, b)
	case config.FormatNotion:
		return sendNotion(ctx, c.Notion, b)
	default:
		return "", fmt.Errorf("unknown format %q", format)
	}
}

func writeFile(path, content string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return "", err
	}
	return path, os.Rename(tmp, path)
}

func obsidianNote(b Brief) string {
	var fm strings.Builder
	fm.WriteString("---\n")
	fm.WriteString("date: " + b.Date.Format("2006-01-02") + "\n")
	fm.WriteString("tags: [whatsapp, daily-brief]\n")
	for _, k := range []string{"messages", "chats"} {
		if v, ok := b.Stats[k]; ok {
			fmt.Fprintf(&fm, "%s: %d\n", k, v)
		}
	}
	fm.WriteString("source: willy\n---\n\n")
	return fm.String() + b.Markdown
}
