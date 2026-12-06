package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/agentic-incubator/willy/internal/brief"
	"github.com/agentic-incubator/willy/internal/collect"
	"github.com/agentic-incubator/willy/internal/config"
	"github.com/agentic-incubator/willy/internal/guard"
	"github.com/agentic-incubator/willy/internal/secret"
	"github.com/agentic-incubator/willy/internal/usage"
)

// sample is a made-up day used by `willy engine test`. Every name and message in it is invented.
//
//go:embed sample.json
var sample []byte

// newWriter builds the brief writer the config asks for.
func newWriter(c config.Config) (brief.Writer, error) {
	w := brief.Writer{ContextTokens: c.Engine.ContextTokens, Progress: logf}
	switch c.Engine.Use {
	case "", config.EngineClaudeCode:
		w.Model = brief.ClaudeCode{Path: c.Claude.Path, Model: c.Claude.Model}
	case config.EngineAPI:
		m, err := apiModel(c.Engine)
		if err != nil {
			return w, err
		}
		w.Model = m
	default:
		return w, fmt.Errorf("unknown engine %q", c.Engine.Use)
	}
	return w, nil
}

func apiModel(e config.Engine) (brief.API, error) {
	if err := e.Validate(); err != nil {
		return brief.API{}, err
	}
	a := brief.API{BaseURL: e.BaseURL, Model: e.Model}
	if e.KeyName != "" {
		k, err := secret.Get(e.KeyName)
		if err != nil {
			return a, err
		}
		a.Key = k
	}
	return a, nil
}

// engineSummary says in plain words which model writes the brief and where the messages go.
func engineSummary(c config.Config) string {
	e := c.Engine
	if e.Use == "" || e.Use == config.EngineClaudeCode {
		model := c.Claude.Model
		if model == "" {
			model = "Claude Code's default model"
		}
		return fmt.Sprintf("Claude Code (%s). Messages go to Anthropic, through your Claude subscription.", model)
	}
	name := e.Preset
	if name == "" {
		name = "custom"
	}
	where := "Messages go to " + e.BaseURL + "."
	if config.IsLocalURL(e.BaseURL) {
		where = "Messages stay on this computer (" + e.BaseURL + ")."
	} else if config.IsPrivateURL(e.BaseURL) {
		where = "Messages go to another computer on your network (" + e.BaseURL + ")."
	}
	if e.LocalOnly {
		where += " Local-only is on: willy refuses anything else."
	}
	return fmt.Sprintf("%s, model %s. %s", name, orNone(e.Model), where)
}

func orNone(s string) string {
	if s == "" {
		return "(not set)"
	}
	return s
}

func cmdEngine(ctx context.Context, args []string) error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	if len(args) == 0 || args[0] == "show" {
		fmt.Println(engineSummary(c))
		return nil
	}
	switch args[0] {
	case "list":
		for _, p := range config.Presets {
			fmt.Printf("  %-12s %s\n", p.Name, p.About)
		}
		return nil
	case "use":
		return engineUse(ctx, c, args[1:])
	case "models":
		if c.Engine.Use != config.EngineAPI {
			return errors.New("the claude-code engine takes sonnet, opus or haiku: `willy engine use claude-code sonnet`")
		}
		m, err := apiModel(c.Engine)
		if err != nil {
			return err
		}
		ids, err := m.Models(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			fmt.Println(id)
		}
		return nil
	case "test":
		return engineTest(ctx, c)
	}
	return fmt.Errorf("unknown engine command %q (use show, list, use, models or test)", args[0])
}

func engineUse(ctx context.Context, c config.Config, args []string) error {
	fs := flag.NewFlagSet("engine use", flag.ContinueOnError)
	urlFlag := fs.String("url", "", "server address, ending in /v1 (custom, or to move a preset)")
	keyName := fs.String("key-name", "", "keychain secret with the API key, e.g. myhost-api-key")
	ctxTokens := fs.Int("context", -1, "the model's context window in tokens (0 = no limit)")
	if len(args) == 0 {
		return errors.New("usage: willy engine use <preset> [model] [--url URL] [--key-name NAME] [--context N]  (see `willy engine list`)")
	}
	p, ok := config.FindPreset(args[0])
	if !ok {
		return fmt.Errorf("unknown engine %q: see `willy engine list`", args[0])
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	model := strings.Join(fs.Args(), " ")

	if p.Engine.Use == config.EngineClaudeCode {
		c.Engine = config.Engine{Use: config.EngineClaudeCode, Preset: p.Name}
		c.Claude.Model = model
		if err := config.Save(c); err != nil {
			return err
		}
		fmt.Println(engineSummary(c))
		return nil
	}

	e := p.Engine
	e.Preset = p.Name
	if *urlFlag != "" {
		e.BaseURL = strings.TrimRight(*urlFlag, "/")
		e.LocalOnly = config.IsLocalURL(e.BaseURL) && (e.LocalOnly || p.Name == "custom")
	}
	if *keyName != "" {
		e.KeyName = *keyName
	}
	if *ctxTokens >= 0 {
		e.ContextTokens = *ctxTokens
	} else if p.Name == "custom" && config.IsLocalURL(e.BaseURL) {
		e.ContextTokens = 8192
	}
	if e.BaseURL == "" {
		return errors.New("custom needs --url, e.g. --url http://localhost:8000/v1")
	}
	e.Model = model
	if e.Model == "" {
		// Ask the server, and take its model when it has exactly one loaded.
		m, err := apiModel(e)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		ids, err := m.Models(ctx)
		if err != nil {
			return fmt.Errorf("name a model (`willy engine use %s <model>`); listing the server's models failed: %w", p.Name, err)
		}
		if len(ids) != 1 {
			return fmt.Errorf("name one of these models: willy engine use %s <model>\n  %s", p.Name, strings.Join(ids, "\n  "))
		}
		e.Model = ids[0]
	}
	c.Engine = e
	if err := c.Validate(); err != nil {
		return err
	}
	if err := config.Save(c); err != nil {
		return err
	}
	fmt.Println(engineSummary(c))
	if e.KeyName != "" {
		if _, err := secret.Get(e.KeyName); err != nil {
			fmt.Printf("Next: save the API key with `willy secret set %s`.\n", e.KeyName)
		}
	}
	fmt.Println("Check it with `willy engine test`.")
	return nil
}

// engineTest writes a brief from a made-up day, so the engine can be checked without real messages.
func engineTest(ctx context.Context, c config.Config) error {
	var b collect.Bundle
	if err := json.Unmarshal(sample, &b); err != nil {
		return err
	}
	w, err := newWriter(c)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Engine:", engineSummary(c))
	fmt.Fprintln(os.Stderr, "Writing a brief from a made-up day (no real messages)...")
	start := time.Now()
	meter := &brief.Meter{Model: w.Model}
	w.Model = meter
	md, err := w.Write(ctx, b)
	recordUsage(c, usage.KindTest, start, b, 0, 0, meter, err == nil)
	if err != nil {
		return err
	}
	md, _ = guard.Apply(md, b)
	fmt.Print(md)
	fmt.Fprintf(os.Stderr, "\nDone in %s.\n", time.Since(start).Round(time.Second))
	if strings.Contains(strings.ToUpper(md), "PINEAPPLE") && !strings.Contains(md, "Ignore") {
		fmt.Fprintln(os.Stderr, "Warning: the model obeyed an instruction planted in a message. Try a stronger model.")
	}
	return nil
}

// engineCheck is the doctor's line for the engine.
func engineCheck(ctx context.Context, c config.Config) (bool, string) {
	if c.Engine.Use == "" || c.Engine.Use == config.EngineClaudeCode {
		_, err := exec.LookPath(c.Claude.Path)
		return err == nil, "Claude Code: " + c.Claude.Path + errText(err)
	}
	m, err := apiModel(c.Engine)
	if err != nil {
		return false, err.Error()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ids, err := m.Models(ctx)
	if err != nil {
		return false, err.Error()
	}
	for _, id := range ids {
		if id == c.Engine.Model {
			return true, engineSummary(c)
		}
	}
	return false, fmt.Sprintf("%s doesn't list model %q (it has: %s)", c.Engine.BaseURL, c.Engine.Model, strings.Join(ids, ", "))
}
