package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/conformance"
)

type quintReplayState struct {
	Op, Feedback, Result, Detail string
	Launches                     struct {
		Value string `json:"#bigint"`
	}
	Live *bool
}

func runQuintSessionReplay(t *testing.T) {
	for _, req := range []struct {
		name    string
		actions []string
	}{
		{"closedTest", []string{"init:", "close:", "round:"}},
		{"failedTest", []string{"init:", "crash:", "round:continue"}},
		{"feedbackTest", []string{"init:", "finish:", "round:", "round:continue"}},
		{"liveCloseTest", []string{"init:", "begin:", "close:"}},
	} {
		t.Run(req.name, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join("testdata", "session-replay", req.name+".itf.json"))
			if err != nil {
				t.Fatalf("required replay path %s: %v", req.name, err)
			}
			var trace struct {
				States []struct{ State quintReplayState }
			}
			if err := json.Unmarshal(b, &trace); err != nil {
				t.Fatal(err)
			}
			actions := make([]string, 0, len(trace.States))
			states := make([]quintReplayState, 0, len(trace.States))
			for _, row := range trace.States {
				actions = append(actions, row.State.Op+":"+row.State.Feedback)
				states = append(states, row.State)
			}
			if !slices.Equal(actions, req.actions) {
				t.Fatalf("required path %s: actions %v, want %v", req.name, actions, req.actions)
			}
			replayQuintSessionPath(t, states)
		})
	}
}

func replayQuintSessionPath(t *testing.T, states []quintReplayState) {
	script := finishRound
	cfg := fakeConfig{}
	switch states[1].Op {
	case "crash":
		cfg.NoResult, cfg.ExitCode = true, 7
	case "begin":
		script.Actions = []conformance.Action{{SleepSeconds: 30}}
	}
	cfg.Script = oneRound(script)
	h := newHarness(t, cfg)
	s := h.startOK().(*session)

	// Install this recorder after preflight. It execs the existing fake with the same PID and argv.
	scratch := t.TempDir()
	log := filepath.Join(scratch, "launches")
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	wrapper := filepath.Join(scratch, "record-launch")
	scriptText := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$$\" >> %s || exit 72\nexec %s \"$@\"\n", quote(log), quote(s.bin))
	if err := os.WriteFile(wrapper, []byte(scriptText), 0700); err != nil {
		t.Fatal(err)
	}
	s.bin = wrapper
	pids := func() []int {
		t.Helper()
		b, err := os.ReadFile(log)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		var result []int
		for _, line := range strings.Fields(string(b)) {
			pid, err := strconv.Atoi(line)
			if err != nil || pid <= 1 {
				t.Fatalf("invalid recorded process identity %q", line)
			}
			result = append(result, pid)
		}
		return result
	}
	alive := func() bool {
		t.Helper()
		for _, pid := range pids() {
			if err := syscall.Kill(-pid, 0); err == nil {
				return true
			} else if !errors.Is(err, syscall.ESRCH) {
				t.Fatalf("checking round process group %d: %v", pid, err)
			}
		}
		return false
	}

	var done chan struct{}
	var roundErr error
	for i, state := range states {
		got, detail := "", ""
		var err error
		switch state.Op {
		case "init":
		case "finish", "crash", "round":
			feedback := state.Feedback
			// The model's missing-feedback path must differ from the first round's feedback;
			// identical feedback now reports repeated_failure instead.
			if state.Op == "finish" && len(states) > 2 && states[2].Op == "round" {
				feedback = "initial"
			}
			_, err = s.Round(context.Background(), executor.Input{Feedback: feedback})
			if state.Op == "round" {
				detail = wantError(t, err, "executor/failed").Detail
			}
			got = replayResult(err)
		case "begin":
			ctx, cancel := context.WithCancel(context.Background())
			done = make(chan struct{})
			go func() { defer close(done); _, roundErr = s.Round(ctx, executor.Input{Feedback: state.Feedback}) }()
			t.Cleanup(func() {
				cancel()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
					t.Error("round did not stop during replay cleanup")
				}
			})
			// The fake records the prompt after it has started and drained stdin, before sleeping.
			ready := filepath.Join(h.f.cfg.State, "prompt-1.bin")
			timer := time.NewTimer(10 * time.Second)
			defer timer.Stop()
			tick := time.NewTicker(5 * time.Millisecond)
			defer tick.Stop()
		waitForProcess:
			for {
				select {
				case <-done:
					t.Fatalf("round returned before Close: %v", roundErr)
				case <-timer.C:
					t.Fatal("fake did not start a live round")
				case <-tick.C:
					if _, err := os.Stat(ready); err == nil && alive() {
						break waitForProcess
					} else if err != nil && !errors.Is(err, os.ErrNotExist) {
						t.Fatal(err)
					}
				}
			}
			got = "pending"
		case "close":
			if done == nil {
				err = s.Close()
			} else {
				select {
				case <-done:
					t.Fatalf("round returned before Close: %v", roundErr)
				default:
				}
				closed := make(chan error, 1)
				go func() { closed <- s.Close() }()
				select {
				case closeErr := <-closed:
					if closeErr != nil {
						t.Fatal(closeErr)
					}
				case <-time.After(10 * time.Second):
					t.Fatal("Close did not return during a live round")
				}
				select {
				case <-done:
					err = roundErr
				case <-time.After(10 * time.Second):
					t.Fatal("Round did not return after Close")
				}
			}
			got = replayResult(err)
		default:
			t.Fatalf("unknown model action %q", state.Op)
		}
		if got != state.Result {
			t.Fatalf("step %d %s: result %q, want %q (error %v)", i, state.Op, got, state.Result, err)
		}
		if detail != state.Detail {
			t.Fatalf("step %d %s: detail %q, want %q", i, state.Op, detail, state.Detail)
		}
		if launches := strconv.Itoa(len(pids())); launches != state.Launches.Value {
			t.Fatalf("step %d %s: launches %s, want %s", i, state.Op, launches, state.Launches.Value)
		}
		if live := alive(); state.Live == nil || live != *state.Live {
			t.Fatalf("step %d %s: live %t disagrees with model", i, state.Op, live)
		}
	}
}

func replayResult(err error) string {
	if err == nil {
		return "ok"
	}
	return "error"
}
