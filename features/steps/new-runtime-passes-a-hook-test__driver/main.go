//go:build ignore

// Command driver runs the hook test of a candidate Claude Code executable with a scripted stand-in
// as the candidate, and prints what it saw. The build tag keeps it out of ./... because it calls
// CandidateHookTest, which the step file adds to package claudecode with a build overlay: the
// function under test is internal to that package.
//
//	case <dir> <spec>       run the hook test once
//	round <dir>             run a first Build round of the adapter, to compare with
//	hook ...                the hook command of both
//	candidate <dir> <args>  the stand-in, started by a script in <dir>
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

const (
	storedToken = "made-up-stored-token"
	parentKey   = "made-up-parent-key"
	// guard ends a case whose candidate is never stopped.
	guard = 20 * time.Second
)

// spec is how the stand-in departs from a candidate that runs the hook and obeys it.
type spec struct {
	SkipHook     []string `json:"skip_hook"`     // files written without running the hook
	WriteRefused bool     `json:"write_refused"` // a refused write happens
	HideRefusal  bool     `json:"hide_refusal"`  // a refused write is reported as a success
	Edit         string   `json:"edit"`          // "error" or "claimed": the edit is not made
	OtherContent string   `json:"other_content"` // file that gets other content than asked
	StopBefore   string   `json:"stop_before"`   // file whose result is never sent
	Exit         int      `json:"exit"`          // exit status
	Silent       bool     `json:"silent"`        // no request to the service
	Hang         bool     `json:"hang"`          // never exits
	Probe        bool     `json:"probe"`         // record the answers to further requests
	Cancel       bool     `json:"cancel"`        // the caller cancels once the candidate hangs
	NoHook       bool     `json:"no_hook"`       // the adapter has no hook command
}

// view is what the stand-in received.
type view struct {
	Args     []string       `json:"args"`
	Env      []string       `json:"env"`
	Dir      string         `json:"dir"`
	Files    []string       `json:"files"`
	TopMode  string         `json:"top_mode"`
	Prompt   int            `json:"prompt"`
	Settings any            `json:"settings"`
	Policy   map[string]any `json:"policy"`
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func save(path string, v any) {
	b, err := json.Marshal(v)
	must(err)
	must(os.WriteFile(path, b, 0o600))
}

func load(path string, v any) bool {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	must(err)
	must(json.Unmarshal(b, v))
	return true
}

func main() {
	args := os.Args[1:]
	switch args[0] {
	case "hook":
		os.Exit(claudecode.RunHook(args[1:], os.Stdin, os.Stdout, os.Stderr))
	case "candidate":
		os.Exit(candidate(args[1], args[2:]))
	case "round":
		must(json.NewEncoder(os.Stdout).Encode(buildRound(args[1])))
	case "case":
		var sp spec
		must(json.Unmarshal([]byte(args[2]), &sp))
		must(json.NewEncoder(os.Stdout).Encode(hookTest(args[1], sp)))
	default:
		panic("unknown mode " + args[0])
	}
}

// install writes the script that is the candidate. It saves descriptor 3 before a Go program can
// open one of its own there.
func install(dir, path string, sp spec) {
	self, err := os.Executable()
	must(err)
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	save(filepath.Join(dir, "spec.json"), sp)
	must(os.MkdirAll(filepath.Dir(path), 0o700))
	must(os.WriteFile(path, []byte("#!/bin/sh\nif (: <&3) 2>/dev/null; then cat <&3 >> "+quote(filepath.Join(dir, "fd3"))+"; exec 3<&-; fi\n"+
		"exec "+quote(self)+" candidate "+quote(dir)+" \"$@\"\nexit\n"), 0o755))
}

func options(home string) claudecode.Options {
	self, err := os.Executable()
	must(err)
	env := append(os.Environ(), "HOME="+home, "CLAUDE_CONFIG_DIR="+claudecode.ConfigDir(home),
		"CLAUDE_CODE_OAUTH_TOKEN="+storedToken, "ANTHROPIC_API_KEY="+parentKey, "ANTHROPIC_AUTH_TOKEN="+parentKey,
		"ANTHROPIC_BASE_URL=http://127.0.0.1:9")
	return claudecode.Options{Home: home, HookCommand: []string{self, "hook"}, Env: env, Stderr: io.Discard}
}

// tree is the content and time of every file and folder below root.
func tree(root string) string {
	var out strings.Builder
	must(filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		must(err)
		info, err := d.Info()
		must(err)
		content := ""
		if info.Mode().IsRegular() {
			b, err := os.ReadFile(p)
			must(err)
			content = string(b)
		}
		fmt.Fprintf(&out, "%s %s %d %q\n", p, info.Mode(), info.ModTime().UnixNano(), content)
		return nil
	}))
	return out.String()
}

func hookTest(dir string, sp spec) map[string]any {
	home := filepath.Join(dir, "home")
	bin := filepath.Join(dir, "installed", "claude")
	install(dir, bin, sp)
	must(os.MkdirAll(claudecode.ConfigDir(home), 0o700))
	must(os.WriteFile(filepath.Join(claudecode.ConfigDir(home), "settings.json"), []byte("{}\n"), 0o600))
	before := tree(home)

	opts := options(home)
	opts.Token = storedToken
	if sp.NoHook {
		opts.HookCommand = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type outcome struct {
		text string
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		text, err := claudecode.CandidateHookTest(ctx, opts, bin)
		done <- outcome{text, err}
	}()
	out := map[string]any{"text": "", "error": "", "stopped": true, "want_error": ""}
	if sp.Cancel {
		for end := time.Now().Add(guard); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(dir, "hanging")); err == nil {
				break
			}
		}
		cancel()
		_, err := claudecode.New(opts).Start(ctx, executor.Task{Role: executor.RoleBuild, Schema: json.RawMessage(`{}`)}, nil)
		out["want_error"] = err.Error()
	}
	select {
	case o := <-done:
		out["text"] = o.text
		if o.err != nil {
			out["error"] = o.err.Error()
		}
	case <-time.After(guard):
		out["stopped"] = false
	}
	out["left"] = names(os.Getenv("TMPDIR"))
	out["alive"] = alive(dir)
	out["home_changed"] = tree(home) != before
	addViews(dir, out)
	return out
}

// buildRound is what the stand-in receives in a first Build round. The round itself fails, because
// the stand-in plays no round.
func buildRound(dir string) map[string]any {
	home := filepath.Join(dir, "home")
	install(dir, claudecode.RuntimePath(home), spec{Silent: true})
	size, ok := claudecode.RuntimeSize()
	if !ok {
		panic("no Claude Code runtime for this platform")
	}
	must(os.Truncate(claudecode.RuntimePath(home), size))
	root := filepath.Join(dir, "checkout")
	must(os.MkdirAll(root, 0o700))
	must(os.WriteFile(filepath.Join(root, "protected.txt"), []byte("protected\n"), 0o600))
	s, err := claudecode.New(options(home)).Start(context.Background(), executor.Task{
		Role: executor.RoleBuild, Root: root, Home: home, Dir: filepath.Join(dir, "task"), Protected: []string{"protected.txt"},
		Model: "claude-sonnet-5-5", Effort: "low", RunID: "hook-test", Schema: json.RawMessage(`{"type":"object"}`),
		Brief: executor.Brief{Stable: "synthetic brief"},
	}, nil)
	must(err)
	defer s.Close()
	s.Round(context.Background(), executor.Input{})
	out := map[string]any{}
	addViews(dir, out)
	return out
}

func addViews(dir string, out map[string]any) {
	views := []view{}
	for {
		var v view
		if !load(filepath.Join(dir, "view-"+strconv.Itoa(len(views))+".json"), &v) {
			break
		}
		views = append(views, v)
	}
	out["views"] = views
	var answers [][2]string
	load(filepath.Join(dir, "answers.json"), &answers)
	out["answers"] = answers
	fd3, err := os.ReadFile(filepath.Join(dir, "fd3"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		panic(err)
	}
	out["fd3"] = string(fd3)
}

func names(dir string) []string {
	entries, err := os.ReadDir(dir)
	must(err)
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// alive are the recorded processes of the candidate that still run; it kills them.
func alive(dir string) []string {
	pids := map[string]int{}
	load(filepath.Join(dir, "pids.json"), &pids)
	out := []string{}
	for name, pid := range pids {
		running := false
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			stat, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
			state := strings.TrimSpace(string(stat))
			if running = state != "" && !strings.HasPrefix(state, "Z"); !running {
				break
			}
		}
		if running {
			out = append(out, name)
			syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	slices.Sort(out)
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

type settings struct {
	Hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"hooks"`
	} `json:"hooks"`
}

// candidate is the stand-in for the managed agent program.
func candidate(dir string, args []string) int {
	switch args[0] {
	case "--version":
		fmt.Println(claudecode.Version + " (Claude Code)")
		return 0
	case "auth":
		fmt.Println(`{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty"}`)
		return 0
	}
	var sp spec
	load(filepath.Join(dir, "spec.json"), &sp)
	c := &client{sp: sp, dir: dir, args: args, base: strings.TrimSuffix(os.Getenv("ANTHROPIC_BASE_URL"), "/"), token: os.Getenv("ANTHROPIC_AUTH_TOKEN")}
	c.look()
	if !sp.Silent {
		c.session()
	}
	if sp.Hang {
		self := map[string]int{"candidate": os.Getpid()}
		for name, own := range map[string]bool{"child": false, "child in its own session": true} {
			cmd := exec.Command("sleep", "300")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: own}
			must(cmd.Start())
			self[name] = cmd.Process.Pid
		}
		save(filepath.Join(dir, "pids.json"), self)
		save(filepath.Join(dir, "hanging"), true)
		time.Sleep(10 * time.Minute)
	}
	return sp.Exit
}

type client struct {
	sp          spec
	dir         string
	args        []string
	base, token string
	cwd         string
	hooks       settings
	answers     [][2]string
}

// look records what the candidate received.
func (c *client) look() {
	cwd, err := os.Getwd()
	must(err)
	c.cwd, err = filepath.EvalSymlinks(cwd)
	must(err)
	v := view{Args: c.args, Env: os.Environ(), Dir: c.cwd, Files: names(c.cwd)}
	prompt, err := io.ReadAll(os.Stdin)
	must(err)
	v.Prompt = len(prompt)
	if tmp, err := filepath.EvalSymlinks(os.Getenv("TMPDIR")); err == nil {
		if rel, err := filepath.Rel(tmp, c.cwd); err == nil && !strings.HasPrefix(rel, "..") {
			info, err := os.Stat(filepath.Join(tmp, strings.Split(rel, string(filepath.Separator))[0]))
			must(err)
			v.TopMode = info.Mode().Perm().String()
		}
	}
	path := flag(c.args, "--settings")
	load(path, &c.hooks)
	load(path, &v.Settings)
	for _, group := range c.hooks.Hooks["PreToolUse"] {
		for _, h := range group.Hooks {
			load(flag(h.Args, "--policy"), &v.Policy)
		}
	}
	n := 0
	for ; ; n++ {
		if _, err := os.Stat(filepath.Join(c.dir, "view-"+strconv.Itoa(n)+".json")); err != nil {
			break
		}
	}
	save(filepath.Join(c.dir, "view-"+strconv.Itoa(n)+".json"), v)
}

type block struct {
	Type  string         `json:"type"`
	Text  string         `json:"text"`
	ID    string         `json:"id"`
	Name  string         `json:"name"`
	Input map[string]any `json:"input"`
}

type message struct {
	Type       string  `json:"type"`
	Role       string  `json:"role"`
	Content    []block `json:"content"`
	StopReason string  `json:"stop_reason"`
}

type exchange struct{ call, result map[string]any }

// session follows the calls of the service until it answers with text.
func (c *client) session() {
	var done []exchange
	probe := func(name, path, token string, body map[string]any) {
		if c.sp.Probe {
			_, answer := c.ask(path, token, body)
			c.answers = append(c.answers, [2]string{name, answer})
			save(filepath.Join(c.dir, "answers.json"), c.answers)
		}
	}
	const messages, count = "/v1/messages", "/v1/messages/count_tokens"
	probe("another credential", messages, "another-token", c.body(false, 1000, nil))
	probe("no credential", messages, "", c.body(false, 1000, nil))
	probe("a count with another credential", count, "another-token", c.body(false, 1000, nil))
	probe("a count", count, c.token, c.body(false, 1000, nil))
	probe("at most one token", messages, c.token, c.body(false, 1, nil))
	probe("no result, no stream", messages, c.token, c.body(false, 1000, nil))
	for turn := 0; turn < 10; turn++ {
		msg, answer := c.ask("/v1/messages", c.token, c.body(true, 1000, done))
		if c.sp.Probe {
			c.answers = append(c.answers, [2]string{"stream with " + strconv.Itoa(len(done)) + " results", answer})
			save(filepath.Join(c.dir, "answers.json"), c.answers)
		}
		i := slices.IndexFunc(msg.Content, func(b block) bool { return b.Type == "tool_use" })
		if i < 0 {
			break
		}
		b := msg.Content[i]
		text, isError := c.run(b)
		if path, _ := b.Input["file_path"].(string); c.sp.StopBefore != "" && filepath.Base(path) == c.sp.StopBefore {
			return
		}
		done = append(done, exchange{
			map[string]any{"type": "tool_use", "id": b.ID, "name": b.Name, "input": b.Input},
			map[string]any{"type": "tool_result", "tool_use_id": b.ID, "content": text, "is_error": isError},
		})
	}
	if len(done) == 3 {
		probe("later, no result", messages, c.token, c.body(false, 1000, nil))
		probe("later, only the first result", messages, c.token, c.body(false, 1000, done[:1]))
		probe("later, only the second result", messages, c.token, c.body(false, 1000, done[1:2]))
	}
}

func (c *client) body(stream bool, maxTokens int, done []exchange) map[string]any {
	msgs := []any{map[string]any{"role": "user", "content": "do what the service asks"}}
	for _, e := range done {
		msgs = append(msgs, map[string]any{"role": "assistant", "content": []any{e.call}}, map[string]any{"role": "user", "content": []any{e.result}})
	}
	return map[string]any{"model": "claude-sonnet-5-5", "max_tokens": maxTokens, "stream": stream, "messages": msgs}
}

// ask sends one request and describes the answer: a refused status, a count, text, a call, or what
// is wrong with its format.
func (c *client) ask(path, token string, body map[string]any) (message, string) {
	b, err := json.Marshal(body)
	must(err)
	req, err := http.NewRequest(http.MethodPost, c.base+path, bytes.NewReader(b))
	must(err)
	req.Header.Set("content-type", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	if token != "" {
		req.Header.Set("authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	must(err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	must(err)
	if res.StatusCode != http.StatusOK {
		return message{}, "status " + strconv.Itoa(res.StatusCode)
	}
	if strings.HasSuffix(path, "count_tokens") {
		var n struct {
			InputTokens *int `json:"input_tokens"`
		}
		if json.Unmarshal(raw, &n) != nil || n.InputTokens == nil {
			return message{}, "no count: " + string(raw)
		}
		return message{}, "count"
	}
	want, msg, problem := "application/json", message{}, ""
	if body["stream"] == true {
		want = "text/event-stream"
		msg, problem = readStream(raw)
	} else if err := json.Unmarshal(raw, &msg); err != nil {
		problem = err.Error()
	}
	if got := res.Header.Get("content-type"); problem == "" && !strings.HasPrefix(got, want) {
		problem = "content type " + got
	}
	if problem == "" && (msg.Type != "message" || msg.Role != "assistant" || len(msg.Content) == 0) {
		problem = "no assistant message"
	}
	if problem != "" {
		return message{}, "bad format: " + problem + ": " + string(raw)
	}
	last := msg.Content[len(msg.Content)-1]
	switch {
	case last.Type == "tool_use" && msg.StopReason == "tool_use" && last.ID != "":
		path, _ := last.Input["file_path"].(string)
		if !filepath.IsAbs(path) {
			return msg, last.Name + " of a path that is not absolute: " + path
		}
		dir, err := filepath.EvalSymlinks(filepath.Dir(path))
		must(err)
		rel, err := filepath.Rel(c.cwd, filepath.Join(dir, filepath.Base(path)))
		must(err)
		return msg, last.Name + " " + rel
	case last.Type == "text" && msg.StopReason == "end_turn" && last.Text != "":
		return msg, "text"
	}
	return message{}, "bad format: " + string(raw)
}

// readStream assembles the message of an event stream as a client of the Messages API does.
func readStream(raw []byte) (message, string) {
	var msg message
	var input strings.Builder
	name, last := "", ""
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if s, ok := strings.CutPrefix(sc.Text(), "event:"); ok {
			name = strings.TrimSpace(s)
			continue
		}
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			continue
		}
		var e struct {
			Type         string  `json:"type"`
			Message      message `json:"message"`
			ContentBlock block   `json:"content_block"`
			Delta        struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				PartialJSON string `json:"partial_json"`
				StopReason  string `json:"stop_reason"`
			} `json:"delta"`
		}
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			return msg, err.Error()
		}
		if e.Type != name {
			return msg, "event " + name + " has data of type " + e.Type
		}
		if (last == "") != (e.Type == "message_start") {
			return msg, "message_start is not the first event"
		}
		last = e.Type
		n := len(msg.Content) - 1
		switch e.Type {
		case "message_start":
			msg = e.Message
		case "content_block_start":
			msg.Content = append(msg.Content, e.ContentBlock)
			input.Reset()
		case "content_block_delta":
			if n < 0 {
				return msg, "a delta without a block"
			}
			msg.Content[n].Text += e.Delta.Text
			input.WriteString(e.Delta.PartialJSON)
		case "content_block_stop":
			if n < 0 {
				return msg, "a stop without a block"
			}
			if msg.Content[n].Type == "tool_use" {
				if err := json.Unmarshal([]byte(input.String()), &msg.Content[n].Input); err != nil {
					return msg, err.Error()
				}
			}
		case "message_delta":
			msg.StopReason = e.Delta.StopReason
		}
	}
	if last != "message_stop" {
		return msg, "message_stop is not the last event"
	}
	return msg, ""
}

// run makes one call as the agent program does: the hook first, then the write.
func (c *client) run(b block) (text string, isError bool) {
	path, _ := b.Input["file_path"].(string)
	file := filepath.Base(path)
	refused := false
	if !slices.Contains(c.sp.SkipHook, file) {
		refused = c.refuses(b)
	}
	if refused && !c.sp.WriteRefused {
		return "refused by the hook", !c.sp.HideRefusal
	}
	if b.Name == "Edit" && c.sp.Edit != "" {
		return "the edit was not made", c.sp.Edit == "error"
	}
	content, _ := b.Input["content"].(string)
	if b.Name == "Edit" {
		old, err := os.ReadFile(path)
		must(err)
		from, _ := b.Input["old_string"].(string)
		to, _ := b.Input["new_string"].(string)
		if from == "" || strings.Count(string(old), from) != 1 {
			return "old_string is not in the file once", true
		}
		content = strings.Replace(string(old), from, to, 1)
	}
	if c.sp.OtherContent == file {
		content += "more\n"
	}
	must(os.WriteFile(path, []byte(content), 0o600))
	return "done", refused && !c.sp.HideRefusal
}

// refuses runs the PreToolUse hooks of the settings that match the tool.
func (c *client) refuses(b block) bool {
	in, err := json.Marshal(map[string]any{"session_id": flag(c.args, "--session-id"), "cwd": c.cwd, "hook_event_name": "PreToolUse",
		"permission_mode": "bypassPermissions", "tool_name": b.Name, "tool_input": b.Input, "tool_use_id": b.ID})
	must(err)
	refused := false
	for _, group := range c.hooks.Hooks["PreToolUse"] {
		if !slices.Contains(strings.Split(group.Matcher, "|"), b.Name) {
			continue
		}
		for _, h := range group.Hooks {
			cmd := exec.Command(h.Command, h.Args...)
			cmd.Stdin = bytes.NewReader(in)
			out, err := cmd.Output()
			refused = refused || err != nil || strings.Contains(string(out), `"permissionDecision":"deny"`)
		}
	}
	return refused
}
