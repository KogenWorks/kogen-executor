package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

type questionResumer interface {
	ResumeQuestion(context.Context, executor.Task, executor.Sink, json.RawMessage) (executor.Session, error)
}

func pendingQuestion(t *testing.T) (executor.Task, executor.Handle, json.RawMessage) {
	t.Helper()
	root := t.TempDir()
	script := `#!/bin/sh
case "$1" in
--version) echo "$VERSION"; exit 0;;
conversations)
  [ "$*" = "conversations list --limit 0" ] || exit 3
  echo "$LIST"
  exit "$STATUS";;
esac
if [ -e first ]; then
  printf '%s\n' "$@" > arguments
  /bin/cat > answer
  echo '{"event":"result","result":{"status":"SUCCESS","conversation_id":"saved-id","structured_output":{"files":[]},"usage":{"input_tokens":32,"output_tokens":15,"cache_read_tokens":6,"thinking_tokens":4}}}'
else
  /bin/cat > first
  echo '{"event":"result","result":{"status":"SUCCESS","conversation_id":"saved-id","structured_output":{"questions":["Which?"]},"usage":{"input_tokens":30,"output_tokens":11,"cache_read_tokens":5,"thinking_tokens":1}}}'
fi
`
	if err := os.WriteFile(filepath.Join(root, "agy"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	t.Setenv("VERSION", "1.2")
	t.Setenv("LIST", "ID Title\nsaved-id   Example")
	t.Setenv("STATUS", "0")
	task := executor.Task{Role: executor.RoleShape, Root: root, Model: "gemini", Effort: "low", RunID: "shape-one", Schema: json.RawMessage("{}"), Brief: executor.Brief{Stable: "private brief"}}
	s, err := New().Start(t.Context(), task, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cp := s.(interface {
		QuestionCheckpoint() (json.RawMessage, error)
	})
	if _, err := cp.QuestionCheckpoint(); err == nil {
		t.Fatal("checkpoint before first round")
	}
	if _, err := s.Round(t.Context(), executor.Input{}); err != nil {
		t.Fatal(err)
	}
	raw, err := cp.QuestionCheckpoint()
	if err != nil || strings.Contains(string(raw), "private brief") {
		t.Fatalf("checkpoint error or copied brief: %v", err)
	}
	return task, s.Handle(), raw
}

func TestResumeShapeQuestion(t *testing.T) {
	task, h, raw := pendingQuestion(t)
	s, err := New().(questionResumer).ResumeQuestion(t.Context(), task, nil, raw)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Handle() != h || h.Resume != executor.ResumeNone {
		t.Fatal("changed session identity or resume capability")
	}
	if _, err := os.Stat(filepath.Join(task.Root, "answer")); !os.IsNotExist(err) {
		t.Fatal("resume did inference")
	}
	r, err := s.Round(t.Context(), executor.Input{Feedback: "complete answer"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Handle != h || r.Usage.State != executor.UsageComplete || *r.Usage.Input != 2 || *r.Usage.Output != 4 || *r.Usage.Cached != 1 || r.Usage.Reasoning == nil || *r.Usage.Reasoning != 3 {
		t.Fatalf("unexpected resumed result: %+v", r)
	}
	args, err := os.ReadFile(filepath.Join(task.Root, "arguments"))
	if err != nil || !strings.Contains(string(args), "--conversation\nsaved-id\n--dangerously-skip-permissions\n") {
		t.Fatal("wrong conversation or mode")
	}
	answer, err := os.ReadFile(filepath.Join(task.Root, "answer"))
	if err != nil || strings.Count(string(answer), "complete answer") != 1 || strings.Contains(string(answer), "private brief") {
		t.Fatal("expected answer once without replaying initial task")
	}
}

func TestResumeShapeQuestionMalformedCheckpoint(t *testing.T) {
	task, _, raw := pendingQuestion(t)
	marker := filepath.Join(task.Root, "invoked")
	if err := os.WriteFile(filepath.Join(task.Root, "agy"), []byte("#!/bin/sh\necho invoked > \"$MARKER\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MARKER", marker)
	for _, tc := range []struct{ name, data string }{
		{"unknown top-level", strings.Replace(string(raw), "{", `{"unexpected_field":"injected",`, 1)},
		{"unknown totals", strings.Replace(string(raw), `"totals":{`, `"totals":{"unexpected_field":"injected",`, 1)},
		{"trailing value", string(raw) + " {}"},
		{"malformed trailing", string(raw) + " {"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := New().(questionResumer).ResumeQuestion(t.Context(), task, nil, json.RawMessage(tc.data))
			if e, ok := sys.AsError(err); s != nil || !ok || e.Reason != executor.ReasonProtocol {
				t.Fatalf("resume got %v, %v; want nil, protocol", s, err)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("agy invocation marker got %v; want absent", err)
			}
		})
	}
}

func TestResumeShapeQuestionUnavailable(t *testing.T) {
	task, _, raw := pendingQuestion(t)
	for _, tc := range []struct{ name, key, value string }{
		{"missing", "LIST", "saved-id-old Private title\nother-id saved-id"},
		{"failed list", "STATUS", "2"},
		{"different version", "VERSION", "1.3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			s, err := New().(questionResumer).ResumeQuestion(t.Context(), task, nil, raw)
			if e, ok := sys.AsError(err); s != nil || !ok || e.Reason != executor.ReasonUnavailable || strings.Contains(err.Error(), "Private title") {
				t.Fatalf("expected unavailable without list details: %v", err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(task.Root, "answer")); !os.IsNotExist(err) {
		t.Fatal("unexpected fallback inference")
	}
}

func TestQuestionBoundToShapeTask(t *testing.T) {
	task, _, raw := pendingQuestion(t)
	for _, mutate := range []func(*executor.Task){
		func(x *executor.Task) { x.Root = t.TempDir() },
		func(x *executor.Task) { x.Model += "other" },
		func(x *executor.Task) { x.Effort = "high" },
		func(x *executor.Task) { x.RunID += "other" },
		func(x *executor.Task) { x.Schema = json.RawMessage("{ }") },
		func(x *executor.Task) { x.Role = executor.RoleBuild },
		func(x *executor.Task) { x.Role = executor.RoleReview },
	} {
		other := task
		mutate(&other)
		s, err := New().(questionResumer).ResumeQuestion(t.Context(), other, nil, raw)
		if e, ok := sys.AsError(err); s != nil || !ok || e.Reason != executor.ReasonProtocol {
			t.Fatalf("mismatched task: %v", err)
		}
	}
}

func TestQuestionCheckpointRejectsInvalidState(t *testing.T) {
	task, _, raw := pendingQuestion(t)
	var q questionCheckpoint
	if err := json.Unmarshal(raw, &q); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*questionCheckpoint){
		func(c *questionCheckpoint) { c.Handle.Role = executor.RoleReview },
		func(c *questionCheckpoint) { c.Handle.Resume = executor.ResumeExact },
		func(c *questionCheckpoint) { c.Conversation = "" },
		func(c *questionCheckpoint) { c.Totals = nil },
		func(c *questionCheckpoint) { n := -1; c.Totals = &counters{Input: &n} },
	} {
		bad := q
		mutate(&bad)
		b, err := json.Marshal(bad)
		if err != nil {
			t.Fatal(err)
		}
		s, err := New().(questionResumer).ResumeQuestion(t.Context(), task, nil, b)
		if e, ok := sys.AsError(err); s != nil || !ok || e.Reason != executor.ReasonProtocol {
			t.Fatalf("invalid checkpoint: %v", err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s, err := New().(questionResumer).ResumeQuestion(ctx, task, nil, raw)
	if e, ok := sys.AsError(err); s != nil || !ok || e.Reason != executor.ReasonInterrupted {
		t.Fatalf("cancelled resume: %v", err)
	}
}

func TestQuestionConversationIDControls(t *testing.T) {
	task, handle, raw := pendingQuestion(t)
	var q questionCheckpoint
	if err := json.Unmarshal(raw, &q); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		id    string
		valid bool
	}{
		{"vertical tab", "abc\vdef", false},
		{"form feed", "abc\fdef", false},
		{"bell", "abc\adef", false},
		{"delete", "abc\x7fdef", false},
		{"valid", "saved-id", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			live := &session{task: task, handle: handle, conversation: tc.id, totals: *q.Totals}
			checkpoint, err := live.QuestionCheckpoint()
			if tc.valid {
				if err != nil || checkpoint == nil {
					t.Fatalf("checkpoint got %q, %v; want checkpoint", checkpoint, err)
				}
			} else if e, ok := sys.AsError(err); checkpoint != nil || !ok || e.Reason != executor.ReasonProtocol {
				t.Fatalf("checkpoint got %q, %v; want nil, protocol", checkpoint, err)
			}
			saved := q
			saved.Conversation = tc.id
			data, err := json.Marshal(saved)
			if err != nil {
				t.Fatal(err)
			}
			resumed, err := New().(questionResumer).ResumeQuestion(t.Context(), task, nil, data)
			if tc.valid {
				if err != nil || resumed == nil {
					t.Fatalf("resume got %v, %v; want session", resumed, err)
				}
				defer resumed.Close()
				if resumed.Handle() != handle {
					t.Fatalf("resume handle got %+v; want %+v", resumed.Handle(), handle)
				}
			} else if e, ok := sys.AsError(err); resumed != nil || !ok || e.Reason != executor.ReasonProtocol {
				t.Fatalf("resume got %v, %v; want nil, protocol", resumed, err)
			}
		})
	}
}
