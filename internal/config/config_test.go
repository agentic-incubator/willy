package config

import (
	"os"
	"strings"
	"testing"
)

func TestPresetsAreValid(t *testing.T) {
	for _, p := range Presets {
		e := p.Engine
		if p.Name == "custom" {
			continue
		}
		if e.Use == EngineAPI {
			e.Model = "some-model"
		}
		if err := e.Validate(); err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
		if e.Use == EngineAPI && e.LocalOnly != IsLocalURL(e.BaseURL) {
			t.Errorf("%s: local presets, and only those, should be local-only", p.Name)
		}
		if e.Use == EngineAPI && !e.LocalOnly && e.KeyName == "" {
			t.Errorf("%s: cloud presets need a key name", p.Name)
		}
	}
}

func TestEngineValidate(t *testing.T) {
	cases := []struct {
		e    Engine
		want string // "" = valid
	}{
		{Engine{}, ""},
		{Engine{Use: EngineClaudeCode, LocalOnly: true}, "sends the messages to Anthropic"},
		{Engine{Use: "magic"}, "engine.use"},
		{Engine{Use: EngineAPI}, "base_url is empty"},
		{Engine{Use: EngineAPI, BaseURL: "localhost:11434"}, "http or https"},
		{Engine{Use: EngineAPI, BaseURL: "http://localhost:11434/v1", LocalOnly: true}, ""},
		{Engine{Use: EngineAPI, BaseURL: "http://127.0.0.1:1234/v1", LocalOnly: true}, ""},
		{Engine{Use: EngineAPI, BaseURL: "http://[::1]:8080/v1", LocalOnly: true}, ""},
		{Engine{Use: EngineAPI, BaseURL: "http://192.168.1.20:1234/v1", LocalOnly: true}, "must be written on this computer"},
		{Engine{Use: EngineAPI, BaseURL: "http://192.168.1.20:1234/v1"}, ""},
		{Engine{Use: EngineAPI, BaseURL: "http://studio.local:1234/v1"}, ""},
		{Engine{Use: EngineAPI, BaseURL: "http://api.example.com/v1"}, "unencrypted"},
		{Engine{Use: EngineAPI, BaseURL: "https://api.example.com/v1"}, ""},
		{Engine{Use: EngineAPI, BaseURL: "https://localhost.example.com/v1", LocalOnly: true}, "must be written on this computer"},
		{Engine{Use: EngineAPI, BaseURL: "https://api.example.com/v1", ContextTokens: -1}, "negative"},
	}
	for _, tc := range cases {
		err := tc.e.Validate()
		if (tc.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%+v: err = %v, want %q", tc.e, err, tc.want)
		}
	}
}

func TestEngineSettings(t *testing.T) {
	c := Default()
	if c.Engine.Use != EngineClaudeCode {
		t.Errorf("default engine = %q", c.Engine.Use)
	}
	for _, kv := range [][2]string{{"engine.use", "api"}, {"engine.base_url", "http://localhost:11434/v1/"}, {"engine.model", "qwen3:8b"}, {"engine.local_only", "true"}, {"engine.context_tokens", "16384"}} {
		if err := c.Set(kv[0], kv[1]); err != nil && kv[0] != "engine.use" {
			t.Fatalf("set %s: %v", kv[0], err)
		}
	}
	if c.Engine.BaseURL != "http://localhost:11434/v1" || c.Engine.ContextTokens != 16384 || !c.Engine.LocalOnly {
		t.Errorf("engine = %+v", c.Engine)
	}
	if err := c.Set("engine.base_url", "https://api.x.ai/v1"); err == nil {
		t.Errorf("local_only should refuse a cloud address")
	}
}

func TestChatFilterSettings(t *testing.T) {
	c := Default()
	for _, kv := range [][2]string{
		{"brief.exclude_chats", "*padel*, Old Reunion"},
		{"brief.include_chats", "Family"},
		{"brief.skip_archived", "true"},
		{"brief.skip_muted", "true"},
	} {
		if err := c.Set(kv[0], kv[1]); err != nil {
			t.Fatalf("%s: %v", kv[0], err)
		}
	}
	if got := c.Brief.ExcludeChats; len(got) != 2 || got[0] != "*padel*" || got[1] != "Old Reunion" {
		t.Errorf("exclude_chats = %q", got)
	}
	if len(c.Brief.IncludeChats) != 1 || !c.Brief.SkipArchived || !c.Brief.SkipMuted {
		t.Errorf("settings not applied: %+v", c.Brief)
	}
	if err := c.Set("brief.exclude_chats", ""); err != nil || len(c.Brief.ExcludeChats) != 0 {
		t.Errorf("an empty value should clear the list: %q, %v", c.Brief.ExcludeChats, err)
	}
	if err := c.Set("brief.skip_muted", "maybe"); err == nil {
		t.Error("a non-boolean should be refused")
	}
}

func TestChatFilterSettingsSurviveSaveAndLoad(t *testing.T) {
	t.Setenv("WILLY_CONFIG", t.TempDir()+"/config.toml")
	c := Default()
	c.Brief.ExcludeChats = []string{"Chess, Thursdays"} // a comma is fine when edited in the file
	c.Brief.SkipMuted = true
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Brief.ExcludeChats) != 1 || got.Brief.ExcludeChats[0] != "Chess, Thursdays" || !got.Brief.SkipMuted {
		t.Errorf("round trip lost the filter settings: %+v", got.Brief)
	}
}

func TestUsageTrackingIsOnByDefaultAndCanBeTurnedOff(t *testing.T) {
	c := Default()
	if !c.Usage.Track {
		t.Fatal("usage tracking should be on by default")
	}
	if err := c.Set("usage.track", "false"); err != nil || c.Usage.Track {
		t.Errorf("Set usage.track false: %v, track = %v", err, c.Usage.Track)
	}
	t.Setenv("WILLY_CONFIG", t.TempDir()+"/config.toml")
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || got.Usage.Track {
		t.Errorf("an off switch must survive save and load: %v, track = %v", err, got.Usage.Track)
	}
	// A settings file written before this feature has no [usage] section: tracking stays on.
	if err := os.WriteFile(os.Getenv("WILLY_CONFIG"), []byte("[brief]\ntime = \"07:00\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(); err != nil || !got.Usage.Track {
		t.Errorf("old settings file: %v, track = %v", err, got.Usage.Track)
	}
}
