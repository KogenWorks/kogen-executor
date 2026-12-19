//go:build ignore

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
	"github.com/KogenAI/kogen-loop/sys"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: driver <silent-ended|silent-detail|busy-round|every-executor|deadline-active>")
		os.Exit(2)
	}
	var (
		out any
		err error
	)
	switch os.Args[1] {
	case "silent-ended":
		out, err = runSilentClaude("Bash", `{"command":"sleep 300 --silent-marker"}`, true)
	case "silent-detail":
		out, err = runSilentDetail()
	case "busy-round":
		out, err = runBusyClaude()
	case "every-executor":
		out, err = runEveryExecutor()
	case "deadline-active":
		out, err = runDeadlineActive()
	default:
		err = fmt.Errorf("unknown mode %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type fakeTimer struct {
	deadline time.Time
	fn       func()
	active   bool
}

type fakeClock struct {
	mu      sync.Mutex
	now     time.Time
	timers  []*fakeTimer
	resets  int
	lastDur time.Duration
	notify  chan struct{}
}

func newFakeClock() *fakeClock {
	return &fakeClock{
		now:    time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC),
		notify: make(chan struct{}, 1),
	}
}

func (c *fakeClock) AfterFunc(d time.Duration, f func()) func() bool {
	c.mu.Lock()
	c.resets++
	c.lastDur = d
	t := &fakeTimer{deadline: c.now.Add(d), fn: f, active: true}
	c.timers = append(c.timers, t)
	c.mu.Unlock()
	select {
	case c.notify <- struct{}{}:
	default:
	}
	return func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		was := t.active
		t.active = false
		return was
	}
}

func (c *fakeClock) Resets() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.resets
}

func (c *fakeClock) LastDuration() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastDur
}

func (c *fakeClock) WaitResets(want int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if c.Resets() >= want {
			return nil
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			return fmt.Errorf("timed out waiting for %d clock resets (got %d)", want, c.Resets())
		}
		select {
		case <-c.notify:
		case <-time.After(rem):
		}
	}
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	var due []func()
	for _, t := range c.timers {
		if t.active && !t.deadline.After(c.now) {
			t.active = false
			due = append(due, t.fn)
		}
	}
	c.mu.Unlock()
	for _, fn := range due {
		fn()
	}
}

func waitFile(path string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for {
		if b, err := os.ReadFile(path); err == nil {
			if s := strings.TrimSpace(string(b)); s != "" {
				return s, nil
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("timed out waiting for file %s", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func procAlive(pid int) bool {
	if pid <= 1 {
		return false
	}
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return false
	}
	stat := strings.TrimSpace(string(out))
	return stat != "" && !strings.HasPrefix(stat, "Z")
}

func waitProcGone(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if !procAlive(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func installFakeClaude(home, scriptBody string) error {
	binPath := claudecode.RuntimePath(home)
	if err := os.MkdirAll(filepath.Dir(binPath), 0o700); err != nil {
		return err
	}
	full := "#!/bin/sh\n" + scriptBody + "\nexit 0\n"
	if err := os.WriteFile(binPath, []byte(full), 0o755); err != nil {
		return err
	}
	if size, ok := claudecode.RuntimeSize(); ok {
		if err := os.Truncate(binPath, size); err != nil {
			return err
		}
	}
	return os.Chmod(binPath, 0o755)
}

func startClaudeSession(home, root, artifactDir string) (executor.Session, error) {
	ex := claudecode.New(claudecode.Options{
		Home:        home,
		HookCommand: []string{"/bin/true"},
	})
	task := executor.Task{
		Role:   executor.RoleShape,
		Root:   root,
		Brief:  executor.Brief{Stable: "stable", Dynamic: "dynamic"},
		Model:  "claude-sonnet-5-5",
		Effort: "low",
		RunID:  "run-silent-test",
		Home:   home,
		Dir:    artifactDir,
		Schema: json.RawMessage(`{"type":"object"}`),
	}
	return ex.Start(context.Background(), task, nil)
}

const claudePrelude = `
if [ "$1" = "--version" ]; then
  echo "` + claudecode.Version + ` (Claude Code)"
  exit 0
fi
if [ "$1" = "auth" ] && [ "$2" = "status" ]; then
  echo '{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","subscriptionType":"max"}'
  exit 0
fi
cat >/dev/null
SID=""
while [ $# -gt 0 ]; do
  case "$1" in
    --session-id|--resume) SID="$2"; shift 2 ;;
    *) shift ;;
  esac
done
CWD=$(pwd -P)
printf '{"type":"system","subtype":"init","cwd":"%s","session_id":"%s","mcp_servers":[],"model":"claude-sonnet-5-5","permissionMode":"bypassPermissions","apiKeySource":"none","claude_code_version":"` + claudecode.Version + `"}\n' "$CWD" "$SID"
`

type silentOutcome struct {
	Executor       string `json:"executor"`
	Class          string `json:"class"`
	Reason         string `json:"reason"`
	Detail         string `json:"detail"`
	TimeoutMinutes int    `json:"timeout_minutes"`
	EarlyReturn    bool   `json:"early_return"`
	AgentAlive     bool   `json:"agent_alive"`
	ChildAlive     bool   `json:"child_alive"`
}

func runSilentClaude(toolName, toolInputJSON string, spawnChild bool) (silentOutcome, error) {
	dir, err := os.MkdirTemp("", "kogen-silent-claude-")
	if err != nil {
		return silentOutcome{}, err
	}
	defer os.RemoveAll(dir)

	home := filepath.Join(dir, "home")
	root := filepath.Join(dir, "root")
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return silentOutcome{}, err
	}
	if err := os.MkdirAll(state, 0o755); err != nil {
		return silentOutcome{}, err
	}
	agentPIDFile := filepath.Join(state, "agent.pid")
	childPIDFile := filepath.Join(state, "child.pid")

	var extra strings.Builder
	fmt.Fprintf(&extra, "echo $$ > '%s'\n", agentPIDFile)
	if spawnChild {
		fmt.Fprintf(&extra, "sleep 300 >/dev/null 2>&1 &\necho $! > '%s'\n", childPIDFile)
	}
	fmt.Fprintf(&extra, `printf '{"type":"assistant","session_id":"%%s","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_open","name":"%s","input":%s}]}}\n' "$SID"`+"\n", toolName, toolInputJSON)
	extra.WriteString("exec sleep 300\n")

	if err := installFakeClaude(home, claudePrelude+extra.String()); err != nil {
		return silentOutcome{}, err
	}
	sess, err := startClaudeSession(home, root, filepath.Join(dir, "artifacts"))
	if err != nil {
		return silentOutcome{}, fmt.Errorf("start claude: %w", err)
	}
	defer sess.Close()

	clk := newFakeClock()
	ctx, cancel := context.WithTimeout(executor.WithClock(context.Background(), clk), 8*time.Second)
	defer cancel()

	type roundRes struct {
		res executor.RoundResult
		err error
	}
	done := make(chan roundRes, 1)
	go func() {
		r, e := sess.Round(ctx, executor.Input{})
		done <- roundRes{r, e}
	}()

	if err := clk.WaitResets(3, 5*time.Second); err != nil {
		cancel()
		<-done
		return silentOutcome{}, err
	}
	agentPIDStr, err := waitFile(agentPIDFile, 5*time.Second)
	if err != nil {
		cancel()
		<-done
		return silentOutcome{}, err
	}
	agentPID, _ := strconv.Atoi(agentPIDStr)
	var childPID int
	if spawnChild {
		childPIDStr, err := waitFile(childPIDFile, 5*time.Second)
		if err != nil {
			cancel()
			<-done
			return silentOutcome{}, err
		}
		childPID, _ = strconv.Atoi(childPIDStr)
		defer syscall.Kill(childPID, syscall.SIGKILL)
	}
	defer syscall.Kill(agentPID, syscall.SIGKILL)

	clk.Advance(29*time.Minute + 59*time.Second)
	early := false
	select {
	case <-done:
		early = true
		return silentOutcome{Executor: executor.ClaudeCode, EarlyReturn: early}, errors.New("round returned before 30 minutes elapsed")
	case <-time.After(30 * time.Millisecond):
	}

	clk.Advance(time.Second)
	var rr roundRes
	select {
	case rr = <-done:
	case <-time.After(5 * time.Second):
		cancel()
		<-done
		return silentOutcome{}, errors.New("silent round did not end after 30 minutes on test clock")
	}
	if rr.err == nil {
		return silentOutcome{}, errors.New("silent round succeeded instead of failing")
	}
	se, ok := sys.AsError(rr.err)
	if !ok {
		return silentOutcome{}, fmt.Errorf("expected *sys.Error, got %T: %v", rr.err, rr.err)
	}
	agentAlive := !waitProcGone(agentPID, 3*time.Second)
	childAlive := false
	if spawnChild {
		childAlive = !waitProcGone(childPID, 3*time.Second)
	}
	return silentOutcome{
		Executor:       executor.ClaudeCode,
		Class:          se.Class,
		Reason:         se.Reason,
		Detail:         se.Detail,
		TimeoutMinutes: int(clk.LastDuration() / time.Minute),
		EarlyReturn:    early,
		AgentAlive:     agentAlive,
		ChildAlive:     childAlive,
	}, nil
}

func runSilentDetail() (map[string]any, error) {
	// Case 1: finished Read("done.go") then open Bash("go test ./hung-pkg")
	dir, err := os.MkdirTemp("", "kogen-silent-detail-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	home := filepath.Join(dir, "home")
	root := filepath.Join(dir, "root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	script := claudePrelude + `
printf '{"type":"assistant","session_id":"%s","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_done","name":"Read","input":{"file_path":"done.go"}}]}}\n' "$SID"
printf '{"type":"user","session_id":"%s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_done","content":"ok"}]}}\n' "$SID"
printf '{"type":"assistant","session_id":"%s","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_hung","name":"Bash","input":{"command":"go test ./hung-pkg"}}]}}\n' "$SID"
exec sleep 300
`
	if err := installFakeClaude(home, script); err != nil {
		return nil, err
	}
	sess, err := startClaudeSession(home, root, filepath.Join(dir, "artifacts"))
	if err != nil {
		return nil, err
	}
	defer sess.Close()

	clk := newFakeClock()
	ctx, cancel := context.WithTimeout(executor.WithClock(context.Background(), clk), 8*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, e := sess.Round(ctx, executor.Input{})
		done <- e
	}()
	// Resets: 1 initial + 2 init + 3 Read start + 4 Read result + 5 Bash start
	if err := clk.WaitResets(5, 5*time.Second); err != nil {
		cancel()
		<-done
		return nil, err
	}
	clk.Advance(30 * time.Minute)
	var cmdErr error
	select {
	case cmdErr = <-done:
	case <-time.After(5 * time.Second):
		cancel()
		<-done
		return nil, errors.New("command silent round did not end")
	}
	seCmd, ok := sys.AsError(cmdErr)
	if !ok {
		return nil, fmt.Errorf("expected *sys.Error, got %v", cmdErr)
	}

	// Case 2: open Read("pkg/slow/server.go")
	pathOut, err := runSilentClaude("Read", `{"file_path":"pkg/slow/server.go"}`, false)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"command_case": map[string]any{
			"class":  seCmd.Class,
			"reason": seCmd.Reason,
			"detail": seCmd.Detail,
		},
		"path_case": map[string]any{
			"class":  pathOut.Class,
			"reason": pathOut.Reason,
			"detail": pathOut.Detail,
		},
	}, nil
}

type busyOutcome struct {
	Executor             string          `json:"executor"`
	Ending               executor.Ending `json:"ending"`
	Structured           json.RawMessage `json:"structured"`
	TotalAdvancedMinutes int             `json:"total_advanced_minutes"`
}

func runBusyClaude() (busyOutcome, error) {
	dir, err := os.MkdirTemp("", "kogen-busy-claude-")
	if err != nil {
		return busyOutcome{}, err
	}
	defer os.RemoveAll(dir)

	home := filepath.Join(dir, "home")
	root := filepath.Join(dir, "root")
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return busyOutcome{}, err
	}
	if err := os.MkdirAll(state, 0o755); err != nil {
		return busyOutcome{}, err
	}
	script := claudePrelude + fmt.Sprintf(`
while [ ! -f '%s/go-1' ]; do sleep 0.01; done
printf '{"type":"assistant","session_id":"%%s","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"Bash","input":{"command":"echo step1"}}]}}\n' "$SID"
while [ ! -f '%s/go-2' ]; do sleep 0.01; done
printf '{"type":"user","session_id":"%%s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"step1"}]}}\n' "$SID"
while [ ! -f '%s/go-3' ]; do sleep 0.01; done
printf '{"type":"result","subtype":"success","is_error":false,"num_turns":1,"session_id":"%%s","result":"ok","terminal_reason":"completed","structured_output":{"verdict":"claude-busy-ok"}}\n' "$SID"
`, state, state, state)

	if err := installFakeClaude(home, script); err != nil {
		return busyOutcome{}, err
	}
	sess, err := startClaudeSession(home, root, filepath.Join(dir, "artifacts"))
	if err != nil {
		return busyOutcome{}, err
	}
	defer sess.Close()

	clk := newFakeClock()
	ctx, cancel := context.WithTimeout(executor.WithClock(context.Background(), clk), 8*time.Second)
	defer cancel()
	type roundRes struct {
		res executor.RoundResult
		err error
	}
	done := make(chan roundRes, 1)
	go func() {
		r, e := sess.Round(ctx, executor.Input{})
		done <- roundRes{r, e}
	}()

	totalMins := 0
	for step := 1; step <= 3; step++ {
		if err := clk.WaitResets(step+1, 5*time.Second); err != nil {
			cancel()
			<-done
			return busyOutcome{}, err
		}
		clk.Advance(20 * time.Minute)
		totalMins += 20
		if err := os.WriteFile(filepath.Join(state, fmt.Sprintf("go-%d", step)), []byte("1"), 0o600); err != nil {
			cancel()
			<-done
			return busyOutcome{}, err
		}
	}
	var rr roundRes
	select {
	case rr = <-done:
	case <-time.After(5 * time.Second):
		cancel()
		<-done
		return busyOutcome{}, errors.New("busy claude round did not finish")
	}
	if rr.err != nil {
		return busyOutcome{}, fmt.Errorf("busy claude round failed: %w", rr.err)
	}
	return busyOutcome{
		Executor:             executor.ClaudeCode,
		Ending:               rr.res.Ending,
		Structured:           rr.res.Structured,
		TotalAdvancedMinutes: totalMins,
	}, nil
}

func runSilentAntigravity() (silentOutcome, error) {
	dir, err := os.MkdirTemp("", "kogen-silent-agy-")
	if err != nil {
		return silentOutcome{}, err
	}
	defer os.RemoveAll(dir)

	binDir := filepath.Join(dir, "bin")
	root := filepath.Join(dir, "root")
	state := filepath.Join(dir, "state")
	for _, p := range []string{binDir, root, state} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return silentOutcome{}, err
		}
	}
	agentPIDFile := filepath.Join(state, "agent.pid")
	childPIDFile := filepath.Join(state, "child.pid")
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--version" ]; then echo "1.0.0-fake"; exit 0; fi
cat >/dev/null
echo $$ > '%s'
sleep 300 >/dev/null 2>&1 &
echo $! > '%s'
echo '{"event":"init","init":{"permission_mode":"always-proceed"}}'
echo '{"event":"step_update","step_update":{"step_id":"s1","step_type":"tool","state":"ACTIVE","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"./wait-local-http --agy-hang"}}}}'
exec sleep 300
`, agentPIDFile, childPIDFile)
	if err := os.WriteFile(filepath.Join(binDir, "agy"), []byte(script), 0o755); err != nil {
		return silentOutcome{}, err
	}
	origPath := os.Getenv("PATH")
	os.Setenv("PATH", binDir+string(os.PathListSeparator)+origPath)
	defer os.Setenv("PATH", origPath)

	task := executor.Task{
		Role:   executor.RoleShape,
		Root:   root,
		Brief:  executor.Brief{Stable: "stable", Dynamic: "dynamic"},
		Model:  "test-model",
		Effort: "low",
		RunID:  "run-silent-agy",
		Schema: json.RawMessage(`{"type":"object"}`),
	}
	sess, err := antigravity.New().Start(context.Background(), task, nil)
	if err != nil {
		return silentOutcome{}, fmt.Errorf("start agy: %w", err)
	}
	defer sess.Close()

	clk := newFakeClock()
	ctx, cancel := context.WithTimeout(executor.WithClock(context.Background(), clk), 8*time.Second)
	defer cancel()
	type roundRes struct {
		res executor.RoundResult
		err error
	}
	done := make(chan roundRes, 1)
	go func() {
		r, e := sess.Round(ctx, executor.Input{})
		done <- roundRes{r, e}
	}()

	if err := clk.WaitResets(3, 5*time.Second); err != nil {
		cancel()
		<-done
		return silentOutcome{}, err
	}
	agentPIDStr, err := waitFile(agentPIDFile, 5*time.Second)
	if err != nil {
		cancel()
		<-done
		return silentOutcome{}, err
	}
	childPIDStr, err := waitFile(childPIDFile, 5*time.Second)
	if err != nil {
		cancel()
		<-done
		return silentOutcome{}, err
	}
	agentPID, _ := strconv.Atoi(agentPIDStr)
	childPID, _ := strconv.Atoi(childPIDStr)
	defer syscall.Kill(agentPID, syscall.SIGKILL)
	defer syscall.Kill(childPID, syscall.SIGKILL)

	clk.Advance(30 * time.Minute)
	var rr roundRes
	select {
	case rr = <-done:
	case <-time.After(5 * time.Second):
		cancel()
		<-done
		return silentOutcome{}, errors.New("silent agy round did not end after 30 minutes on test clock")
	}
	if rr.err == nil {
		return silentOutcome{}, errors.New("silent agy round succeeded instead of failing")
	}
	se, ok := sys.AsError(rr.err)
	if !ok {
		return silentOutcome{}, fmt.Errorf("expected *sys.Error, got %T: %v", rr.err, rr.err)
	}
	return silentOutcome{
		Executor:       executor.Antigravity,
		Class:          se.Class,
		Reason:         se.Reason,
		Detail:         se.Detail,
		TimeoutMinutes: int(clk.LastDuration() / time.Minute),
		AgentAlive:     !waitProcGone(agentPID, 3*time.Second),
		ChildAlive:     !waitProcGone(childPID, 3*time.Second),
	}, nil
}

func runBusyAntigravity() (busyOutcome, error) {
	dir, err := os.MkdirTemp("", "kogen-busy-agy-")
	if err != nil {
		return busyOutcome{}, err
	}
	defer os.RemoveAll(dir)

	binDir := filepath.Join(dir, "bin")
	root := filepath.Join(dir, "root")
	state := filepath.Join(dir, "state")
	for _, p := range []string{binDir, root, state} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return busyOutcome{}, err
		}
	}
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--version" ]; then echo "1.0.0-fake"; exit 0; fi
cat >/dev/null
echo '{"event":"init","init":{"permission_mode":"always-proceed"}}'
while [ ! -f '%s/go-1' ]; do sleep 0.01; done
echo '{"event":"step_update","step_update":{"step_id":"s1","step_type":"tool","state":"ACTIVE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"a.go"}}}}'
while [ ! -f '%s/go-2' ]; do sleep 0.01; done
echo '{"event":"step_update","step_update":{"step_id":"s1","step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"a.go"}}}}'
while [ ! -f '%s/go-3' ]; do sleep 0.01; done
echo '{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-busy","structured_output":{"verdict":"agy-busy-ok"},"usage":{"input_tokens":10,"output_tokens":5,"cache_read_tokens":0}}}'
`, state, state, state)
	if err := os.WriteFile(filepath.Join(binDir, "agy"), []byte(script), 0o755); err != nil {
		return busyOutcome{}, err
	}
	origPath := os.Getenv("PATH")
	os.Setenv("PATH", binDir+string(os.PathListSeparator)+origPath)
	defer os.Setenv("PATH", origPath)

	task := executor.Task{
		Role:   executor.RoleShape,
		Root:   root,
		Brief:  executor.Brief{Stable: "stable", Dynamic: "dynamic"},
		Model:  "test-model",
		Effort: "low",
		RunID:  "run-busy-agy",
		Schema: json.RawMessage(`{"type":"object"}`),
	}
	sess, err := antigravity.New().Start(context.Background(), task, nil)
	if err != nil {
		return busyOutcome{}, err
	}
	defer sess.Close()

	clk := newFakeClock()
	ctx, cancel := context.WithTimeout(executor.WithClock(context.Background(), clk), 8*time.Second)
	defer cancel()
	type roundRes struct {
		res executor.RoundResult
		err error
	}
	done := make(chan roundRes, 1)
	go func() {
		r, e := sess.Round(ctx, executor.Input{})
		done <- roundRes{r, e}
	}()

	totalMins := 0
	for step := 1; step <= 3; step++ {
		if err := clk.WaitResets(step+1, 5*time.Second); err != nil {
			cancel()
			<-done
			return busyOutcome{}, err
		}
		clk.Advance(20 * time.Minute)
		totalMins += 20
		if err := os.WriteFile(filepath.Join(state, fmt.Sprintf("go-%d", step)), []byte("1"), 0o600); err != nil {
			cancel()
			<-done
			return busyOutcome{}, err
		}
	}
	var rr roundRes
	select {
	case rr = <-done:
	case <-time.After(5 * time.Second):
		cancel()
		<-done
		return busyOutcome{}, errors.New("busy agy round did not finish")
	}
	if rr.err != nil {
		return busyOutcome{}, fmt.Errorf("busy agy round failed: %w", rr.err)
	}
	return busyOutcome{
		Executor:             executor.Antigravity,
		Ending:               rr.res.Ending,
		Structured:           rr.res.Structured,
		TotalAdvancedMinutes: totalMins,
	}, nil
}

func runEveryExecutor() (map[string]any, error) {
	sc, err := runSilentClaude("Bash", `{"command":"./wait-local-http --claude-hang"}`, true)
	if err != nil {
		return nil, fmt.Errorf("claudecode silent: %w", err)
	}
	bc, err := runBusyClaude()
	if err != nil {
		return nil, fmt.Errorf("claudecode busy: %w", err)
	}
	sa, err := runSilentAntigravity()
	if err != nil {
		return nil, fmt.Errorf("antigravity silent: %w", err)
	}
	ba, err := runBusyAntigravity()
	if err != nil {
		return nil, fmt.Errorf("antigravity busy: %w", err)
	}
	return map[string]any{
		"claudecode":  map[string]any{"silent": sc, "busy": bc},
		"antigravity": map[string]any{"silent": sa, "busy": ba},
	}, nil
}

func runDeadlineActive() (map[string]any, error) {
	// Claude Code with task deadline while actively emitting events.
	dir, err := os.MkdirTemp("", "kogen-deadline-active-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	home := filepath.Join(dir, "home")
	root := filepath.Join(dir, "root")
	binDir := filepath.Join(dir, "bin")
	for _, p := range []string{home, root, binDir} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return nil, err
		}
	}
	claudeScript := claudePrelude + `
i=0
while [ "$i" -lt 100 ]; do
  printf '{"type":"assistant","session_id":"%s","message":{"role":"assistant","content":[{"type":"text","text":"tick"}]}}\n' "$SID"
  sleep 0.05
  i=$((i + 1))
done
`
	if err := installFakeClaude(home, claudeScript); err != nil {
		return nil, err
	}
	exCC := claudecode.New(claudecode.Options{Home: home, HookCommand: []string{"/bin/true"}})
	taskCC := executor.Task{
		Role:     executor.RoleShape,
		Root:     root,
		Brief:    executor.Brief{Stable: "stable", Dynamic: "dynamic"},
		Model:    "claude-sonnet-5-5",
		Effort:   "low",
		RunID:    "run-deadline-cc",
		Home:     home,
		Dir:      filepath.Join(dir, "artifacts"),
		Schema:   json.RawMessage(`{"type":"object"}`),
		Deadline: time.Now().Add(350 * time.Millisecond),
	}
	sessCC, err := exCC.Start(context.Background(), taskCC, nil)
	if err != nil {
		return nil, fmt.Errorf("start claude deadline: %w", err)
	}
	defer sessCC.Close()
	_, errCC := sessCC.Round(context.Background(), executor.Input{})
	seCC, okCC := sys.AsError(errCC)
	if !okCC {
		return nil, fmt.Errorf("claude deadline expected *sys.Error, got %v", errCC)
	}

	// Antigravity with task deadline while actively emitting events.
	agyScript := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "1.0.0-fake"; exit 0; fi
cat >/dev/null
echo '{"event":"init","init":{"permission_mode":"always-proceed"}}'
i=0
while [ "$i" -lt 100 ]; do
  echo '{"event":"step_update","step_update":{"step_type":"thought","state":"ACTIVE"}}'
  sleep 0.05
  i=$((i + 1))
done
`
	if err := os.WriteFile(filepath.Join(binDir, "agy"), []byte(agyScript), 0o755); err != nil {
		return nil, err
	}
	origPath := os.Getenv("PATH")
	os.Setenv("PATH", binDir+string(os.PathListSeparator)+origPath)
	defer os.Setenv("PATH", origPath)

	taskAgy := executor.Task{
		Role:     executor.RoleShape,
		Root:     root,
		Brief:    executor.Brief{Stable: "stable", Dynamic: "dynamic"},
		Model:    "test-model",
		Effort:   "low",
		RunID:    "run-deadline-agy",
		Schema:   json.RawMessage(`{"type":"object"}`),
		Deadline: time.Now().Add(350 * time.Millisecond),
	}
	sessAgy, err := antigravity.New().Start(context.Background(), taskAgy, nil)
	if err != nil {
		return nil, fmt.Errorf("start agy deadline: %w", err)
	}
	defer sessAgy.Close()
	_, errAgy := sessAgy.Round(context.Background(), executor.Input{})
	seAgy, okAgy := sys.AsError(errAgy)
	if !okAgy {
		return nil, fmt.Errorf("agy deadline expected *sys.Error, got %v", errAgy)
	}
	return map[string]any{
		"claudecode":  map[string]any{"class": seCC.Class, "reason": seCC.Reason, "detail": seCC.Detail},
		"antigravity": map[string]any{"class": seAgy.Class, "reason": seAgy.Reason, "detail": seAgy.Detail},
	}, nil
}
