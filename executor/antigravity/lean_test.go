package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestLeanAgentAndProtectedSettings(t *testing.T) {
	binDir := buildFakeAgy(t)
	t.Setenv("PATH", binDir)
	for _, role := range []string{executor.RoleBuild, executor.RoleReview} {
		t.Run(role, func(t *testing.T) {
			home := t.TempDir()
			capturePath := filepath.Join(t.TempDir(), "capture.json")
			t.Setenv("FAKE_AGY_CAPTURE", capturePath)
			task := executor.Task{
				Role:      role,
				Root:      t.TempDir(),
				Home:      home,
				Model:     "gemini-4-neon",
				Effort:    "medium",
				Protected: []string{".kogen/project.yaml"},
				Schema:    json.RawMessage(`{"type":"object"}`),
				Brief:     executor.Brief{Stable: "stable", Lean: true},
			}
			sess, err := New().Start(context.Background(), task, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sess.Round(context.Background(), executor.Input{}); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(capturePath)
			if err != nil {
				t.Fatal(err)
			}
			var cap fakeAgyCapture
			if err := json.Unmarshal(raw, &cap); err != nil {
				t.Fatal(err)
			}
			wantAgent := "kogen-" + role
			i := slices.Index(cap.Args, "--agent")
			if i < 0 || i+1 >= len(cap.Args) || cap.Args[i+1] != wantAgent {
				t.Fatalf("args %q missing --agent %s", cap.Args, wantAgent)
			}
			if !slices.Contains(cap.Args, "--disable-slash-commands") {
				t.Fatalf("args %q missing --disable-slash-commands", cap.Args)
			}
			si := slices.Index(cap.Args, "--settings")
			if si < 0 || !strings.Contains(cap.Args[si+1], `write_file(.kogen/project.yaml)`) {
				t.Fatalf("settings missing protected deny rule: %q", cap.Args)
			}
			agentDoc, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "agents", wantAgent+".md"))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"excludeDefaultComponents: true", "- run_command", "- read_file", "- edit_file", "- write_file", "- finish", roleConstraints(role)} {
				if !strings.Contains(string(agentDoc), want) {
					t.Errorf("agent doc missing %q:\n%s", want, agentDoc)
				}
			}
		})
	}
}

func TestStreamEmitsEditWriteAndCommandTools(t *testing.T) {
	stream := strings.Join([]string{
		`{"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"edit_file","tool_info":{"name":"edit_file","parameters":{"Path":"a.go"}}}}`,
		`{"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"write_file","tool_info":{"name":"write_file","parameters":{"Path":"b.go"}}}}`,
		`{"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"go test ./..."}}}}`,
		`{"event":"result","result":{"status":"SUCCESS"}}`,
	}, "\n")
	var events []map[string]any
	if _, err := finalResult(strings.NewReader(stream), func(e map[string]any) { events = append(events, e) }); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{
		{"event": "executor_tool", "executor": "antigravity", "name": "Edit", "arguments": map[string]any{"file_path": "a.go"}, "denied": false, "result_error": false},
		{"event": "executor_tool", "executor": "antigravity", "name": "Write", "arguments": map[string]any{"file_path": "b.go"}, "denied": false, "result_error": false},
		{"event": "executor_tool", "executor": "antigravity", "name": "Bash", "arguments": map[string]any{"command": "go test ./..."}, "denied": false, "result_error": false},
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("got %v, want %v", events, want)
	}
}

func TestOnlyALeanBriefGetsTheLeanAgent(t *testing.T) {
	t.Setenv("PATH", buildFakeAgy(t))
	home := t.TempDir()
	capturePath := filepath.Join(t.TempDir(), "capture.json")
	t.Setenv("FAKE_AGY_CAPTURE", capturePath)
	sess, err := New().Start(context.Background(), executor.Task{
		Role: executor.RoleBuild, Root: t.TempDir(), Home: home, Model: "gemini-4-neon", Effort: "medium",
		Protected: []string{".kogen/project.yaml"}, Schema: json.RawMessage(`{"type":"object"}`),
		Brief: executor.Brief{Stable: "stable"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(capturePath)
	if err != nil {
		t.Fatal(err)
	}
	var cap fakeAgyCapture
	if err := json.Unmarshal(raw, &cap); err != nil {
		t.Fatal(err)
	}
	si := slices.Index(cap.Args, "--settings")
	if slices.Contains(cap.Args, "--agent") || slices.Contains(cap.Args, "--disable-slash-commands") || si < 0 || cap.Args[si+1] != `{"agentMode":""}` {
		t.Errorf("args %q", cap.Args)
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini")); err == nil {
		t.Error("an agent file was written for a brief that is not lean")
	}
}
