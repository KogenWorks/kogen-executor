package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

func envValue(key string) string {
	prefix := key + "="
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, prefix) {
			return kv[len(prefix):]
		}
	}
	return ""
}

func main() {
	base := filepath.Base(os.Args[0])
	switch base {
	case "claude":
		runFakeClaude()
		return
	case "agy":
		runFakeAgy()
		return
	}
	mode := flag.String("mode", "", "driver mode")
	role := flag.String("role", "build", "role")
	protected := flag.String("protected", "", "protected path")
	flag.Parse()

	var out any
	var err error
	switch *mode {
	case "claudecode-lean":
		out, err = runClaudeCode(*role, true)
	case "claudecode-plain":
		out, err = runClaudeCode(*role, false)
	case "antigravity-lean":
		out, err = runAntigravityLean(*protected)
	case "antigravity-plain":
		out, err = runAntigravityPlain()
	case "antigravity-tools":
		out, err = runAntigravityTools()
	default:
		err = fmt.Errorf("unknown mode %q", *mode)
	}
	if err != nil {
		b, _ := json.Marshal(map[string]any{"error": err.Error()})
		fmt.Println(string(b))
		os.Exit(1)
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
}

type capturedRound struct {
	Args     []string        `json:"args"`
	Env      []string        `json:"env"`
	Stdin    string          `json:"stdin"`
	Settings json.RawMessage `json:"settings,omitempty"`
}

func runFakeClaude() {
	args := os.Args[1:]
	if len(args) >= 1 && args[0] == "--version" {
		fmt.Println("99.99.99 (Claude Code)")
		return
	}
	if len(args) >= 2 && args[0] == "auth" && args[1] == "status" {
		fmt.Println(`{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","subscriptionType":"max"}`)
		return
	}
	state := envValue("KOGEN_DRIVER_STATE")
	cwd := envValue("KOGEN_DRIVER_CWD")
	stdinBytes, _ := io.ReadAll(os.Stdin)
	n := nextCall(state)
	var settingsRaw json.RawMessage
	var sid string
	for i := 0; i < len(args)-1; i++ {
		switch args[i] {
		case "--session-id", "--resume":
			sid = args[i+1]
		case "--settings":
			if b, err := os.ReadFile(args[i+1]); err == nil {
				settingsRaw = json.RawMessage(b)
			}
		}
	}
	rec := capturedRound{Args: args, Env: os.Environ(), Stdin: string(stdinBytes), Settings: settingsRaw}
	b, _ := json.Marshal(rec)
	_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("round-%d.json", n)), b, 0o600)
	initLine, _ := json.Marshal(map[string]any{
		"type": "system", "subtype": "init", "cwd": cwd, "session_id": sid,
		"mcp_servers": []any{}, "permissionMode": "bypassPermissions",
		"apiKeySource": "none", "claude_code_version": "99.99.99", "model": "claude-sonnet-5-5",
	})
	resLine, _ := json.Marshal(map[string]any{
		"type": "result", "subtype": "success", "is_error": false, "result": "done",
		"session_id": sid, "num_turns": 1, "terminal_reason": "completed",
	})
	fmt.Println(string(initLine))
	fmt.Println(string(resLine))
}

func runFakeAgy() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println("1.6.4-fake")
		return
	}
	state := envValue("KOGEN_DRIVER_STATE")
	stdinBytes, _ := io.ReadAll(os.Stdin)
	n := nextCall(state)
	rec := capturedRound{Args: args, Env: os.Environ(), Stdin: string(stdinBytes)}
	b, _ := json.Marshal(rec)
	_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("round-%d.json", n)), b, 0o600)
	if lines, err := os.ReadFile(filepath.Join(state, fmt.Sprintf("reply-%d.jsonl", n))); err == nil {
		_, _ = os.Stdout.Write(lines)
		return
	}
	fmt.Println(`{"event":"init","init":{"permission_mode":"always-proceed"}}`)
	fmt.Println(`{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-1","structured_output":{"summary":"ok"},"usage":{"input_tokens":10,"output_tokens":5,"cache_read_tokens":2}}}`)
}

func nextCall(state string) int {
	p := filepath.Join(state, "calls")
	b, _ := os.ReadFile(p)
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	n++
	_ = os.WriteFile(p, []byte(strconv.Itoa(n)), 0o600)
	return n
}

func setLean(b *executor.Brief, lean bool) error {
	if !lean {
		return nil
	}
	v := reflect.ValueOf(b).Elem().FieldByName("Lean")
	if !v.IsValid() || v.Kind() != reflect.Bool || !v.CanSet() {
		return fmt.Errorf("executor.Brief has no bool Lean field")
	}
	v.SetBool(true)
	return nil
}

func copySelf(dst string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o700)
}

func runClaudeCode(role string, lean bool) (any, error) {
	tmp, err := os.MkdirTemp("", "kogen-cc-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	home := filepath.Join(tmp, "home")
	checkout := filepath.Join(tmp, "checkout")
	dir := filepath.Join(tmp, "dir")
	state := filepath.Join(tmp, "state")
	for _, d := range []string{home, checkout, state, filepath.Join(home, ".kogen"), filepath.Join(home, ".kogen", "claude-code"), filepath.Join(home, ".kogen", "claude-code", "99.99.99")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	if err := copySelf(filepath.Join(home, ".kogen", "claude-code", "99.99.99", "claude")); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(home, ".kogen", "claude-code", "active"), []byte("99.99.99\n"), 0o600); err != nil {
		return nil, err
	}
	realCheckout, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		return nil, err
	}
	brief := executor.Brief{Stable: "STABLE brief", Dynamic: "DYNAMIC files"}
	if err := setLean(&brief, lean); err != nil {
		return nil, err
	}
	baseEnv := append(append([]string(nil), os.Environ()...),
		"KOGEN_DRIVER_STATE="+state,
		"KOGEN_DRIVER_CWD="+realCheckout,
		"CLAUDE_CODE_DISABLE_ATTACHMENTS=0",
		"FORCE_PROMPT_CACHING_5M=0",
	)
	ex := claudecode.New(claudecode.Options{
		Home:        home,
		HookCommand: []string{"/bin/true"},
		Env:         baseEnv,
	})
	task := executor.Task{
		Role:   role,
		Root:   checkout,
		Brief:  brief,
		Model:  "claude-sonnet-5-5",
		Effort: "low",
		Home:   home,
		Dir:    dir,
		RunID:  "run-1",
		Schema: json.RawMessage(`{"type":"object"}`),
	}
	sess, err := ex.Start(context.Background(), task, nil)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	if _, err := sess.Round(context.Background(), executor.Input{}); err != nil {
		return nil, err
	}
	if _, err := sess.Round(context.Background(), executor.Input{Feedback: "fix the test"}); err != nil {
		return nil, err
	}
	var rounds []capturedRound
	for _, n := range []int{1, 2} {
		b, err := os.ReadFile(filepath.Join(state, fmt.Sprintf("round-%d.json", n)))
		if err != nil {
			return nil, err
		}
		var r capturedRound
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		rounds = append(rounds, r)
	}
	constraints := claudecode.Constraints
	if role == executor.RoleReview {
		constraints = claudecode.ReviewConstraints
	}
	return map[string]any{
		"constraints": constraints,
		"rounds":      rounds,
	}, nil
}

func runAntigravitySession(role string, lean bool, protected []string, prewriteAgent string) (map[string]any, error) {
	tmp, err := os.MkdirTemp("", "kogen-agy-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	binDir := filepath.Join(tmp, "bin")
	home := filepath.Join(tmp, "home")
	checkout := filepath.Join(tmp, "checkout")
	state := filepath.Join(tmp, "state")
	for _, d := range []string{binDir, home, checkout, state} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	if err := copySelf(filepath.Join(binDir, "agy")); err != nil {
		return nil, err
	}
	if prewriteAgent != "" {
		agentPath := filepath.Join(home, ".gemini", "config", "agents", prewriteAgent)
		if err := os.MkdirAll(filepath.Dir(agentPath), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(agentPath, []byte("stale agent content\n"), 0o600); err != nil {
			return nil, err
		}
	}
	oldPath := envValue("PATH")
	oldHome := envValue("HOME")
	_ = os.Setenv("PATH", binDir+string(os.PathListSeparator)+oldPath)
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("KOGEN_DRIVER_STATE", state)
	defer func() {
		_ = os.Setenv("PATH", oldPath)
		_ = os.Setenv("HOME", oldHome)
		_ = os.Unsetenv("KOGEN_DRIVER_STATE")
	}()

	brief := executor.Brief{Stable: "STABLE brief", Dynamic: "DYNAMIC files"}
	if err := setLean(&brief, lean); err != nil {
		return nil, err
	}
	task := executor.Task{
		Role:      role,
		Root:      checkout,
		Protected: protected,
		Brief:     brief,
		Model:     "gemini-test",
		Effort:    "low",
		Home:      home,
		RunID:     "run-1",
		Schema:    json.RawMessage(`{"type":"object"}`),
	}
	ex := antigravity.New()
	var firstBytes int
	if sizer, ok := ex.(executor.PromptSizer); ok {
		firstBytes = sizer.FirstPromptBytes(role, brief)
	}
	sess, err := ex.Start(context.Background(), task, nil)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	if _, err := sess.Round(context.Background(), executor.Input{}); err != nil {
		return nil, err
	}
	if _, err := sess.Round(context.Background(), executor.Input{Feedback: "second round feedback"}); err != nil {
		return nil, err
	}
	var rounds []capturedRound
	for _, n := range []int{1, 2} {
		b, err := os.ReadFile(filepath.Join(state, fmt.Sprintf("round-%d.json", n)))
		if err != nil {
			return nil, err
		}
		var r capturedRound
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		rounds = append(rounds, r)
	}
	agents := map[string]string{}
	entries, _ := os.ReadDir(filepath.Join(home, ".gemini", "config", "agents"))
	for _, e := range entries {
		if b, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "agents", e.Name())); err == nil {
			agents[e.Name()] = string(b)
		}
	}
	return map[string]any{
		"first_prompt_bytes": firstBytes,
		"rounds":             rounds,
		"agents":             agents,
	}, nil
}

func runAntigravityLean(protected string) (any, error) {
	var prot []string
	if protected != "" {
		prot = []string{protected}
	}
	buildRes, err := runAntigravitySession(executor.RoleBuild, true, prot, "kogen-build.md")
	if err != nil {
		return nil, err
	}
	reviewRes, err := runAntigravitySession(executor.RoleReview, true, prot, "kogen-review.md")
	if err != nil {
		return nil, err
	}
	return map[string]any{"build": buildRes, "review": reviewRes}, nil
}

func runAntigravityPlain() (any, error) {
	return runAntigravitySession(executor.RoleBuild, false, []string{".kogen/project.yaml"}, "")
}

func runAntigravityTools() (any, error) {
	tmp, err := os.MkdirTemp("", "kogen-agy-tools-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	binDir := filepath.Join(tmp, "bin")
	home := filepath.Join(tmp, "home")
	checkout := filepath.Join(tmp, "checkout")
	state := filepath.Join(tmp, "state")
	for _, d := range []string{binDir, home, checkout, state} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	if err := copySelf(filepath.Join(binDir, "agy")); err != nil {
		return nil, err
	}
	reply := strings.Join([]string{
		`{"event":"init","init":{"permission_mode":"always-proceed"}}`,
		`{"event":"step_update","step_update":{"step_id":"s1","step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"a.go"}}}}`,
		`{"event":"step_update","step_update":{"step_id":"s2","step_type":"tool","state":"DONE","tool_name":"edit_file","tool_info":{"name":"edit_file","parameters":{"Path":"b.go"}}}}`,
		`{"event":"step_update","step_update":{"step_id":"s3","step_type":"tool","state":"DONE","tool_name":"write_file","tool_info":{"name":"write_file","parameters":{"Path":"c.go"}}}}`,
		`{"event":"step_update","step_update":{"step_id":"s4","step_type":"tool","state":"DONE","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"echo hello"}}}}`,
		`{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-1","structured_output":{"summary":"ok"},"usage":{"input_tokens":10,"output_tokens":5,"cache_read_tokens":2}}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(state, "reply-1.jsonl"), []byte(reply), 0o600); err != nil {
		return nil, err
	}
	oldPath := envValue("PATH")
	oldHome := envValue("HOME")
	_ = os.Setenv("PATH", binDir+string(os.PathListSeparator)+oldPath)
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("KOGEN_DRIVER_STATE", state)
	defer func() {
		_ = os.Setenv("PATH", oldPath)
		_ = os.Setenv("HOME", oldHome)
		_ = os.Unsetenv("KOGEN_DRIVER_STATE")
	}()
	var events []map[string]any
	task := executor.Task{
		Role:   executor.RoleBuild,
		Root:   checkout,
		Brief:  executor.Brief{Stable: "plain", Dynamic: "brief"},
		Model:  "gemini-test",
		Effort: "low",
		Home:   home,
		RunID:  "run-1",
		Schema: json.RawMessage(`{"type":"object"}`),
	}
	sess, err := antigravity.New().Start(context.Background(), task, func(ev map[string]any) {
		if ev["event"] == "executor_tool" {
			events = append(events, ev)
		}
	})
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	if _, err := sess.Round(context.Background(), executor.Input{}); err != nil {
		return nil, err
	}
	return map[string]any{"tools": events}, nil
}
