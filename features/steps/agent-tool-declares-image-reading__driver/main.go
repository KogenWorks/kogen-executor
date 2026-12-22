// Command driver observes the Claude Code executor through its public API. "describe" prints the
// descriptor. "prompts" runs the first round of every role and prints what the scripted agent tool
// received. "reads <file>" runs one Build round in which the scripted agent tool reports the Read
// calls of the JSON file, and prints the events.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

const (
	recordEnv = "IMAGE_READING_RECORD"
	readsEnv  = "IMAGE_READING_READS"
)

var roles = []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview}

type read struct {
	File    string `json:"file"`
	Content any    `json:"content"`
}

type received struct {
	Role         string `json:"role"`
	Prompt       string `json:"prompt"`
	SystemPrompt string `json:"system_prompt"`
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func emit(v any) {
	b, err := json.Marshal(v)
	must(err)
	fmt.Println(string(b))
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		panic("usage: driver describe | prompts | reads <file>")
	}
	switch args[0] {
	case "hook":
		os.Exit(claudecode.RunHook(args[1:], os.Stdin, os.Stdout, os.Stderr))
	case "--version":
		fmt.Println(claudecode.Version + " (Claude Code)")
	case "auth":
		emit(map[string]any{"loggedIn": true, "authMethod": "claude.ai", "apiProvider": "firstParty"})
	case "-p":
		agentTool(args)
	case "describe":
		describe()
	case "prompts":
		out := []received{}
		for _, role := range roles {
			got, _ := round(role, "")
			out = append(out, got)
		}
		emit(out)
	case "reads":
		_, events := round(executor.RoleBuild, args[1])
		emit(events)
	default:
		panic("unknown mode " + args[0])
	}
}

func describe() {
	home, err := os.MkdirTemp("", "image-reading-home-")
	must(err)
	defer os.RemoveAll(home)
	d := claudecode.New(claudecode.Options{Home: home}).Describe()
	images, limitations := map[string]bool{}, map[string][]string{}
	for _, role := range roles {
		c, ok := d.For(role)
		if !ok {
			panic("the executor does not serve " + role)
		}
		images[role], limitations[role] = c.Images, c.Limitations
	}
	emit(map[string]any{"images": d.Capabilities.Images, "role_images": images, "limitations": limitations})
}

// round runs one round of the role with this program as the installed agent tool and returns what
// the tool received and the events of the session.
func round(role, reads string) (received, []map[string]any) {
	tmp, err := os.MkdirTemp("", "image-reading-round-")
	must(err)
	defer os.RemoveAll(tmp)
	root, home, record := filepath.Join(tmp, "checkout"), filepath.Join(tmp, "home"), filepath.Join(tmp, "record.json")
	must(os.MkdirAll(root, 0o700))
	exe, err := os.Executable()
	must(err)
	install(home, exe)
	env := append(os.Environ(), recordEnv+"="+record, readsEnv+"="+reads)
	ex := claudecode.New(claudecode.Options{Home: home, HookCommand: []string{exe, "hook"}, Env: env})
	var mu sync.Mutex
	events := []map[string]any{}
	s, err := ex.Start(context.Background(), executor.Task{
		Role: role, Root: root, Home: home, Dir: filepath.Join(tmp, "artifacts"), Model: "claude-sonnet-5-5",
		Effort: "low", RunID: "image-reading", MaxRounds: 1, Schema: json.RawMessage(`{"type":"object"}`),
		Brief: executor.Brief{Stable: "synthetic brief"},
	}, func(e map[string]any) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, e)
	})
	must(err)
	defer s.Close()
	_, err = s.Round(context.Background(), executor.Input{})
	must(err)
	got := received{Role: role}
	b, err := os.ReadFile(record)
	must(err)
	must(json.Unmarshal(b, &got))
	mu.Lock()
	defer mu.Unlock()
	return got, events
}

// install puts a stand-in of the pinned size that runs exe at the managed runtime path.
func install(home, exe string) {
	p := claudecode.RuntimePath(home)
	must(os.MkdirAll(filepath.Dir(p), 0o700))
	script := "#!/bin/sh\nexec '" + strings.ReplaceAll(exe, "'", `'\''`) + "' \"$@\"\nexit\n"
	must(os.WriteFile(p, []byte(script), 0o755))
	if size, ok := claudecode.RuntimeSize(); ok {
		must(os.Truncate(p, size))
	}
}

func flag(args []string, name string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// agentTool plays one round of the agent tool.
func agentTool(args []string) {
	prompt, err := io.ReadAll(os.Stdin)
	must(err)
	b, err := json.Marshal(map[string]string{"prompt": string(prompt), "system_prompt": flag(args, "--append-system-prompt")})
	must(err)
	must(os.WriteFile(os.Getenv(recordEnv), b, 0o600))
	cwd, err := os.Getwd()
	must(err)
	cwd, err = filepath.EvalSymlinks(cwd)
	must(err)
	sid := flag(args, "--session-id")
	emit(map[string]any{
		"type": "system", "subtype": "init", "cwd": cwd, "session_id": sid, "mcp_servers": []any{},
		"model": "claude-sonnet-5-5", "permissionMode": "bypassPermissions", "apiKeySource": "none",
		"claude_code_version": claudecode.Version,
	})
	var reads []read
	if file := os.Getenv(readsEnv); file != "" {
		b, err := os.ReadFile(file)
		must(err)
		must(json.Unmarshal(b, &reads))
	}
	for i, r := range reads {
		id := fmt.Sprintf("read_%d", i+1)
		message := func(kind string, block map[string]any) {
			emit(map[string]any{"type": kind, "session_id": sid, "message": map[string]any{"role": kind, "content": []any{block}}})
		}
		message("assistant", map[string]any{"type": "tool_use", "id": id, "name": "Read", "input": map[string]any{"file_path": r.File}})
		message("user", map[string]any{"type": "tool_result", "tool_use_id": id, "content": r.Content, "is_error": false})
	}
	emit(map[string]any{
		"type": "result", "subtype": "success", "is_error": false, "num_turns": 1, "session_id": sid, "result": "done",
		"terminal_reason": "completed", "permission_denials": []any{}, "structured_output": map[string]any{},
	})
}
