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
	Claude   Claude   `toml:"claude"`
	Email    Email    `toml:"email"`
	Obsidian Obsidian `toml:"obsidian"`
	Notion   Notion   `toml:"notion"`
}

type Brief struct {
	Time        string   `toml:"time"`         // "06:00", local time of the machine
	WindowHours int      `toml:"window_hours"` // how far back each brief looks
	Formats     []string `toml:"formats"`
	OutputDir   string   `toml:"output_dir"` // Markdown and HTML files land here
	MyNames     []string `toml:"my_names"`   // names people call you, to spot questions aimed at you
	MaxPerChat  int      `toml:"max_messages_per_chat"`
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
		Claude: Claude{Path: "claude"},
		Email:  Email{SMTPPort: 587},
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
	for _, f := range c.Brief.Formats {
		if !contains(AllFormats, f) {
			return fmt.Errorf("unknown format %q (use one of %s)", f, strings.Join(AllFormats, ", "))
		}
	}
	return nil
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
