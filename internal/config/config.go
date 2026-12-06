// Package config loads and saves willy's settings file (TOML).
//
// Location: $XDG_CONFIG_HOME/willy/config.toml, else ~/.config/willy/config.toml on macOS and Linux,
// and %APPDATA%\willy\config.toml on Windows. WILLY_CONFIG overrides it. Secrets never live here:
// they go to the OS keychain (see package secret).
package config

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Formats willy can deliver a brief in.
const (
	FormatMarkdown = "markdown"
	FormatHTML     = "html"
	FormatEmail    = "email"
	FormatObsidian = "obsidian"
	FormatNotion   = "notion"
)

// AllFormats lists every supported delivery format.
var AllFormats = []string{FormatMarkdown, FormatHTML, FormatEmail, FormatObsidian, FormatNotion}

type Config struct {
	Brief    Brief    `toml:"brief"`
	Wacli    Wacli    `toml:"wacli"`
	Voice    Voice    `toml:"voice"`
	Engine   Engine   `toml:"engine"`
	Claude   Claude   `toml:"claude"`
	Email    Email    `toml:"email"`
	Obsidian Obsidian `toml:"obsidian"`
	Notion   Notion   `toml:"notion"`
	Usage    Usage    `toml:"usage"`
}

// Usage controls the local log of tokens used (see `willy usage`).
type Usage struct {
	Track bool `toml:"track"` // keep a log of tokens, messages and timings per run; numbers only, never message text
}

type Brief struct {
	Time        string   `toml:"time"`         // "06:00", local time of the machine
	WindowHours int      `toml:"window_hours"` // how far back each brief looks
	Formats     []string `toml:"formats"`
	OutputDir   string   `toml:"output_dir"` // Markdown and HTML files land here
	MyNames     []string `toml:"my_names"`   // names people call you, to spot questions aimed at you
	MaxPerChat  int      `toml:"max_messages_per_chat"`
	// IncludeChats limits the brief to chats with these names ("*" matches any text); empty means all chats.
	IncludeChats []string `toml:"include_chats"`
	// ExcludeChats leaves these chats out of the brief entirely. It wins over IncludeChats.
	ExcludeChats []string `toml:"exclude_chats"`
	SkipArchived bool     `toml:"skip_archived"` // leave out chats archived in WhatsApp
	SkipMuted    bool     `toml:"skip_muted"`    // leave out chats that are muted right now
}

type Wacli struct {
	Path      string `toml:"path"`
	Store     string `toml:"store"` // empty = wacli's default
	MaxDBSize string `toml:"max_db_size"`
}

type Voice struct {
	Enabled  bool   `toml:"enabled"`
	Download bool   `toml:"download"` // fetch voice-note audio through wacli when it isn't on disk yet
	FFmpeg   string `toml:"ffmpeg"`
	Whisper  string `toml:"whisper"`
	Model    string `toml:"model"`
	Language string `toml:"language"`
}

// Engines that can write the brief.
const (
	EngineClaudeCode = "claude-code" // Claude Code on the user's Claude subscription
	EngineAPI        = "api"         // a chat-completions endpoint: a local server or a cloud provider
)

// Engine says which model writes the brief. Whatever the engine, the model gets no tools.
type Engine struct {
	Use           string `toml:"use"`            // claude-code (default) or api
	Preset        string `toml:"preset"`         // which preset filled the rest, for display: ollama, xai, ...
	BaseURL       string `toml:"base_url"`       // api: e.g. http://localhost:11434/v1
	Model         string `toml:"model"`          // api: the model name the server knows
	KeyName       string `toml:"key_name"`       // api: keychain secret holding the API key; empty for none
	LocalOnly     bool   `toml:"local_only"`     // refuse any base_url that isn't on this computer
	ContextTokens int    `toml:"context_tokens"` // the model's context window; 0 = big enough for any day
}

// Preset is a known engine: a name, what it is, and the settings it fills in.
type Preset struct {
	Name   string
	About  string
	Engine Engine
}

// Presets are the engines `willy engine use` knows by name. Any other OpenAI-compatible server works with
// `willy engine use custom --url ...`.
var Presets = []Preset{
	{"claude-code", "Claude Code on your Claude subscription (the default)", Engine{Use: EngineClaudeCode}},
	{"lmstudio", "LM Studio on this computer", Engine{Use: EngineAPI, BaseURL: "http://localhost:1234/v1", LocalOnly: true, ContextTokens: 8192}},
	{"ollama", "Ollama on this computer", Engine{Use: EngineAPI, BaseURL: "http://localhost:11434/v1", LocalOnly: true, ContextTokens: 8192}},
	{"llamacpp", "llama.cpp's llama-server on this computer", Engine{Use: EngineAPI, BaseURL: "http://localhost:8080/v1", LocalOnly: true, ContextTokens: 8192}},
	{"openai", "OpenAI's API (GPT models), with your API key", Engine{Use: EngineAPI, BaseURL: "https://api.openai.com/v1", KeyName: "openai-api-key"}},
	{"xai", "xAI's API (Grok models), with your API key", Engine{Use: EngineAPI, BaseURL: "https://api.x.ai/v1", KeyName: "xai-api-key"}},
	{"gemini", "Google's Gemini API, with your API key", Engine{Use: EngineAPI, BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", KeyName: "gemini-api-key"}},
	{"anthropic", "Anthropic's API (Claude models billed per use), with your API key", Engine{Use: EngineAPI, BaseURL: "https://api.anthropic.com/v1", KeyName: "anthropic-api-key"}},
	{"openrouter", "OpenRouter (many providers and open models, such as Hermes), with your API key", Engine{Use: EngineAPI, BaseURL: "https://openrouter.ai/api/v1", KeyName: "openrouter-api-key"}},
	{"custom", "Any other OpenAI-compatible server: give --url (and --key-name if it needs a key)", Engine{Use: EngineAPI}},
}

// FindPreset returns the preset with that name.
func FindPreset(name string) (Preset, bool) {
	for _, p := range Presets {
		if p.Name == name {
			return p, true
		}
	}
	return Preset{}, false
}

type Claude struct {
	Path  string `toml:"path"`
	Model string `toml:"model"`
}

type Email struct {
	To       string `toml:"to"`
	From     string `toml:"from"`
	SMTPHost string `toml:"smtp_host"`
	SMTPPort int    `toml:"smtp_port"`
	Username string `toml:"username"`
}

type Obsidian struct {
	Vault  string `toml:"vault"`
	Folder string `toml:"folder"`
}

type Notion struct {
	ParentPage string `toml:"parent_page"` // page ID or URL
}

// Default returns the settings a fresh install starts with.
func Default() Config {
	return Config{
		Brief: Brief{
			Time:        "06:00",
			WindowHours: 24,
			Formats:     []string{FormatMarkdown},
			OutputDir:   filepath.Join("~", "Documents", "willy"),
			MaxPerChat:  300,
		},
		Wacli:  Wacli{Path: "wacli", MaxDBSize: "4GB"},
		Voice:  Voice{Enabled: true, Download: true, FFmpeg: "ffmpeg", Whisper: "whisper-cli", Model: filepath.Join("~", ".local", "share", "willy", "models", "ggml-base.bin"), Language: "auto"},
		Engine: Engine{Use: EngineClaudeCode, Preset: "claude-code"},
		Claude: Claude{Path: "claude"},
		Email:  Email{SMTPPort: 587},
		Usage:  Usage{Track: true},
		Obsidian: Obsidian{
			Folder: "Daily Briefs",
		},
	}
}

// Path returns the config file's location.
func Path() (string, error) {
	if p := os.Getenv("WILLY_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.toml"), nil
}

// Dir returns willy's config directory.
func Dir() (string, error) {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "willy"), nil
	}
	if runtime.GOOS == "windows" {
		if a := os.Getenv("APPDATA"); a != "" {
			return filepath.Join(a, "willy"), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "willy"), nil
}

// Load reads the config file, filling anything missing with defaults. A missing file is not an error.
func Load() (Config, error) {
	p, err := Path()
	if err != nil {
		return Config{}, err
	}
	return LoadFile(p)
}

// LoadFile reads a specific config file.
func LoadFile(p string) (Config, error) {
	c := Default()
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if _, err := toml.Decode(string(b), &c); err != nil {
		return c, fmt.Errorf("reading %s: %w", p, err)
	}
	return c, c.Validate()
}

// Save writes the config file with owner-only permissions.
func Save(c Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("# willy settings. Change with `willy config set <key> <value>`, or edit by hand.\n# Secrets are not stored here: see `willy secret`.\n\n")
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return err
	}
	return os.WriteFile(p, buf.Bytes(), 0o600)
}

// Validate checks values that would otherwise fail later at 6 AM.
func (c Config) Validate() error {
	if _, _, err := ParseClock(c.Brief.Time); err != nil {
		return err
	}
	if c.Brief.WindowHours < 1 || c.Brief.WindowHours > 24*7 {
		return fmt.Errorf("brief.window_hours must be between 1 and 168, got %d", c.Brief.WindowHours)
	}
	if err := c.Engine.Validate(); err != nil {
		return err
	}
	for _, f := range c.Brief.Formats {
		if !contains(AllFormats, f) {
			return fmt.Errorf("unknown format %q (use one of %s)", f, strings.Join(AllFormats, ", "))
		}
	}
	return nil
}

// Validate checks the engine settings, including the local-only promise.
func (e Engine) Validate() error {
	switch e.Use {
	case "", EngineClaudeCode:
		if e.LocalOnly {
			return errors.New("engine.local_only is on, but Claude Code sends the messages to Anthropic: pick a local engine (willy engine use ollama) or turn local_only off")
		}
		return nil
	case EngineAPI:
	default:
		return fmt.Errorf("engine.use must be %s or %s, got %q", EngineClaudeCode, EngineAPI, e.Use)
	}
	if e.BaseURL == "" {
		return errors.New("engine.base_url is empty: run `willy engine use <preset>`")
	}
	u, err := url.Parse(e.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("engine.base_url must be an http or https address, got %q", e.BaseURL)
	}
	if e.LocalOnly && !IsLocalURL(e.BaseURL) {
		return fmt.Errorf("engine.local_only is on, so the brief must be written on this computer, but engine.base_url is %s", e.BaseURL)
	}
	if u.Scheme == "http" && !IsPrivateURL(e.BaseURL) {
		return fmt.Errorf("engine.base_url %s would send your messages over the internet unencrypted: use https", e.BaseURL)
	}
	if e.ContextTokens < 0 {
		return errors.New("engine.context_tokens can't be negative")
	}
	return nil
}

// IsLocalURL reports whether a URL points at this computer (localhost or a loopback address).
func IsLocalURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := u.Hostname()
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// IsPrivateURL reports whether a URL points at this computer or a private network address (another machine
// at home). Plain http is accepted only for these.
func IsPrivateURL(raw string) bool {
	if IsLocalURL(raw) {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if strings.HasSuffix(h, ".local") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

// ParseClock parses "HH:MM" (24-hour).
func ParseClock(s string) (hour, minute int, err error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, 0, fmt.Errorf("brief.time must look like 06:00, got %q", s)
	}
	return t.Hour(), t.Minute(), nil
}

// Expand turns a leading ~ into the home directory.
func Expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

// Set changes one setting by its dotted key, as `willy config set` does.
func (c *Config) Set(key, value string) error {
	list := func() []string {
		var out []string
		for _, v := range strings.Split(value, ",") {
			if v = strings.TrimSpace(v); v != "" {
				out = append(out, v)
			}
		}
		return out
	}
	num := func() (int, error) { return strconv.Atoi(strings.TrimSpace(value)) }
	boolean := func() (bool, error) { return strconv.ParseBool(strings.TrimSpace(value)) }
	var err error
	switch key {
	case "brief.time":
		c.Brief.Time = value
	case "brief.window_hours":
		c.Brief.WindowHours, err = num()
	case "brief.formats":
		c.Brief.Formats = list()
	case "brief.output_dir":
		c.Brief.OutputDir = value
	case "brief.my_names":
		c.Brief.MyNames = list()
	case "brief.max_messages_per_chat":
		c.Brief.MaxPerChat, err = num()
	case "brief.include_chats":
		c.Brief.IncludeChats = list()
	case "brief.exclude_chats":
		c.Brief.ExcludeChats = list()
	case "brief.skip_archived":
		c.Brief.SkipArchived, err = boolean()
	case "brief.skip_muted":
		c.Brief.SkipMuted, err = boolean()
	case "usage.track":
		c.Usage.Track, err = boolean()
	case "wacli.path":
		c.Wacli.Path = value
	case "wacli.store":
		c.Wacli.Store = value
	case "wacli.max_db_size":
		c.Wacli.MaxDBSize = value
	case "voice.enabled":
		c.Voice.Enabled, err = boolean()
	case "voice.download":
		c.Voice.Download, err = boolean()
	case "voice.ffmpeg":
		c.Voice.FFmpeg = value
	case "voice.whisper":
		c.Voice.Whisper = value
	case "voice.model":
		c.Voice.Model = value
	case "voice.language":
		c.Voice.Language = value
	case "engine.use":
		c.Engine.Use = value
	case "engine.preset":
		c.Engine.Preset = value
	case "engine.base_url":
		c.Engine.BaseURL = strings.TrimRight(strings.TrimSpace(value), "/")
	case "engine.model":
		c.Engine.Model = value
	case "engine.key_name":
		c.Engine.KeyName = value
	case "engine.local_only":
		c.Engine.LocalOnly, err = boolean()
	case "engine.context_tokens":
		c.Engine.ContextTokens, err = num()
	case "claude.path":
		c.Claude.Path = value
	case "claude.model":
		c.Claude.Model = value
	case "email.to":
		c.Email.To = value
	case "email.from":
		c.Email.From = value
	case "email.smtp_host":
		c.Email.SMTPHost = value
	case "email.smtp_port":
		c.Email.SMTPPort, err = num()
	case "email.username":
		c.Email.Username = value
	case "obsidian.vault":
		c.Obsidian.Vault = value
	case "obsidian.folder":
		c.Obsidian.Folder = value
	case "notion.parent_page":
		c.Notion.ParentPage = value
	default:
		return fmt.Errorf("unknown setting %q", key)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	return c.Validate()
}

// EmailPresets fills SMTP details for common providers.
var EmailPresets = map[string]Email{
	"gmail":    {SMTPHost: "smtp.gmail.com", SMTPPort: 587},
	"icloud":   {SMTPHost: "smtp.mail.me.com", SMTPPort: 587},
	"outlook":  {SMTPHost: "smtp.office365.com", SMTPPort: 587},
	"fastmail": {SMTPHost: "smtp.fastmail.com", SMTPPort: 587},
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
