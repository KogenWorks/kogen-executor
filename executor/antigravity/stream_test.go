package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestStream(t *testing.T) {
	const result = `{"event":"result","result":{"status":"SUCCESS","structured_output":{"summary":"ok"}}}`
	const step = `{"event":"step_update","result":{"status":"SUCCESS","structured_output":{"summary":"ignore"}}}`
	for _, tc := range []struct{ name, stream string }{
		{"compact_null", `{"event":"result","result":null}`},
		{"padded_null", `{"event":"result","result":   null   }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := finalResult(strings.NewReader(tc.stream), nil)
			e, ok := sys.AsError(err)
			if result != nil || !ok || e.Reason != executor.ReasonProtocol {
				t.Fatalf("got result %s, error %v; want nil result and protocol error", result, err)
			}
		})
	}
	for _, bad := range []string{"", step, result + step, result + result, "garbage", result + "!", `{"event":"result"}`} {
		if _, err := finalResult(strings.NewReader(bad), nil); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	d, err := finalResult(strings.NewReader(step+"\n"+result+"\n"), nil)
	if err != nil || strings.Contains(string(d), "ignore") || !strings.Contains(string(d), "ok") {
		t.Fatal(string(d), err)
	}
}

func TestLongPromptAndFailedUsage(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "agy"), []byte(`#!/bin/sh
case "$*" in *--disable-slash-commands*|*secret-brief*) exit 3;; esac
case "$*" in *"--input-format stream-json"*"--output-format stream-json"*"--mode plan"*) ;; *) exit 2;; esac
/bin/cat > stdin.json
echo '{"event":"result","result":{"status":"SUCCESS","conversation_id":"one","denied_actions":[{"action":"command"}],"usage":{"input_tokens":138,"output_tokens":7,"cache_read_tokens":33}}}'
`), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	var event map[string]any
	prompt := strings.Repeat("x", 130000) + "secret-brief"
	s := session{emit: func(e map[string]any) { event = e }, task: executor.Task{Root: root, Role: executor.RoleShape, Schema: json.RawMessage("{}"), Brief: executor.Brief{Stable: prompt}}}
	res, err := s.Round(context.Background(), executor.Input{})
	if err == nil || !strings.Contains(err.Error(), "denied") || res.Usage.Output == nil || *res.Usage.Output != 7 || event["event"] != "executor_round_failed" || event["usage"] != res.Usage || len(res.Structured) > 0 {
		t.Fatal(res, err, event)
	}
	var v struct {
		Event   string
		Message struct{ Role, Content string }
	}
	b, err := os.ReadFile(filepath.Join(root, "stdin.json"))
	if err != nil || json.Unmarshal(b, &v) != nil || v.Event != "user" || v.Message.Role != "user" || !strings.Contains(v.Message.Content, "Do not load skills") || !strings.Contains(v.Message.Content, prompt) || strings.Count(string(b), "\n") != 1 {
		t.Fatal("prompt not delivered intact")
	}
}

func TestStreamReadEvidence(t *testing.T) {
	const step = `{"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"formatter.js"},"output":"1 lines, 61 bytes"}}}`
	const result = `{"event":"result","result":{"status":"SUCCESS"}}`
	want := map[string]any{"event": "executor_tool", "executor": "antigravity", "name": "Read", "arguments": map[string]any{"file_path": "formatter.js"}, "denied": false, "result_error": false}
	for _, tc := range []struct {
		name  string
		raw   string
		emits bool
	}{
		{"omitted", step, true},
		{"null", strings.Replace(step, `"output":`, `"error":null,"output":`, 1), true},
		{"string", strings.Replace(step, `"output":`, `"error":"failure","output":`, 1), false},
		{"object", strings.Replace(step, `"output":`, `"error":{},"output":`, 1), false},
		{"false", strings.Replace(step, `"output":`, `"error":false,"output":`, 1), false},
		{"zero", strings.Replace(step, `"output":`, `"error":0,"output":`, 1), false},
		{"array", strings.Replace(step, `"output":`, `"error":[],"output":`, 1), false},
		{"empty string", strings.Replace(step, `"output":`, `"error":"","output":`, 1), false},
		{"active", strings.Replace(step, "DONE", "ACTIVE", 1), false},
		{"error state", strings.Replace(step, "DONE", "ERROR", 1), false},
		{"different tool", strings.Replace(step, "read_file", "other", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []map[string]any
			if _, err := finalResult(strings.NewReader(tc.raw+"\n"+result), func(e map[string]any) { events = append(events, e) }); err != nil {
				t.Fatal(err)
			}
			if !tc.emits {
				if len(events) != 0 {
					t.Fatalf("got events %v, want none", events)
				}
				return
			}
			if len(events) != 1 || !reflect.DeepEqual(events[0], want) {
				t.Fatalf("got events %v, want [%v]", events, want)
			}
		})
	}
}

func TestPromptLimit(t *testing.T) {
	for _, role := range []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview} {
		for _, a := range []adapter{{}, {readOnly: true}} {
			b := executor.Brief{Stable: "α", Dynamic: "β"}
			b.Dynamic += strings.Repeat("x", promptLimit-a.FirstPromptBytes(role, b))
			rendered := a.render(role, b.Stable+"\n\n"+b.Dynamic)
			if a.FirstPromptBytes(role, b) != len(rendered) || len(rendered) != a.FirstPromptLimit(role) {
				t.Fatal("size mismatch")
			}
			if a.readOnly && !strings.Contains(rendered, "Do not edit") {
				t.Fatal("read only instruction missing")
			}
			b.Dynamic += "x"
			s := session{adapter: a, task: executor.Task{Role: role, Brief: b, Root: t.TempDir(), Schema: json.RawMessage("{}")}}
			if _, err := s.Round(context.Background(), executor.Input{}); err == nil || !strings.Contains(err.Error(), "exceeds") {
				t.Fatalf("%s %v", role, err)
			}
		}
	}
}
