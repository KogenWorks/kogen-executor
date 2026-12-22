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

func TestRoundOutput(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 1.2; exit; fi\nprintf '%s' \"$OUTPUT\"\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	cases := []struct {
		output, role    string
		valid, complete bool
		ending          executor.Ending
	}{
		{` {"ending":"no_call","usage":{"input":1,"cached":2,"output":3}} `, executor.RoleReview, true, true, executor.EndNoCall},
		{`{"usage":{"input":1,"output":3}}`, executor.RoleShape, true, false, executor.EndFinish},
		{`{}`, executor.RoleBuild, true, false, executor.EndFinish},
		{`[1,2]`, executor.RoleBuild, false, false, ""},
		{`null`, executor.RoleReview, false, false, ""},
		{`"text"`, executor.RoleReview, false, false, ""},
		{`42`, executor.RoleReview, false, false, ""},
		{`true`, executor.RoleReview, false, false, ""},
		{`{} extra`, executor.RoleReview, false, false, ""},
		{``, executor.RoleReview, false, false, ""},
	}
	for _, c := range cases {
		t.Run(c.output, func(t *testing.T) {
			t.Setenv("OUTPUT", c.output)
			s, err := New().Start(context.Background(), executor.Task{Role: c.role, Root: t.TempDir()}, nil)
			if err != nil {
				t.Fatal(err)
			}
			r, err := s.Round(context.Background(), executor.Input{})
			if !c.valid {
				e, ok := sys.AsError(err)
				if !ok || e.Reason != executor.ReasonProtocol {
					t.Fatalf("error got %v, want protocol", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if r.Ending != c.ending || (r.Usage.State == executor.UsageComplete) != c.complete {
				t.Fatalf("result %+v", r)
			}
			if c.role == executor.RoleBuild {
				if len(r.Structured) != 0 {
					t.Fatal("build submission")
				}
			} else if !json.Valid(r.Structured) {
				t.Fatalf("structured %s", r.Structured)
			}
			if r.Handle.Version != "agy 1.2" || r.Handle.Role != c.role || r.Handle.Resume != executor.ResumeNone {
				t.Fatalf("handle %+v", r.Handle)
			}
		})
	}
}

func TestNonzeroExitRejectsValidOutput(t *testing.T) {
	root := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 1.2; exit 0; fi\nprintf '%s\\n' \"$OUTPUT\"\nexit \"$STATUS\"\n"
	if err := os.WriteFile(filepath.Join(root, "agy"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	first := `{"event":"result","result":{"status":"SUCCESS","structured_output":{"questions":["Which?"]},"conversation_id":"one","usage":{"input_tokens":30,"output_tokens":11,"cache_read_tokens":5,"thinking_tokens":1}}}`
	later := `{"event":"result","result":{"status":"SUCCESS","structured_output":{},"conversation_id":"one","usage":{"input_tokens":32,"output_tokens":15,"cache_read_tokens":6,"thinking_tokens":4}}}`
	for _, tc := range []struct {
		name        string
		established bool
		usage       string
		totals      string
	}{
		{"first", false, `{"input":30,"cached":5,"cache_write":null,"output":11,"reasoning":1,"state":"complete","source":"harness"}`, `{"input_tokens":null,"output_tokens":null,"cache_read_tokens":null,"thinking_tokens":null}`},
		{"later", true, `{"input":2,"cached":1,"cache_write":null,"output":4,"reasoning":3,"state":"complete","source":"harness"}`, `{"input_tokens":30,"output_tokens":11,"cache_read_tokens":5,"thinking_tokens":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []map[string]any
			task := executor.Task{Role: executor.RoleShape, Root: root, Model: "model", RunID: "run", Schema: json.RawMessage(`{}`)}
			started, err := New().Start(context.Background(), task, func(event map[string]any) { events = append(events, event) })
			if err != nil {
				t.Fatal(err)
			}
			s := started.(*session)
			if tc.established {
				t.Setenv("OUTPUT", first)
				t.Setenv("STATUS", "0")
				if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
					t.Fatal(err)
				}
				if checkpoint, err := s.QuestionCheckpoint(); err != nil || len(checkpoint) == 0 {
					t.Fatalf("checkpoint %s, error %v", checkpoint, err)
				}
			}
			events = nil
			t.Setenv("OUTPUT", first)
			if tc.established {
				t.Setenv("OUTPUT", later)
			}
			t.Setenv("STATUS", "1")
			r, err := s.Round(context.Background(), executor.Input{})
			if e, ok := sys.AsError(err); !ok || e.Reason != executor.ReasonFailed {
				t.Fatalf("error got %v, want executor/failed", err)
			}
			if r.Ending != "" || len(r.Structured) != 0 || r.Handle != s.Handle() {
				t.Fatalf("result got %+v, want failure with session handle", r)
			}
			wantConversation := ""
			if tc.established {
				wantConversation = "one"
			}
			if s.conversation != wantConversation {
				t.Fatalf("conversation got %q, want %q", s.conversation, wantConversation)
			}
			gotTotals, _ := json.Marshal(s.totals)
			if string(gotTotals) != tc.totals {
				t.Fatalf("totals got %s, want %s", gotTotals, tc.totals)
			}
			if !tc.established {
				checkpoint, err := s.QuestionCheckpoint()
				if e, ok := sys.AsError(err); !ok || e.Reason != executor.ReasonProtocol || len(checkpoint) != 0 {
					t.Fatalf("checkpoint got %s, error %v; want no data and protocol error", checkpoint, err)
				}
			}
			gotUsage, _ := json.Marshal(r.Usage)
			if string(gotUsage) != tc.usage {
				t.Fatalf("usage got %s, want %s", gotUsage, tc.usage)
			}
			var failed []map[string]any
			for _, event := range events {
				if event["event"] == "executor_round_failed" {
					failed = append(failed, event)
				}
			}
			wantEvent := map[string]any{"event": "executor_round_failed", "role": executor.RoleShape, "executor": executor.Antigravity, "usage": r.Usage, "session_id": s.Handle().SessionID}
			if len(failed) != 1 || !reflect.DeepEqual(failed[0], wantEvent) {
				t.Fatalf("failure events got %+v, want %+v", failed, wantEvent)
			}
		})
	}
}

func TestFailedRoundNamesCause(t *testing.T) {
	root := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 1.2; exit 0; fi\nprintf '%s\\n' \"$OUTPUT\"\nprintf '%s' \"$ERRORS\" >&2\nexit \"$STATUS\"\n"
	if err := os.WriteFile(filepath.Join(root, "agy"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	result := func(fields string) string { return `{"event":"result","result":{` + fields + `}}` }
	success := result(`"status":"SUCCESS","response":"all done","conversation_id":"one","structured_output":{}`)
	const lines = "warming up\nnetwork lost\n\n"
	const exited = "agy exited unsuccessfully: exit status 3"
	const unsuccessful = "agy did not finish successfully"
	for _, tc := range []struct {
		name, output, stderr, status string
		plain                        bool
		want                         string
	}{
		{"streamed exit", "", lines, "3", false, exited + ": network lost"},
		{"plain exit", "", lines, "3", true, exited + ": network lost"},
		{"result error, exit", result(`"status":"ERROR","error":"refused","response":"partial"`), lines, "3", false, exited + ": refused"},
		{"result error, exit 0", result(`"status":"ERROR","error":"refused","response":"partial"`), lines, "0", false, unsuccessful + ": refused"},
		{"result error message", result(`"status":"ERROR","error":{"message":"refused"},"response":"partial"`), lines, "0", false, unsuccessful + ": refused"},
		{"result response", result(`"status":"ERROR","response":"partial"`), lines, "0", false, unsuccessful + ": partial"},
		{"successful result, failed exit", success, lines, "3", false, exited + ": network lost"},
		{"rejected stream", result(`"status":"ERROR","error":"refused"`) + "\n{}", lines, "3", false, exited + ": network lost"},
		{"streamed exit, no message", "", "", "3", false, exited},
		{"plain exit, no message", "", "", "3", true, exited},
		{"result, no message", result(`"status":"ERROR"`), "", "0", false, unsuccessful},
		{"success", success, lines, "0", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OUTPUT", tc.output)
			t.Setenv("ERRORS", tc.stderr)
			t.Setenv("STATUS", tc.status)
			task := executor.Task{Role: executor.RoleShape, Root: root}
			if !tc.plain {
				task.Schema = json.RawMessage(`{}`)
			}
			var events []map[string]any
			s, err := New().Start(context.Background(), task, func(event map[string]any) { events = append(events, event) })
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.Round(context.Background(), executor.Input{})
			if got, _ := json.Marshal(events); strings.Contains(string(got), "network lost") {
				t.Fatalf("events got %s, want no standard error output", got)
			}
			if tc.want == "" {
				if err != nil {
					t.Fatalf("error got %v, want nil", err)
				}
				return
			}
			if e, ok := sys.AsError(err); !ok || e.Reason != executor.ReasonFailed || e.Detail != tc.want {
				t.Fatalf("error got %v, want executor/failed with %q", err, tc.want)
			}
		})
	}
}
