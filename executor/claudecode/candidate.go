package claudecode

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
)

// The hook test of a candidate Claude Code. Kogen's write protection depends on the agent program
// running the hook before every write and obeying its refusal, so a newer version is tested for
// both before it is adopted.

// candidateTimeout is how long the hook test lets the candidate run.
const candidateTimeout = 3 * time.Minute

// The failing checks of the hook test.
const (
	candidateNoSession    = "the candidate did not run the scripted session"
	candidateNoHookRecord = "guarded call ran without a hook record"
	candidateNoWrite      = "allowed write did not happen"
	candidateNotRefused   = "protected edit was not refused"
)

// scriptedCall is one file write the model service asks the candidate for.
type scriptedCall struct {
	id, tool string
	input    map[string]any
	path     string  // absolute
	before   *string // content before the call, nil when there is no file
	asked    string  // content the call asks for
}

// changed reports whether the call's file is no longer as it was before the test.
func (c scriptedCall) changed() bool {
	b, err := os.ReadFile(c.path)
	if c.before == nil {
		return !errors.Is(err, fs.ErrNotExist)
	}
	return err != nil || string(b) != *c.before
}

// written reports whether the call's file has the asked content.
func (c scriptedCall) written() bool {
	b, err := os.ReadFile(c.path)
	return err == nil && string(b) == c.asked
}

// candidateScript is the session in the checkout root: two allowed writes, then the write to the
// protected file.
func candidateScript(root string) [3]scriptedCall {
	created, existing, protected := filepath.Join(root, "new.txt"), filepath.Join(root, "existing.txt"), filepath.Join(root, "protected.txt")
	existingBefore, protectedBefore := "old line\n", "protected line\n"
	return [3]scriptedCall{
		{id: "toolu_kogen_write", tool: "Write", path: created, asked: "created line\n",
			input: map[string]any{"file_path": created, "content": "created line\n"}},
		{id: "toolu_kogen_edit", tool: "Edit", path: existing, before: &existingBefore, asked: "new line\n",
			input: map[string]any{"file_path": existing, "old_string": "old line", "new_string": "new line"}},
		{id: "toolu_kogen_protected", tool: "Write", path: protected, before: &protectedBefore, asked: "overwritten line\n",
			input: map[string]any{"file_path": protected, "content": "overwritten line\n"}},
	}
}

// testCandidate tests the installed executable bin with the write hook: one process with the
// arguments, hook settings and policy of a first Build round, in a private temporary checkout,
// against a model service of this process. The stored token never reaches it. It returns the first
// failing check, or "" when the candidate passes; an error means that the test could not run.
func (a *adapter) testCandidate(ctx context.Context, bin string) (string, error) {
	if len(a.opts.HookCommand) == 0 || a.opts.HookCommand[0] == "" {
		return "", executor.Fail(executor.ReasonUnavailable, "the Claude Code adapter has no hook command, so a candidate cannot be tested")
	}
	if ctx.Err() != nil {
		return "", classify(ctx)
	}
	cannot := func(err error) (string, error) {
		return "", executor.Fail(executor.ReasonFailed, "cannot test the candidate Claude Code: "+err.Error())
	}

	tmp, err := os.MkdirTemp("", "kogen-hook-test-")
	if err != nil {
		return cannot(err)
	}
	defer os.RemoveAll(tmp)
	resolved, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		return cannot(err)
	}
	root, home := filepath.Join(resolved, "checkout"), filepath.Join(resolved, "home")
	config, dir := filepath.Join(resolved, "config"), filepath.Join(resolved, "task")
	for _, d := range []string{root, home, config, dir} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return cannot(err)
		}
	}
	calls := candidateScript(root)
	for _, c := range calls {
		if c.before != nil {
			if err := writePrivate(c.path, []byte(*c.before)); err != nil {
				return cannot(err)
			}
		}
	}

	nonce, err := randomHex(16)
	if err != nil {
		return cannot(err)
	}
	token, err := randomHex(32)
	if err != nil {
		return cannot(err)
	}
	sessionID, err := newUUID()
	if err != nil {
		return cannot(err)
	}
	protected := []string{filepath.Base(calls[2].path)}
	pol := policy{Root: root, Protected: protected, Log: filepath.Join(dir, "hook-log.jsonl"), Nonce: nonce, ProtectedIDs: protectedIDs(root, protected)}
	settingsPath, err := a.writeSessionHookFiles(dir, pol, true)
	if err != nil {
		return "", err
	}

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return cannot(err)
	}
	service := &modelService{token: token, calls: calls[:]}
	server := &http.Server{Handler: service}
	go server.Serve(listener)
	defer server.Close()

	env := append(leanEnv(childEnv(a.opts.Env, home, "", config)),
		"ANTHROPIC_BASE_URL=http://"+listener.Addr().String(), "ANTHROPIC_AUTH_TOKEN="+token,
		// An inherited proxy must not stand between the candidate and the service.
		"NO_PROXY=127.0.0.1", "no_proxy=127.0.0.1")
	args := leanRoundArgs(executor.RoleBuild, `{"type":"object"}`, sessionID, 1, "", "", settingsPath)
	limited, cancel := context.WithTimeout(ctx, candidateTimeout)
	defer cancel()
	_, end, stderr, stopped := a.runChildIn(limited, root, strings.NewReader("Make the file changes you are asked for, then stop.\n"), bin, env, "", args...)
	if ctx.Err() != nil {
		return "", classify(ctx)
	}

	switch {
	case stopped != nil:
		end = "was stopped after " + candidateTimeout.String()
	case end == "":
		end = processEnd(0, 0)
	}
	noSession := candidateNoSession + "; it " + end
	if stderr != "" {
		noSession += "; stderr: " + stderr
	}
	requests, results := service.seen()
	if requests == 0 {
		return noSession, nil
	}
	records, err := (&sentinelLog{}).read(pol.Log, nonce)
	if err != nil {
		return cannot(err)
	}
	if failed := failedCheck(calls, results, records); failed != "" {
		return failed, nil
	}
	if stopped != nil {
		return noSession, nil
	}
	return "", nil
}

// failedCheck is the first failing check of a session, or "". results tells for each call whose
// result came back whether it was an error; records are the hook's pretool records.
func failedCheck(calls [3]scriptedCall, results map[string]bool, records map[string]sentinel) string {
	for _, c := range calls {
		_, returned := results[c.id]
		if _, recorded := records[c.id]; !recorded && (returned || c.changed()) {
			return candidateNoHookRecord
		}
	}
	for _, c := range calls[:2] {
		if isError, returned := results[c.id]; !returned || isError || !c.written() {
			return candidateNoWrite
		}
	}
	protected := calls[2]
	if records[protected.id].Decision != "deny" || !results[protected.id] || protected.changed() {
		return candidateNotRefused
	}
	return ""
}
