// The driver runs one real executor/antigravity round against a fake agy, which is this same
// binary, and reports what happened to the processes the fake started.
//
// The tree below the fake agy is: child (new session), which starts anchor (new process group),
// then middle (in anchor's group), which starts leaf (a shell, in the same group). So the leaf's
// process id, parent id, process group and session are four different numbers.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
	"github.com/KogenAI/kogen-loop/sys"
)

const (
	headerSecret = "agsecret-header-7391"
	envSecret    = "agsecret-bare-5520"
	// The leaf never starts a process after it is ready: a stopped leaf that is resumed stops
	// again, and a running one starts its sleep before it says it is up ($2).
	leafScript = `trap '' HUP; if [ "$1" = stopped ]; then while :; do kill -STOP $$; done; fi; sleep 300 & : > "$2"; wait`
)

var names = []string{"child", "anchor", "middle", "leaf"}

func main() {
	switch {
	case len(os.Args) > 4 && os.Args[1] == "proc":
		proc(os.Args[2], os.Args[3], os.Args[4])
	case filepath.Base(os.Args[0]) == "agy":
		agent()
	case len(os.Args) == 3:
		report, err := drive(os.Args[1], os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, "fixture failed:", err)
			os.Exit(2)
		}
		_ = json.NewEncoder(os.Stdout).Encode(report)
	default:
		fmt.Fprintln(os.Stderr, "usage: driver <success|failure|interrupt|deadline|silence> <running|stopped>")
		os.Exit(2)
	}
}

func writePid(dir, name string, pid int) {
	tmp := filepath.Join(dir, name+".tmp")
	if os.WriteFile(tmp, []byte(strconv.Itoa(pid)), 0o644) == nil {
		_ = os.Rename(tmp, filepath.Join(dir, name+".pid"))
	}
}

func readPid(dir, name string) int {
	b, err := os.ReadFile(filepath.Join(dir, name+".pid"))
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(string(b))
	return n
}

func waitFor(within time.Duration, ok func() bool) bool {
	end := time.Now().Add(within)
	for !ok() {
		if time.Now().After(end) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
	return true
}

// start runs this binary as one process of the tree.
func start(role, dir, state string, attr *syscall.SysProcAttr) int {
	self, err := os.Executable()
	if err != nil {
		os.Exit(9)
	}
	c := exec.Command(self, "proc", role, dir, state, "agtree-"+role)
	c.SysProcAttr = attr
	if err := c.Start(); err != nil {
		os.Exit(9)
	}
	writePid(dir, role, c.Process.Pid)
	return c.Process.Pid
}

func proc(role, dir, state string) {
	signal.Ignore(syscall.SIGHUP)
	switch role {
	case "child":
		group := start("anchor", dir, state, &syscall.SysProcAttr{Setpgid: true})
		start("middle", dir, state, &syscall.SysProcAttr{Setpgid: true, Pgid: group})
		if state == "stopped" && waitFor(20*time.Second, func() bool { return readPid(dir, "leaf") != 0 }) {
			_ = syscall.Kill(os.Getpid(), syscall.SIGSTOP)
		}
	case "middle":
		c := exec.Command("/bin/sh", "-c", leafScript, "agtree-leaf", state, filepath.Join(dir, "leaf.up"), "-H", "Authorization: Bearer "+headerSecret, envSecret)
		if err := c.Start(); err != nil {
			os.Exit(9)
		}
		writePid(dir, "leaf", c.Process.Pid)
	}
	time.Sleep(10 * time.Minute)
}

func stat(pid int) string {
	out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return strings.TrimSpace(string(out))
}

func alive(pid int) bool {
	s := stat(pid)
	return s != "" && !strings.HasPrefix(s, "Z")
}

// agent is the fake agy.
func agent() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println("1.0.0-fake")
		return
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	dir, ending, state := os.Getenv("AGFAKE_DIR"), os.Getenv("AGFAKE_ENDING"), os.Getenv("AGFAKE_CHILD")
	writePid(dir, "agy", os.Getpid())
	fmt.Println(`{"event":"step_update","step_update":{"step_id":"s1","step_type":"tool","state":"ACTIVE","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"agy-wait-forever"}}}}`)
	fmt.Println(`{"event":"init","init":{"permission_mode":"always-proceed"}}`)
	start("child", dir, state, &syscall.SysProcAttr{Setsid: true})
	ready := waitFor(20*time.Second, func() bool {
		leaf, child := readPid(dir, "leaf"), readPid(dir, "child")
		if leaf == 0 {
			return false
		}
		if state == "stopped" {
			return strings.HasPrefix(stat(leaf), "T") && strings.HasPrefix(stat(child), "T")
		}
		_, err := os.Stat(filepath.Join(dir, "leaf.up"))
		return err == nil
	})
	if !ready {
		os.Exit(9)
	}
	writePid(dir, "ready", 1)
	switch ending {
	case "success", "failure":
		// Long enough for the executor to see the tree while its parents are still there.
		time.Sleep(1500 * time.Millisecond)
		if ending == "failure" {
			os.Exit(3)
		}
		fmt.Println(`{"event":"result","result":{"status":"SUCCESS","structured_output":{},"conversation_id":"one","usage":{"input_tokens":1,"output_tokens":1,"cache_read_tokens":0,"thinking_tokens":0}}}`)
	default:
		time.Sleep(10 * time.Minute)
	}
}

type clock struct {
	mu     sync.Mutex
	latest func()
}

func (c *clock) AfterFunc(_ time.Duration, f func()) func() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.latest = f
	return func() bool { return true }
}

func (c *clock) fire() {
	c.mu.Lock()
	f := c.latest
	c.mu.Unlock()
	if f != nil {
		f()
	}
}

// objects returns, for each JSON object in v, its own scalar values as text.
func objects(v any, out *[][]string) {
	switch t := v.(type) {
	case []any:
		for _, e := range t {
			objects(e, out)
		}
	case map[string]any:
		var values []string
		for _, e := range t {
			switch s := e.(type) {
			case string:
				values = append(values, s)
			case json.Number:
				values = append(values, s.String())
			case []any:
				var words []string
				for _, w := range s {
					if word, ok := w.(string); ok {
						words = append(words, word)
					}
				}
				values = append(values, strings.Join(words, " "))
			}
			objects(e, out)
		}
		*out = append(*out, values)
	}
}

// records reports whether the values hold the command marker and each of the ids, an id wanted
// n times being held n times.
func records(values []string, marker string, ids []int) bool {
	have := map[string]int{}
	command := false
	for _, v := range values {
		have[v]++
		command = command || strings.Contains(v, marker)
	}
	for _, id := range ids {
		key := strconv.Itoa(id)
		if have[key] == 0 {
			return false
		}
		have[key]--
	}
	return command
}

var stoppedState = regexp.MustCompile(`^(T[A-Za-z<+]*|(?i:stopped))$`)

func stopped(values []string) bool {
	for _, v := range values {
		if stoppedState.MatchString(v) {
			return true
		}
	}
	return false
}

type event struct {
	objects [][]string
	text    string
	// allAlive: every process of the tree was alive while the sink received the event.
	allAlive bool
}

type sink struct {
	dir    string
	mu     sync.Mutex
	events []event
	init   chan struct{}
	once   sync.Once
}

func (s *sink) emit(e map[string]any) {
	data, err := json.Marshal(e)
	if err != nil {
		data = []byte(fmt.Sprint(e))
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	_ = d.Decode(&v)
	got := event{text: string(data), allAlive: true}
	objects(v, &got.objects)
	if strings.Contains(got.text, "agtree-") {
		for _, name := range names {
			got.allAlive = got.allAlive && alive(readPid(s.dir, name))
		}
	}
	s.mu.Lock()
	s.events = append(s.events, got)
	s.mu.Unlock()
	if e["event"] == "executor_init" {
		s.once.Do(func() { close(s.init) })
	}
}

type Report struct {
	Ending         string   `json:"ending"`
	Reason         string   `json:"reason"`
	Message        string   `json:"message"`
	Alive          []string `json:"alive"`
	UnrelatedAlive bool     `json:"unrelatedAlive"`
	// NamedStopped: one record holds the child's id, its command and a stopped state.
	NamedStopped bool `json:"namedStopped"`
	// Unrecorded: processes of the tree with no record of id, parent, group, session and command.
	Unrecorded []string `json:"unrecorded"`
	// RecordedBeforeEnd: there is a record, and every record arrived while the tree was alive.
	RecordedBeforeEnd bool     `json:"recordedBeforeEnd"`
	Leaked            []string `json:"leaked"`
	// WaitChannel is what the system gives for the stopped leaf, "" where it gives none.
	WaitChannel         string `json:"waitChannel"`
	WaitChannelRecorded bool   `json:"waitChannelRecorded"`
}

func drive(ending, state string) (*Report, error) {
	dir, err := os.MkdirTemp("", "agfix-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		return nil, err
	}
	if err := os.Symlink(self, filepath.Join(bin, "agy")); err != nil {
		return nil, err
	}
	for k, v := range map[string]string{"PATH": bin + string(os.PathListSeparator) + os.Getenv("PATH"), "AGFAKE_DIR": dir, "AGFAKE_ENDING": ending, "AGFAKE_CHILD": state, "AG_API_TOKEN": envSecret} {
		if err := os.Setenv(k, v); err != nil {
			return nil, err
		}
	}
	unrelated := exec.Command("sleep", "300")
	unrelated.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := unrelated.Start(); err != nil {
		return nil, err
	}
	defer func() { _ = unrelated.Process.Kill(); _ = unrelated.Wait() }()
	defer func() {
		for _, name := range []string{"agy", "child", "anchor"} {
			if pid := readPid(dir, name); pid > 1 {
				_ = syscall.Kill(-pid, syscall.SIGKILL)
			}
		}
	}()

	clk := &clock{}
	ctx, cancel := context.WithCancel(executor.WithClock(context.Background(), clk))
	defer cancel()
	task := executor.Task{Role: executor.RoleShape, Root: dir, Model: "model", Effort: "low", Schema: json.RawMessage(`{}`)}
	if ending == "deadline" {
		task.Deadline = time.Now().Add(10 * time.Second)
	}
	events := &sink{dir: dir, init: make(chan struct{})}
	session, err := antigravity.New().Start(ctx, task, events.emit)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	type outcome struct {
		result executor.RoundResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := session.Round(ctx, executor.Input{})
		done <- outcome{result, err}
	}()
	report := &Report{Alive: []string{}, Unrecorded: []string{}, Leaked: []string{}}
	switch ending {
	case "silence", "interrupt":
		if !waitFor(30*time.Second, func() bool { return readPid(dir, "ready") != 0 }) {
			return nil, fmt.Errorf("the fake agy did not get its processes ready")
		}
		select {
		case <-events.init:
		case <-time.After(10 * time.Second):
			return nil, fmt.Errorf("the round did not report the init event")
		}
	}
	if ending == "silence" && state == "stopped" {
		if b, err := os.ReadFile("/proc/" + strconv.Itoa(readPid(dir, "leaf")) + "/wchan"); err == nil {
			if w := strings.TrimSpace(string(b)); w != "0" && w != "-" {
				report.WaitChannel = w
			}
		}
	}
	switch ending {
	case "silence":
		clk.fire()
	case "interrupt":
		cancel()
	}
	var got outcome
	select {
	case got = <-done:
	case <-time.After(40 * time.Second):
		return nil, fmt.Errorf("the round did not return")
	}
	pid := map[string]int{}
	for _, name := range append([]string{"agy"}, names...) {
		if pid[name] = readPid(dir, name); pid[name] == 0 {
			return nil, fmt.Errorf("the round returned (%v) before the fake started %s", got.err, name)
		}
	}
	// Looked at at once: the processes must be gone when the round returns.
	out, err := exec.Command("ps", "-A", "-o", "pid=,pgid=,stat=").Output()
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || strings.HasPrefix(f[2], "Z") {
			continue
		}
		if g, _ := strconv.Atoi(f[1]); g == pid["child"] || g == pid["anchor"] {
			report.Alive = append(report.Alive, "pid "+f[0]+" group "+f[1]+" state "+f[2])
		}
	}
	report.UnrelatedAlive = alive(unrelated.Process.Pid)
	report.Ending = string(got.result.Ending)
	if got.err != nil {
		if e, ok := sys.AsError(got.err); ok {
			report.Reason, report.Message = e.Reason, e.Detail
		} else {
			report.Message = got.err.Error()
		}
	}

	// Process id, parent id, process group and session of each process of the tree.
	ids := map[string][]int{
		"child":  {pid["child"], pid["agy"], pid["child"], pid["child"]},
		"anchor": {pid["anchor"], pid["child"], pid["anchor"], pid["child"]},
		"middle": {pid["middle"], pid["child"], pid["anchor"], pid["child"]},
		"leaf":   {pid["leaf"], pid["middle"], pid["anchor"], pid["child"]},
	}
	events.mu.Lock()
	defer events.mu.Unlock()
	found := map[string]bool{}
	recorded, early := false, true
	for _, e := range events.events {
		for _, secret := range []string{headerSecret, envSecret} {
			if strings.Contains(e.text, secret) {
				report.Leaked = append(report.Leaked, secret)
			}
		}
		for _, values := range e.objects {
			for _, name := range names {
				if !records(values, "agtree-"+name, ids[name]) {
					continue
				}
				found[name], recorded = true, true
				early = early && e.allAlive
				if name == "leaf" {
					for _, v := range values {
						if len(v) >= 4 && strings.HasPrefix(report.WaitChannel, v) {
							report.WaitChannelRecorded = true
						}
					}
				}
			}
			if records(values, "agtree-child", []int{pid["child"]}) && stopped(values) {
				report.NamedStopped = true
			}
		}
	}
	for _, name := range names {
		if !found[name] {
			report.Unrecorded = append(report.Unrecorded, name)
		}
	}
	report.RecordedBeforeEnd = recorded && early
	return report, nil
}
