// Package usage keeps a small local log of what each brief cost in tokens, and adds it up per day, week,
// month, year and all time.
//
// The log is a file with one JSON line per run. A line holds only numbers and short labels (the day, the
// engine, the model name, counts, token counts): never a message, a chat name, a person's name or a brief.
// TestRecordHoldsNoMessageContent keeps it that way.
package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

// What a record is about.
const (
	KindBrief = "brief" // a brief written from real messages
	KindTest  = "test"  // `willy engine test`, written from a made-up day
)

// How the tokens are paid for.
const (
	Subscription = "subscription" // Claude Code on a Claude plan: counts toward the plan's limits, no per-token bill
	API          = "api"          // a cloud provider's API: billed per token by that provider
	Local        = "local"        // a model on this computer: free, but uses the computer
)

// BytesPerToken is the rough size of a token in the JSON willy sends. It is a cautious guess, used only
// when an engine doesn't say how many tokens it counted.
const BytesPerToken = 3

// Tokens is what one model call (or a sum of calls) used.
type Tokens struct {
	Input      int     // tokens read that were not cached
	Output     int     // tokens written
	CacheRead  int     // tokens read from the provider's cache
	CacheWrite int     // tokens written to the provider's cache
	CostUSD    float64 // what Claude Code says this is worth at API list prices; 0 when not reported
	Model      string  // the model that answered, when known
	Estimated  bool    // the engine didn't report these counts, so they are guesses
}

// In is every token the model read, cached or not.
func (t Tokens) In() int { return t.Input + t.CacheRead + t.CacheWrite }

// Add folds another call into t.
func (t *Tokens) Add(o Tokens) {
	t.Input += o.Input
	t.Output += o.Output
	t.CacheRead += o.CacheRead
	t.CacheWrite += o.CacheWrite
	t.CostUSD += o.CostUSD
	t.Estimated = t.Estimated || o.Estimated
	if o.Model != "" {
		t.Model = o.Model
	}
}

// Estimate guesses a call's tokens from the bytes that went in and came out.
func Estimate(inBytes, outBytes int) Tokens {
	return Tokens{Input: inBytes / BytesPerToken, Output: outBytes / BytesPerToken, Estimated: true}
}

// Record is one run of the model: one line in the log.
type Record struct {
	Time    time.Time `json:"time"`    // when the run finished
	Day     string    `json:"day"`     // the brief's date on this computer's clock, "2026-12-06"
	Kind    string    `json:"kind"`    // brief or test
	OK      bool      `json:"ok"`      // false when the run failed part-way (its tokens still count)
	Engine  string    `json:"engine"`  // claude-code, ollama, xai, custom, ...
	Billing string    `json:"billing"` // subscription, api or local
	Model   string    `json:"model,omitempty"`

	Messages    int `json:"messages"`
	Chats       int `json:"chats"`                    // chats with messages in the window
	LeftOut     int `json:"chats_left_out,omitempty"` // chats your include/exclude settings skipped
	VoiceNotes  int `json:"voice_notes,omitempty"`    // voice notes turned into text
	BundleBytes int `json:"bundle_bytes"`             // size of the day's messages, as sent to the model

	Calls   int     `json:"calls"`   // requests to the model: more than 1 when a big day is split
	Seconds float64 `json:"seconds"` // time spent waiting for the model

	InputTokens      int     `json:"input_tokens"`
	OutputTokens     int     `json:"output_tokens"`
	CacheReadTokens  int     `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int     `json:"cache_write_tokens,omitempty"`
	Estimated        bool    `json:"estimated,omitempty"`
	CostUSD          float64 `json:"cost_usd,omitempty"` // at API list prices; on a subscription, not what you paid
}

// SetTokens copies a call's token counts into the record.
func (r *Record) SetTokens(t Tokens) {
	r.InputTokens, r.OutputTokens = t.Input, t.Output
	r.CacheReadTokens, r.CacheWriteTokens = t.CacheRead, t.CacheWrite
	r.CostUSD, r.Estimated = t.CostUSD, t.Estimated
	if t.Model != "" {
		r.Model = t.Model
	}
}

// TokensIn is every token the model read for this run.
func (r Record) TokensIn() int { return r.InputTokens + r.CacheReadTokens + r.CacheWriteTokens }

// Path is where the log lives: WILLY_USAGE_FILE if set, else ~/.local/share/willy/usage.jsonl (next to
// the voice model, so removing willy's data folder removes it too).
func Path() (string, error) {
	if p := os.Getenv("WILLY_USAGE_FILE"); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "willy", "usage.jsonl"), nil
}

// Append adds one record to the log, creating it (readable by you alone) if needed.
func Append(path string, r Record) error {
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	// One write, so two runs finishing together can't interleave their lines.
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Load reads every record in the log. A missing file is an empty log. Lines that can't be read are
// skipped and counted, so one damaged line doesn't hide the rest.
func Load(path string) (records []Record, skipped int, err error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	rd := bufio.NewReader(f)
	for {
		line, rerr := rd.ReadBytes('\n')
		if len(line) > 0 {
			var r Record
			switch {
			case len(bytes.TrimSpace(line)) == 0:
			case json.Unmarshal(line, &r) != nil:
				skipped++
			default:
				records = append(records, r)
			}
		}
		if rerr == io.EOF {
			return records, skipped, nil
		}
		if rerr != nil {
			return records, skipped, rerr
		}
	}
}
