package conformance

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

type usageDriver struct{ usage executor.Usage }

func (d usageDriver) Name() string                 { return executor.ClaudeCode }
func (d usageDriver) Feedback(*testing.T) []string { return nil }
func (d usageDriver) Prepare(t *testing.T, root string, s Script) (executor.Executor, executor.Task) {
	return usageExecutor{script: s, usage: d.usage}, executor.Task{}
}

type usageExecutor struct {
	script Script
	usage  executor.Usage
}

func (e usageExecutor) Describe() executor.Descriptor {
	return executor.Descriptor{Name: executor.ClaudeCode, Contract: executor.Contract, Capabilities: executor.Capabilities{Roles: []string{executor.RoleBuild}}}
}
func (e usageExecutor) Start(ctx context.Context, task executor.Task, sink executor.Sink) (executor.Session, error) {
	return &usageSession{e: e, root: task.Root}, nil
}

type usageSession struct {
	e     usageExecutor
	root  string
	round int
}

func (s *usageSession) Handle() executor.Handle {
	return executor.Handle{Executor: executor.ClaudeCode}
}
func (s *usageSession) Close() error { return nil }
func (s *usageSession) Round(ctx context.Context, in executor.Input) (executor.RoundResult, error) {
	r := s.e.script.Rounds[s.round]
	s.round++
	for _, a := range r.Actions {
		if a.Write != nil {
			p := filepath.Join(s.root, a.Write.Path)
			if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
				return executor.RoundResult{}, err
			}
			if err := os.WriteFile(p, []byte(a.Write.Content), 0644); err != nil {
				return executor.RoundResult{}, err
			}
		}
	}
	return executor.RoundResult{Ending: executor.Ending(r.End), Usage: s.e.usage, Handle: s.Handle()}, nil
}

func TestUsageRunChild(t *testing.T) {
	data := os.Getenv("CONFORMANCE_TEST_USAGE")
	if data == "" {
		return
	}
	var u executor.Usage
	if err := json.Unmarshal([]byte(data), &u); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("CONFORMANCE_TEST_SYNTHETIC") != "" {
		state := os.Getenv("CONFORMANCE_TEST_EXPECT_STATE")
		runScript(t, usageDriver{usage: u}, Script{
			Rounds: []RoundScript{{End: "finish", Usage: &ScriptUsage{Input: 10, Cached: 4, Output: 2}}},
			Expect: Expect{Rounds: []ExpectRound{{Ending: executor.Ending("finish"), UsageState: state}}},
		})
		return
	}
	Run(t, usageDriver{usage: u})
}

func TestUsageRun(t *testing.T) {
	tests := []struct {
		name, script, usage string
		fields              []string
	}{
		{"unknown absent", "usage_unknown", `{"state":"unknown"}`, nil},
		{"unknown counts", "usage_unknown", `{"state":"unknown","input":0,"cached":0,"cache_write":99,"output":0,"reasoning":2}`, []string{"input", "cached", "cache_write", "output", "reasoning"}},
		{"complete matching", "usage_cache_write", `{"state":"complete","input":1010,"cached":700,"cache_write":300,"output":5,"reasoning":7}`, nil},
		{"complete absent", "usage_cache_write", `{"state":"complete","cache_write":300}`, []string{"input", "cached", "output"}},
		{"complete wrong", "usage_cache_write", `{"state":"complete","input":10,"cached":0,"cache_write":300,"output":999}`, []string{"input", "cached", "output"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestUsageRunChild$/^"+tc.script+"$")
			cmd.Env = append(os.Environ(), "CONFORMANCE_TEST_USAGE="+tc.usage)
			out, err := cmd.CombinedOutput()
			if (err != nil) != (len(tc.fields) > 0) {
				t.Fatalf("error = %v, output %s, want failure %v", err, out, len(tc.fields) > 0)
			}
			text := string(out)
			for _, field := range []string{"input", "cached", "cache_write", "output", "reasoning"} {
				found := false
				for _, line := range strings.Split(text, "\n") {
					if strings.Contains(line, "round 1") && strings.Contains(line, field) {
						found = true
					}
				}
				want := false
				for _, f := range tc.fields {
					if f == field {
						want = true
					}
				}
				if found != want {
					t.Errorf("field %s found = %v, want %v; output %s", field, found, want, text)
				}
			}
		})
	}
}

func TestUsageCompleteEitherState(t *testing.T) {
	for _, tc := range []struct {
		name, state, usage string
		failure            bool
	}{
		{"reported complete without expectation", "", `{"state":"complete","input":11,"cached":4,"output":2}`, true},
		{"reported complete matching without expectation", "", `{"state":"complete","input":10,"cached":4,"output":2}`, false},
		{"expected complete with different reported state", "complete", `{"state":"partial","input":11,"cached":4,"output":2}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestUsageRunChild$")
			cmd.Env = append(os.Environ(), "CONFORMANCE_TEST_SYNTHETIC=1", "CONFORMANCE_TEST_EXPECT_STATE="+tc.state, "CONFORMANCE_TEST_USAGE="+tc.usage)
			out, err := cmd.CombinedOutput()
			if (err != nil) != tc.failure {
				t.Fatalf("error = %v, output %s", err, out)
			}
			if tc.failure && !strings.Contains(string(out), "round 1 input 11, want 10") {
				t.Fatalf("missing input mismatch: %s", out)
			}
		})
	}
}
