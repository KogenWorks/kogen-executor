package antigravity

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

type capturedAgyRound struct {
	Args  []string `json:"args"`
	Stdin string   `json:"stdin"`
}

func buildLeanFakeAgy(t *testing.T) string {
	t.Helper()
	binDir := t.TempDir()
	srcDir := t.TempDir()
	src := `package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println("1.6.4-fake")
		return
	}
	stdinBytes, _ := io.ReadAll(os.Stdin)
	stateDir := os.Getenv("FAKE_AGY_STATE")
	if stateDir == "" {
		fmt.Fprintln(os.Stderr, "missing FAKE_AGY_STATE")
		os.Exit(2)
	}
	countPath := filepath.Join(stateDir, "count")
	rawCount, _ := os.ReadFile(countPath)
	n, _ := strconv.Atoi(strings.TrimSpace(string(rawCount)))
	n++
	_ = os.WriteFile(countPath, []byte(strconv.Itoa(n)), 0o600)
	data, _ := json.Marshal(struct {
		Args  []string ` + "`json:\"args\"`" + `
		Stdin string   ` + "`json:\"stdin\"`" + `
	}{Args: args, Stdin: string(stdinBytes)})
	_ = os.WriteFile(filepath.Join(stateDir, fmt.Sprintf("round-%d.json", n)), data, 0o600)
	fmt.Println(` + "`" + `{"event":"init","init":{"permission_mode":"always-proceed"}}` + "`" + `)
	fmt.Println(` + "`" + `{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-1","structured_output":{"summary":"ok"},"usage":{"input_tokens":10,"output_tokens":5,"cache_read_tokens":2}}}` + "`" + `)
}
`
	srcFile := filepath.Join(srcDir, "main.go")
	if err := os.WriteFile(srcFile, []byte(src), 0o600); err != nil {
		t.Fatalf("write fake agy source: %v", err)
	}
	outBin := filepath.Join(binDir, "agy")
	cmd := exec.Command("go", "build", "-o", outBin, srcFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake agy: %v\n%s", err, out)
	}
	return binDir
}

func readCapturedRound(t *testing.T, stateDir string, n int) capturedAgyRound {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(stateDir, fmt.Sprintf("round-%d.json", n)))
	if err != nil {
		t.Fatalf("read round %d capture: %v", n, err)
	}
	var r capturedAgyRound
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatalf("unmarshal round %d capture: %v", n, err)
	}
	return r
}

func decodeStreamPrompt(t *testing.T, stdin string) string {
	t.Helper()
	var msg struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdin)), &msg); err != nil {
		t.Fatalf("unmarshal stream prompt %q: %v", stdin, err)
	}
	return msg.Message.Content
}

func agyFlagValue(args []string, flag string) (string, bool) {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag {
			return args[i+1], true
		}
	}
	return "", false
}

func TestEveryAgyBuildAndReviewRunsAsAKogenAgent(t *testing.T) {
	binDir := buildLeanFakeAgy(t)
	cases := []struct {
		name      string
		role      string
		wantAgent string
		useTaskHM bool
	}{
		{name: "build with task home", role: executor.RoleBuild, wantAgent: "kogen-build", useTaskHM: true},
		{name: "review with fallback home", role: executor.RoleReview, wantAgent: "kogen-review", useTaskHM: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			root := t.TempDir()
			state := t.TempDir()
			t.Setenv("PATH", binDir)
			t.Setenv("HOME", home)
			t.Setenv("FAKE_AGY_STATE", state)

			agentPath := filepath.Join(home, ".gemini", "config", "agents", tc.wantAgent+".md")
			if err := os.MkdirAll(filepath.Dir(agentPath), 0o700); err != nil {
				t.Fatalf("mkdir agents dir: %v", err)
			}
			if err := os.WriteFile(agentPath, []byte("stale agent content\n"), 0o600); err != nil {
				t.Fatalf("write stale agent: %v", err)
			}

			brief := executor.Brief{Stable: "STABLE brief", Dynamic: "DYNAMIC files"}
			ex := New()
			sizer := ex.(executor.PromptSizer)
			firstBytes := sizer.FirstPromptBytes(tc.role, brief)

			taskHome := ""
			if tc.useTaskHM {
				taskHome = home
			}
			task := executor.Task{
				Role:      tc.role,
				Root:      root,
				Protected: []string{".kogen/project.yaml"},
				Brief:     brief,
				Model:     "gemini-test",
				Effort:    "low",
				Home:      taskHome,
				RunID:     "run-1",
				Schema:    json.RawMessage(`{"type":"object"}`),
			}
			sess, err := ex.Start(context.Background(), task, nil)
			if err != nil {
				t.Fatalf("Start got error %v, want nil", err)
			}
			t.Cleanup(func() { _ = sess.Close() })

			if _, err := sess.Round(context.Background(), executor.Input{}); err != nil {
				t.Fatalf("round 1 got error %v, want nil", err)
			}
			if _, err := sess.Round(context.Background(), executor.Input{Feedback: "second round feedback"}); err != nil {
				t.Fatalf("round 2 got error %v, want nil", err)
			}

			agentBytes, err := os.ReadFile(agentPath)
			if err != nil {
				t.Fatalf("read agent file got error %v, want nil", err)
			}
			agentContent := string(agentBytes)
			if strings.Contains(agentContent, "stale agent content") {
				t.Fatalf("agent file was not replaced: %q", agentContent)
			}
			for _, want := range []string{"excludeDefaultComponents: true", "read_file", "edit_file", "write_file", "run_command", "finish", roleInstructions(tc.role)} {
				if !strings.Contains(agentContent, want) {
					t.Errorf("agent file missing %q: %q", want, agentContent)
				}
			}

			for _, n := range []int{1, 2} {
				cap := readCapturedRound(t, state, n)
				if !slices.Contains(cap.Args, "--disable-slash-commands") {
					t.Errorf("round %d args %v missing --disable-slash-commands", n, cap.Args)
				}
				if got, ok := agyFlagValue(cap.Args, "--agent"); !ok || got != tc.wantAgent {
					t.Errorf("round %d --agent got (%q, %v), want (%q, true)", n, got, ok, tc.wantAgent)
				}
				rawSettings, ok := agyFlagValue(cap.Args, "--settings")
				if !ok {
					t.Fatalf("round %d missing --settings", n)
				}
				var settings struct {
					AgentMode   string `json:"agentMode"`
					Permissions struct {
						Deny []string `json:"deny"`
					} `json:"permissions"`
				}
				if err := json.Unmarshal([]byte(rawSettings), &settings); err != nil {
					t.Fatalf("round %d unmarshal settings %q: %v", n, rawSettings, err)
				}
				if settings.AgentMode != "" {
					t.Errorf("round %d agentMode got %q, want empty", n, settings.AgentMode)
				}
				wantDeny := []string{"write_file(.kogen/project.yaml)", "edit_file(.kogen/project.yaml)"}
				if !reflect.DeepEqual(settings.Permissions.Deny, wantDeny) {
					t.Errorf("round %d permissions.deny got %v, want %v", n, settings.Permissions.Deny, wantDeny)
				}
			}

			p1 := decodeStreamPrompt(t, readCapturedRound(t, state, 1).Stdin)
			p2 := decodeStreamPrompt(t, readCapturedRound(t, state, 2).Stdin)
			if got := strings.Count(p1, "You are running a headless Kogen task."); got != 0 {
				t.Errorf("round 1 constraints count got %d, want 0", got)
			}
			if !strings.Contains(p1, "STABLE brief") || !strings.Contains(p1, "DYNAMIC files") {
				t.Errorf("round 1 prompt %q missing brief", p1)
			}
			if firstBytes != len(p1) {
				t.Errorf("FirstPromptBytes got %d, want %d", firstBytes, len(p1))
			}
			if p2 != "second round feedback" {
				t.Errorf("round 2 prompt got %q, want %q", p2, "second round feedback")
			}
		})
	}
}

func TestAShapeSessionRunsWithoutAKogenAgent(t *testing.T) {
	binDir := buildLeanFakeAgy(t)
	home := t.TempDir()
	root := t.TempDir()
	state := t.TempDir()
	t.Setenv("PATH", binDir)
	t.Setenv("HOME", home)
	t.Setenv("FAKE_AGY_STATE", state)

	brief := executor.Brief{Stable: "STABLE brief", Dynamic: "DYNAMIC files"}
	ex := New()
	firstBytes := ex.(executor.PromptSizer).FirstPromptBytes(executor.RoleShape, brief)
	task := executor.Task{
		Role:      executor.RoleShape,
		Root:      root,
		Protected: []string{".kogen/project.yaml"},
		Brief:     brief,
		Model:     "gemini-test",
		Effort:    "low",
		Home:      home,
		RunID:     "run-1",
		Schema:    json.RawMessage(`{"type":"object"}`),
	}
	sess, err := ex.Start(context.Background(), task, nil)
	if err != nil {
		t.Fatalf("Start got error %v, want nil", err)
	}
	t.Cleanup(func() { _ = sess.Close() })

	if _, err := sess.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatalf("round 1 got error %v, want nil", err)
	}
	if _, err := sess.Round(context.Background(), executor.Input{Feedback: "second round feedback"}); err != nil {
		t.Fatalf("round 2 got error %v, want nil", err)
	}

	if entries, err := os.ReadDir(filepath.Join(home, ".gemini", "config", "agents")); err == nil && len(entries) > 0 {
		t.Fatalf("non-lean session wrote agent files: %v", entries)
	}

	for _, n := range []int{1, 2} {
		cap := readCapturedRound(t, state, n)
		if slices.Contains(cap.Args, "--disable-slash-commands") {
			t.Errorf("non-lean round %d unexpectedly passed --disable-slash-commands", n)
		}
		if slices.Contains(cap.Args, "--agent") {
			t.Errorf("non-lean round %d unexpectedly passed --agent", n)
		}
		if got, ok := agyFlagValue(cap.Args, "--settings"); !ok || got != `{"agentMode":""}` {
			t.Errorf("non-lean round %d --settings got (%q, %v), want (%q, true)", n, got, ok, `{"agentMode":""}`)
		}
	}

	p1 := decodeStreamPrompt(t, readCapturedRound(t, state, 1).Stdin)
	p2 := decodeStreamPrompt(t, readCapturedRound(t, state, 2).Stdin)
	if got := strings.Count(p1, "You are running a headless Kogen task."); got != 2 {
		t.Errorf("non-lean round 1 constraints count got %d, want 2", got)
	}
	if got := strings.Count(p2, "You are running a headless Kogen task."); got != 2 {
		t.Errorf("non-lean round 2 constraints count got %d, want 2", got)
	}
	if firstBytes != len(p1) {
		t.Errorf("non-lean FirstPromptBytes got %d, want %d", firstBytes, len(p1))
	}
}

func TestStreamEmitsEditWriteAndCommandTools(t *testing.T) {
	t.Parallel()
	stream := strings.Join([]string{
		`{"event":"init","init":{"permission_mode":"always-proceed"}}`,
		`{"event":"step_update","step_update":{"step_id":"s1","step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"a.go"}}}}`,
		`{"event":"step_update","step_update":{"step_id":"s2","step_type":"tool","state":"DONE","tool_name":"edit_file","tool_info":{"name":"edit_file","parameters":{"Path":"b.go"}}}}`,
		`{"event":"step_update","step_update":{"step_id":"s3","step_type":"tool","state":"DONE","tool_name":"write_file","tool_info":{"name":"write_file","parameters":{"Path":"c.go"}}}}`,
		`{"event":"step_update","step_update":{"step_id":"s4","step_type":"tool","state":"DONE","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"echo hello"}}}}`,
		`{"event":"step_update","step_update":{"step_id":"s5","step_type":"tool","state":"DONE","tool_name":"edit_file","tool_info":{"name":"edit_file","parameters":{"Path":"err.go"},"error":"failed"}}}`,
		`{"event":"step_update","step_update":{"step_id":"s6","step_type":"tool","state":"ACTIVE","tool_name":"write_file","tool_info":{"name":"write_file","parameters":{"Path":"active.go"}}}}`,
		`{"event":"step_update","step_update":{"step_id":"s7","step_type":"tool","state":"DONE","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{}}}}`,
		`{"event":"result","result":{"status":"SUCCESS"}}`,
	}, "\n")

	var got []map[string]any
	if _, err := finalResult(strings.NewReader(stream), func(ev map[string]any) {
		if ev["event"] == "executor_tool" {
			got = append(got, ev)
		}
	}); err != nil {
		t.Fatalf("finalResult got error %v, want nil", err)
	}

	want := []map[string]any{
		{"event": "executor_tool", "executor": executor.Antigravity, "name": "Read", "arguments": map[string]any{"file_path": "a.go"}, "denied": false, "result_error": false},
		{"event": "executor_tool", "executor": executor.Antigravity, "name": "Edit", "arguments": map[string]any{"file_path": "b.go"}, "denied": false, "result_error": false},
		{"event": "executor_tool", "executor": executor.Antigravity, "name": "Write", "arguments": map[string]any{"file_path": "c.go"}, "denied": false, "result_error": false},
		{"event": "executor_tool", "executor": executor.Antigravity, "name": "Bash", "arguments": map[string]any{"command": "echo hello"}, "denied": false, "result_error": false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("executor_tool events got %#v, want %#v", got, want)
	}
}
