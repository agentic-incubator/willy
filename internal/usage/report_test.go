package usage

import (
	"strings"
	"testing"
	"time"
)

func rec(day string, in, out int) Record {
	return Record{Day: day, Kind: KindBrief, OK: true, Engine: "claude-code", Billing: Subscription, Messages: 100, Chats: 10, Calls: 1, InputTokens: in, OutputTokens: out}
}

func TestGroupPeriods(t *testing.T) {
	recs := []Record{
		rec("2026-12-01", 100, 10),
		rec("2026-12-01", 50, 5), // a second run the same day
		rec("2026-12-02", 200, 20),
		rec("2026-11-30", 400, 40), // the Monday of the same ISO week as 2026-12-01
		rec("2025-06-15", 1000, 100),
		{Day: "garbage", Kind: KindBrief, OK: true, InputTokens: 999999},
	}
	cases := []struct {
		by   Period
		want map[string]int // label -> tokens in
	}{
		{Day, map[string]int{"2025-06-15": 1000, "2026-11-30": 400, "2026-12-01": 150, "2026-12-02": 200}},
		{Week, map[string]int{"2025-W24": 1000, "2026-W49": 750}},
		{Month, map[string]int{"2025-06": 1000, "2026-11": 400, "2026-12": 350}},
		{Year, map[string]int{"2025": 1000, "2026": 750}},
	}
	for _, c := range cases {
		rows := Group(recs, c.by)
		if len(rows) != len(c.want) {
			t.Errorf("%s: %d rows, want %d: %+v", c.by, len(rows), len(c.want), rows)
			continue
		}
		for i, r := range rows {
			if c.want[r.Label] != r.TokensIn {
				t.Errorf("%s %s: tokens in = %d, want %d", c.by, r.Label, r.TokensIn, c.want[r.Label])
			}
			if i > 0 && rows[i-1].Label >= r.Label {
				t.Errorf("%s: rows are not oldest first: %s then %s", c.by, rows[i-1].Label, r.Label)
			}
		}
	}
}

func TestISOWeekAcrossNewYear(t *testing.T) {
	// 2026 has 53 ISO weeks, so Thursday 31 December and Friday 1 January belong to the same week.
	rows := Group([]Record{rec("2026-12-31", 1, 1), rec("2027-01-01", 1, 1)}, Week)
	if len(rows) != 1 || rows[0].Label != "2026-W53" || rows[0].Briefs != 2 {
		t.Errorf("rows = %+v, want one row 2026-W53 with 2 briefs", rows)
	}
}

func TestSummaryIsRelativeToNow(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.Local) // a Thursday
	recs := []Record{
		rec("2026-12-03", 1, 1),     // today
		rec("2026-12-01", 10, 1),    // earlier this week
		rec("2026-11-30", 100, 1),   // Monday, still this week, but last month
		rec("2026-11-02", 1000, 1),  // last month
		rec("2025-12-03", 10000, 1), // last year
	}
	rows := Summary(recs, now)
	want := []struct {
		label string
		in    int
	}{{"Today", 1}, {"This week", 111}, {"This month", 11}, {"This year", 1111}, {"All time", 11111}}
	if len(rows) != len(want) {
		t.Fatalf("rows = %+v", rows)
	}
	for i, w := range want {
		if rows[i].Label != w.label || rows[i].TokensIn != w.in {
			t.Errorf("row %d = %s %d, want %s %d", i, rows[i].Label, rows[i].TokensIn, w.label, w.in)
		}
	}
}

func TestFailedRunsAndTestsCountTokensNotBriefs(t *testing.T) {
	failed := rec("2026-12-01", 500, 0)
	failed.OK = false
	test := rec("2026-12-01", 30, 3)
	test.Kind = KindTest
	row := Total([]Record{rec("2026-12-01", 100, 10), failed, test})
	if row.Briefs != 1 || row.FailedRuns != 1 {
		t.Errorf("briefs = %d, failed = %d; want 1 and 1", row.Briefs, row.FailedRuns)
	}
	if row.TokensIn != 630 || row.TokensOut != 13 {
		t.Errorf("tokens = %d in, %d out; want 630 and 13", row.TokensIn, row.TokensOut)
	}
	if row.Messages != 100 {
		t.Errorf("messages = %d: only the written brief should count them", row.Messages)
	}
}

func TestCacheTokensCountAsTokensIn(t *testing.T) {
	r := rec("2026-12-01", 2, 4)
	r.CacheReadTokens, r.CacheWriteTokens = 1000, 104
	row := Total([]Record{r})
	if row.TokensIn != 1106 || row.CacheReadTokens != 1000 || row.CacheWriteTokens != 104 {
		t.Errorf("row = %+v", row)
	}
}

func TestByEngineSeparatesHowTokensArePaidFor(t *testing.T) {
	local := rec("2026-12-01", 10, 1)
	local.Engine, local.Billing = "ollama", Local
	paid := rec("2026-12-01", 5000, 500)
	paid.Engine, paid.Billing = "xai", API
	rows := ByEngine([]Record{rec("2026-12-01", 100, 10), local, paid})
	var labels []string
	for _, r := range rows {
		labels = append(labels, r.Label)
	}
	want := "Paid API (xai)|Claude subscription (claude-code)|This computer (ollama)"
	if strings.Join(labels, "|") != want {
		t.Errorf("labels = %v, want biggest first: %s", labels, want)
	}
}

func TestTableMarksEstimatesAndShowsCostOnlyWhenKnown(t *testing.T) {
	plain := Table("Day", []Row{{Label: "2026-12-01", Briefs: 1, Messages: 412, TokensIn: 18204, TokensOut: 1310}})
	for _, want := range []string{"Day", "Briefs", "Tokens in", "18,204", "1,310", "412"} {
		if !strings.Contains(plain, want) {
			t.Errorf("table missing %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "API prices") || strings.Contains(plain, "~") {
		t.Errorf("no cost and no estimates, but the table shows them:\n%s", plain)
	}
	rich := Table("Day", []Row{{Label: "x", TokensIn: 1000, TokensOut: 10, Estimated: true, CostUSD: 0.0446}})
	if !strings.Contains(rich, "~1,000") || !strings.Contains(rich, "At API prices") || !strings.Contains(rich, "$0.04") {
		t.Errorf("table should mark estimates and show the cost:\n%s", rich)
	}
	lines := strings.Split(strings.TrimSpace(rich), "\n")
	if len(lines) != 2 || len(lines[0]) != len(lines[1]) {
		t.Errorf("columns don't line up:\n%s", rich)
	}
}

func TestComma(t *testing.T) {
	for in, want := range map[int]string{0: "0", 12: "12", 999: "999", 1000: "1,000", 18204: "18,204", 1234567: "1,234,567", -4321: "-4,321"} {
		if got := Comma(in); got != want {
			t.Errorf("Comma(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestParsePeriod(t *testing.T) {
	if p, ok := ParsePeriod(" Week "); !ok || p != Week {
		t.Errorf("ParsePeriod = %q, %v", p, ok)
	}
	if _, ok := ParsePeriod("fortnight"); ok {
		t.Error("fortnight is not a period")
	}
}
