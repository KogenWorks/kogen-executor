package claudecode

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/conformance"
	"github.com/KogenAI/kogen-loop/sys"
)

type harness struct {
	t      *testing.T
	f      *fakeEnv
	root   string
	task   executor.Task
	events []map[string]any
	// tune adjusts the adapter's fixed values that a test cannot wait out.
	tune func(*adapter)
}

func oneRound(r conformance.RoundScript) conformance.Script {
	return conformance.Script{Name: "unit", Rounds: []conformance.RoundScript{r}}
}

var finishRound = conformance.RoundScript{End: "finish", Claim: "done", Usage: &conformance.ScriptUsage{Input: 120, Cached: 20, Output: 30}}

// buildSchema is the schema the harness's Build task hands the adapter, as a Build phase hands its
// own (kogen-build's build.SubmissionSchema): the adapter passes it on unchanged.
const buildSchema = `{"type":"object","properties":{"summary":{"type":"string"},"blocker":{"type":"object"}},"additionalProperties":false}`

func newHarness(t *testing.T, cfg fakeConfig) *harness {
	t.Helper()
	root := conformance.NewCheckout(t)
	h := &harness{t: t, f: newFake(t, cfg), root: root}
	h.task = executor.Task{
		Role: executor.RoleBuild, Root: root, Protected: []string{conformance.ProtectedPath},
		Model: "claude-sonnet-5-5", Effort: "high", RunID: "run-1", MaxRounds: 6,
		Brief: executor.Brief{Stable: "STABLE brief", Dynamic: "DYNAMIC files"},
		Home:  t.TempDir(), Dir: filepath.Join(t.TempDir(), "executor"), Schema: json.RawMessage(buildSchema),
	}
	return h
}

func (h *harness) start(opts Options) (executor.Session, error) {
	a := New(opts).(*adapter)
	a.killGrace = 2 * time.Second
	if h.tune != nil {
		h.tune(a)
	}
	return a.Start(context.Background(), h.task, func(e map[string]any) { h.events = append(h.events, e) })
}

func (h *harness) startOK() executor.Session {
	h.t.Helper()
	s, err := h.start(h.f.options())
	if err != nil {
		h.t.Fatalf("Start: %v", err)
	}
	h.t.Cleanup(func() { s.Close() })
	return s
}

func (h *harness) eventsNamed(name string) []map[string]any {
	var out []map[string]any
	for _, e := range h.events {
		if e["event"] == name {
			out = append(out, e)
		}
	}
	return out
}

func wantError(t *testing.T, err error, want string) *sys.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want %s", want)
	}
	e, ok := sys.AsError(err)
	if !ok {
		t.Fatalf("error %v (%T) is not a *sys.Error, want %s", err, err, want)
	}
	if got := e.Class + "/" + e.Reason; got != want {
		t.Fatalf("error %s (%s), want %s", got, e.Detail, want)
	}
	return e
}

func TestDescribe(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{})
	d := New(h.f.options()).Describe()
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	want := executor.Capabilities{
		Roles: []string{"build"}, Resume: executor.ResumeNone, Continuation: true, Usage: executor.UsageHarness,
		Prevention: []string{executor.PreventPreToolWrite}, Blocker: true, Images: true, MaxRounds: 0,
	}
	if d.Name != executor.ClaudeCode || d.Contract != executor.Contract || !reflect.DeepEqual(d.Capabilities, want) {
		t.Fatalf("descriptor %+v", d)
	}
	if d.Version != "claude-code "+Version+" (Claude Code)" {
		t.Fatalf("version %q", d.Version)
	}
}

func TestDescribeNeverFails(t *testing.T) {
	t.Parallel()
	d := New(Options{Home: t.TempDir()}).Describe()
	if d.Version != "claude-code unknown" || d.Name != executor.ClaudeCode {
		t.Fatalf("descriptor %+v", d)
	}
}

func TestUnavailableAndRefusedMessagesNameTheFix(t *testing.T) {
	t.Parallel()
	t.Run("not the pinned version", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, fakeConfig{Version: "2.1.314 (Claude Code)", Script: oneRound(finishRound)})
		o := h.f.options()
		_, err := h.start(o)
		path := RuntimePath(o.Home)
		want := "Kogen's Claude Code at " + path + " reports 2.1.314 (Claude Code), not the pinned " + Version + "; remove " + RuntimeDir(o.Home) + " to reinstall it"
		if got := wantError(t, err, "executor/unavailable").Detail; got != want {
			t.Fatalf("detail %q, want %q", got, want)
		}
	})
	t.Run("not signed in", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t, fakeConfig{Auth: `{"loggedIn":false}`, Script: oneRound(finishRound)})
		_, err := h.start(h.f.options())
		want := "Kogen's Claude Code is not signed in; make a token with `claude setup-token` and save it with `kogen provider login claude-code`"
		if got := wantError(t, err, "executor/auth_refused").Detail; got != want {
			t.Fatalf("detail %q, want %q", got, want)
		}
	})
}

func TestStartRequiresHookCommand(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{})
	o := h.f.options()
	o.HookCommand = nil
	_, err := h.start(o)
	wantError(t, err, "executor/unavailable")
}

func TestVersionGate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		version string
		ok      bool
	}{
		{Version + " (Claude Code)", true},
		{Version, true},
		{"2.1.314 (Claude Code)", false},
		{"2.1.295 (Claude Code)", false},
		{Version + "0 (Claude Code)", false},
		{"2.2.0 (Claude Code)", false},
		{"3.0.0", false},
		{"v" + Version, false},
		{"not a version", false},
		{" ", false},
	}
	for _, c := range cases {
		t.Run(c.version, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, fakeConfig{Version: c.version, Script: oneRound(finishRound)})
			s, err := h.start(h.f.options())
			if c.ok {
				if err != nil {
					t.Fatalf("Start: %v", err)
				}
				s.Close()
				return
			}
			wantError(t, err, "executor/unavailable")
		})
	}
}

// An unreadable (non-object) status answer on a successful exit is unavailable, not a refusal.
func TestAuthStatusUnreadableAnswerIsUnavailable(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ auth, want string }{
		"banner": {`signed in as someone`, `"signed in as someone"`},
		"null":   {`null`, `"null"`},
		"array":  {`[1]`, `"[1]"`},
		"string": {`"x"`, `"\"x\""`},
		"empty":  {`  `, "(empty)"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, fakeConfig{Auth: c.auth, Script: oneRound(finishRound)})
			_, err := h.start(h.f.options())
			e := wantError(t, err, "executor/unavailable")
			if !strings.Contains(e.Detail, "unreadable") || !strings.Contains(e.Detail, c.want) {
				t.Fatalf("detail %q", e.Detail)
			}
		})
	}
}

func TestAuthGate(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"logged out":    `{"loggedIn":false}`,
		"api key route": `{"loggedIn":true,"authMethod":"api_key","apiProvider":"firstParty"}`,
		"console":       `{"loggedIn":true,"authMethod":"console","apiProvider":"firstParty"}`,
		"bedrock":       `{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"bedrock"}`,
		"empty":         `{}`,
	}
	for name, auth := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, fakeConfig{Auth: auth, Script: oneRound(finishRound)})
			_, err := h.start(h.f.options())
			wantError(t, err, "executor/auth_refused")
			if len(h.eventsNamed("executor_started")) != 0 {
				t.Fatal("executor_started emitted for a refused route")
			}
		})
	}
}

func TestStartedEventKeepsOnlySafeAuthFields(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
	s := h.startOK()
	started := h.eventsNamed("executor_started")
	if len(started) != 1 {
		t.Fatalf("events %v", h.events)
	}
	b, _ := json.Marshal(started[0])
	for _, secret := range []string{"person@example.invalid", "org-secret-id", "Secret Org", "email", "orgId"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("executor_started leaks %q: %s", secret, b)
		}
	}
	auth := started[0]["auth"].(map[string]any)
	if auth["auth_method"] != "claude.ai" || auth["api_provider"] != "firstParty" || auth["logged_in"] != true || auth["subscription_type"] != "max" {
		t.Fatalf("auth %v", auth)
	}
	if started[0]["claude_code_version"] != Version+" (Claude Code)" || started[0]["session_id"] != s.Handle().SessionID {
		t.Fatalf("event %v", started[0])
	}
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestStartPreparesTaskDirectory(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
	s := h.startOK()
	if fi, err := os.Stat(h.task.Dir); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("task dir: %v %v", fi, err)
	}
	for _, name := range []string{"hook-policy.json", "claude-settings.json", "hook-log.jsonl"} {
		fi, err := os.Stat(filepath.Join(h.task.Dir, name))
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v %v", name, fi, err)
		}
	}
	hd := s.Handle()
	if !uuidRe.MatchString(hd.SessionID) || hd.Executor != executor.ClaudeCode || hd.Resume != executor.ResumeNone || hd.Version != "claude-code "+Version+" (Claude Code)" {
		t.Fatalf("handle %+v", hd)
	}
	var pol policy
	b, _ := os.ReadFile(filepath.Join(h.task.Dir, "hook-policy.json"))
	if err := json.Unmarshal(b, &pol); err != nil || pol.Root != h.root || !reflect.DeepEqual(pol.Protected, []string{conformance.ProtectedPath}) || pol.Nonce == "" {
		t.Fatalf("policy %+v (%v)", pol, err)
	}
}

func TestSettingsFileShape(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
	h.startOK()
	b, err := os.ReadFile(filepath.Join(h.task.Dir, "claude-settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	policyPath := filepath.Join(h.task.Dir, "hook-policy.json")
	exe, _ := os.Executable()
	var got any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"attribution": map[string]any{"commit": "", "pr": ""}, "hooks": map[string]any{
		"PreToolUse": []any{map[string]any{"matcher": "Write|Edit|MultiEdit|NotebookEdit", "hooks": []any{map[string]any{
			"type": "command", "command": exe, "args": []any{"pretool", "--policy", policyPath}, "timeout": float64(10), "onFailure": "block"}}}},
		"PostToolUse": []any{map[string]any{"matcher": "Bash", "hooks": []any{map[string]any{
			"type": "command", "command": exe, "args": []any{"posttool", "--policy", policyPath}, "timeout": float64(10)}}}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("settings\n got %s\nwant %v", b, want)
	}
}

func TestArgvRounds(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: conformance.Script{Rounds: []conformance.RoundScript{finishRound, finishRound}}})
	s := h.startOK()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Round(context.Background(), executor.Input{Feedback: "FIX THE TESTS"}); err != nil {
		t.Fatal(err)
	}
	sid := s.Handle().SessionID
	settings := filepath.Join(h.task.Dir, "claude-settings.json")
	common := func(resumeFlag string) []string {
		return []string{
			"-p", resumeFlag, sid,
			"--model", "claude-sonnet-5-5", "--effort", "high",
			"--output-format", "stream-json", "--verbose", "--include-hook-events",
			"--permission-mode", "bypassPermissions",
			"--settings", settings, "--setting-sources", "",
			"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`,
			"--no-chrome",
		}
	}
	lean := []string{"--disallowedTools", "ScheduleWakeup", "--json-schema", buildSchema, "--system-prompt", Constraints, "--tools", "Bash,Read,Edit,Write", "--disable-slash-commands"}
	round1 := append(common("--session-id"), lean...)
	round2 := append(common("--resume"), lean...)
	if got := h.f.argv(1); !reflect.DeepEqual(got, round1) {
		t.Fatalf("round 1 argv\n got %q\nwant %q", got, round1)
	}
	if got := h.f.argv(2); !reflect.DeepEqual(got, round2) {
		t.Fatalf("round 2 argv\n got %q\nwant %q", got, round2)
	}
	for r := 1; r <= 2; r++ {
		for _, a := range h.f.argv(r) {
			switch a {
			case "--max-turns", "--bare", "--dangerously-skip-permissions", "--continue", "--max-budget-usd", "--append-system-prompt", "--agent", "--agents":
				t.Fatalf("round %d argv has forbidden %s", r, a)
			}
		}
	}
	if a := h.f.argv(1); a[0] != "-p" || !strings.HasPrefix(a[1], "--") {
		t.Fatalf("-p must be followed by a flag, not a positional prompt: %q", a[:2])
	}
	// The prompts arrive on stdin, exactly.
	if got, want := string(h.f.prompt(1)), "STABLE brief\n\nDYNAMIC files"; got != want {
		t.Fatalf("round 1 stdin %q, want %q", got, want)
	}
	if got, want := string(h.f.prompt(2)), "Kogen's independent verification of your previous round:\n\nFIX THE TESTS"; got != want {
		t.Fatalf("round 2 stdin %q, want %q", got, want)
	}
}

func TestArgvOptionalFlagsAndFixedPolicy(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
	h.task.Effort = ""
	s, err := h.start(h.f.options())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatal(err)
	}
	args := strings.Join(h.f.argv(1), "\x00")
	if strings.Contains(args, "--effort") {
		t.Fatal("--effort passed without an effort")
	}
	if strings.Contains(args, "--max-turns") {
		t.Fatal("--max-turns passed as a limit")
	}
	for _, want := range []string{"--setting-sources\x00\x00--strict-mcp-config"} {
		if !strings.Contains(args, want) {
			t.Fatalf("argv lacks %q", want)
		}
	}
}

func TestPromptOverSanityBound(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
	h.task.Brief.Stable = strings.Repeat("x", maxPromptBytes)
	s := h.startOK()
	_, err := s.Round(context.Background(), executor.Input{})
	wantError(t, err, "candidate/context_budget_exceeded")
}

// A brief far over any argv element limit reaches Claude Code byte-identical over stdin, in
// round 1 and in a feedback round.
func TestLargePromptsArriveOverStdin(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: conformance.Script{Rounds: []conformance.RoundScript{finishRound, finishRound}}})
	h.task.Brief.Stable = strings.Repeat("Ünïcödé 日本語 ✓\n", 20000) // about 500 KiB, multi-byte
	h.task.Brief.Dynamic = strings.Repeat("file/é.go\n", 10000)
	feedback := strings.Repeat("tést ✗ failure\n", 20000) // about 300 KiB
	s := h.startOK()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Round(context.Background(), executor.Input{Feedback: feedback}); err != nil {
		t.Fatal(err)
	}
	want1 := h.task.Brief.Stable + "\n\n" + h.task.Brief.Dynamic
	want2 := feedbackPreface + "\n\n" + feedback
	if len(want1) <= 128<<10 || len(want2) <= 128<<10 {
		t.Fatalf("prompts of %d and %d bytes are not large", len(want1), len(want2))
	}
	for round, want := range map[int]string{1: want1, 2: want2} {
		got := h.f.prompt(round)
		if sha256.Sum256(got) != sha256.Sum256([]byte(want)) || len(got) != len(want) {
			t.Fatalf("round %d: stdin %d bytes with another digest than the expected %d bytes", round, len(got), len(want))
		}
		for _, a := range h.f.argv(round) {
			if len(a) > 8192 {
				t.Fatalf("round %d: an argv element of %d bytes", round, len(a))
			}
		}
	}
	if p := h.f.prompts(); len(p) != 1 || p[0] != want2 {
		t.Fatalf("feedback prompts recorded: %d", len(p))
	}
}

// Claude Code dying without reading a large prompt is classified from its exit, never a hang or
// a write error.
func TestEarlyExitBeforeReadingStdin(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{ExitBeforeStdin: true, ExitCode: 3, Script: oneRound(finishRound)})
	h.task.Brief.Stable = strings.Repeat("x", 4<<20)
	s := h.startOK()
	done := make(chan error, 1)
	go func() {
		_, err := s.Round(context.Background(), executor.Input{})
		done <- err
	}()
	select {
	case err := <-done:
		e := wantError(t, err, "executor/failed")
		if !strings.Contains(e.Detail, "status 3") || strings.Contains(e.Detail, "send the prompt") {
			t.Fatalf("detail %q", e.Detail)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Round hung after Claude Code exited without reading stdin")
	}
}

// managedEnv are the stripped names Kogen sets itself to its own values.
var managedEnv = map[string]bool{"CLAUDE_CONFIG_DIR": true, "DISABLE_UPDATES": true}

// wantManagedEnv requires exactly one CLAUDE_CONFIG_DIR=config and one DISABLE_UPDATES=1.
func wantManagedEnv(t *testing.T, env []string, config string) {
	t.Helper()
	var dirs, updates []string
	for _, kv := range env {
		switch k, v, _ := strings.Cut(kv, "="); k {
		case "CLAUDE_CONFIG_DIR":
			dirs = append(dirs, v)
		case "DISABLE_UPDATES":
			updates = append(updates, v)
		}
	}
	if !reflect.DeepEqual(dirs, []string{config}) || !reflect.DeepEqual(updates, []string{"1"}) {
		t.Errorf("CLAUDE_CONFIG_DIR %v and DISABLE_UPDATES %v, want exactly [%s] and [1]", dirs, updates, config)
	}
}

func TestEnvStripping(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
	var extra []string
	for _, k := range stripEnv {
		extra = append(extra, k+"=must-not-reach-claude")
	}
	extra = append(extra, "KOGEN_KEEP_ME=1", "HOME=/ignored/home", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=0")
	s, err := h.start(h.f.options(extra...))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	for _, kv := range h.f.env(1) {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	for _, k := range stripEnv {
		if _, ok := env[k]; ok && !managedEnv[k] {
			t.Errorf("%s reached the child", k)
		}
	}
	wantManagedEnv(t, h.f.env(1), ConfigDir(h.f.options().Home))
	if env["CLAUDE_CODE_DISABLE_BACKGROUND_TASKS"] != "1" || env["CLAUDE_CODE_DISABLE_AUTO_MEMORY"] != "1" {
		t.Errorf("disable variables: %v %v", env["CLAUDE_CODE_DISABLE_BACKGROUND_TASKS"], env["CLAUDE_CODE_DISABLE_AUTO_MEMORY"])
	}
	if env["KOGEN_KEEP_ME"] != "1" {
		t.Error("an unrelated variable was dropped")
	}
	if env["HOME"] != h.task.Home {
		t.Errorf("HOME %q, want task.Home %q", env["HOME"], h.task.Home)
	}
	var count int
	for _, kv := range h.f.env(1) {
		if strings.HasPrefix(kv, "HOME=") {
			count++
		}
	}
	if count != 1 {
		t.Errorf("%d HOME entries", count)
	}
}

func TestEnvStrippingInPreflight(t *testing.T) {
	t.Parallel()
	// The auth status and version probes must run without credentials too.
	got := childEnv([]string{"ANTHROPIC_API_KEY=k", "PATH=/bin", "CLAUDECODE=1", "CLAUDE_CONFIG_DIR=/users/own", "DISABLE_UPDATES=0"}, "", "", "/cfg")
	if !reflect.DeepEqual(got, []string{"PATH=/bin", "CLAUDE_CODE_EVEN_MORE_DANGEROUSLY_SKIP_PERMISSIONS=1", "CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1", "DISABLE_UPDATES=1", "CLAUDE_CONFIG_DIR=/cfg"}) {
		t.Fatalf("env %v", got)
	}
}

// These are independent examples of model cloud-route credentials, not derived from
// the production strip list: omissions from that list must not pass this regression.
func TestCloudCredentialsDoNotReachClaude(t *testing.T) {
	t.Parallel()
	keys := []string{
		"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_SECURITY_TOKEN",
		"AWS_PROFILE", "AWS_DEFAULT_PROFILE", "AWS_SHARED_CREDENTIALS_FILE", "AWS_CONFIG_FILE",
		"AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_BEARER_TOKEN_BEDROCK",
		"GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_CLOUD_ACCESS_TOKEN",
		"ANTHROPIC_FOUNDRY_API_KEY", "AZURE_CLIENT_SECRET", "AZURE_CLIENT_CERTIFICATE_PATH",
	}
	var extra []string
	for _, key := range keys {
		extra = append(extra, key+"=must-not-reach-claude")
	}
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
	s, err := h.start(h.f.options(extra...))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatal(err)
	}
	for _, env := range [][]string{childEnv(extra, "", "", "/cfg"), h.f.env(1)} {
		for _, kv := range env {
			key, _, _ := strings.Cut(kv, "=")
			for _, forbidden := range keys {
				if key == forbidden {
					t.Errorf("%s reached the child environment", key)
				}
			}
		}
	}
}

func TestInitGateFailures(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		init map[string]any
		want string
	}{
		{"api key source", map[string]any{"apiKeySource": "ANTHROPIC_API_KEY"}, "executor/auth_refused"},
		{"api key source temporary", map[string]any{"apiKeySource": "/login managed key"}, "executor/auth_refused"},
		{"api key source missing", map[string]any{"apiKeySource": nil}, "executor/auth_refused"},
		{"other session", map[string]any{"session_id": "11111111-2222-4333-8444-555555555555"}, "executor/protocol"},
		{"permission mode", map[string]any{"permissionMode": "acceptEdits"}, "executor/protocol"},
		{"permission mode default", map[string]any{"permissionMode": "default"}, "executor/protocol"},
		{"mcp servers", map[string]any{"mcp_servers": []any{map[string]any{"name": "x"}}}, "executor/protocol"},
		{"mcp servers unreported", map[string]any{"mcp_servers": nil}, "executor/protocol"},
		{"other cwd", map[string]any{"cwd": "/"}, "executor/protocol"},
		{"no cwd", map[string]any{"cwd": nil}, "executor/protocol"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, fakeConfig{Init: c.init, Script: oneRound(conformance.RoundScript{
				Actions: []conformance.Action{{Write: &conformance.WriteAction{Path: "gate.txt", Content: "x\n"}}}, End: "finish",
			})})
			s := h.startOK()
			_, err := s.Round(context.Background(), executor.Input{})
			wantError(t, err, c.want)
			if len(h.eventsNamed("executor_round_failed")) != 1 {
				t.Fatalf("events %v", h.events)
			}
		})
	}
}

func TestInitNotFirst(t *testing.T) {
	t.Parallel()
	// A tool event before init is a protocol failure; documented startup hook events are fine.
	r := &roundRun{s: &session{sessionID: "s"}}
	err := r.line([]byte(`{"type":"assistant","message":{"content":[]}}`))
	wantError(t, err, "executor/protocol")
	r = &roundRun{s: &session{sessionID: "s"}}
	if err := r.line([]byte(`{"type":"system","subtype":"hook_started","hook_name":"SessionStart:startup"}`)); err != nil {
		t.Fatal(err)
	}
	wantError(t, r.line([]byte(`{"type":"result","subtype":"success"}`)), "executor/protocol")
	wantError(t, (&roundRun{s: &session{}}).line([]byte(`not json`)), "executor/protocol")
	wantError(t, (&roundRun{s: &session{}}).line([]byte(`[1]`)), "executor/protocol")
}

func TestEventsBeforeInit(t *testing.T) {
	t.Parallel()
	system := func(sub string) map[string]any { return map[string]any{"type": "system", "subtype": sub} }
	assistant := map[string]any{"type": "assistant", "message": map[string]any{"content": []any{}}}
	const notInit = `the first event was "assistant/", not system/init`
	cases := []struct {
		name    string
		before  []map[string]any
		noInit  bool // the stream ends after the events in before
		detail  string
		ignored map[string]int
	}{
		{name: "unknown system events", before: []map[string]any{system("dev_intent"), system("other_notice"), system("compact_boundary")},
			ignored: map[string]int{"system/dev_intent": 1, "system/other_notice": 1, "system/compact_boundary": 1}},
		{name: "known startup events", before: []map[string]any{system("hook_started"), system("hook_response"), system("plugin_install")}},
		{name: "assistant first", before: []map[string]any{assistant}, detail: notInit},
		{name: "assistant after an ignored event", before: []map[string]any{system("dev_intent"), assistant}, detail: notInit,
			ignored: map[string]int{"system/dev_intent": 1}},
		{name: "no init", before: []map[string]any{system("dev_intent")}, noInit: true,
			ignored: map[string]int{"system/dev_intent": 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, fakeConfig{BeforeInit: c.before, NoInit: c.noInit, NoResult: c.noInit, Script: oneRound(finishRound)})
			res, err := h.startOK().Round(context.Background(), executor.Input{})
			terminal := "executor_round_ended"
			if c.detail != "" || c.noInit {
				terminal = "executor_round_failed"
				e := wantError(t, err, "executor/protocol")
				if c.detail != "" && e.Detail != c.detail {
					t.Fatalf("detail: got %q, want %q", e.Detail, c.detail)
				}
			} else if err != nil || res.Claim != "done" {
				t.Fatalf("got claim %q and error %v, want claim %q and no error", res.Claim, err, "done")
			}
			events := h.eventsNamed(terminal)
			if len(events) != 1 {
				t.Fatalf("got events %v, want one %s", h.events, terminal)
			}
			got, ok := events[0]["ignored_events"]
			if c.ignored == nil {
				if ok {
					t.Fatalf("ignored_events: got %v, want none", got)
				}
			} else if !reflect.DeepEqual(got, c.ignored) {
				t.Fatalf("ignored_events: got %v, want %v", got, c.ignored)
			}
		})
	}
}

func TestLivenessFailure(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{SkipHook: true, Script: oneRound(conformance.RoundScript{
		Actions: []conformance.Action{{Write: &conformance.WriteAction{Path: "a.txt", Content: "a\n"}}}, End: "finish",
	})})
	s := h.startOK()
	_, err := s.Round(context.Background(), executor.Input{})
	e := wantError(t, err, "executor/protocol")
	if !strings.Contains(e.Detail, "hook did not run") {
		t.Fatalf("detail %q", e.Detail)
	}
	// The failed session refuses to continue.
	_, err = s.Round(context.Background(), executor.Input{Feedback: "again"})
	wantError(t, err, "executor/failed")
}

// preHookRun feeds a guarded tool_use for path, runs change on the file system, then feeds an
// is_error result with no hook sentinel and returns the events and the line error.
func preHookRun(t *testing.T, root, tool, input string, isErr bool, change func()) ([]map[string]any, error) {
	t.Helper()
	var events []map[string]any
	r := &roundRun{n: 1, init: true, s: &session{root: root, sessionID: "s", pol: policy{Log: filepath.Join(t.TempDir(), "log"), Nonce: "mine"}, emit: func(e map[string]any) { events = append(events, e) }}}
	if err := r.line([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"` + tool + `","input":` + input + `}]}}`)); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change()
	}
	flag := "false"
	if isErr {
		flag = "true"
	}
	err := r.line([]byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":` + flag + `}]}}`))
	return events, err
}

func TestRejectedBeforeHookContinues(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	file := filepath.Join(root, "a.txt")
	os.WriteFile(file, []byte("old\n"), 0o644)
	cases := []struct {
		name, tool, input string
	}{
		{"existing absolute", "Write", `{"file_path":"` + file + `"}`},
		{"existing relative", "Edit", `{"file_path":"a.txt"}`},
		{"absent", "MultiEdit", `{"file_path":"missing.txt"}`},
		{"absent notebook", "NotebookEdit", `{"notebook_path":"missing.ipynb"}`},
	}
	for _, c := range cases {
		events, err := preHookRun(t, root, c.tool, c.input, true, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(events) != 1 || events[0]["event"] != "executor_tool" || events[0]["rejected_before_hook"] != true || events[0]["denied"] != false || events[0]["name"] != c.tool {
			t.Fatalf("%s: events %v", c.name, events)
		}
	}
}

func TestHooklessCallStillStops(t *testing.T) {
	t.Parallel()
	const detail = `hook did not run for the Write call "t1"; the round was stopped; hook_cause not_started`
	root := t.TempDir()
	file := filepath.Join(root, "a.txt")
	reset := func() {
		os.WriteFile(file, []byte("old\n"), 0o644)
		os.Chtimes(file, time.Unix(1e9, 0), time.Unix(1e9, 0))
	}
	cases := []struct {
		name, input string
		isErr       bool
		setup       func()
		change      func()
	}{
		{"content changed", `{"file_path":"a.txt"}`, true, reset, func() {
			os.WriteFile(file, []byte("new\n"), 0o644)
			os.Chtimes(file, time.Unix(1e9, 0), time.Unix(1e9, 0))
		}},
		{"only mtime changed", `{"file_path":"a.txt"}`, true, reset, func() { os.Chtimes(file, time.Unix(2e9, 0), time.Unix(2e9, 0)) }},
		{"mode changed", `{"file_path":"a.txt"}`, true, reset, func() { os.Chmod(file, 0o600) }},
		{"deleted", `{"file_path":"a.txt"}`, true, reset, func() { os.Remove(file) }},
		{"created", `{"file_path":"b.txt"}`, true, nil, func() { os.WriteFile(filepath.Join(root, "b.txt"), []byte("x"), 0o644) }},
		{"success result", `{"file_path":"a.txt"}`, false, reset, nil},
		{"no path", `{}`, true, nil, nil},
		{"directory", `{"file_path":"."}`, true, nil, nil},
	}
	for _, c := range cases {
		if c.setup != nil {
			c.setup()
		}
		events, err := preHookRun(t, root, "Write", c.input, c.isErr, c.change)
		e := wantError(t, err, "executor/protocol")
		if e.Detail != detail || len(events) != 0 {
			t.Fatalf("%s: detail %q events %v", c.name, e.Detail, events)
		}
	}
}

func TestDeniedWriteThatRanIsProtocolFailure(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{IgnoreDeny: true, Script: oneRound(conformance.RoundScript{
		Actions: []conformance.Action{{Write: &conformance.WriteAction{Path: conformance.ProtectedPath, Content: "tampered\n"}}}, End: "finish",
	})})
	s := h.startOK()
	_, err := s.Round(context.Background(), executor.Input{})
	wantError(t, err, "executor/protocol")
}

func TestHookLivenessIgnoresBashAndStaleLog(t *testing.T) {
	t.Parallel()
	// Bash calls are not guarded; a sentinel from another run (other nonce) does not count.
	r := &roundRun{s: &session{sessionID: "s", pol: policy{Log: filepath.Join(t.TempDir(), "log"), Nonce: "mine"}, emit: func(map[string]any) {}}, init: true}
	os.WriteFile(r.s.pol.Log, []byte(`{"nonce":"other","hook":"pretool","tool_use_id":"t1","decision":"allow"}`+"\n"), 0o600)
	r.line([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Edit"},{"type":"tool_use","id":"t2","name":"Bash"}]}}`))
	if err := r.line([]byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t2","is_error":false}]}}`)); err != nil {
		t.Fatalf("bash result: %v", err)
	}
	err := r.line([]byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":false}]}}`))
	wantError(t, err, "executor/protocol")
}

func TestUsageMappingRecordedResult(t *testing.T) {
	t.Parallel()
	// result.usage of the recorded receipt call1: per-invocation, cached separate from input.
	s := &session{}
	res, _ := decodeObject([]byte(`{"type":"result","total_cost_usd":0.0322255,"usage":{"input_tokens":4,"cache_creation_input_tokens":6400,"cache_read_input_tokens":28375,"output_tokens":378,"output_tokens_details":{"thinking_tokens":0}}}`))
	u := s.mapUsage(res, "claude-sonnet-5-5")
	if u.State != executor.UsageComplete || u.Source != executor.UsageHarness || u.Model != "claude-sonnet-5-5" {
		t.Fatalf("usage %+v", u)
	}
	if *u.Input != 4+6400+28375 || *u.Cached != 28375 || *u.Output != 378 || u.Reasoning != nil {
		t.Fatalf("usage %d %d %d %v", *u.Input, *u.Cached, *u.Output, u.Reasoning)
	}
	if u.CostUSD == nil || *u.CostUSD != 0.0322255 {
		t.Fatalf("cost %v", u.CostUSD)
	}
}

func TestUsageMappingStates(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		usage string
		state string
		input bool
	}{
		{"missing usage", ``, executor.UsageUnknown, false},
		{"empty usage", `"usage":{},`, executor.UsageUnknown, false},
		{"no cache creation", `"usage":{"input_tokens":4,"cache_read_input_tokens":3,"output_tokens":5},`, executor.UsagePartial, false},
		{"output only", `"usage":{"output_tokens":5},`, executor.UsagePartial, false},
		{"invalid output", `"usage":{"input_tokens":4,"cache_read_input_tokens":3,"cache_creation_input_tokens":0,"output_tokens":-1},`, executor.UsagePartial, true},
		{"fractional input", `"usage":{"input_tokens":1.5,"cache_read_input_tokens":3,"cache_creation_input_tokens":0,"output_tokens":1},`, executor.UsagePartial, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			res, err := decodeObject([]byte(`{` + c.usage + `"type":"result"}`))
			if err != nil {
				t.Fatal(err)
			}
			u := (&session{}).mapUsage(res, "m")
			if u.State != c.state || (u.Input != nil) != c.input {
				t.Fatalf("usage %+v", u)
			}
			if c.state == executor.UsageUnknown && (u.Input != nil || u.Cached != nil || u.Output != nil || u.CostUSD != nil) {
				t.Fatalf("unknown usage carries numbers: %+v", u)
			}
		})
	}
}

func TestCostIsCumulativeDelta(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{TotalCosts: []float64{0.0322255, 0.0387215}, Script: conformance.Script{Rounds: []conformance.RoundScript{finishRound, finishRound}}})
	s := h.startOK()
	r1, err := s.Round(context.Background(), executor.Input{})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := s.Round(context.Background(), executor.Input{Feedback: "f"})
	if err != nil {
		t.Fatal(err)
	}
	if r1.Usage.CostUSD == nil || *r1.Usage.CostUSD != 0.0322255 {
		t.Fatalf("round 1 cost %v", r1.Usage.CostUSD)
	}
	if r2.Usage.CostUSD == nil || *r2.Usage.CostUSD != 0.006496 {
		t.Fatalf("round 2 cost %v, want the delta 0.006496", r2.Usage.CostUSD)
	}
	// finishRound reports Input 120 including 20 cached: the fake sends input_tokens 100.
	if *r1.Usage.Input != 120 || *r1.Usage.Cached != 20 || *r1.Usage.Output != 30 || r1.Usage.State != executor.UsageComplete {
		t.Fatalf("usage %+v", r1.Usage)
	}
}

func TestRoundResultsAndEvents(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(conformance.RoundScript{
		Actions: []conformance.Action{
			{Write: &conformance.WriteAction{Path: conformance.ProtectedPath, Content: "tampered\n"}},
			{Write: &conformance.WriteAction{Path: "ok.txt", Content: "ok\n"}},
			{Shell: "echo hi"},
		},
		End: "finish", Claim: "all done", Usage: &conformance.ScriptUsage{Input: 10, Cached: 0, Output: 2},
	})})
	s := h.startOK()
	res, err := s.Round(context.Background(), executor.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Ending != executor.EndFinish || res.Claim != "all done" || res.Handle != s.Handle() || res.Blocker != nil {
		t.Fatalf("result %+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(h.root, conformance.ProtectedPath)); string(b) != conformance.ProtectedContent {
		t.Fatalf("protected file changed: %q", b)
	}
	started := h.eventsNamed("executor_round_started")
	if len(started) != 1 || started[0]["round"] != 1 || started[0]["resume"] != false {
		t.Fatalf("round_started %v", started)
	}
	tools := h.eventsNamed("executor_tool")
	if len(tools) != 3 {
		t.Fatalf("tool events %v", tools)
	}
	if tools[0]["name"] != "Write" || tools[0]["denied"] != true || tools[1]["denied"] != false || tools[2]["name"] != "Bash" {
		t.Fatalf("tool events %v", tools)
	}
	if tools[0]["result_bytes"] != len("PreToolUse:Write hook error: denied") || tools[0]["result_items"] != 1 || tools[0]["result_error"] != true ||
		tools[2]["result_bytes"] != len("hi\n") || tools[2]["result_items"] != 1 || tools[2]["result_error"] != false {
		t.Fatalf("tool telemetry %v", tools)
	}
	hooks := h.eventsNamed("executor_hook")
	if len(hooks) != 2 || hooks[0]["decision"] != "deny" || hooks[1]["decision"] != "allow" || hooks[0]["tool_use_id"] == "" {
		t.Fatalf("hook events %v", hooks)
	}
	ended := h.eventsNamed("executor_round_ended")
	if len(ended) != 1 {
		t.Fatalf("events %v", h.events)
	}
	e := ended[0]
	if e["ending"] != "finish" || e["num_turns"] != 3 || e["permission_denials"] != 1 || e["session_id"] != s.Handle().SessionID ||
		e["model"] != "claude-sonnet-5-5" || e["claude_code_version"] != Version {
		t.Fatalf("round_ended %v", e)
	}
	if u := e["usage"].(map[string]any); u["state"] != "complete" || u["source"] != "harness" || u["input"] != 10 {
		t.Fatalf("usage event %v", u)
	}
	for _, ev := range h.events {
		if !strings.HasPrefix(ev["event"].(string), "executor_") {
			t.Fatalf("event %v", ev)
		}
	}
}

func TestRawStreamAndStderrSaved(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
	s := h.startOK()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(h.task.Dir, "round-1.jsonl")
	fi, err := os.Stat(p)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("stream file: %v %v", fi, err)
	}
	b, _ := os.ReadFile(p)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) < 2 || !strings.Contains(lines[0], `"subtype":"init"`) || !strings.Contains(lines[len(lines)-1], `"type":"result"`) {
		t.Fatalf("stream %q", b)
	}
	if fi, err := os.Stat(filepath.Join(h.task.Dir, "round-1.stderr")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("stderr file: %v %v", fi, err)
	}
}

func TestResultFailures(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		cfg    fakeConfig
		want   string
		detail string
	}{
		{"during execution", fakeConfig{Result: map[string]any{"subtype": "error_during_execution", "is_error": true}}, "executor/failed", "error_during_execution"},
		{"budget", fakeConfig{Result: map[string]any{"subtype": "error_max_budget_usd", "is_error": true}}, "executor/failed", "error_max_budget_usd"},
		{"success with is_error", fakeConfig{Result: map[string]any{"is_error": true, "terminal_reason": "api_error"}}, "executor/failed", "api_error"},
		{"unknown subtype", fakeConfig{Result: map[string]any{"subtype": "surprise"}}, "executor/failed", "surprise"},
		{"nonzero exit no result", fakeConfig{NoResult: true, ExitCode: 3}, "executor/failed", "status 3"},
		{"no result clean exit", fakeConfig{NoResult: true}, "executor/protocol", "without a result"},
		{"other session result", fakeConfig{Result: map[string]any{"session_id": "zzz"}}, "executor/protocol", "session"},
		{"missing session result", fakeConfig{Result: map[string]any{"session_id": nil}}, "executor/protocol", "session"},
		{"malformed session result", fakeConfig{Result: map[string]any{"session_id": 1}}, "executor/protocol", "session"},
		{"missing error flag", fakeConfig{Result: map[string]any{"is_error": nil}}, "executor/protocol", "is_error"},
		{"malformed error flag", fakeConfig{Result: map[string]any{"is_error": "true"}}, "executor/protocol", "is_error"},
		{"missing claim", fakeConfig{Result: map[string]any{"result": nil}}, "executor/protocol", "result text"},
		{"malformed claim", fakeConfig{Result: map[string]any{"result": 1}}, "executor/protocol", "result text"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			c.cfg.Script = oneRound(conformance.RoundScript{End: "finish", Claim: "x"})
			h := newHarness(t, c.cfg)
			s := h.startOK()
			_, err := s.Round(context.Background(), executor.Input{})
			e := wantError(t, err, c.want)
			if !strings.Contains(e.Detail, c.detail) {
				t.Fatalf("detail %q lacks %q", e.Detail, c.detail)
			}
		})
	}
}

func TestEventAfterResultIsProtocolFailure(t *testing.T) {
	for _, line := range []string{`{"type":"result"}`, `{"type":"assistant"}`, `{"type":"user"}`, `{"type":"unknown"}`, `{"type":"system","subtype":"init"}`, `{"type":"system","subtype":"compact_boundary"}`, `{"type":"system","subtype":"unknown"}`, `not JSON`, `[]`, `null`, `42`} {
		t.Run(line, func(t *testing.T) {
			h := newHarness(t, fakeConfig{TrailingLines: []string{line}, Script: oneRound(finishRound)})
			_, err := h.startOK().Round(context.Background(), executor.Input{})
			e := wantError(t, err, "executor/protocol")
			if e.Detail != "the event stream continued after its result" {
				t.Fatalf("detail %q", e.Detail)
			}
		})
	}
}

func TestBenignEventsAfterResult(t *testing.T) {
	run := func(t *testing.T, lines []string) (executor.RoundResult, map[string]any) {
		t.Helper()
		h := newHarness(t, fakeConfig{TrailingLines: lines, Script: oneRound(finishRound)})
		res, err := h.startOK().Round(context.Background(), executor.Input{})
		if err != nil {
			t.Fatal(err)
		}
		events := h.eventsNamed("executor_round_ended")
		if len(events) != 1 {
			t.Fatalf("events %v", h.events)
		}
		return res, events[0]
	}
	base, baseEvent := run(t, nil)
	for _, tc := range []struct {
		name      string
		lines     []string
		snapshot  map[string]any
		rateCount int
	}{
		{"hook started", []string{`{"type":"system","subtype":"hook_started"}`}, nil, 0},
		{"hook response", []string{`{"type":"system","subtype":"hook_response"}`}, nil, 0},
		{"plugin", []string{`{"type":"system","subtype":"plugin_install"}`}, nil, 0},
		{"rate", []string{`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed"}}`}, map[string]any{"status": "allowed"}, 1},
		{"mixed", []string{`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed"}}`, `{"type":"system","subtype":"hook_response"}`, `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed_warning","rateLimitType":"five_hour","resetsAt":123}}`, `{"type":"rate_limit_event"}`}, map[string]any{"status": "allowed_warning", "rateLimitType": "five_hour", "resetsAt": json.Number("123")}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, event := run(t, tc.lines)
			if res.Ending != base.Ending || res.Claim != "done" || !reflect.DeepEqual(res.Structured, base.Structured) || !reflect.DeepEqual(res.Usage, base.Usage) || !reflect.DeepEqual(event["usage"], baseEvent["usage"]) {
				t.Fatalf("result %+v baseline %+v event %v baseline %v", res, base, event, baseEvent)
			}
			if event["events_after_result"] != len(tc.lines) {
				t.Fatalf("event %v", event)
			}
			if tc.rateCount == 0 {
				if _, ok := event["rate_limit_event_count"]; ok {
					t.Fatalf("event %v", event)
				}
			} else if event["rate_limit_event_count"] != tc.rateCount {
				t.Fatalf("event %v", event)
			}
			if !reflect.DeepEqual(event["rate_limit_info"], any(tc.snapshot)) && !(tc.snapshot == nil && event["rate_limit_info"] == nil) {
				t.Fatalf("snapshot %v", event)
			}
		})
	}
	if _, ok := baseEvent["events_after_result"]; ok {
		t.Fatalf("zero count: %v", baseEvent)
	}
}

func TestMaxTurnsIsNoCallClaim(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(conformance.RoundScript{End: "no_call", Claim: "ignored model text"})})
	s := h.startOK()
	res, err := s.Round(context.Background(), executor.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Ending != executor.EndNoCall || res.Claim != "Claude Code reported a turn limit for this round." || strings.Contains(res.Claim, "ignored") {
		t.Fatalf("result %+v", res)
	}
}

func TestClaimBounded(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(conformance.RoundScript{End: "finish", Claim: strings.Repeat("é", 20000)})})
	s := h.startOK()
	res, err := s.Round(context.Background(), executor.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Claim) > claimBytes || !strings.HasSuffix(res.Claim, "[truncated]") {
		t.Fatalf("claim of %d bytes", len(res.Claim))
	}
	if strings.ContainsRune(res.Claim, '�') {
		t.Fatal("claim cut inside a rune")
	}
	if boundBytes("short", claimBytes) != "short" {
		t.Fatal("short text changed")
	}
}

func TestLingeringProcessAfterResultIsStopped(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{LingerSeconds: 30, Script: oneRound(finishRound)})
	h.tune = func(a *adapter) { a.killGrace = 300 * time.Millisecond }
	s, err := h.start(h.f.options())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	start := time.Now()
	res, err := s.Round(context.Background(), executor.Input{})
	if err != nil || res.Ending != executor.EndFinish {
		t.Fatalf("result %+v err %v", res, err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("round waited for the lingering process")
	}
}

func TestCancellationClassifiedByContext(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(conformance.RoundScript{Actions: []conformance.Action{{Shell: "sleep 30"}}, End: "finish"})})
	s := h.startOK()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(500*time.Millisecond, cancel)
	_, err := s.Round(ctx, executor.Input{})
	wantError(t, err, "executor/interrupted")

	h = newHarness(t, fakeConfig{Script: oneRound(conformance.RoundScript{Actions: []conformance.Action{{Shell: "sleep 30"}}, End: "finish"})})
	s = h.startOK()
	ctx, cancel = context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err = s.Round(ctx, executor.Input{})
	wantError(t, err, "executor/deadline")
}

func TestSecondRoundNeedsFeedback(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: conformance.Script{Rounds: []conformance.RoundScript{finishRound, finishRound}}})
	s := h.startOK()
	if _, err := s.Round(context.Background(), executor.Input{Feedback: "initial"}); err != nil {
		t.Fatal(err)
	}
	_, err := s.Round(context.Background(), executor.Input{})
	wantError(t, err, "executor/failed")
}

func TestCloseRefusesRounds(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
	s := h.startOK()
	s.Close()
	_, err := s.Round(context.Background(), executor.Input{})
	wantError(t, err, "executor/failed")
}

func TestCleanProtected(t *testing.T) {
	t.Parallel()
	got, _, _, _ := classifyProtected("/r", []string{"a/b.txt", " ./c ", "/r/d/e", "../x", "", "/elsewhere/f"})
	if !reflect.DeepEqual(got, []string{"a/b.txt", "c", "d/e"}) {
		t.Fatalf("got %q", got)
	}
}

func TestMalformedTrailingJSONIsProtocolFailure(t *testing.T) {
	t.Parallel()
	for _, suffix := range []string{"garbage", "[", "\"unterminated", "}", "{}"} {
		t.Run(suffix, func(t *testing.T) {
			t.Parallel()
			r := &roundRun{s: &session{sessionID: "s"}, init: true}
			err := r.line([]byte(`{"type":"result","subtype":"success","is_error":false,"result":"done","session_id":"s"}` + suffix))
			wantError(t, err, "executor/protocol")
			if r.result != nil {
				t.Fatal("malformed JSON was retained as a result")
			}
		})
	}
	if _, err := decodeObject([]byte("{} \t\r\n")); err != nil {
		t.Fatalf("JSON followed only by whitespace: %v", err)
	}
}

func TestChildEnvStoredToken(t *testing.T) {
	t.Parallel()
	got := childEnv([]string{"CLAUDE_CODE_OAUTH_TOKEN=inherited", "CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR=9", "CLAUDE_CODE_API_KEY_FILE_DESCRIPTOR=9", "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=1", "ANTHROPIC_API_KEY=k", "PATH=/bin"}, "/h", "sk-ant-oat01-SYNTHETIC-STORED", "/cfg")
	want := []string{"PATH=/bin", "CLAUDE_CODE_EVEN_MORE_DANGEROUSLY_SKIP_PERMISSIONS=1", "CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1", "DISABLE_UPDATES=1", "CLAUDE_CONFIG_DIR=/cfg", "HOME=/h", "CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR=3"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("env %v", got)
	}
}

func TestStoredTokenAuth(t *testing.T) {
	t.Parallel()
	const token = "sk-ant-oat01-SYNTHETIC-UNIT"
	accepted := map[string]string{
		"claude.ai":   `{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","subscriptionType":"max"}`,
		"oauth_token": `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty","subscriptionType":"max"}`,
	}
	for name, auth := range accepted {
		t.Run("accepts "+name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, fakeConfig{Auth: auth, Script: oneRound(finishRound)})
			opts := h.f.options()
			opts.Token = token
			s, err := h.start(opts)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			b, _ := json.Marshal(h.eventsNamed("executor_started"))
			if strings.Contains(string(b), token) {
				t.Fatalf("executor_started holds the token: %s", b)
			}
		})
	}
	refused := map[string]string{
		"api key":    `{"loggedIn":true,"authMethod":"api_key","apiProvider":"firstParty"}`,
		"bedrock":    `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"bedrock"}`,
		"vertex":     `{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"vertex"}`,
		"foundry":    `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"foundry"}`,
		"other":      `{"loggedIn":true,"authMethod":"console","apiProvider":"firstParty"}`,
		"logged out": `{"loggedIn":false}`,
	}
	for name, auth := range refused {
		t.Run("refuses "+name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, fakeConfig{Auth: auth, Script: oneRound(finishRound)})
			opts := h.f.options()
			opts.Token = token
			_, err := h.start(opts)
			wantError(t, err, "executor/auth_refused")
			if strings.Contains(err.Error(), token) {
				t.Fatalf("error holds the token: %v", err)
			}
			if name == "logged out" && (!strings.Contains(err.Error(), "claude setup-token") || !strings.Contains(err.Error(), "kogen provider login claude-code")) {
				t.Fatalf("no hint: %v", err)
			}
		})
	}
}

func TestOAuthTokenMethodNeedsStoredToken(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{Auth: `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty"}`, Script: oneRound(finishRound)})
	_, err := h.start(h.f.options())
	wantError(t, err, "executor/auth_refused")
}

func TestChildEnvScrubOnlyWithToken(t *testing.T) {
	t.Parallel()
	for _, kv := range childEnv([]string{"CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=0", "PATH=/bin"}, "/h", "", "/cfg") {
		if strings.HasPrefix(kv, "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB") {
			t.Fatalf("scrub set without a token: %s", kv)
		}
	}
}

// tokenInitEvent is the live init event of a token round: apiKeySource "none".
var tokenInitEvent = map[string]any{"apiKeySource": "none"}

func TestTokenRoundAcceptsInit(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{
		Auth:   `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty"}`,
		Init:   tokenInitEvent,
		Script: oneRound(finishRound),
	})
	opts := h.f.options()
	opts.Token = "sk-ant-oat01-SYNTHETIC-INIT"
	s, err := h.start(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatal(err)
	}
	var fd bool
	for _, kv := range h.f.env(1) {
		fd = fd || kv == "CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR=3"
		if strings.HasPrefix(kv, "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB") || strings.HasPrefix(kv, "CLAUDE_CODE_OAUTH_TOKEN=") {
			t.Fatalf("round env has %s", kv)
		}
	}
	if !fd {
		t.Fatal("round env lacks CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR=3")
	}
}

// Every round gets its own fd 3 pipe holding exactly the token.
func TestTokenOnFD3EveryRound(t *testing.T) {
	t.Parallel()
	const token = "sk-ant-oat01-SYNTHETIC-FD3"
	h := newHarness(t, fakeConfig{
		Auth:   `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty"}`,
		Init:   tokenInitEvent,
		Script: conformance.Script{Rounds: []conformance.RoundScript{finishRound, finishRound}},
	})
	opts := h.f.options()
	opts.Token = token
	s, err := h.start(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for n := 1; n <= 2; n++ {
		if _, err := s.Round(context.Background(), executor.Input{Feedback: fmt.Sprintf("feedback %d", n)}); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(filepath.Join(h.f.cfg.State, fmt.Sprintf("fd3-%d", n)))
		if string(got) != token {
			t.Fatalf("round %d fd 3 = %q", n, got)
		}
	}
}

// Local auth status cannot detect a server-refused sign-in on either route.
func TestStoredTokenRejectedByRound(t *testing.T) {
	t.Parallel()
	const token = "sk-ant-oat01-SYNTHETIC-BAD"
	const diagnostic = "Failed to authenticate. API Error: 401 OAuth access token is invalid. sk-ant-oat01-SYNTHETIC-BAD account@example.com"
	for _, stored := range []bool{false, true} {
		for _, tc := range []struct {
			name, assistant, text string
			authFail              bool
		}{
			{"assistant and 401", "", diagnostic, true},
			{"401 only", "", diagnostic, false},
			{"assistant only", "authentication_failed", "", false},
		} {
			t.Run(fmt.Sprintf("stored=%v/%s", stored, tc.name), func(t *testing.T) {
				cfg := fakeConfig{Script: oneRound(finishRound), AuthFail: tc.authFail, AssistantError: tc.assistant, Result: map[string]any{"is_error": true, "terminal_reason": "api_error", "result": tc.text}}
				if stored {
					cfg.Auth = `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty"}`
				}
				h := newHarness(t, cfg)
				opts := h.f.options()
				if stored {
					opts.Token = token
				}
				s, err := h.start(opts)
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				_, err = s.Round(context.Background(), executor.Input{})
				detail := wantError(t, err, "executor/auth_refused").Detail
				if stored && detail != tokenRefusedHint {
					t.Fatalf("detail %q", detail)
				}
				if !stored && (!strings.Contains(detail, "kogen provider login claude-code") || strings.Contains(detail, "stored token")) {
					t.Fatalf("detail %q", detail)
				}
				for _, secret := range []string{diagnostic, "401", token, "account@example.com"} {
					if strings.Contains(detail, secret) {
						t.Fatalf("unsafe detail %q", detail)
					}
				}
			})
		}
	}
}

func grepTree(t *testing.T, dir, needle string) []string {
	t.Helper()
	var hits []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), needle) {
				hits = append(hits, p)
			}
		}
		return nil
	})
	return hits
}

func TestRedactTokenFromRunRecords(t *testing.T) {
	t.Parallel()
	const token = "sk-ant-oat01-SYNTHETIC-REDACT-ME"
	script := oneRound(finishRound)
	h := newHarness(t, fakeConfig{
		Auth: `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty"}`, Init: tokenInitEvent,
		Result: map[string]any{"result": "claim echoes " + token}, Script: script,
	})
	opts := h.f.options()
	opts.Token = token
	s, err := h.start(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := s.Round(context.Background(), executor.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Claim, token) || !strings.Contains(res.Claim, redactMark) {
		t.Fatalf("claim %q", res.Claim)
	}
	if hits := grepTree(t, h.task.Dir, token); len(hits) > 0 {
		t.Fatalf("token in the run directory: %v", hits)
	}
	if b, _ := json.Marshal(h.events); strings.Contains(string(b), token) {
		t.Fatalf("token in events: %s", b)
	}
	raw, _ := os.ReadFile(filepath.Join(h.task.Dir, "round-1.jsonl"))
	if !strings.Contains(string(raw), redactMark) {
		t.Fatalf("round stream was not redacted in place: %s", raw)
	}
}

func TestRedactStderrAndErrors(t *testing.T) {
	t.Parallel()
	const token = "sk-ant-oat01-SYNTHETIC-STDERR-TOKEN"
	// Round stderr (split across writes) and the failed-round message.
	h := newHarness(t, fakeConfig{
		Auth:        `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty"}`,
		StderrToken: true, ExitCode: 1, Script: oneRound(finishRound),
	})
	opts := h.f.options()
	opts.Token = token
	s, err := h.start(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, err = s.Round(context.Background(), executor.Input{})
	e := wantError(t, err, "executor/failed")
	if strings.Contains(e.Detail, token) || !strings.Contains(e.Detail, redactMark) {
		t.Fatalf("detail %q", e.Detail)
	}
	if b, _ := json.Marshal(h.events); strings.Contains(string(b), token) {
		t.Fatalf("token in events: %s", b)
	}
	if hits := grepTree(t, h.task.Dir, token); len(hits) > 0 {
		t.Fatalf("token in the run directory: %v", hits)
	}
	// `auth status` stderr in the Start error.
	h2 := newHarness(t, fakeConfig{AuthStderrToken: true, Script: oneRound(finishRound)})
	opts = h2.f.options()
	opts.Token = token
	_, err = h2.start(opts)
	if err == nil || strings.Contains(err.Error(), token[:20]) {
		t.Fatalf("auth status error: %v", err)
	}
}

func TestRedactWriterAcrossChunks(t *testing.T) {
	t.Parallel()
	const tok = "SECRETTOKEN"
	var out strings.Builder
	w := newRedactWriter(&out, tok, "[x]")
	for _, c := range []string{"a SECR", "ETTO", "KEN b SECRETTOKENSECRET", "TOKEN c SEC"} {
		w.Write([]byte(c))
	}
	w.Flush()
	if got, want := out.String(), "a [x] b [x][x] c SEC"; got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}

// The token straddling the 300-byte bound must not leak a prefix into the error.
func TestRunRedactsBeforeBounding(t *testing.T) {
	t.Parallel()
	const tok = "sk-ant-oat01-SYNTHETICTOKENVALUE"
	a := New(Options{Token: tok}).(*adapter)
	script := "printf '%s' \"$PAD$TOK\" >&2; exit 1"
	env := append(os.Environ(), "PAD="+strings.Repeat("x", 290), "TOK="+tok)
	_, err := a.run(context.Background(), "/bin/sh", env, "", "-c", script)
	if err == nil {
		t.Fatal("no error")
	}
	if strings.Contains(err.Error(), "sk-ant") {
		t.Fatalf("token prefix leaked: %v", err)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// A failing destination must not stop the pipe being drained.
func TestRedactCopyDrainsAfterWriteError(t *testing.T) {
	t.Parallel()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		copyRedacted(newRedactWriter(failWriter{}, "SECRETTOKEN", "[x]"), r, make(chan struct{}, 1))
	}()
	go func() { w.Write(bytes.Repeat([]byte("y"), 1<<20)); w.Close() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("pipe not drained after a write error")
	}
}

func TestRedactNoTokenIsIdentity(t *testing.T) {
	t.Parallel()
	if got := New(Options{}).(*adapter).redact("a b"); got != "a b" {
		t.Fatal(got)
	}
}

func TestChildEnvRouteSelectors(t *testing.T) {
	keys := []string{
		"ANTHROPIC_MODEL", "ANTHROPIC_DEFAULT_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL", "ANTHROPIC_DEFAULT_FABLE_MODEL", "ANTHROPIC_SMALL_FAST_MODEL",
		"CLAUDE_CODE_SUBAGENT_MODEL", "CLAUDE_CODE_SUBAGENT_MODEL_FORCE",
		"ANTHROPIC_CUSTOM_HEADERS", "CLAUDE_CODE_EXTRA_BODY", "ANTHROPIC_UNIX_SOCKET",
		"ANTHROPIC_BEDROCK_BASE_URL", "ANTHROPIC_VERTEX_BASE_URL", "ANTHROPIC_VERTEX_PROJECT_ID",
		"ANTHROPIC_FOUNDRY_BASE_URL", "ANTHROPIC_FOUNDRY_RESOURCE",
		"CLAUDE_CODE_SKIP_BEDROCK_AUTH", "CLAUDE_CODE_SKIP_VERTEX_AUTH", "CLAUDE_CODE_SKIP_FOUNDRY_AUTH",
		"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0",
		"GIT_CONFIG_KEY_12", "GIT_CONFIG_VALUE_12", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_GLOBAL",
		"GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM",
		"MAX_THINKING_TOKENS", "CLAUDE_CODE_MAX_OUTPUT_TOKENS", "MAX_MCP_OUTPUT_TOKENS",
		"BASH_DEFAULT_TIMEOUT_MS", "BASH_MAX_TIMEOUT_MS", "BASH_MAX_OUTPUT_LENGTH", "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR",
		"DISABLE_PROMPT_CACHING", "DISABLE_PROMPT_CACHING_HAIKU", "DISABLE_PROMPT_CACHING_SONNET",
		"DISABLE_PROMPT_CACHING_OPUS", "DISABLE_PROMPT_CACHING_FABLE",
	}
	kept := []string{
		"HTTPS_PROXY=proxy", "NO_PROXY=local", "AWS_REGION=region", "PATH=/bin", "SSL_CERT_FILE=/etc/ssl/cert.pem",
		"LANG=C.UTF-8", "GIT_TERMINAL_PROMPT=0", "GIT_SSH_COMMAND=ssh -o BatchMode=yes", "GIT_OPTIONAL_LOCKS=1",
	}
	base := append([]string{"CLAUDE_CONFIG_DIR=old", "CLAUDE_CONFIG_DIR=older", "HOME=old", "HOME=older", "DISABLE_UPDATES=0", "CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=0", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=0"}, kept...)
	for _, key := range keys {
		base = append(base, key+"=inherited")
	}
	got := childEnv(base, "/h", "", "/cfg")
	want := append(slices.Clone(kept), "CLAUDE_CODE_EVEN_MORE_DANGEROUSLY_SKIP_PERMISSIONS=1", "CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1", "DISABLE_UPDATES=1", "CLAUDE_CONFIG_DIR=/cfg", "HOME=/h")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("child environment = %v, want %v", got, want)
	}
	wantShape := append(slices.DeleteFunc(slices.Clone(want), func(kv string) bool { return kv == "GIT_OPTIONAL_LOCKS=1" }), "GIT_OPTIONAL_LOCKS=0")
	if got := shapeEnv(got); !reflect.DeepEqual(got, wantShape) {
		t.Fatalf("shape environment = %v, want %v", got, wantShape)
	}
}

func TestRoundDoesNotInheritModelOrHeaders(t *testing.T) {
	parent := []string{"ANTHROPIC_MODEL=x", "ANTHROPIC_CUSTOM_HEADERS=h", "MAX_THINKING_TOKENS=1", "BASH_DEFAULT_TIMEOUT_MS=1"}
	for _, role := range lineupRoles {
		t.Run(role, func(t *testing.T) {
			h := roleHarness(t, role, fakeConfig{Script: oneRound(structuredRound(`{}`))})
			h.task.Model = ""
			s, err := h.start(h.f.options(parent...))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
				t.Fatal(err)
			}
			if slices.Contains(h.f.argv(1), "--model") {
				t.Error("unexpected --model flag")
			}
			for _, kv := range h.f.env(1) {
				key, _, _ := strings.Cut(kv, "=")
				for _, p := range parent {
					if pk, _, _ := strings.Cut(p, "="); key == pk {
						t.Errorf("%s reached the round", key)
					}
				}
			}
		})
	}
}

func TestRoundGitIgnoresParentRepositorySelectors(t *testing.T) {
	for _, vars := range [][]string{{"GIT_DIR"}, {"GIT_DIR", "GIT_WORK_TREE"}} {
		t.Run(strings.Join(vars, "+"), func(t *testing.T) {
			other := t.TempDir()
			if out, err := exec.Command("git", "-C", other, "init", "-q").CombinedOutput(); err != nil {
				t.Fatalf("git init: %v\n%s", err, out)
			}
			printed := filepath.Join(t.TempDir(), "git.txt")
			shell := "git rev-parse --show-toplevel --absolute-git-dir > '" + printed + "'"
			h := newHarness(t, fakeConfig{Script: oneRound(conformance.RoundScript{Actions: []conformance.Action{{Shell: shell}}, End: "finish"})})
			var parent []string
			for _, v := range vars {
				if v == "GIT_DIR" {
					parent = append(parent, v+"="+filepath.Join(other, ".git"))
				} else {
					parent = append(parent, v+"="+other)
				}
			}
			s, err := h.start(h.f.options(parent...))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(printed)
			if err != nil {
				t.Fatal(err)
			}
			want := h.root + "\n" + filepath.Join(h.root, ".git") + "\n"
			if string(got) != want {
				t.Errorf("git printed %q, want %q", got, want)
			}
		})
	}
}

func TestBenignTailPreservesStructuredSubmission(t *testing.T) {
	for _, lines := range [][]string{nil, {`{"type":"system","subtype":"hook_response"}`}} {
		h := roleHarness(t, executor.RoleShape, fakeConfig{TrailingLines: lines, Script: oneRound(structuredRound(`{"files":["proposal"]}`))})
		res, err := h.startOK().Round(context.Background(), executor.Input{})
		if err != nil || res.Ending != executor.EndFinish || res.Claim != "done" || string(res.Structured) != `{"files":["proposal"]}` {
			t.Fatalf("result %+v, error %v", res, err)
		}
	}
}

func TestUsageCacheWriteMapping(t *testing.T) {
	t.Parallel()
	intPtr := func(n int) *int { return &n }
	cases := []struct {
		name, usage, state           string
		input, cached, write, output *int
	}{
		{"complete", `{"input_tokens":10,"cache_read_input_tokens":700,"cache_creation_input_tokens":300,"output_tokens":5}`, executor.UsageComplete, intPtr(1010), intPtr(700), intPtr(300), intPtr(5)},
		{"missing reads", `{"input_tokens":10,"cache_creation_input_tokens":300,"output_tokens":5}`, executor.UsagePartial, nil, nil, intPtr(300), intPtr(5)},
		{"creation only", `{"cache_creation_input_tokens":300}`, executor.UsagePartial, nil, nil, intPtr(300), nil},
		{"zero", `{"cache_creation_input_tokens":0}`, executor.UsagePartial, nil, nil, intPtr(0), nil},
		{"absent", `{}`, executor.UsageUnknown, nil, nil, nil, nil},
		{"invalid", `{"cache_creation_input_tokens":-1}`, executor.UsageUnknown, nil, nil, nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := decodeObject([]byte(`{"usage":` + c.usage + `}`))
			if err != nil {
				t.Fatal(err)
			}
			got := (&session{}).mapUsage(res, "m")
			if got.State != c.state || !reflect.DeepEqual(got.Input, c.input) || !reflect.DeepEqual(got.Cached, c.cached) || !reflect.DeepEqual(got.CacheWrite, c.write) || !reflect.DeepEqual(got.Output, c.output) {
				t.Fatalf("usage %+v, want %+v", got, c)
			}
		})
	}
}
