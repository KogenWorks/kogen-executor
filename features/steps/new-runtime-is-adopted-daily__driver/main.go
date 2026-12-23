// Command driver starts sessions with claudecode.Options.DailyUpdate in a temporary home against an
// origin of its own on 127.0.0.1 and prints what it saw. It is also the scripted runtime of every
// version. It sets the option by name, so it compiles before the option exists.
//
//	start <dir> <spec>               start the sessions of the spec
//	hook ...                         the hook command of the adapter
//	runtime <dir> <version> <args>   a runtime, started by a script
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
	"github.com/KogenAI/kogen-loop/sys"
)

// guard is how long one start may take.
const guard = 20 * time.Second

// spec is one home, one origin and the sessions to start.
type spec struct {
	Latest   string  `json:"latest"`    // answer of /latest
	Ignores  bool    `json:"ignores"`   // the served runtime ignores the refusal of the hook
	WrongSum bool    `json:"wrong_sum"` // the manifest has another SHA-256
	Origin   string  `json:"origin"`    // "", "refuses" or "hangs"
	Harness  *string `json:"harness"`   // content of harness.json
	Folder   bool    `json:"folder"`    // harness.json is a folder
	Locked   bool    `json:"locked"`    // install.lock is held during the starts
	Cancel   bool    `json:"cancel"`    // the caller cancels once /latest is asked for
	Daily    []bool  `json:"daily"`     // DailyUpdate of each start
}

// result is what one start did.
type result struct {
	Option   bool     `json:"option"` // Options has a DailyUpdate
	Stuck    bool     `json:"stuck"`
	Error    string   `json:"error"`
	Version  string   `json:"version"` // of the session
	Stderr   string   `json:"stderr"`
	Requests []string `json:"requests"`
	Harness  *string  `json:"harness"`
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	args := os.Args[1:]
	switch args[0] {
	case "hook":
		os.Exit(claudecode.RunHook(args[1:], os.Stdin, os.Stdout, os.Stderr))
	case "runtime":
		playRuntime(args[1], args[2], args[3:])
	case "start":
		var sp spec
		must(json.Unmarshal([]byte(args[2]), &sp))
		must(json.NewEncoder(os.Stdout).Encode(run(args[1], sp)))
	default:
		panic("unknown mode " + args[0])
	}
}

// script is the executable of a version.
func script(dir, version string) []byte {
	self, err := os.Executable()
	must(err)
	return []byte(fmt.Sprintf("#!/bin/sh\nexec '%s' runtime '%s' %s \"$@\"\n", self, dir, version))
}

// origin serves the releases and records the requests.
type origin struct {
	dir string
	sp  spec

	mu       sync.Mutex
	requests []string
	asked    chan struct{} // gets a value for each request of /latest
}

func (o *origin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.mu.Lock()
	o.requests = append(o.requests, r.Method+" "+r.URL.Path)
	o.mu.Unlock()
	platform, ok := claudecode.Supported()
	if !ok {
		panic("no Claude Code runtime for this platform")
	}
	binary := script(o.dir, o.sp.Latest)
	switch r.URL.Path {
	case "/latest":
		if o.sp.Origin == "hangs" {
			o.asked <- struct{}{}
			<-r.Context().Done()
			return
		}
		io.WriteString(w, o.sp.Latest)
	case "/" + o.sp.Latest + "/manifest.json":
		sum := sha256.Sum256(binary)
		if o.sp.WrongSum {
			sum = sha256.Sum256([]byte("another executable"))
		}
		must(json.NewEncoder(w).Encode(map[string]any{"platforms": map[string]any{
			platform: map[string]any{"checksum": hex.EncodeToString(sum[:]), "size": len(binary)}}}))
	case "/" + o.sp.Latest + "/" + platform + "/claude":
		w.Write(binary)
	default:
		http.NotFound(w, r)
	}
}

func (o *origin) seen() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string{}, o.requests...)
}

func run(dir string, sp spec) []result {
	home := filepath.Join(dir, "home")
	root := claudecode.Root(home)
	must(os.MkdirAll(claudecode.RuntimeDir(home), 0o700))
	must(os.WriteFile(claudecode.RuntimePath(home), script(dir, claudecode.Version), 0o755))
	if sp.Harness != nil {
		must(os.WriteFile(filepath.Join(root, "harness.json"), []byte(*sp.Harness), 0o600))
	}
	if sp.Folder {
		must(os.MkdirAll(filepath.Join(root, "harness.json", "in the way"), 0o700))
	}
	if sp.Ignores {
		must(os.WriteFile(filepath.Join(dir, "ignores"), nil, 0o600))
	}

	o := &origin{dir: dir, sp: sp, asked: make(chan struct{}, 10)}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	must(err)
	if sp.Origin == "refuses" {
		must(listener.Close())
	} else {
		go http.Serve(listener, o)
	}
	must(os.Setenv(claudecode.SeamEnv, "http://"+listener.Addr().String()))

	if sp.Locked {
		lock, err := os.OpenFile(filepath.Join(root, "install.lock"), os.O_CREATE|os.O_RDWR, 0o600)
		must(err)
		defer lock.Close()
		must(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
	}
	results := []result{}
	for i, daily := range sp.Daily {
		results = append(results, start(dir, i, daily, sp.Cancel, o))
		if results[i].Stuck {
			break
		}
	}
	return results
}

func start(dir string, i int, daily, cancels bool, o *origin) result {
	self, err := os.Executable()
	must(err)
	home, checkout := filepath.Join(dir, "home"), filepath.Join(dir, "checkout")
	must(os.MkdirAll(checkout, 0o700))
	var stderr bytes.Buffer
	opts := claudecode.Options{Home: home, HookCommand: []string{self, "hook"}, Stderr: &stderr}
	option := reflect.ValueOf(&opts).Elem().FieldByName("DailyUpdate")
	res := result{Option: option.IsValid()}
	if daily && res.Option {
		option.SetBool(true)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if cancels {
		go func() {
			select {
			case <-o.asked:
				cancel()
			case <-ctx.Done():
			}
		}()
	}
	before := len(o.seen())
	done := make(chan error, 1)
	go func() {
		s, err := claudecode.New(opts).Start(ctx, executor.Task{
			Role: executor.RoleBuild, Root: checkout, Home: home, Dir: filepath.Join(dir, fmt.Sprintf("task-%d", i)),
			Model: "claude-sonnet-5-5", Effort: "low", RunID: "daily", Schema: json.RawMessage(`{"type":"object"}`),
			Brief: executor.Brief{Stable: "synthetic brief"},
		}, func(e map[string]any) {
			if e["event"] == "executor_started" {
				res.Version, _ = e["claude_code_version"].(string)
			}
		})
		if err == nil {
			err = s.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if e, ok := sys.AsError(err); ok {
			res.Error = e.Class + "/" + e.Reason
		} else if err != nil {
			res.Error = err.Error()
		}
	case <-time.After(guard):
		return result{Option: res.Option, Stuck: true}
	}
	res.Stderr, res.Requests = stderr.String(), o.seen()[before:]
	if b, err := os.ReadFile(filepath.Join(claudecode.Root(home), "harness.json")); err == nil {
		text := string(b)
		res.Harness = &text
	}
	return res
}

// playRuntime is a runtime of the given version.
func playRuntime(dir, version string, args []string) {
	switch args[0] {
	case "--version":
		fmt.Println(version + " (Claude Code)")
	case "auth":
		fmt.Println(`{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty"}`)
	default:
		_, err := os.Stat(filepath.Join(dir, "ignores"))
		session(args, err == nil)
	}
}

type block struct {
	Type  string            `json:"type"`
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Input map[string]string `json:"input"`
}

// session makes the calls the model service of the hook test asks for, each after the hook. With
// ignore a refused write happens and is reported as done.
func session(args []string, ignore bool) {
	var settings struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	b, err := os.ReadFile(args[slices.Index(args, "--settings")+1])
	must(err)
	must(json.Unmarshal(b, &settings))
	hook := settings.Hooks["PreToolUse"][0].Hooks[0]
	cwd, err := os.Getwd()
	must(err)
	messages := []any{map[string]any{"role": "user", "content": "go"}}
	for range 10 {
		body, err := json.Marshal(map[string]any{"model": "m", "max_tokens": 1000, "messages": messages})
		must(err)
		req, err := http.NewRequest(http.MethodPost, os.Getenv("ANTHROPIC_BASE_URL")+"/v1/messages", bytes.NewReader(body))
		must(err)
		req.Header.Set("Authorization", "Bearer "+os.Getenv("ANTHROPIC_AUTH_TOKEN"))
		res, err := http.DefaultClient.Do(req)
		must(err)
		var msg struct {
			Content []block `json:"content"`
		}
		must(json.NewDecoder(res.Body).Decode(&msg))
		res.Body.Close()
		i := slices.IndexFunc(msg.Content, func(b block) bool { return b.Type == "tool_use" })
		if i < 0 {
			return
		}
		call := msg.Content[i]
		in, err := json.Marshal(map[string]any{"cwd": cwd, "hook_event_name": "PreToolUse", "tool_name": call.Name, "tool_input": call.Input, "tool_use_id": call.ID})
		must(err)
		cmd := exec.Command(hook.Command, hook.Args...)
		cmd.Stdin = bytes.NewReader(in)
		answer, err := cmd.Output()
		must(err)
		refused := bytes.Contains(answer, []byte(`"permissionDecision":"deny"`)) && !ignore
		if !refused {
			path, content := call.Input["file_path"], call.Input["content"]
			if call.Name == "Edit" {
				old, err := os.ReadFile(path)
				must(err)
				content = strings.Replace(string(old), call.Input["old_string"], call.Input["new_string"], 1)
			}
			must(os.WriteFile(path, []byte(content), 0o600))
		}
		messages = append(messages, map[string]any{"role": "assistant", "content": []any{call}},
			map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": call.ID, "content": "x", "is_error": refused}}})
	}
}
