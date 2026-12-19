package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

const (
	agyCaptureEnv   = "KOGEN_ACCEPTANCE_AGY_CAPTURE"
	forceStorageEnv = "AGY_CLI_FORCE_FILE_TOKEN_STORAGE"
)

type agyCapture struct {
	Args []string `json:"args"`
	Env  []string `json:"env"`
}

func main() {
	if filepath.Base(os.Args[0]) == "agy" {
		os.Exit(runFakeAgy(os.Args[1:]))
	}
	if len(os.Args) >= 2 && (os.Args[1] == "--version" || os.Args[1] == "auth" || os.Args[1] == "-p") {
		os.Exit(runFakeClaude(os.Args[1:]))
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runFakeAgy(args []string) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println("1.6.0-fake")
		return 0
	}
	_, _ = io.ReadAll(os.Stdin)
	capturePath := os.Getenv(agyCaptureEnv)
	if capturePath == "" {
		fmt.Fprintln(os.Stderr, "missing capture path")
		return 2
	}
	data, err := json.Marshal(agyCapture{Args: args, Env: os.Environ()})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := os.WriteFile(capturePath, data, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	stream := false
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--output-format" && args[i+1] == "stream-json" {
			stream = true
			break
		}
	}
	if stream {
		fmt.Println(`{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-1","structured_output":{},"usage":{"input_tokens":10,"output_tokens":5,"cache_read_tokens":2}}}`)
	} else {
		fmt.Println(`{"usage":{"input":10,"cached":2,"output":5}}`)
	}
	return 0
}

func runFakeClaude(args []string) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println(claudecode.Version + " (Claude Code)")
		return 0
	}
	if len(args) >= 2 && args[0] == "auth" && args[1] == "status" {
		fmt.Println(`{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty"}`)
		return 0
	}
	_, _ = io.ReadAll(os.Stdin)
	cfgDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if cfgDir != "" {
		data, _ := json.Marshal(os.Environ())
		_ = os.WriteFile(filepath.Join(cfgDir, "claude-env.json"), data, 0o600)
	}
	sessionID := ""
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--session-id" || args[i] == "--resume" {
			sessionID = args[i+1]
			break
		}
	}
	cwd, _ := os.Getwd()
	cwd, _ = filepath.EvalSymlinks(cwd)
	out := func(m map[string]any) {
		b, _ := json.Marshal(m)
		os.Stdout.Write(append(b, '\n'))
	}
	out(map[string]any{
		"type": "system", "subtype": "init", "cwd": cwd, "session_id": sessionID, "mcp_servers": []any{},
		"model": "claude-sonnet-5-5", "permissionMode": "bypassPermissions", "apiKeySource": "none",
		"claude_code_version": claudecode.Version, "uuid": "00000000-0000-4000-8000-000000000001",
	})
	out(map[string]any{
		"type": "result", "subtype": "success", "is_error": false, "num_turns": 1, "session_id": sessionID,
		"result": "done", "terminal_reason": "completed", "stop_reason": "end_turn",
		"permission_denials": []any{}, "structured_output": map[string]any{},
	})
	return 0
}

func run(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: driver antigravity <role> <root> <unset|preset:val> | driver claudecode <root>")
	}
	switch args[0] {
	case "antigravity":
		if len(args) != 4 {
			return fmt.Errorf("usage: driver antigravity <role> <root> <unset|preset:val>")
		}
		return runAntigravity(args[1], args[2], args[3])
	case "claudecode":
		return runClaudecode(args[1])
	default:
		return fmt.Errorf("unknown mode %q", args[0])
	}
}

func runAntigravity(role, root, envMode string) error {
	binDir := filepath.Join(root, "bin")
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(binDir, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(workDir); err == nil {
		workDir = resolved
	}
	if err := os.Chdir(workDir); err != nil {
		return err
	}
	if err := os.Setenv("PWD", workDir); err != nil {
		return err
	}
	if err := os.Setenv("KOGEN_ACCEPTANCE_SENTINEL", "keep-me"); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	agyPath := filepath.Join(binDir, "agy")
	if err := os.Symlink(self, agyPath); err != nil {
		return err
	}
	capturePath := filepath.Join(root, "capture.json")
	if err := os.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		return err
	}
	if err := os.Setenv(agyCaptureEnv, capturePath); err != nil {
		return err
	}
	if envMode == "unset" {
		if err := os.Unsetenv(forceStorageEnv); err != nil {
			return err
		}
	} else if val, ok := strings.CutPrefix(envMode, "preset:"); ok {
		if err := os.Setenv(forceStorageEnv, val); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("invalid env mode %q", envMode)
	}
	parentEnv := os.Environ()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	task := executor.Task{
		Role:   role,
		Root:   workDir,
		Model:  "test-model",
		Effort: "low",
		Schema: json.RawMessage(`{"type":"object"}`),
		Brief:  executor.Brief{Stable: "stable", Dynamic: "dynamic"},
	}
	sess, err := antigravity.New().Start(ctx, task, nil)
	if err != nil {
		return fmt.Errorf("antigravity Start(%s): %w", role, err)
	}
	defer sess.Close()
	if _, err := sess.Round(ctx, executor.Input{}); err != nil {
		return fmt.Errorf("antigravity Round(%s): %w", role, err)
	}
	raw, err := os.ReadFile(capturePath)
	if err != nil {
		return fmt.Errorf("read capture: %w", err)
	}
	var cap agyCapture
	if err := json.Unmarshal(raw, &cap); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{
		"role":       role,
		"parent_env": parentEnv,
		"child_env":  cap.Env,
		"args":       cap.Args,
	})
}

func runClaudecode(root string) error {
	home := filepath.Join(root, "home")
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(workDir); err == nil {
		workDir = resolved
	}
	if err := os.Chdir(workDir); err != nil {
		return err
	}
	if err := os.Setenv("PWD", workDir); err != nil {
		return err
	}
	if err := os.Setenv("KOGEN_ACCEPTANCE_SENTINEL", "keep-me"); err != nil {
		return err
	}
	if err := installFakeClaude(home); err != nil {
		return err
	}
	var baseEnv []string
	prefix := forceStorageEnv + "="
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, prefix) {
			baseEnv = append(baseEnv, kv)
		}
	}
	opts := claudecode.Options{Home: home, HookCommand: []string{"/bin/true"}, Stderr: io.Discard, Env: baseEnv}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	task := executor.Task{
		Role:   executor.RoleBuild,
		Root:   workDir,
		Dir:    filepath.Join(root, "artifacts"),
		Home:   home,
		Model:  "claude-sonnet-5-5",
		Schema: json.RawMessage(`{"type":"object"}`),
		Brief:  executor.Brief{Stable: "stable", Dynamic: "dynamic"},
	}
	sess, err := claudecode.New(opts).Start(ctx, task, nil)
	if err != nil {
		return fmt.Errorf("claudecode Start: %w", err)
	}
	defer sess.Close()
	if _, err := sess.Round(ctx, executor.Input{}); err != nil {
		return fmt.Errorf("claudecode Round: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(claudecode.ConfigDir(home), "claude-env.json"))
	if err != nil {
		return fmt.Errorf("read claude capture: %w", err)
	}
	var env []string
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{
		"child_env": env,
	})
}

func installFakeClaude(home string) error {
	if err := os.MkdirAll(claudecode.RuntimeDir(home), 0o700); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	src, err := os.Open(self)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(claudecode.RuntimePath(home), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return err
	}
	size, ok := claudecode.RuntimeSize()
	if !ok {
		return fmt.Errorf("unsupported local fixture platform")
	}
	if err := dst.Truncate(size); err != nil {
		return err
	}
	return dst.Close()
}
