package claudecode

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

func waitForStoppedPIDFile(t *testing.T, ctx context.Context, path string) int {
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

func waitForStoppedFile(t *testing.T, ctx context.Context, path string) {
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

func stoppedProcState(pid int) string {
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func waitForStoppedProcState(t *testing.T, ctx context.Context, pid int) {
	t.Helper()
	for {
		if strings.HasPrefix(stoppedProcState(pid), "T") {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for pid %d to enter stopped state; got %q", pid, stoppedProcState(pid))
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func waitForStoppedProcGone(t *testing.T, ctx context.Context, pid int) {
	t.Helper()
	for {
		if !detachedAlive(pid) {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("got pid %d alive (state %q), want process gone", pid, stoppedProcState(pid))
		case <-time.After(20 * time.Millisecond):
		}
	}
}

const claudeStoppedChildPy = `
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

func startStandaloneClaudeSession(t *testing.T, body string, extraEnv []string, emit executor.Sink) executor.Session {
	t.Helper()
	home := t.TempDir()
	root := t.TempDir()
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	artDir := filepath.Join(t.TempDir(), "executor")
	if err := os.MkdirAll(artDir, 0o700); err != nil {
		t.Fatal(err)
	}
	bin := RuntimePath(home)
	if err := os.MkdirAll(filepath.Dir(bin), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(Root(home), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(bin), 0o700); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"--version\" ]; then echo \"" + Version + " (Claude Code)\"; exit 0; fi\n" +
		"if [ \"$1\" = \"auth\" ] && [ \"$2\" = \"status\" ]; then echo '{\"loggedIn\":true,\"authMethod\":\"claude.ai\",\"apiProvider\":\"firstParty\",\"subscriptionType\":\"max\"}'; exit 0; fi\n" +
		"cat >/dev/null\n" +
		"sid=\"\"\n" +
		"prev=\"\"\n" +
		"for arg in \"$@\"; do\n" +
		"  if [ \"$prev\" = \"--session-id\" ] || [ \"$prev\" = \"--resume\" ]; then sid=\"$arg\"; fi\n" +
		"  prev=\"$arg\"\n" +
		"done\n" +
		"cwd=$(pwd -P)\n" +
		"printf '{\"type\":\"system\",\"subtype\":\"init\",\"cwd\":\"%s\",\"session_id\":\"%s\",\"mcp_servers\":[],\"model\":\"claude-sonnet-5-5\",\"permissionMode\":\"bypassPermissions\",\"apiKeySource\":\"none\",\"claude_code_version\":\"" + Version + "\"}\\n' \"$cwd\" \"$sid\"\n" +
		body + "\n" +
		"printf '{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false,\"result\":\"done\",\"session_id\":\"%s\",\"num_turns\":1,\"terminal_reason\":\"completed\"}\\n' \"$sid\"\n"
	writeStandIn(t, bin, script, 0o700)

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := append(append([]string(nil), os.Environ()...), extraEnv...)
	a := New(Options{
		Home:        home,
		HookCommand: []string{exe, HookSubcommand},
		Env:         env,
	})
	task := executor.Task{
		Role:      executor.RoleBuild,
		Root:      root,
		Model:     "claude-sonnet-5-5",
		Effort:    "high",
		RunID:     "run-stopped",
		MaxRounds: 6,
		Brief:     executor.Brief{Stable: "STABLE", Dynamic: "DYNAMIC"},
		Schema:    json.RawMessage(`{"type":"object"}`),
		Home:      home,
		Dir:       artDir,
	}
	s, err := a.Start(context.Background(), task, emit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestStoppedChildDoesNotHangRound(t *testing.T) {
	pyPath := filepath.Join(t.TempDir(), "child.py")
	if err := os.WriteFile(pyPath, []byte(claudeStoppedChildPy), 0o600); err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	markerFile := filepath.Join(t.TempDir(), "marker")
	const secret = "supersecrettoken987654"
	const marker = "stopped-child-marker"

	var mu sync.Mutex
	var events []map[string]any
	s := startStandaloneClaudeSession(t,
		`python3 "$PY_SCRIPT" "$PID_FILE" hang "$MARKER_FILE" "`+marker+`" "Authorization: Bearer `+secret+`"`,
		[]string{"PY_SCRIPT=" + pyPath, "PID_FILE=" + pidFile, "MARKER_FILE=" + markerFile},
		func(ev map[string]any) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	)

	clk := newFakeStoppedClock()
	ctx, cancel := context.WithTimeout(executor.WithStoppedCommandClock(context.Background(), clk), 20*time.Second)
	defer cancel()

	type roundOut struct {
		res executor.RoundResult
		err error
	}
	done := make(chan roundOut, 1)
	go func() {
		res, err := s.Round(ctx, executor.Input{})
		done <- roundOut{res, err}
	}()

	childPID := waitForStoppedPIDFile(t, ctx, pidFile)
	t.Cleanup(func() { _ = syscall.Kill(childPID, syscall.SIGKILL) })
	waitForStoppedProcState(t, ctx, childPID)

	t0 := time.Unix(1000, 0)
	clk.send(t, ctx, t0)
	clk.send(t, ctx, t0.Add(executor.StoppedCommandLimit))

	out := <-done
	if out.err != nil {
		t.Fatalf("got %v, want successful round", out.err)
	}
	if out.res.Ending != executor.EndFinish {
		t.Fatalf("got ending %q, want %q", out.res.Ending, executor.EndFinish)
	}
	waitForStoppedProcGone(t, ctx, childPID)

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
}

func TestBrieflyStoppedChildNotEnded(t *testing.T) {
	pyPath := filepath.Join(t.TempDir(), "child.py")
	if err := os.WriteFile(pyPath, []byte(claudeStoppedChildPy), 0o600); err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	markerFile := filepath.Join(t.TempDir(), "marker")

	var mu sync.Mutex
	var events []map[string]any
	s := startStandaloneClaudeSession(t,
		"python3 \"$PY_SCRIPT\" \"$PID_FILE\" brief \"$MARKER_FILE\" brief-child-marker\nstatus=$?\nif [ \"$status\" -ne 0 ]; then exit \"$status\"; fi",
		[]string{"PY_SCRIPT=" + pyPath, "PID_FILE=" + pidFile, "MARKER_FILE=" + markerFile},
		func(ev map[string]any) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	)

	clk := newFakeStoppedClock()
	ctx, cancel := context.WithTimeout(executor.WithStoppedCommandClock(context.Background(), clk), 20*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := s.Round(ctx, executor.Input{})
		done <- err
	}()

	childPID := waitForStoppedPIDFile(t, ctx, pidFile)
	t.Cleanup(func() { _ = syscall.Kill(childPID, syscall.SIGKILL) })
	waitForStoppedProcState(t, ctx, childPID)

	t0 := time.Unix(2000, 0)
	clk.send(t, ctx, t0)
	clk.send(t, ctx, t0.Add(executor.StoppedCommandLimit-time.Second))

	if err := syscall.Kill(childPID, syscall.SIGCONT); err != nil {
		t.Fatalf("SIGCONT child %d: %v", childPID, err)
	}
	waitForStoppedFile(t, ctx, markerFile)

	clk.send(t, ctx, t0.Add(executor.StoppedCommandLimit+time.Minute))
	clk.send(t, ctx, t0.Add(executor.StoppedCommandLimit+time.Minute+time.Second))

	if err := os.WriteFile(markerFile+".done", []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := <-done; err != nil {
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
	ctx, cancel := context.WithTimeout(executor.WithStoppedCommandClock(context.Background(), clk), 20*time.Second)
	defer cancel()
	waitForStoppedProcState(t, ctx, un.Process.Pid)

	startedFile := filepath.Join(t.TempDir(), "started")
	gateFile := filepath.Join(t.TempDir(), "gate")

	var mu sync.Mutex
	var events []map[string]any
	s := startStandaloneClaudeSession(t,
		"touch \"$STARTED_FILE\"\nwhile [ ! -f \"$GATE_FILE\" ]; do sleep 0.02; done",
		[]string{"STARTED_FILE=" + startedFile, "GATE_FILE=" + gateFile},
		func(ev map[string]any) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	)

	done := make(chan error, 1)
	go func() {
		_, err := s.Round(ctx, executor.Input{})
		done <- err
	}()

	waitForStoppedFile(t, ctx, startedFile)
	t0 := time.Unix(3000, 0)
	clk.send(t, ctx, t0)
	clk.send(t, ctx, t0.Add(executor.StoppedCommandLimit))
	clk.send(t, ctx, t0.Add(executor.StoppedCommandLimit+time.Minute))

	if err := os.WriteFile(gateFile, []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("got %v, want successful round", err)
	}
	if !detachedAlive(un.Process.Pid) {
		t.Fatalf("got unrelated stopped process %d dead, want it alive", un.Process.Pid)
	}
	if st := stoppedProcState(un.Process.Pid); !strings.HasPrefix(st, "T") {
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
