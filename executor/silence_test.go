package executor

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/KogenAI/kogen-loop/sys"
)

type testClock struct {
	mu    sync.Mutex
	now   time.Duration
	timer []*struct {
		at     time.Duration
		f      func()
		active bool
	}
}

func (c *testClock) AfterFunc(d time.Duration, f func()) func() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &struct {
		at     time.Duration
		f      func()
		active bool
	}{c.now + d, f, true}
	c.timer = append(c.timer, t)
	return func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		was := t.active
		t.active = false
		return was
	}
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now += d
	var due []func()
	for _, t := range c.timer {
		if t.active && t.at <= c.now {
			t.active = false
			due = append(due, t.f)
		}
	}
	c.mu.Unlock()
	for _, f := range due {
		f()
	}
}

func expired(s *Silence) bool {
	select {
	case <-s.C():
		return true
	default:
		return false
	}
}

func TestSilence(t *testing.T) {
	tests := []struct {
		name   string
		run    func(s *Silence, c *testClock)
		expire bool
		want   []string
		absent []string
	}{
		{"events restart the interval", func(s *Silence, c *testClock) {
			for i := 0; i < 3; i++ {
				c.advance(20 * time.Minute)
				s.Event()
			}
		}, false, nil, nil},
		{"silence expires with open command", func(s *Silence, c *testClock) {
			s.ToolStarted("a", "Read", "done.go")
			s.ToolFinished("a")
			s.ToolStarted("b", "Bash", "go test ./x")
			c.advance(29*time.Minute + 59*time.Second)
			if expired(s) {
				t.Fatal("expired early")
			}
			c.advance(time.Second)
		}, true, []string{"30 minutes", "Bash", "go test ./x"}, []string{"done.go"}},
		{"no open tool", func(s *Silence, c *testClock) {
			s.ToolStarted("a", "Read", "p.go")
			s.ToolFinished("a")
			c.advance(SilentInterval)
		}, true, []string{"30 minutes", "no tool call was open"}, []string{"p.go"}},
		{"open tool update preserves prior detail", func(s *Silence, c *testClock) {
			s.ToolStarted("s1", "run_command", "go test ./pkg")
			s.ToolStarted("s1", "", "")
			c.advance(SilentInterval)
		}, true, []string{"30 minutes", "run_command", "go test ./pkg"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &testClock{}
			s := NewSilence(WithClock(context.Background(), c))
			defer s.Stop()
			tc.run(s, c)
			if got := expired(s); got != tc.expire {
				t.Fatalf("expired = %v, want %v", got, tc.expire)
			}
			if !tc.expire {
				return
			}
			e, ok := sys.AsError(s.Err())
			if !ok || e.Class != "executor" || e.Reason != ReasonSilent || e.Reason == ReasonDeadline {
				t.Fatalf("got %+v, want executor/%s", e, ReasonSilent)
			}
			for _, w := range tc.want {
				if !strings.Contains(e.Detail, w) {
					t.Errorf("detail %q: want %q", e.Detail, w)
				}
			}
			for _, w := range tc.absent {
				if strings.Contains(e.Detail, w) {
					t.Errorf("detail %q: unwanted %q", e.Detail, w)
				}
			}
		})
	}
}
