package render

import (
	"strconv"
	"strings"
	"testing"
)

func TestInlineManyCodeSpans(t *testing.T) {
	var parts []string
	for i := 0; i < 40; i++ {
		parts = append(parts, "`c"+strconv.Itoa(i)+"`")
	}
	got := Inline(strings.Join(parts, " "))
	if strings.Contains(got, "\x00") || !strings.Contains(got, "<code>c39</code>") || !strings.Contains(got, "<code>c0</code>") {
		t.Fatalf("stash not restored: %q", got)
	}
}
