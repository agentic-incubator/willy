package brief

import (
	"context"
	"sync"
	"time"

	"github.com/agentic-incubator/willy/internal/usage"
)

// Metered is a Model that can also say how many tokens a call used. Both real engines are Metered.
type Metered interface {
	Model
	CompleteMetered(ctx context.Context, system, instruction, input string) (string, usage.Tokens, error)
}

// Meter wraps a Model and adds up what its calls used, so a run can be logged. It changes nothing about
// the calls: the wrapped model still gets no tools. A model that can't report tokens is estimated.
type Meter struct {
	Model Model

	mu      sync.Mutex
	tokens  usage.Tokens
	calls   int
	elapsed time.Duration
}

// Complete implements Model.
func (m *Meter) Complete(ctx context.Context, system, instruction, input string) (string, error) {
	start := time.Now()
	var (
		out string
		t   usage.Tokens
		err error
	)
	if mm, ok := m.Model.(Metered); ok {
		out, t, err = mm.CompleteMetered(ctx, system, instruction, input)
	} else {
		out, err = m.Model.Complete(ctx, system, instruction, input)
		if err == nil {
			t = usage.Estimate(len(system)+len(instruction)+len(input), len(out))
		}
	}
	m.mu.Lock()
	m.tokens.Add(t)
	m.calls++
	m.elapsed += time.Since(start)
	m.mu.Unlock()
	return out, err
}

// Where implements Model.
func (m *Meter) Where() string { return m.Model.Where() }

// Totals is everything the wrapped model has used so far: tokens, requests, and time spent waiting.
func (m *Meter) Totals() (tokens usage.Tokens, calls int, elapsed time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokens, m.calls, m.elapsed
}
