package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

// Every name, number and chat in these tests is made up.

// The log must never hold what people said. This lists every field a record may have: adding one means
// changing this test on purpose, which is the moment to ask whether it could carry message content.
func TestRecordHoldsNoMessageContent(t *testing.T) {
	full := Record{
		Time: time.Now(), Day: "2026-12-06", Kind: KindBrief, OK: true, Engine: "ollama", Billing: Local, Model: "m",
		Messages: 1, Chats: 1, LeftOut: 1, VoiceNotes: 1, BundleBytes: 1, Calls: 1, Seconds: 1,
		InputTokens: 1, OutputTokens: 1, CacheReadTokens: 1, CacheWriteTokens: 1, Estimated: true, CostUSD: 1,
	}
	b, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{
		"time": true, "day": true, "kind": true, "ok": true, "engine": true, "billing": true, "model": true,
		"messages": true, "chats": true, "chats_left_out": true, "voice_notes": true, "bundle_bytes": true,
		"calls": true, "seconds": true, "input_tokens": true, "output_tokens": true, "cache_read_tokens": true,
		"cache_write_tokens": true, "estimated": true, "cost_usd": true,
	}
	for k, v := range got {
		if !allowed[k] {
			t.Errorf("record has a field %q that the privacy check doesn't know: could it hold message content?", k)
		}
		// Text fields are short labels: a day, a kind, an engine, a model name.
		if s, ok := v.(string); ok && len(s) > 40 {
			t.Errorf("field %q holds %d characters of text", k, len(s))
		}
	}
	for k := range allowed {
		if _, ok := got[k]; !ok {
			t.Errorf("allowed field %q is no longer in the record: update the list", k)
		}
	}
}

func TestAppendAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "usage.jsonl")
	a := Record{Day: "2026-12-01", Kind: KindBrief, OK: true, InputTokens: 100, OutputTokens: 10}
	b := Record{Day: "2026-12-02", Kind: KindTest, OK: true, InputTokens: 5, CacheReadTokens: 7}
	for _, r := range []Record{a, b} {
		if err := Append(path, r); err != nil {
			t.Fatal(err)
		}
	}
	got, skipped, err := Load(path)
	if err != nil || skipped != 0 || len(got) != 2 {
		t.Fatalf("Load = %d records, %d skipped, %v", len(got), skipped, err)
	}
	if got[0].InputTokens != 100 || got[1].CacheReadTokens != 7 || got[1].TokensIn() != 12 {
		t.Errorf("records changed on the way: %+v", got)
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Errorf("log mode = %v, want 0600", st.Mode().Perm())
		}
	}
}

func TestLoadMissingFileIsEmpty(t *testing.T) {
	got, skipped, err := Load(filepath.Join(t.TempDir(), "nope.jsonl"))
	if err != nil || skipped != 0 || len(got) != 0 {
		t.Errorf("Load = %v, %d, %v", got, skipped, err)
	}
}

func TestLoadSkipsDamagedLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.jsonl")
	body := `{"day":"2026-12-01","kind":"brief","ok":true,"input_tokens":3}` + "\n" +
		"not json at all\n\n" +
		`{"day":"2026-12-02","kind":"brief","ok":true,"input_tokens":4}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	got, skipped, err := Load(path)
	if err != nil || len(got) != 2 || skipped != 1 {
		t.Errorf("Load = %d records, %d skipped, %v; want 2 and 1", len(got), skipped, err)
	}
}

func TestConcurrentAppendsStayWholeLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.jsonl")
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := Append(path, Record{Day: "2026-12-01", Kind: KindBrief, OK: true, Engine: "claude-code", InputTokens: 1}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	got, skipped, err := Load(path)
	if err != nil || len(got) != 30 || skipped != 0 {
		t.Errorf("Load = %d records, %d skipped, %v; want 30 and 0", len(got), skipped, err)
	}
}

func TestPathHonoursEnvironment(t *testing.T) {
	t.Setenv("WILLY_USAGE_FILE", "/somewhere/else.jsonl")
	if p, err := Path(); err != nil || p != "/somewhere/else.jsonl" {
		t.Errorf("Path = %q, %v", p, err)
	}
}

func TestTokens(t *testing.T) {
	var sum Tokens
	sum.Add(Tokens{Input: 10, Output: 2, CacheRead: 5, CacheWrite: 1, CostUSD: 0.5, Model: "a"})
	sum.Add(Tokens{Input: 1, Output: 1, Estimated: true})
	if sum.In() != 17 || sum.Output != 3 || !sum.Estimated || sum.Model != "a" || sum.CostUSD != 0.5 {
		t.Errorf("sum = %+v", sum)
	}
	e := Estimate(300, 30)
	if e.Input != 100 || e.Output != 10 || !e.Estimated {
		t.Errorf("Estimate = %+v", e)
	}
	var r Record
	r.SetTokens(Tokens{Input: 4, Output: 5, CacheRead: 6, CacheWrite: 7, Model: "x", Estimated: true})
	if r.TokensIn() != 17 || r.OutputTokens != 5 || r.Model != "x" || !r.Estimated {
		t.Errorf("SetTokens = %+v", r)
	}
}
