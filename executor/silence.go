package executor

import (
	"context"
	"strings"
	"sync"
	"time"
)

// SilentInterval is how long an agent round may produce no event before it is ended.
const SilentInterval = 30 * time.Minute

// ReasonSilent is the executor error reason of a round ended by SilentInterval.
const ReasonSilent = "silent"

// Clock schedules the silence timer. AfterFunc runs f after d and returns a function that
// stops the timer and reports whether it was still pending.
type Clock interface {
	AfterFunc(d time.Duration, f func()) func() bool
}

type clockKey struct{}

// WithClock returns a context whose rounds use c for their silence timer.
func WithClock(ctx context.Context, c Clock) context.Context {
	return context.WithValue(ctx, clockKey{}, c)
}

type realClock struct{}

func (realClock) AfterFunc(d time.Duration, f func()) func() bool {
	return time.AfterFunc(d, f).Stop
}

type openTool struct {
	id, name, detail string
}

// Silence watches one round's event stream. Every event restarts the silent interval; when it
// expires without one, C is closed.
type Silence struct {
	clock Clock

	mu      sync.Mutex
	stop    func() bool
	done    bool
	expired bool
	gen     int
	open    []openTool
	c       chan struct{}
}

// NewSilence starts watching a round. The clock comes from ctx (WithClock) or is the real one.
func NewSilence(ctx context.Context) *Silence {
	var clock Clock = realClock{}
	if c, ok := ctx.Value(clockKey{}).(Clock); ok && c != nil {
		clock = c
	}
	s := &Silence{clock: clock, c: make(chan struct{})}
	s.mu.Lock()
	s.arm()
	s.mu.Unlock()
	return s
}

func (s *Silence) arm() {
	s.gen++
	gen := s.gen
	s.stop = s.clock.AfterFunc(SilentInterval, func() { s.fire(gen) })
}

func (s *Silence) fire(gen int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done || s.expired || gen != s.gen {
		return
	}
	s.expired = true
	close(s.c)
}

// C is closed when the round has been silent for SilentInterval.
func (s *Silence) C() <-chan struct{} { return s.c }

// Event restarts the silent interval.
func (s *Silence) Event() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done || s.expired {
		return
	}
	s.stop()
	s.arm()
}

// ToolStarted records a tool call that has begun; detail is its command or path.
// Updating an already-open tool call preserves its previous name or detail when empty.
func (s *Silence) ToolStarted(id, name, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.open {
		if s.open[i].id == id {
			if name == "" {
				name = s.open[i].name
			}
			if detail == "" {
				detail = s.open[i].detail
			}
			s.open = append(s.open[:i], s.open[i+1:]...)
			break
		}
	}
	s.open = append(s.open, openTool{id, name, detail})
}

// ToolFinished records that the tool call id has finished.
func (s *Silence) ToolFinished(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.open {
		if s.open[i].id == id {
			s.open = append(s.open[:i], s.open[i+1:]...)
			return
		}
	}
}

// Stop ends the watch.
func (s *Silence) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.done {
		s.done = true
		s.stop()
	}
}

// Err is the failure of a silent round: it states the silent time and names the last tool
// call that was started and not finished, with its command or path, when there is one.
func (s *Silence) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	msg := "the agent produced no event for " + SilentInterval.String() + " (30 minutes of silence); the agent and its processes were stopped; "
	if len(s.open) == 0 {
		return Fail(ReasonSilent, msg+"no tool call was open")
	}
	t := s.open[len(s.open)-1]
	msg += "last tool call started and not finished: " + t.name
	if t.detail != "" {
		msg += " " + strings.TrimSpace(t.detail)
	}
	return Fail(ReasonSilent, msg)
}
