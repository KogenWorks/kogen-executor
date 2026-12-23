//go:build ignore

// Command driver runs claudecode.Update in a temporary home against an origin of its own on
// 127.0.0.1 and prints what it saw. This program is also the scripted runtime of every version it
// installs or serves. The build tag keeps it out of ./..., because it cannot compile without Update.
//
//	update <dir> <spec>              run the updates of the spec
//	hook ...                         the hook command of the adapter
//	runtime <dir> <version> <args>   a runtime, started by a script
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
	"github.com/KogenAI/kogen-loop/sys"
)

// other is a version folder that no check may touch.
const other = "2.1.300"

// officialHost serves the releases when no test origin is set.
const officialHost = "downloads.claude.ai"

// spec is one home, one origin and what runs.
type spec struct {
	Latest    string          `json:"latest"`    // answer of /latest
	Candidate string          `json:"candidate"` // "", "ignores the refusal" or "sends nothing"
	WrongSum  bool            `json:"wrong_sum"` // the manifest has another SHA-256
	Origin    string          `json:"origin"`    // "", "refuses", "hangs", "stalls" or "official"
	Active    string          `json:"active"`    // content of the file active; "" leaves it out
	Record    json.RawMessage `json:"record"`    // content of harness.json
	Installed string          `json:"installed"` // a further version that can run
	Unusable  string          `json:"unusable"`  // a further version whose executable cannot run
	Locked    bool            `json:"locked"`    // another process holds the lock at first
	Updates   int             `json:"updates"`   // number of updates, at least 1
	Start     bool            `json:"start"`     // start a session after them
	Guard     int             `json:"guard"`     // seconds one update may take
}

// result is what one update left.
type result struct {
	Out        string          `json:"out"`
	Class      string          `json:"class"`
	Reason     string          `json:"reason"`
	Exit       int             `json:"exit"`
	Detail     string          `json:"detail"`
	Stuck      bool            `json:"stuck"`
	Requests   []string        `json:"requests"` // of this update
	Runs       []string        `json:"runs"`     // calls of runtimes during this update
	WhileHeld  int             `json:"while_held"`
	Active     *string         `json:"active"`
	Record     json.RawMessage `json:"record"`
	InTime     bool            `json:"in_time"` // checked_at lies within this update
	Folders    []string        `json:"folders"`
	OthersSame bool            `json:"others_same"`
	OldActive  string          `json:"old_active"` // the replaced files, seen through a second name
	OldRecord  json.RawMessage `json:"old_record"`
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
		os.Exit(playRuntime(args[1], args[2], args[3:]))
	case "update":
		var sp spec
		must(json.Unmarshal([]byte(args[2]), &sp))
		must(json.NewEncoder(os.Stdout).Encode(run(args[1], sp)))
	default:
		panic("unknown mode " + args[0])
	}
}

func rootOf(dir string) string { return claudecode.Root(filepath.Join(dir, "home")) }

// script is the executable of a version.
func script(dir, version string) []byte {
	self, err := os.Executable()
	must(err)
	return []byte(fmt.Sprintf("#!/bin/sh\nexec '%s' runtime '%s' %s \"$@\"\n", self, dir, version))
}

func install(dir, version string, mode fs.FileMode) {
	folder := filepath.Join(rootOf(dir), version)
	must(os.MkdirAll(folder, 0o700))
	must(os.WriteFile(filepath.Join(folder, "claude"), script(dir, version), mode))
}

// unlocked is a mark for everything that happens while nobody holds the install lock.
func unlocked(dir string) string {
	f, err := os.OpenFile(filepath.Join(rootOf(dir), "install.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	must(err)
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
		return " without the lock"
	}
	return ""
}

// origin serves the releases and records the requests.
type origin struct {
	dir      string
	sp       spec
	base     string
	mu       sync.Mutex
	requests []string
}

func (o *origin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/claude-code-releases")
	version := strings.TrimSpace(o.sp.Latest)
	binary := script(o.dir, version)
	platform, ok := claudecode.Supported()
	if !ok {
		panic("no Claude Code runtime for this platform")
	}
	switch path {
	case "/latest":
		switch o.sp.Origin {
		case "hangs":
			<-r.Context().Done()
			return
		case "stalls":
			io.WriteString(w, "2.1.")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		io.WriteString(w, o.sp.Latest)
	case "/" + version + "/manifest.json":
		sum := sha256.Sum256(binary)
		if o.sp.WrongSum {
			sum = sha256.Sum256([]byte("another executable"))
		}
		must(json.NewEncoder(w).Encode(map[string]any{"version": version, "platforms": map[string]any{
			platform: map[string]any{"binary": "claude", "checksum": hex.EncodeToString(sum[:]), "size": len(binary)}}}))
	case "/" + version + "/" + platform + "/claude":
		w.Write(binary)
	default:
		http.NotFound(w, r)
	}
}

// RoundTrip is the way of every request of the adapter. It records the request, brings one for
// the official origin to this process and lets nothing else leave the machine.
func (o *origin) RoundTrip(r *http.Request) (*http.Response, error) {
	platform, _ := claudecode.Supported()
	name := strings.TrimPrefix(r.URL.String(), o.base)
	o.mu.Lock()
	o.requests = append(o.requests, r.Method+" "+strings.ReplaceAll(name, platform, "<platform>")+unlocked(o.dir))
	o.mu.Unlock()
	if r.URL.Host == officialHost && o.sp.Origin == "official" {
		to, err := url.Parse(o.base)
		must(err)
		r = r.Clone(r.Context())
		r.URL.Scheme, r.URL.Host, r.Host = to.Scheme, to.Host, to.Host
	}
	if r.URL.Hostname() != "127.0.0.1" {
		return nil, errors.New("the driver lets no request leave this machine")
	}
	return loopback.RoundTrip(r)
}

var loopback = &http.Transport{}

func (o *origin) seen() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.requests)
}

func run(dir string, sp spec) map[string]any {
	home, root := filepath.Join(dir, "home"), rootOf(dir)
	must(os.MkdirAll(root, 0o700))
	install(dir, claudecode.Version, 0o755)
	install(dir, other, 0o755)
	if sp.Installed != "" {
		install(dir, sp.Installed, 0o755)
	}
	if sp.Unusable != "" {
		install(dir, sp.Unusable, 0o644)
	}
	save := func(name string, content []byte) {
		if len(content) == 0 {
			return
		}
		must(os.WriteFile(filepath.Join(root, name), content, 0o600))
		must(os.Link(filepath.Join(root, name), filepath.Join(dir, "old-"+name)))
	}
	save("active", []byte(sp.Active))
	save("harness.json", sp.Record)
	must(os.WriteFile(filepath.Join(dir, "candidate"), []byte(sp.Candidate), 0o600))

	o := &origin{dir: dir, sp: sp}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	must(err)
	o.base = "http://" + listener.Addr().String()
	if sp.Origin == "refuses" {
		must(listener.Close())
	} else {
		go http.Serve(listener, o)
	}
	http.DefaultTransport = o
	must(os.Unsetenv(claudecode.SeamEnv))
	if sp.Origin != "official" {
		must(os.Setenv(claudecode.SeamEnv, o.base))
	}

	self, err := os.Executable()
	must(err)
	opts := claudecode.Options{Home: home, HookCommand: []string{self, "hook"}, Stderr: io.Discard}
	out := map[string]any{}
	results := []result{}
	for range max(sp.Updates, 1) {
		results = append(results, update(dir, sp, o, opts))
	}
	out["updates"] = results
	if sp.Start {
		before := len(o.seen())
		out["started"] = start(dir, opts)
		out["start_requests"] = o.seen()[before:]
	}
	return out
}

func update(dir string, sp spec, o *origin, opts claudecode.Options) result {
	root := rootOf(dir)
	folders := []string{claudecode.Version, other}
	if sp.Installed != "" && sp.Installed != strings.TrimSpace(sp.Latest) {
		folders = append(folders, sp.Installed)
	}
	others := tree(root, folders)
	requests, runs := len(o.seen()), len(lines(dir))
	var lock *os.File
	if sp.Locked {
		var err error
		lock, err = os.OpenFile(filepath.Join(root, "install.lock"), os.O_CREATE|os.O_RDWR, 0o600)
		must(err)
		must(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
	}
	var printed bytes.Buffer
	began := time.Now().Truncate(time.Second)
	done := make(chan error, 1)
	go func() { done <- claudecode.Update(context.Background(), opts, &printed) }()
	var res result
	if sp.Locked {
		time.Sleep(700 * time.Millisecond)
		res.WhileHeld = len(o.seen())
		must(lock.Close())
	}
	select {
	case err := <-done:
		res.Out = printed.String()
		if err != nil {
			res.Detail = err.Error()
			if e, ok := sys.AsError(err); ok {
				res.Class, res.Reason, res.Exit = e.Class, e.Reason, e.Exit
			}
		}
	case <-time.After(time.Duration(sp.Guard) * time.Second):
		res.Stuck = true
		return res
	}
	res.Requests, res.Runs = o.seen()[requests:], lines(dir)[runs:]
	if b, err := os.ReadFile(filepath.Join(root, "active")); err == nil {
		text := string(b)
		res.Active = &text
	}
	res.Record = record(filepath.Join(root, "harness.json"))
	var own struct {
		CheckedAt time.Time `json:"checked_at"`
	}
	res.InTime = json.Unmarshal(res.Record, &own) == nil && !own.CheckedAt.Before(began) && !own.CheckedAt.After(time.Now())
	entries, err := os.ReadDir(root)
	must(err)
	res.Folders = []string{}
	for _, e := range entries {
		if e.IsDir() && e.Name() != "config" {
			res.Folders = append(res.Folders, e.Name())
		}
	}
	res.OthersSame = tree(root, folders) == others
	if b, err := os.ReadFile(filepath.Join(dir, "old-active")); err == nil {
		res.OldActive = string(b)
	}
	res.OldRecord = record(filepath.Join(dir, "old-harness.json"))
	return res
}

// record is the JSON of a file, or null.
func record(path string) json.RawMessage {
	b, err := os.ReadFile(path)
	if err != nil || !json.Valid(b) {
		return json.RawMessage("null")
	}
	return b
}

// tree is the mode, time and content of everything in the folders.
func tree(root string, folders []string) string {
	var out strings.Builder
	for _, folder := range folders {
		must(filepath.WalkDir(filepath.Join(root, folder), func(p string, d fs.DirEntry, err error) error {
			must(err)
			info, err := d.Info()
			must(err)
			var content []byte
			if info.Mode().IsRegular() {
				content, err = os.ReadFile(p)
				must(err)
			}
			fmt.Fprintf(&out, "%s %s %d %q\n", p, info.Mode(), info.ModTime().UnixNano(), content)
			return nil
		}))
	}
	return out.String()
}

func start(dir string, opts claudecode.Options) string {
	checkout := filepath.Join(dir, "checkout")
	must(os.MkdirAll(checkout, 0o700))
	version := ""
	s, err := claudecode.New(opts).Start(context.Background(), executor.Task{
		Role: executor.RoleBuild, Root: checkout, Home: opts.Home, Dir: filepath.Join(dir, "task"),
		Model: "claude-sonnet-5-5", Effort: "low", RunID: "update", Schema: json.RawMessage(`{"type":"object"}`),
		Brief: executor.Brief{Stable: "synthetic brief"},
	}, func(e map[string]any) {
		if e["event"] == "executor_started" {
			version, _ = e["claude_code_version"].(string)
		}
	})
	if err != nil {
		return "error: " + err.Error()
	}
	must(s.Close())
	return version
}

func lines(dir string) []string {
	b, err := os.ReadFile(filepath.Join(dir, "runs"))
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}
	}
	must(err)
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// playRuntime is a runtime of the given version.
func playRuntime(dir, version string, args []string) int {
	// A session under test names what the file active held at that time.
	active := ""
	if args[0] == "-p" {
		b, _ := os.ReadFile(filepath.Join(rootOf(dir), "active"))
		active = " active:" + strings.TrimSpace(string(b)) + unlocked(dir)
	}
	f, err := os.OpenFile(filepath.Join(dir, "runs"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	must(err)
	fmt.Fprintf(f, "%s %s%s\n", version, args[0], active)
	must(f.Close())
	switch args[0] {
	case "--version":
		fmt.Println(version + " (Claude Code)")
		return 0
	case "auth":
		fmt.Println(`{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty"}`)
		return 0
	}
	kind, err := os.ReadFile(filepath.Join(dir, "candidate"))
	must(err)
	if string(kind) == "sends nothing" {
		fmt.Fprint(os.Stderr, "first line\nsecond line\n")
		return 7
	}
	session(args, string(kind) == "ignores the refusal")
	return 0
}

type block struct {
	Type  string            `json:"type"`
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Input map[string]string `json:"input"`
}

// session makes the calls the model service asks for, each after the hook. With ignore a refused
// write happens and is reported as done.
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
