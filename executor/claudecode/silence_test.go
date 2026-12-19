package claudecode

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

type noopClock struct{}

func (noopClock) AfterFunc(time.Duration, func()) func() bool { return func() bool { return true } }

func TestObserveOpenTools(t *testing.T) {
	env := []string{"API_TOKEN=supersecretvalue123"}
	longUTF8 := strings.Repeat("é", 180)
	tests := []struct {
		name   string
		lines  []string
		want   []string
		absent []string
	}{
		{
			name: "redacts command secrets",
			lines: []string{
				`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"curl -H \"Authorization: Bearer tok123456\" https://example.test?k=supersecretvalue123"}}]}}`,
			},
			want:   []string{"Bash", "[redacted]", "https://example.test"},
			absent: []string{"tok123456", "supersecretvalue123"},
		},
		{
			name: "ignores unrelated event types and empty ids",
			lines: []string{
				`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"keep.go"}}]}}`,
				`{"type":"system","message":{"content":[{"type":"tool_result","tool_use_id":"t1"}]}}`,
				`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"","name":"Bash","input":{"command":"ignored"}}]}}`,
			},
			want:   []string{"Read", "keep.go"},
			absent: []string{"ignored"},
		},
		{
			name: "closes on user tool_result",
			lines: []string{
				`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"done.go"}}]}}`,
				`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1"}]}}`,
			},
			want:   []string{"no tool call was open"},
			absent: []string{"done.go"},
		},
		{
			name: "bounds long multibyte target on rune boundary",
			lines: []string{
				`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"` + longUTF8 + `"}}]}}`,
			},
			want: []string{"Read", "..."},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sil := executor.NewSilence(executor.WithClock(context.Background(), noopClock{}))
			defer sil.Stop()
			for _, line := range tc.lines {
				observeOpenTools(sil, []byte(line), env)
			}
			e, ok := sys.AsError(sil.Err())
			if !ok || e.Class != "executor" || e.Reason != executor.ReasonSilent {
				t.Fatalf("got %v, want executor/%s", e, executor.ReasonSilent)
			}
			if !utf8.ValidString(e.Detail) {
				t.Fatalf("detail is not valid UTF-8: %q", e.Detail)
			}
			for _, w := range tc.want {
				if !strings.Contains(e.Detail, w) {
					t.Errorf("detail %q missing %q", e.Detail, w)
				}
			}
			for _, w := range tc.absent {
				if strings.Contains(e.Detail, w) {
					t.Errorf("detail %q unexpectedly contains %q", e.Detail, w)
				}
			}
		})
	}
}
