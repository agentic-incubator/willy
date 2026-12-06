package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/agentic-incubator/willy/internal/brief"
	"github.com/agentic-incubator/willy/internal/collect"
	"github.com/agentic-incubator/willy/internal/config"
	"github.com/agentic-incubator/willy/internal/usage"
)

// billingOf says how the tokens of this engine are paid for.
func billingOf(e config.Engine) string {
	switch {
	case e.Use == "" || e.Use == config.EngineClaudeCode:
		return usage.Subscription
	case config.IsLocalURL(e.BaseURL):
		return usage.Local
	default:
		return usage.API
	}
}

// engineName is the short name shown in reports: claude-code, ollama, xai, custom, ...
func engineName(e config.Engine) string {
	switch {
	case e.Use == "" || e.Use == config.EngineClaudeCode:
		return "claude-code"
	case e.Preset != "":
		return e.Preset
	default:
		return "custom"
	}
}

// recordUsage logs what a run of the model used. It never fails the run: a log that can't be written is
// reported and skipped. day is the brief's date; leftOut is how many chats the filters skipped.
func recordUsage(c config.Config, kind string, day time.Time, b collect.Bundle, voiceNotes, leftOut int, m *brief.Meter, ok bool) {
	tok, calls, took := m.Totals()
	if calls > 0 {
		est := ""
		if tok.Estimated {
			est = " (estimated: the engine didn't report them)"
		}
		logf("used %s tokens in and %s out%s", usage.Comma(tok.In()), usage.Comma(tok.Output), est)
	}
	if !c.Usage.Track {
		return
	}
	payload, _ := json.Marshal(b)
	rec := usage.Record{
		Time: time.Now(), Day: day.Format("2006-01-02"), Kind: kind, OK: ok,
		Engine: engineName(c.Engine), Billing: billingOf(c.Engine), Model: modelOf(c),
		Messages: b.TotalMessages, Chats: b.ActiveChats, LeftOut: leftOut, VoiceNotes: voiceNotes, BundleBytes: len(payload),
		Calls: calls, Seconds: took.Seconds(),
	}
	rec.SetTokens(tok)
	path, err := usage.Path()
	if err == nil {
		err = usage.Append(path, rec)
	}
	if err != nil {
		logf("usage: couldn't save the token count (%v). The brief is not affected.", err)
	}
}

// modelOf is the model name from settings, when settings choose one.
func modelOf(c config.Config) string {
	if c.Engine.Use == config.EngineAPI {
		return c.Engine.Model
	}
	return c.Claude.Model
}

// cmdUsage prints the token report.
func cmdUsage(args []string) error {
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	by := fs.String("by", "", "list one row per day, week, month or year")
	last := fs.Int("last", 0, "with --by: how many of the newest rows to show (default 14 days, 12 weeks, 12 months, all years)")
	asJSON := fs.Bool("json", false, "print the numbers as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	path, err := usage.Path()
	if err != nil {
		return err
	}
	recs, skipped, err := usage.Load(path)
	if err != nil {
		return err
	}

	var rows []usage.Row
	first := "Period"
	if *by == "" {
		rows = usage.Summary(recs, time.Now())
	} else {
		p, ok := usage.ParsePeriod(*by)
		if !ok {
			return fmt.Errorf("--by must be day, week, month or year, got %q", *by)
		}
		n := *last
		if n == 0 {
			n = map[usage.Period]int{usage.Day: 14, usage.Week: 12, usage.Month: 12}[p]
		}
		rows = usage.Last(usage.Group(recs, p), n)
		first = strings.ToUpper((*by)[:1]) + (*by)[1:]
	}
	engines := usage.ByEngine(recs)

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{"rows": rows, "by_engine": engines, "unreadable_lines": skipped, "log": path})
	}
	if len(recs) == 0 {
		fmt.Println("Nothing recorded yet. Each brief adds a line here once it has been written: try `willy run --now`.")
		return nil
	}
	fmt.Print(usage.Table(first, rows))
	if *by == "" {
		fmt.Println("\nAll time, by engine")
		fmt.Print(usage.Table("Engine", engines))
	}
	fmt.Println()
	notes(recs, skipped, path)
	return nil
}

func notes(recs []usage.Record, skipped int, path string) {
	var sub, est, failed bool
	cost := false
	for _, r := range recs {
		sub = sub || r.Billing == usage.Subscription
		est = est || r.Estimated
		failed = failed || !r.OK
		cost = cost || r.CostUSD > 0
	}
	fmt.Println("Tokens in is everything the model read (cached or not); tokens out is what it wrote.")
	if sub && cost {
		fmt.Println("On a Claude subscription there is no per-token bill: tokens count toward your plan's limits, and")
		fmt.Println(`"At API prices" is what the same use would cost on the pay-per-token API.`)
	}
	if est {
		fmt.Println("~ means the figure includes estimates: some engines (often local ones) don't report their tokens.")
	}
	if failed {
		fmt.Println("Runs that failed part-way are not counted as briefs, but the tokens they used are.")
	}
	if skipped > 0 {
		fmt.Printf("%d unreadable line(s) in the log were skipped.\n", skipped)
	}
	fmt.Printf("The log holds numbers only, never messages: %s\nDelete it any time to start over, or stop it with `willy config set usage.track false`.\n", path)
}
