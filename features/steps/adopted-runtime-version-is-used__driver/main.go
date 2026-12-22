// Command driver observes the Claude Code executor through its public API in a temporary home whose
// executables are this program as the stand-in agent. "home <dir> <spec>" installs the home and
// prints its path. "session <dir> <spec>" installs it, asks Describe, runs a session, asks Probe and
// prints what it saw.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

const answerEnv = "ADOPTED_VERSION_ANSWER"

// spec is one home and the session that runs in it.
type spec struct {
	Active       *string `json:"active"`        // content of the file active; null leaves it out
	Compiled     bool    `json:"compiled"`      // the compiled version is installed
	Folder       string  `json:"folder"`        // folder of the other version
	State        string  `json:"state"`         // state of that folder
	Answer       string  `json:"answer"`        // --version answer of its executable
	Rounds       int     `json:"rounds"`        // rounds of the session
	RemoveActive bool    `json:"remove_active"` // remove active after the first round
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
		panic("usage: driver home|session <dir> <spec>")
	}
	switch args[0] {
	case "hook":
		os.Exit(claudecode.RunHook(args[1:], os.Stdin, os.Stdout, os.Stderr))
	case "--version":
		fmt.Println(os.Getenv(answerEnv))
	case "auth":
		emit(map[string]any{"loggedIn": true, "authMethod": "claude.ai", "apiProvider": "firstParty"})
	case "-p":
		agentRound(args)
	case "home", "session":
		var sp spec
		must(json.Unmarshal([]byte(args[2]), &sp))
		home := installHome(args[1], sp)
		if args[0] == "home" {
			emit(home)
			return
		}
		emit(session(args[1], home, sp))
	default:
		panic("unknown mode " + args[0])
	}
}

func callsFile(dir string) string { return filepath.Join(dir, "calls") }

func installHome(dir string, sp spec) string {
	home := filepath.Join(dir, "home")
	root := claudecode.Root(home)
	must(os.MkdirAll(root, 0o700))
	if sp.Compiled {
		size, ok := claudecode.RuntimeSize()
		if !ok {
			panic("no Claude Code runtime for this platform")
		}
		install(dir, claudecode.RuntimeDir(home), claudecode.Version+" (Claude Code)")
		must(os.Truncate(claudecode.RuntimePath(home), size))
	}
	if sp.Folder != "" && sp.State != "folder missing" {
		folder := filepath.Join(root, sp.Folder)
		exe := filepath.Join(folder, "claude")
		install(dir, folder, sp.Answer)
		switch sp.State {
		case "in place":
		case "executable mode 0644":
			must(os.Chmod(exe, 0o644))
		case "executable mode 0775":
			must(os.Chmod(exe, 0o775))
		case "executable empty":
			must(os.Truncate(exe, 0))
		case "folder mode 0777":
			must(os.Chmod(folder, 0o777))
		default:
			panic("unknown state " + sp.State)
		}
	}
	if sp.Active != nil {
		must(os.WriteFile(filepath.Join(root, "active"), []byte(*sp.Active), 0o600))
	}
	return home
}

// install puts a stand-in into folder that logs each call with the folder's name and runs this
// program.
func install(dir, folder, answer string) {
	self, err := os.Executable()
	must(err)
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	script := "#!/bin/sh\nprintf '%s %s\\n' " + quote(filepath.Base(folder)) + " \"$1\" >> " + quote(callsFile(dir)) +
		"\n" + answerEnv + "=" + quote(answer) + " exec " + quote(self) + " \"$@\"\nexit\n"
	must(os.MkdirAll(folder, 0o700))
	must(os.WriteFile(filepath.Join(folder, "claude"), []byte(script), 0o755))
}

func session(dir, home string, sp spec) map[string]any {
	// Without the compiled version a wrong Start would download it: point it at a closed port.
	must(os.Unsetenv(claudecode.SeamEnv))
	if !sp.Compiled {
		must(os.Setenv(claudecode.SeamEnv, "http://127.0.0.1:1"))
	}
	self, err := os.Executable()
	must(err)
	checkout := filepath.Join(dir, "checkout")
	must(os.MkdirAll(checkout, 0o700))
	var mu sync.Mutex
	var started map[string]any
	out := map[string]any{"error": ""}
	ex := claudecode.New(claudecode.Options{Home: home, HookCommand: []string{self, "hook"}, Stderr: io.Discard})
	out["describe"] = ex.Describe().Version
	err = func() error {
		s, err := ex.Start(context.Background(), executor.Task{
			Role: executor.RoleBuild, Root: checkout, Home: home, Dir: filepath.Join(dir, "artifacts"),
			Model: "claude-sonnet-5-5", Effort: "low", RunID: "adopted-version", MaxRounds: 2,
			Schema: json.RawMessage(`{"type":"object"}`), Brief: executor.Brief{Stable: "synthetic brief"},
		}, func(e map[string]any) {
			mu.Lock()
			defer mu.Unlock()
			if e["event"] == "executor_started" {
				started = e
			}
		})
		if err != nil {
			return err
		}
		defer s.Close()
		for n := 1; n <= sp.Rounds; n++ {
			in := executor.Input{}
			if n > 1 {
				in.Feedback = fmt.Sprintf("feedback before round %d", n)
			}
			if _, err := s.Round(context.Background(), in); err != nil {
				return err
			}
			if n == 1 && sp.RemoveActive {
				must(os.Remove(filepath.Join(claudecode.Root(home), "active")))
			}
		}
		return nil
	}()
	if err != nil {
		out["error"] = err.Error()
	}
	mu.Lock()
	out["started"] = started
	mu.Unlock()
	calls, err := os.ReadFile(callsFile(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		panic(err)
	}
	out["calls"] = strings.Split(strings.TrimSpace(string(calls)), "\n")
	_, err = os.Lstat(claudecode.RuntimeDir(home))
	out["compiled_folder"] = err == nil
	if sp.Compiled {
		answer, err := claudecode.Probe(context.Background(), home, "--version")
		must(err)
		out["probe"] = strings.TrimSpace(string(answer))
	}
	return out
}

func flag(args []string, name string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// agentRound plays one round of the agent.
func agentRound(args []string) {
	_, err := io.Copy(io.Discard, os.Stdin)
	must(err)
	cwd, err := os.Getwd()
	must(err)
	cwd, err = filepath.EvalSymlinks(cwd)
	must(err)
	sid := flag(args, "--session-id") + flag(args, "--resume")
	emit(map[string]any{
		"type": "system", "subtype": "init", "cwd": cwd, "session_id": sid, "mcp_servers": []any{},
		"model": "claude-sonnet-5-5", "permissionMode": "bypassPermissions", "apiKeySource": "none",
		"claude_code_version": strings.Fields(os.Getenv(answerEnv))[0],
	})
	emit(map[string]any{
		"type": "result", "subtype": "success", "is_error": false, "num_turns": 1, "session_id": sid, "result": "done",
		"terminal_reason": "completed", "permission_denials": []any{}, "structured_output": map[string]any{},
	})
}
