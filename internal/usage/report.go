package usage

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Period is how records are grouped in a report.
type Period string

const (
	Day   Period = "day"
	Week  Period = "week"
	Month Period = "month"
	Year  Period = "year"
)

// ParsePeriod accepts day, week, month or year.
func ParsePeriod(s string) (Period, bool) {
	switch p := Period(strings.ToLower(strings.TrimSpace(s))); p {
	case Day, Week, Month, Year:
		return p, true
	}
	return "", false
}

// Key names the period a date falls in: 2026-12-06, 2026-W49 (ISO week, Monday first), 2026-12, 2026.
func (p Period) Key(d time.Time) string {
	switch p {
	case Week:
		y, w := d.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	case Month:
		return d.Format("2006-01")
	case Year:
		return d.Format("2006")
	default:
		return d.Format("2006-01-02")
	}
}

// Row is a group of records added up.
type Row struct {
	Label            string  `json:"label"`
	Briefs           int     `json:"briefs"`      // runs that wrote a brief from real messages
	FailedRuns       int     `json:"failed_runs"` // runs that stopped part-way; their tokens are counted
	Messages         int     `json:"messages"`    // messages read, in briefs that were written
	Chats            int     `json:"chats"`       // chats with messages, summed per brief
	ModelCalls       int     `json:"model_calls"` // requests to the model
	TokensIn         int     `json:"tokens_in"`   // everything the model read, cached or not
	TokensOut        int     `json:"tokens_out"`  // everything it wrote
	CacheReadTokens  int     `json:"cache_read_tokens"`
	CacheWriteTokens int     `json:"cache_write_tokens"`
	CostUSD          float64 `json:"cost_usd"`  // at API list prices, where Claude Code reported it
	Estimated        bool    `json:"estimated"` // some counts are guesses
	ModelSeconds     float64 `json:"model_seconds"`
}

// Empty reports whether nothing was recorded.
func (r Row) Empty() bool {
	return r.Briefs == 0 && r.FailedRuns == 0 && r.ModelCalls == 0 && r.TokensIn == 0 && r.TokensOut == 0
}

func (r *Row) add(rec Record) {
	if !rec.OK {
		r.FailedRuns++
	} else if rec.Kind == KindBrief {
		r.Briefs++
		r.Messages += rec.Messages
		r.Chats += rec.Chats
	}
	r.ModelCalls += rec.Calls
	r.TokensIn += rec.TokensIn()
	r.TokensOut += rec.OutputTokens
	r.CacheReadTokens += rec.CacheReadTokens
	r.CacheWriteTokens += rec.CacheWriteTokens
	r.CostUSD += rec.CostUSD
	r.Estimated = r.Estimated || rec.Estimated
	r.ModelSeconds += rec.Seconds
}

func (r Record) date() (time.Time, bool) {
	d, err := time.Parse("2006-01-02", r.Day)
	return d, err == nil
}

// Group adds records up per day, week, month or year, oldest first. Records with no readable day are left out.
func Group(recs []Record, by Period) []Row {
	rows := map[string]*Row{}
	for _, r := range recs {
		d, ok := r.date()
		if !ok {
			continue
		}
		k := by.Key(d)
		if rows[k] == nil {
			rows[k] = &Row{Label: k}
		}
		rows[k].add(r)
	}
	return sorted(rows)
}

// Total adds every record up.
func Total(recs []Record) Row {
	t := Row{Label: "All time"}
	for _, r := range recs {
		t.add(r)
	}
	return t
}

// ByEngine adds records up per engine and how it is paid for, biggest user of tokens first.
func ByEngine(recs []Record) []Row {
	rows := map[string]*Row{}
	for _, r := range recs {
		k := EngineLabel(r)
		if rows[k] == nil {
			rows[k] = &Row{Label: k}
		}
		rows[k].add(r)
	}
	out := sorted(rows)
	sort.SliceStable(out, func(i, j int) bool { return out[i].TokensIn+out[i].TokensOut > out[j].TokensIn+out[j].TokensOut })
	return out
}

// EngineLabel says in plain words which engine a record came from and how it is paid for.
func EngineLabel(r Record) string {
	name := r.Engine
	if name == "" {
		name = "unknown engine"
	}
	switch r.Billing {
	case Subscription:
		return "Claude subscription (" + name + ")"
	case Local:
		return "This computer (" + name + ")"
	case API:
		return "Paid API (" + name + ")"
	}
	return name
}

func sorted(rows map[string]*Row) []Row {
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

// Summary is today, this week, this month, this year and all time, as of now.
func Summary(recs []Record, now time.Time) []Row {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	out := make([]Row, 0, 5)
	for _, s := range []struct {
		name string
		by   Period
	}{{"Today", Day}, {"This week", Week}, {"This month", Month}, {"This year", Year}} {
		row := Row{Label: s.name}
		for _, r := range recs {
			if d, ok := r.date(); ok && s.by.Key(d) == s.by.Key(today) {
				row.add(r)
			}
		}
		out = append(out, row)
	}
	return append(out, Total(recs))
}

// Last keeps the newest n rows (all of them when n <= 0).
func Last(rows []Row, n int) []Row {
	if n > 0 && len(rows) > n {
		return rows[len(rows)-n:]
	}
	return rows
}

// Table lays rows out as plain text. first is the heading of the label column.
func Table(first string, rows []Row) string {
	showCost := false
	for _, r := range rows {
		if r.CostUSD > 0 {
			showCost = true
		}
	}
	head := []string{first, "Briefs", "Messages", "Tokens in", "Tokens out"}
	if showCost {
		head = append(head, "At API prices")
	}
	cells := [][]string{head}
	for _, r := range rows {
		est := ""
		if r.Estimated {
			est = "~"
		}
		c := []string{r.Label, Comma(r.Briefs), Comma(r.Messages), est + Comma(r.TokensIn), est + Comma(r.TokensOut)}
		if showCost {
			cost := "-"
			if r.CostUSD > 0 {
				cost = fmt.Sprintf("$%.2f", r.CostUSD)
			}
			c = append(c, cost)
		}
		cells = append(cells, c)
	}
	widths := make([]int, len(head))
	for _, row := range cells {
		for i, c := range row {
			if n := len([]rune(c)); n > widths[i] {
				widths[i] = n
			}
		}
	}
	var b strings.Builder
	for _, row := range cells {
		for i, c := range row {
			pad := strings.Repeat(" ", widths[i]-len([]rune(c)))
			if i == 0 {
				b.WriteString(c + pad)
			} else {
				b.WriteString("  " + pad + c)
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Comma writes a number with thousands separators: 18,204.
func Comma(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}
