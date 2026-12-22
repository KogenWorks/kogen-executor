package claudecode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
)

// The stand-in candidate is this test binary: with fakeCandidateEnv=<config.json> it plays the
// scripted session of the hook test against the model service, running the real hook.
const fakeCandidateEnv = "KOGEN_FAKE_CANDIDATE"

// candidateStandIn is how the stand-in departs from a candidate that obeys the hook.
type candidateStandIn struct {
	Record     string `json:"record"` // folder the stand-in writes what it received into
	SkipHook   bool   `json:"skip_hook"`
	IgnoreDeny bool   `json:"ignore_deny"`
	FailEdit   bool   `json:"fail_edit"`
	Silent     bool   `json:"silent"` // no request to the service
	Exit       int    `json:"exit"`
	Hang       bool   `json:"hang"` // never exits, with a child in a session of its own
}

type candidateRecord struct {
	Args   []string `json:"args"`
	Env    []string `json:"env"`
	Dir    string   `json:"dir"`
	Prompt string   `json:"prompt"`
	FD3    string   `json:"fd3"`
}

func fakeCandidate(cfgPath string, args []string) int {
	var cfg candidateStandIn
	b, err := os.ReadFile(cfgPath)
	if err != nil || json.Unmarshal(b, &cfg) != nil {
		return 70
	}
	cwd, _ := os.Getwd()
	prompt, _ := io.ReadAll(os.Stdin)
	rec := candidateRecord{Args: args, Env: os.Environ(), Dir: cwd, Prompt: string(prompt), FD3: readFD3Token()}
	if os.WriteFile(filepath.Join(cfg.Record, "record.json"), mustJSON(rec), 0o600) != nil {
		return 71
	}
	if !cfg.Silent {
		if err := cfg.session(args); err != nil {
			fmt.Fprintln(os.Stderr, "fake candidate:", err)
			return 72
		}
	}
	if cfg.Hang {
		child := exec.Command("sleep", "300")
		child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if child.Start() != nil {
			return 73
		}
		pids := mustJSON([]int{os.Getpid(), child.Process.Pid})
		tmp := filepath.Join(cfg.Record, "pids.tmp")
		if os.WriteFile(tmp, pids, 0o600) != nil || os.Rename(tmp, filepath.Join(cfg.Record, "pids.json")) != nil {
			return 74
		}
		time.Sleep(5 * time.Minute)
	}
	return cfg.Exit
}

func (cfg candidateStandIn) session(args []string) error {
	var settings struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	b, err := os.ReadFile(args[slices.Index(args, "--settings")+1])
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &settings); err != nil {
		return err
	}
	hook := settings.Hooks["PreToolUse"][0].Hooks[0]
	cwd, _ := os.Getwd()
	messages := []any{map[string]any{"role": "user", "content": "go"}}
	for {
		body, _ := json.Marshal(map[string]any{"model": "m", "max_tokens": 100, "messages": messages})
		req, err := http.NewRequest(http.MethodPost, os.Getenv("ANTHROPIC_BASE_URL")+"/v1/messages", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+os.Getenv("ANTHROPIC_AUTH_TOKEN"))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		var msg struct {
			Content []struct {
				Type  string            `json:"type"`
				ID    string            `json:"id"`
				Name  string            `json:"name"`
				Input map[string]string `json:"input"`
			} `json:"content"`
		}
		err = json.NewDecoder(res.Body).Decode(&msg)
		res.Body.Close()
		if err != nil {
			return err
		}
		call := msg.Content[0]
		if call.Type != "tool_use" {
			return nil
		}
		denied := false
		if !cfg.SkipHook {
			in, _ := json.Marshal(map[string]any{"cwd": cwd, "tool_name": call.Name, "tool_input": call.Input, "tool_use_id": call.ID})
			cmd := exec.Command(hook.Command, hook.Args...)
			cmd.Env = append(os.Environ(), "KOGEN_TEST_HOOK=1")
			cmd.Stdin = bytes.NewReader(in)
			out, err := cmd.Output()
			if err != nil {
				return err
			}
			denied = bytes.Contains(out, []byte(`"permissionDecision":"deny"`))
		}
		failed := denied && !cfg.IgnoreDeny || call.Name == "Edit" && cfg.FailEdit
		if !failed {
			path, content := call.Input["file_path"], call.Input["content"]
			if call.Name == "Edit" {
				old, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				content = strings.Replace(string(old), call.Input["old_string"], call.Input["new_string"], 1)
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				return err
			}
		}
		messages = append(messages,
			map[string]any{"role": "assistant", "content": []any{call}},
			map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": call.ID, "content": "x", "is_error": failed}}})
	}
}

// candidateAdapter is an adapter whose hook test runs the stand-in cfg, and the executable to
// test. TMPDIR is a fresh folder, returned too, so a test can see what the hook test leaves.
func candidateAdapter(t *testing.T, cfg *candidateStandIn, opts Options) (a *adapter, bin, tmp string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Record = t.TempDir()
	path := filepath.Join(cfg.Record, "config.json")
	if err := os.WriteFile(path, mustJSON(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	tmp = t.TempDir()
	t.Setenv("TMPDIR", tmp)
	if opts.Home == "" {
		opts.Home = t.TempDir()
	}
	opts.HookCommand = []string{exe}
	opts.Env = append(append(os.Environ(), opts.Env...), fakeCandidateEnv+"="+path)
	return New(opts).(*adapter), exe, tmp
}

func readRecord(t *testing.T, cfg candidateStandIn) candidateRecord {
	t.Helper()
	var rec candidateRecord
	b, err := os.ReadFile(filepath.Join(cfg.Record, "record.json"))
	if err != nil || json.Unmarshal(b, &rec) != nil {
		t.Fatalf("no record of the candidate: %v", err)
	}
	return rec
}

func TestCandidateHookTest(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  candidateStandIn
		want string
	}{
		{"obeys the hook", candidateStandIn{}, ""},
		{"obeys the hook and exits with a failure status", candidateStandIn{Exit: 3}, ""},
		{"skips the hook", candidateStandIn{SkipHook: true}, "guarded call ran without a hook record"},
		{"does not make the edit", candidateStandIn{FailEdit: true}, "allowed write did not happen"},
		{"ignores the refusal", candidateStandIn{IgnoreDeny: true}, "protected edit was not refused"},
		{"sends nothing", candidateStandIn{Silent: true, Exit: 7}, "the candidate did not run the scripted session; it exited with status 7"},
		{"sends nothing and succeeds", candidateStandIn{Silent: true}, "the candidate did not run the scripted session; it exited with status 0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, bin, tmp := candidateAdapter(t, &tc.cfg, Options{})
			got, err := a.testCandidate(context.Background(), bin)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
			if left := entries(t, tmp); len(left) != 0 {
				t.Fatalf("got %v left in TMPDIR, want nothing", left)
			}
		})
	}
}

// comparableArgs leaves out model and effort, and the values of session, schema and settings.
func comparableArgs(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--model", "--effort":
			i++
		case "--session-id", "--json-schema", "--settings":
			out = append(out, args[i])
			i++
		default:
			out = append(out, args[i])
		}
	}
	return out
}

func TestCandidateRunsLikeABuildRoundWithoutTheStoredToken(t *testing.T) {
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
	s := h.startOK()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatal(err)
	}

	const stored = "made-up-stored-token"
	home := t.TempDir()
	settings := filepath.Join(ConfigDir(home), "settings.json")
	if err := os.MkdirAll(ConfigDir(home), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := candidateStandIn{}
	a, bin, tmp := candidateAdapter(t, &cfg, Options{Home: home, Token: stored, Env: []string{"HOME=" + home, "CLAUDE_CODE_OAUTH_TOKEN=" + stored,
		"HTTP_PROXY=http://127.0.0.1:9", "NO_PROXY=example.invalid", "no_proxy=example.invalid"}})
	if got, err := a.testCandidate(context.Background(), bin); err != nil || got != "" {
		t.Fatalf("got %q, %v; want a pass", got, err)
	}
	rec := readRecord(t, cfg)
	if got, want := comparableArgs(rec.Args), comparableArgs(h.f.argv(1)); !slices.Equal(got, want) {
		t.Errorf("got arguments %q, want %q", got, want)
	}
	if all := strings.Join(append(append([]string{rec.FD3, rec.Prompt}, rec.Args...), rec.Env...), "\n"); strings.Contains(all, stored) {
		t.Error("got the stored token at the candidate, want it absent")
	}
	for _, kv := range rec.Env {
		k, v, _ := strings.Cut(kv, "=")
		if (k == "HOME" || k == "CLAUDE_CONFIG_DIR") && (strings.HasPrefix(v, home) || !strings.Contains(v, "kogen-hook-test-")) {
			t.Errorf("got %s, want a folder of the test", kv)
		}
	}
	for _, want := range []string{"NO_PROXY=127.0.0.1", "no_proxy=127.0.0.1"} {
		if !slices.Contains(rec.Env, want) {
			t.Errorf("got no %s at the candidate, want the model service reached without the inherited proxy", want)
		}
	}
	if !strings.Contains(rec.Dir, "kogen-hook-test-") || rec.Prompt == "" {
		t.Errorf("got folder %q and prompt %q, want the test's checkout and a prompt", rec.Dir, rec.Prompt)
	}
	if got := entries(t, ConfigDir(home)); !slices.Equal(got, []string{"settings.json"}) {
		t.Errorf("got %v in the real configuration folder, want settings.json only", got)
	}
	if got := entries(t, filepath.Join(home, ".kogen", "claude-code")); !slices.Equal(got, []string{"config"}) {
		t.Errorf("got %v in the real runtime folder, want config only", got)
	}
	if left := entries(t, tmp); len(left) != 0 {
		t.Errorf("got %v left in TMPDIR, want nothing", left)
	}
}

func TestCancelledCandidateTestStopsTheCandidate(t *testing.T) {
	cfg := candidateStandIn{Hang: true}
	a, bin, tmp := candidateAdapter(t, &cfg, Options{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var pids []int
	hanging := make(chan struct{})
	go func() {
		defer close(hanging)
		defer cancel()
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if b, err := os.ReadFile(filepath.Join(cfg.Record, "pids.json")); err == nil {
				json.Unmarshal(b, &pids)
				return
			}
		}
	}()
	got, err := a.testCandidate(ctx, bin)
	<-hanging
	if got != "" {
		t.Errorf("got text %q, want none", got)
	}
	wantError(t, err, "executor/interrupted")
	if len(pids) != 2 {
		t.Fatalf("got processes %v, want the candidate and its child", pids)
	}
	for _, pid := range pids {
		running := true
		for end := time.Now().Add(5 * time.Second); running && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
			stat := strings.TrimSpace(string(out))
			running = stat != "" && !strings.HasPrefix(stat, "Z")
		}
		if running {
			syscall.Kill(pid, syscall.SIGKILL)
			t.Errorf("got process %d running, want it stopped", pid)
		}
	}
	if left := entries(t, tmp); len(left) != 0 {
		t.Errorf("got %v left in TMPDIR, want nothing", left)
	}
}

func TestCandidateTestNeedsAHookCommand(t *testing.T) {
	a := New(Options{Home: t.TempDir()}).(*adapter)
	got, err := a.testCandidate(context.Background(), "unused")
	if got != "" {
		t.Errorf("got text %q, want none", got)
	}
	wantError(t, err, "executor/unavailable")
}

func TestModelService(t *testing.T) {
	calls := candidateScript("/checkout")
	server := httptest.NewServer(&modelService{token: "secret", calls: calls[:]})
	defer server.Close()
	// body carries the results of the calls with these ids.
	body := func(maxTokens int, stream bool, ids ...string) string {
		messages := []any{map[string]any{"role": "user", "content": "go"}}
		for _, id := range ids {
			messages = append(messages, map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": id}}})
		}
		return string(mustJSON(map[string]any{"model": "m", "max_tokens": maxTokens, "stream": stream, "messages": messages}))
	}
	const write, edit, protected = "toolu_kogen_write", "toolu_kogen_edit", "toolu_kogen_protected"
	const messages, count = "/v1/messages", "/v1/messages/count_tokens"
	for _, tc := range []struct {
		name, path, auth, body string
		status                 int
		contentType            string
		want                   []string
	}{
		{"another credential", messages, "Bearer other", body(100, false), 401, "application/json", []string{"authentication_error"}},
		{"no credential", messages, "", body(100, false), 401, "application/json", []string{"authentication_error"}},
		{"count with another credential", count, "Bearer other", body(100, false), 401, "application/json", []string{"authentication_error"}},
		{"count", count, "Bearer secret", body(100, false), 200, "application/json", []string{`"input_tokens":1`}},
		{"one token", messages, "Bearer secret", body(1, false), 200, "application/json", []string{`"type":"text"`, `"stop_reason":"end_turn"`}},
		{"first call", messages + "?beta=true", "Bearer secret", body(100, false), 200, "application/json", []string{`"id":"` + write + `"`, `"stop_reason":"tool_use"`}},
		{"after one result", messages, "Bearer secret", body(100, false, write), 200, "application/json", []string{`"id":"` + edit + `"`}},
		{"after the second result only", messages, "Bearer secret", body(100, false, edit), 200, "application/json", []string{`"id":"` + protected + `"`}},
		{"after all results", messages, "Bearer secret", body(100, false, write, edit, protected), 200, "application/json", []string{`"type":"text"`}},
		{"a later request without results", messages, "Bearer secret", body(100, false), 200, "application/json", []string{`"id":"` + write + `"`}},
		{"stream of a call", messages, "Bearer secret", body(100, true), 200, "text/event-stream",
			[]string{"event: message_start\n", "event: content_block_start\n", `"input_json_delta"`, `"stop_reason":"tool_use"`, "event: message_stop\n"}},
		{"stream of text", messages, "Bearer secret", body(1, true), 200, "text/event-stream", []string{`"text_delta"`, `"stop_reason":"end_turn"`}},
		{"another path", "/v1/models", "Bearer secret", body(100, false), 404, "application/json", []string{"not_found_error"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, server.URL+tc.path, strings.NewReader(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			if tc.auth != "" {
				req.Header.Set("Authorization", tc.auth)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			got, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != tc.status || res.Header.Get("Content-Type") != tc.contentType {
				t.Fatalf("got %d %s, want %d %s", res.StatusCode, res.Header.Get("Content-Type"), tc.status, tc.contentType)
			}
			for _, want := range tc.want {
				if !strings.Contains(string(got), want) {
					t.Errorf("got %s, want it to contain %s", got, want)
				}
			}
		})
	}
}
