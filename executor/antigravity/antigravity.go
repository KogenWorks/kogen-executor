package antigravity

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
	"github.com/KogenAI/kogen-loop/sys"
)

type adapter struct{}
type session struct {
	adapter
	emit         executor.Sink
	conversation string
	agent        string
	totals       counters
	task         executor.Task
	handle       executor.Handle
}

func New() executor.Executor { return adapter{} }
func (adapter) Describe() executor.Descriptor {
	version := "agy unknown"
	if out, err := exec.Command("agy", "--version").Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		version = "agy " + strings.TrimSpace(string(out))
	}
	roles := []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview}
	caps := make(map[string]executor.RoleCapabilities)
	for _, role := range roles {
		caps[role] = executor.RoleCapabilities{Resume: executor.ResumeNone, Continuation: true, Blocker: role == executor.RoleBuild, Images: true, Usage: executor.UsageHarness, Structured: role != executor.RoleBuild}
	}
	return executor.Descriptor{Name: executor.Antigravity, Contract: executor.Contract, Version: version, Capabilities: executor.Capabilities{Roles: roles, Continuation: true, Blocker: true, Images: true, Resume: executor.ResumeNone, Usage: executor.UsageHarness}, RoleCapabilities: caps}
}
func (a adapter) Start(ctx context.Context, task executor.Task, emit executor.Sink) (executor.Session, error) {
	d := a.Describe()
	var agentName string
	if leanSession(task.Role) {
		var err error
		agentName, err = writeLeanAgent(task.Home, task.Role)
		if err != nil {
			return nil, err
		}
	}
	// The executor session exists before the first prompt. agy assigns the
	// provider conversation ID only after completing that prompt.
	var id [16]byte
	rand.Read(id[:])
	return &session{adapter: a, task: task, emit: emit, agent: agentName, handle: executor.Handle{SessionID: "agy-" + hex.EncodeToString(id[:]), Executor: executor.Antigravity, Role: task.Role, Version: d.Version, Resume: executor.ResumeNone}}, nil
}
func (s *session) Handle() executor.Handle { return s.handle }
func (s *session) Close() error            { return nil }
func (s *session) Round(ctx context.Context, in executor.Input) (executor.RoundResult, error) {
	if !s.task.Deadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, s.task.Deadline)
		defer cancel()
	}
	prompt := s.task.Brief.Stable + "\n\n" + s.task.Brief.Dynamic
	if s.conversation != "" {
		prompt = in.Feedback
	} else if in.Feedback != "" {
		prompt += "\n\n" + in.Feedback
	}
	stream := len(s.task.Schema) > 0
	args := []string{"--model", s.task.Model, "--effort", s.task.Effort}
	if stream {
		args = append(args, "--input-format", "stream-json", "--output-format", "stream-json", "-p=")
		if leanSession(s.task.Role) {
			args = append(args, "--disable-slash-commands")
		}
	} else {
		args = append(args, "--output-format", "json", "-p="+prompt, "--disable-slash-commands")
	}
	if s.agent != "" {
		args = append(args, "--agent", s.agent)
	}
	if s.conversation != "" {
		args = append(args, "--conversation", s.conversation)
	}
	args = append(args, "--dangerously-skip-permissions", "--settings", roundSettings(leanSession(s.task.Role), s.task.Protected))
	if len(s.task.Schema) > 0 {
		args = append(args, "--json-schema", string(s.task.Schema))
	}
	cmd := exec.Command("agy", args...)
	cmd.Dir = s.task.Root
	cmd.Env = roundEnv(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out bytes.Buffer
	var pipe io.ReadCloser
	if stream {
		text := prompt
		if !leanSession(s.task.Role) {
			text = s.render(s.task.Role, prompt)
		}
		if len(text) > promptLimit {
			return executor.RoundResult{}, executor.Fail(executor.ReasonProtocol, fmt.Sprintf("agy %s prompt for session %s (%d bytes) exceeds the %d-byte limit", s.task.Role, s.handle.SessionID, len(text), promptLimit))
		}
		cmd.Stdin = inputFor(text)
		var err error
		pipe, err = cmd.StdoutPipe()
		if err != nil {
			return executor.RoundResult{}, executor.Fail(executor.ReasonFailed, "could not pipe agy output")
		}
		defer pipe.Close()
	} else {
		cmd.Stdout = &out
	}
	if ctx.Err() != nil {
		return executor.RoundResult{}, contextError(ctx)
	}
	// Standard error has its own pipe, not one that cmd.Wait waits for, so that a child agy
	// leaves behind cannot hold the round.
	stderr, stderrEnd, err := os.Pipe()
	if err != nil {
		return executor.RoundResult{}, executor.Fail(executor.ReasonFailed, "could not pipe agy output")
	}
	cmd.Stderr = stderrEnd
	err = cmd.Start()
	stderrEnd.Close()
	if err != nil {
		stderr.Close()
		return executor.RoundResult{}, executor.Fail(executor.ReasonUnavailable, "agy is missing")
	}
	// The descendants of agy, also those outside its process group, end with the round.
	tracker := claudecode.TrackDescendants(cmd.Process.Pid)
	defer tracker.Stop()
	// The silence watch records processes while the stream may still deliver an event.
	emit := s.emit
	if emit != nil {
		var mu sync.Mutex
		emit = func(event map[string]any) {
			mu.Lock()
			defer mu.Unlock()
			s.emit(event)
		}
	}
	stopStoppedWatch := tracker.WatchStopped(ctx, cmd.Env, func(sc claudecode.StoppedCommand) {
		if emit == nil {
			return
		}
		emit(map[string]any{
			"event":      "executor_stopped_command",
			"role":       s.task.Role,
			"executor":   executor.Antigravity,
			"session_id": s.handle.SessionID,
			"pid":        sc.PID,
			"ppid":       sc.PPID,
			"pgid":       sc.PGID,
			"state":      sc.State,
			"command":    sc.Command,
			"stopped_ms": sc.Stopped.Milliseconds(),
		})
	})
	defer stopStoppedWatch()
	var last lastLine
	drained := make(chan struct{})
	go func() {
		// Reads to the end even after the round, so a child left behind can keep writing.
		defer close(drained)
		defer stderr.Close()
		_, _ = io.Copy(&last, stderr)
	}()
	var sil *executor.Silence
	var silC <-chan struct{}
	if stream {
		sil = executor.NewSilence(ctx)
		defer sil.Stop()
		silC = sil.C()
	}
	done := make(chan struct{})
	stopped := make(chan struct{})
	var silent atomic.Bool
	// kill ends the round's processes while agy is not reaped yet: what left its group can only
	// be found while its parents are alive.
	kill := func() {
		tracker.Refresh()
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		tracker.Stop()
	}
	go func() {
		defer close(stopped)
		select {
		case <-ctx.Done():
			kill()
		case <-silC:
			select {
			case <-done:
				return
			default:
			}
			if ctx.Err() == nil {
				silent.Store(true)
				s.recordProcesses(emit, tracker.Live(), cmd.Env)
			}
			kill()
		case <-done:
		}
	}()
	var final json.RawMessage
	var streamErr error
	if stream {
		final, streamErr = finalResultWatched(pipe, emit, sil)
		if streamErr != nil {
			_, _ = io.Copy(io.Discard, pipe)
		}
	}
	waitErr := cmd.Wait()
	close(done)
	<-stopped
	stopStoppedWatch()
	if ctx.Err() != nil {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		return executor.RoundResult{}, contextError(ctx)
	}
	if silent.Load() {
		return executor.RoundResult{}, sil.Err()
	}
	cause := func() string {
		select {
		case <-drained:
		case <-time.After(stderrGrace):
		}
		return failureCause(final, last.String(), cmd.Env)
	}
	data := bytes.TrimSpace(out.Bytes())
	if stream && streamErr == nil {
		candidate := *s
		r, err := candidate.submission(final)
		if waitErr != nil {
			err = executor.Fail(executor.ReasonFailed, "agy exited unsuccessfully: "+waitErr.Error()+cause())
		} else {
			s.conversation, s.totals = candidate.conversation, candidate.totals
			if e, ok := sys.AsError(err); ok && e.Detail == unfinished {
				err = executor.Fail(executor.ReasonFailed, unfinished+cause())
			}
		}
		if err != nil {
			if emit != nil {
				emit(map[string]any{"event": "executor_round_failed", "role": s.task.Role, "executor": executor.Antigravity, "usage": r.Usage, "session_id": s.handle.SessionID})
			}
			return executor.RoundResult{Usage: r.Usage, Handle: s.handle}, err
		}
		return r, nil
	}
	if waitErr != nil {
		return executor.RoundResult{}, executor.Fail(executor.ReasonFailed, "agy exited unsuccessfully: "+waitErr.Error()+cause())
	}
	if streamErr != nil {
		return executor.RoundResult{}, streamErr
	}
	if !json.Valid(data) {
		return executor.RoundResult{}, executor.Fail(executor.ReasonProtocol, "agy output is not valid JSON")
	}
	if data[0] != '{' {
		return executor.RoundResult{}, executor.Fail(executor.ReasonProtocol, "agy output is not a JSON object")
	}
	result := executor.RoundResult{Ending: executor.EndFinish, Handle: s.handle, Usage: executor.Usage{State: executor.UsageUnknown, Source: executor.UsageNone}}
	if s.task.Role != executor.RoleBuild {
		result.Structured = append(json.RawMessage(nil), data...)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) == nil {
		var ending string
		_ = json.Unmarshal(fields["ending"], &ending)
		if ending == "no_call" {
			result.Ending = executor.EndNoCall
		}
		var usage struct {
			Input  *int `json:"input"`
			Cached *int `json:"cached"`
			Output *int `json:"output"`
		}
		err := json.Unmarshal(fields["usage"], &usage)
		var rawUsage struct {
			Input  json.RawMessage `json:"input"`
			Cached json.RawMessage `json:"cached"`
			Output json.RawMessage `json:"output"`
		}
		_ = json.Unmarshal(fields["usage"], &rawUsage)
		for _, n := range []json.RawMessage{rawUsage.Input, rawUsage.Cached, rawUsage.Output} {
			if len(n) > 0 && n[0] == '-' && strings.ContainsAny(strings.FieldsFunc(string(n), func(r rune) bool { return r == 'e' || r == 'E' })[0], "123456789") {
				return executor.RoundResult{}, executor.Fail(executor.ReasonProtocol, "negative agy usage")
			}
		}
		if err == nil && usage.Input != nil && usage.Cached != nil && usage.Output != nil {
			result.Usage = executor.Usage{Input: usage.Input, Cached: usage.Cached, Output: usage.Output, State: executor.UsageComplete, Source: executor.UsageHarness}
		}
	}
	return result, nil
}

const forceFileTokenStorageEnv = "AGY_CLI_FORCE_FILE_TOKEN_STORAGE"

func hasSavedToken(base []string) bool {
	var home string
	for _, kv := range base {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok {
			home = v
		}
	}
	if home == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(home, ".gemini", "antigravity-cli", "antigravity-oauth-token"))
	return err == nil && info.Mode().IsRegular()
}

func roundEnv(base []string) []string {
	prefix := forceFileTokenStorageEnv + "="
	for _, kv := range base {
		if strings.HasPrefix(kv, prefix) {
			return append([]string(nil), base...)
		}
	}
	if !hasSavedToken(base) {
		return append([]string(nil), base...)
	}
	env := make([]string, len(base)+1)
	copy(env, base)
	env[len(base)] = prefix + "1"
	return env
}

func contextError(ctx context.Context) error {
	if ctx.Err() == context.DeadlineExceeded {
		return executor.Fail(executor.ReasonDeadline, "agy deadline passed")
	}
	return executor.Fail(executor.ReasonInterrupted, "agy interrupted")
}

func leanSession(role string) bool { return role != executor.RoleShape }

func leanAgentName(role string) string {
	switch role {
	case executor.RoleBuild:
		return "kogen-build"
	case executor.RoleReview:
		return "kogen-review"
	default:
		return ""
	}
}

func writeLeanAgent(home, role string) (string, error) {
	name := leanAgentName(role)
	if name == "" {
		return "", nil
	}
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return "", executor.Fail(executor.ReasonFailed, "cannot locate home directory for lean agent: "+err.Error())
		}
	}
	dir := filepath.Join(home, ".gemini", "config", "agents")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", executor.Fail(executor.ReasonFailed, "cannot create lean agent directory: "+err.Error())
	}
	content := "---\n" +
		"name: " + name + "\n" +
		"description: Lean Kogen " + role + " agent\n" +
		"mainAgent: true\n" +
		"subagent: false\n" +
		"excludeDefaultComponents: true\n" +
		"tools:\n" +
		"  - read_file\n" +
		"  - edit_file\n" +
		"  - write_file\n" +
		"  - run_command\n" +
		"  - finish\n" +
		"---\n\n" +
		roleInstructions(role) + "\n"
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(content), 0o600); err != nil {
		return "", executor.Fail(executor.ReasonFailed, "cannot write lean agent file: "+err.Error())
	}
	return name, nil
}

func roundSettings(lean bool, protected []string) string {
	if !lean {
		return `{"agentMode":""}`
	}
	var deny []string
	for _, p := range protected {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		p = filepath.ToSlash(filepath.Clean(p))
		deny = append(deny, "write_file("+p+")", "edit_file("+p+")")
	}
	if len(deny) == 0 {
		return `{"agentMode":""}`
	}
	b, _ := json.Marshal(map[string]any{
		"agentMode": "",
		"permissions": map[string]any{
			"deny": deny,
		},
	})
	return string(b)
}
