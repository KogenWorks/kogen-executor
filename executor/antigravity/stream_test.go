package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestStream(t *testing.T) {
	const result = `{"event":"result","result":{"status":"SUCCESS","structured_output":{"summary":"ok"}}}`
	const step = `{"event":"step_update","result":{"status":"SUCCESS","structured_output":{"summary":"ignore"}}}`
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
	var events []map[string]any
	for _, raw := range []string{strings.Replace(step, "DONE", "ACTIVE", 1), strings.Replace(step, "DONE", "ERROR", 1), strings.Replace(step, "output", "error", 1), strings.Replace(step, "read_file", "other", 1), step} {
		if _, err := finalResult(strings.NewReader(raw+"\n"+result), func(e map[string]any) { events = append(events, e) }); err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 1 || events[0]["event"] != "executor_tool" || events[0]["name"] != "Read" || events[0]["denied"] != false || events[0]["result_error"] != false || events[0]["arguments"].(map[string]any)["file_path"] != "formatter.js" {
		t.Fatal(events)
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
