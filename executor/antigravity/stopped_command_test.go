package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
)

type fakeStoppedClock struct {
	ch chan time.Time
}

func newFakeStoppedClock() *fakeStoppedClock {
	return &fakeStoppedClock{ch: make(chan time.Time)}
}

func (c *fakeStoppedClock) NewTicker(time.Duration) (<-chan time.Time, func()) {
	return c.ch, func() {}
}

func (c *fakeStoppedClock) send(t *testing.T, ctx context.Context, ts time.Time) {
	t.Helper()
	select {
	case c.ch <- ts:
	case <-ctx.Done():
		t.Fatalf("context ended before stopped-command tick %v was received: %v", ts, ctx.Err())
	}
}

const (
	stoppedChildStartTimeout    = 2 * time.Minute
	stoppedChildBehaviorTimeout = 20 * time.Second
)

func waitForStoppedRound[T any](t *testing.T, ctx context.Context, done <-chan T, what string) T {
	t.Helper()
	select {
	case out := <-done:
		return out
	case <-ctx.Done():
		t.Fatalf("timed out waiting for %s: %v", what, ctx.Err())
		var zero T
		return zero
	}
}

func waitForPIDFile(t *testing.T, ctx context.Context, path string) int {
	t.Helper()
	for {
		if b, err := os.ReadFile(path); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 {
				return pid
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for pid file %s", path)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func waitForFile(t *testing.T, ctx context.Context, path string) {
	t.Helper()
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for file %s", path)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func procState(pid int) string {
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func waitForStoppedState(t *testing.T, ctx context.Context, pid int) {
	t.Helper()
	for {
		if strings.HasPrefix(procState(pid), "T") {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for pid %d to enter stopped state; got %q", pid, procState(pid))
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func procAlive(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	st := procState(pid)
	return st != "" && !strings.HasPrefix(st, "Z")
}

func waitForProcGone(t *testing.T, ctx context.Context, pid int) {
	t.Helper()
	for {
		if !procAlive(pid) {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("got pid %d alive (state %q), want process gone", pid, procState(pid))
		case <-time.After(20 * time.Millisecond):
		}
	}
}

const stoppedChildPy = `
import os, signal, sys, time

pid_file = sys.argv[1]
mode = sys.argv[2]
marker_file = sys.argv[3]

pid = os.fork()
if pid == 0:
    os.setsid()
    tmp = pid_file + ".tmp"
    with open(tmp, "w") as f:
        f.write(str(os.getpid()))
    os.replace(tmp, pid_file)
    os.kill(os.getpid(), signal.SIGSTOP)
    if mode == "brief":
        with open(marker_file + ".tmp", "w") as f:
            f.write("resumed")
        os.replace(marker_file + ".tmp", marker_file)
        while not os.path.exists(marker_file + ".done"):
            time.sleep(0.02)
    os._exit(0)

_, status = os.waitpid(pid, 0)
if mode == "brief":
    if not (os.WIFEXITED(status) and os.WEXITSTATUS(status) == 0):
        sys.exit(9)
`

func writeFakeAgy(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestStoppedChildDoesNotHangRound(t *testing.T) {
	pyPath := filepath.Join(t.TempDir(), "child.py")
	if err := os.WriteFile(pyPath, []byte(stoppedChildPy), 0o600); err != nil {
		t.Fatal(err)
	}
	const secret = "supersecrettoken987654"
	const marker = "stopped-child-marker"

	cases := []struct {
		name   string
		schema json.RawMessage
		output string
	}{
		{
			name:   "streaming",
			schema: json.RawMessage(`{}`),
			output: `echo '{"event":"init","init":{"permission_mode":"always-proceed"}}'
python3 "$PY_SCRIPT" "$PID_FILE" hang "$MARKER_FILE" "` + marker + `" "Authorization: Bearer ` + secret + `"
echo '{"event":"result","result":{"status":"SUCCESS","structured_output":{},"conversation_id":"conv-stopped"}}'`,
		},
		{
			name:   "non_streaming",
			schema: nil,
			output: `python3 "$PY_SCRIPT" "$PID_FILE" hang "$MARKER_FILE" "` + marker + `" "Authorization: Bearer ` + secret + `"
echo '{"ending":"finish"}'`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			script := "#!/bin/sh\n" +
				"if [ \"$1\" = \"--version\" ]; then echo \"1.0.0-fake\"; exit 0; fi\n" +
				"if [ -n \"$IS_STREAM\" ]; then cat >/dev/null; fi\n" +
				tc.output + "\n"
			bin := writeFakeAgy(t, script)
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			t.Setenv("PY_SCRIPT", pyPath)
			pidFile := filepath.Join(t.TempDir(), "child.pid")
			markerFile := filepath.Join(t.TempDir(), "marker")
			t.Setenv("PID_FILE", pidFile)
			t.Setenv("MARKER_FILE", markerFile)
			if len(tc.schema) > 0 {
				t.Setenv("IS_STREAM", "1")
			} else {
				t.Setenv("IS_STREAM", "")
			}

			clk := newFakeStoppedClock()
			roundCtx, roundCancel := context.WithCancel(executor.WithStoppedCommandClock(context.Background(), clk))
			defer roundCancel()
			startCtx, startCancel := context.WithTimeout(roundCtx, stoppedChildStartTimeout)
			defer startCancel()

			var mu sync.Mutex
			var events []map[string]any
			task := executor.Task{Role: executor.RoleShape, Root: t.TempDir(), Schema: tc.schema}
			s, err := New().Start(roundCtx, task, func(ev map[string]any) {
				mu.Lock()
				events = append(events, ev)
				mu.Unlock()
			})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()

			type roundOut struct {
				res executor.RoundResult
				err error
			}
			done := make(chan roundOut, 1)
			go func() {
				res, err := s.Round(roundCtx, executor.Input{})
				done <- roundOut{res, err}
			}()

			childPID := waitForPIDFile(t, startCtx, pidFile)
			t.Cleanup(func() { _ = syscall.Kill(childPID, syscall.SIGKILL) })
			waitForStoppedState(t, startCtx, childPID)

			t0 := time.Unix(1000, 0)
			clk.send(t, startCtx, t0)
			clk.send(t, startCtx, t0.Add(executor.StoppedCommandLimit))

			endCtx, endCancel := context.WithTimeout(roundCtx, stoppedChildBehaviorTimeout)
			defer endCancel()
			out := waitForStoppedRound(t, endCtx, done, "round to finish after stopped-command limit")
			if out.err != nil {
				t.Fatalf("got %v, want successful round", out.err)
			}
			if out.res.Ending != executor.EndFinish {
				t.Fatalf("got ending %q, want %q", out.res.Ending, executor.EndFinish)
			}
			waitForProcGone(t, endCtx, childPID)

			mu.Lock()
			defer mu.Unlock()
			var found map[string]any
			for _, ev := range events {
				if ev["event"] == "executor_stopped_command" {
					found = ev
					break
				}
			}
			if found == nil {
				t.Fatalf("got events %v, want an executor_stopped_command event", events)
			}
			cmd, _ := found["command"].(string)
			if !strings.Contains(cmd, marker) {
				t.Fatalf("got command %q, want it to contain %q", cmd, marker)
			}
			if strings.Contains(cmd, secret) {
				t.Fatalf("got command %q, want secret redacted", cmd)
			}
			if !strings.Contains(cmd, "[redacted]") {
				t.Fatalf("got command %q, want [redacted]", cmd)
			}
		})
	}
}

func TestBrieflyStoppedChildNotEnded(t *testing.T) {
	pyPath := filepath.Join(t.TempDir(), "child.py")
	if err := os.WriteFile(pyPath, []byte(stoppedChildPy), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"--version\" ]; then echo \"1.0.0-fake\"; exit 0; fi\n" +
		"cat >/dev/null\n" +
		"echo '{\"event\":\"init\",\"init\":{\"permission_mode\":\"always-proceed\"}}'\n" +
		"python3 \"$PY_SCRIPT\" \"$PID_FILE\" brief \"$MARKER_FILE\" brief-child-marker\n" +
		"status=$?\n" +
		"if [ \"$status\" -ne 0 ]; then exit \"$status\"; fi\n" +
		"echo '{\"event\":\"result\",\"result\":{\"status\":\"SUCCESS\",\"structured_output\":{},\"conversation_id\":\"conv-brief\"}}'\n"
	bin := writeFakeAgy(t, script)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("PY_SCRIPT", pyPath)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	markerFile := filepath.Join(t.TempDir(), "marker")
	t.Setenv("PID_FILE", pidFile)
	t.Setenv("MARKER_FILE", markerFile)

	clk := newFakeStoppedClock()
	roundCtx, roundCancel := context.WithCancel(executor.WithStoppedCommandClock(context.Background(), clk))
	defer roundCancel()
	startCtx, startCancel := context.WithTimeout(roundCtx, stoppedChildStartTimeout)
	defer startCancel()

	var mu sync.Mutex
	var events []map[string]any
	task := executor.Task{Role: executor.RoleShape, Root: t.TempDir(), Schema: json.RawMessage(`{}`)}
	s, err := New().Start(roundCtx, task, func(ev map[string]any) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	done := make(chan error, 1)
	go func() {
		_, err := s.Round(roundCtx, executor.Input{})
		done <- err
	}()

	childPID := waitForPIDFile(t, startCtx, pidFile)
	t.Cleanup(func() { _ = syscall.Kill(childPID, syscall.SIGKILL) })
	waitForStoppedState(t, startCtx, childPID)

	t0 := time.Unix(2000, 0)
	clk.send(t, startCtx, t0)
	clk.send(t, startCtx, t0.Add(executor.StoppedCommandLimit-time.Second))

	if err := syscall.Kill(childPID, syscall.SIGCONT); err != nil {
		t.Fatalf("SIGCONT child %d: %v", childPID, err)
	}
	endCtx, endCancel := context.WithTimeout(roundCtx, stoppedChildBehaviorTimeout)
	defer endCancel()
	waitForFile(t, endCtx, markerFile)

	clk.send(t, endCtx, t0.Add(executor.StoppedCommandLimit+time.Minute))
	clk.send(t, endCtx, t0.Add(executor.StoppedCommandLimit+time.Minute+time.Second))

	if err := os.WriteFile(markerFile+".done", []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := waitForStoppedRound(t, endCtx, done, "round to finish after child resumed"); err != nil {
		t.Fatalf("got %v, want successful round", err)
	}

	mu.Lock()
	defer mu.Unlock()
	for _, ev := range events {
		if ev["event"] == "executor_stopped_command" {
			t.Fatalf("got unexpected executor_stopped_command event: %v", ev)
		}
	}
}

func TestUnrelatedStoppedProcessLeftUntouched(t *testing.T) {
	un := exec.Command("sleep", "300")
	un.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := un.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = un.Process.Kill()
		_ = un.Wait()
	})
	if err := syscall.Kill(un.Process.Pid, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}

	clk := newFakeStoppedClock()
	roundCtx, roundCancel := context.WithCancel(executor.WithStoppedCommandClock(context.Background(), clk))
	defer roundCancel()
	startCtx, startCancel := context.WithTimeout(roundCtx, stoppedChildStartTimeout)
	defer startCancel()
	waitForStoppedState(t, startCtx, un.Process.Pid)

	startedFile := filepath.Join(t.TempDir(), "started")
	gateFile := filepath.Join(t.TempDir(), "gate")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"--version\" ]; then echo \"1.0.0-fake\"; exit 0; fi\n" +
		"cat >/dev/null\n" +
		"echo '{\"event\":\"init\",\"init\":{\"permission_mode\":\"always-proceed\"}}'\n" +
		"touch \"$STARTED_FILE\"\n" +
		"while [ ! -f \"$GATE_FILE\" ]; do sleep 0.02; done\n" +
		"echo '{\"event\":\"result\",\"result\":{\"status\":\"SUCCESS\",\"structured_output\":{},\"conversation_id\":\"conv-unrelated\"}}'\n"
	bin := writeFakeAgy(t, script)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("STARTED_FILE", startedFile)
	t.Setenv("GATE_FILE", gateFile)

	var mu sync.Mutex
	var events []map[string]any
	task := executor.Task{Role: executor.RoleShape, Root: t.TempDir(), Schema: json.RawMessage(`{}`)}
	s, err := New().Start(roundCtx, task, func(ev map[string]any) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	done := make(chan error, 1)
	go func() {
		_, err := s.Round(roundCtx, executor.Input{})
		done <- err
	}()

	waitForFile(t, startCtx, startedFile)
	t0 := time.Unix(3000, 0)
	clk.send(t, startCtx, t0)
	clk.send(t, startCtx, t0.Add(executor.StoppedCommandLimit))
	clk.send(t, startCtx, t0.Add(executor.StoppedCommandLimit+time.Minute))

	if err := os.WriteFile(gateFile, []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}
	endCtx, endCancel := context.WithTimeout(roundCtx, stoppedChildBehaviorTimeout)
	defer endCancel()
	if err := waitForStoppedRound(t, endCtx, done, "round to finish after gate released"); err != nil {
		t.Fatalf("got %v, want successful round", err)
	}
	if !procAlive(un.Process.Pid) {
		t.Fatalf("got unrelated stopped process %d dead, want it alive", un.Process.Pid)
	}
	if st := procState(un.Process.Pid); !strings.HasPrefix(st, "T") {
		t.Fatalf("got unrelated process %d state %q, want stopped (T)", un.Process.Pid, st)
	}

	mu.Lock()
	defer mu.Unlock()
	for _, ev := range events {
		if ev["event"] == "executor_stopped_command" {
			t.Fatalf("got unexpected executor_stopped_command event: %v", ev)
		}
	}
}
