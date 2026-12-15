package antigravity

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"os/exec"
	"strings"
	"unicode"

	"github.com/KogenAI/kogen-executor/executor"
)

// Shape owns the pending question and approved context. The adapter owns the
// private provider identifier and the cumulative baseline for the next round.
type questionCheckpoint struct {
	Task         questionTask    `json:"task"`
	Handle       executor.Handle `json:"handle"`
	Conversation string          `json:"conversation_id"`
	Totals       *counters       `json:"totals"`
}

type questionTask struct {
	Root, Model, Effort, RunID string
	Schema                     [sha256.Size]byte
}

func bindQuestion(t executor.Task) questionTask {
	return questionTask{t.Root, t.Model, t.Effort, t.RunID, sha256.Sum256(t.Schema)}
}

func (q questionCheckpoint) valid(t executor.Task) bool {
	if t.Role != executor.RoleShape || t.Root == "" || t.Model == "" || t.RunID == "" || !json.Valid(t.Schema) || q.Task != bindQuestion(t) {
		return false
	}
	h := q.Handle
	if h.Role != executor.RoleShape || h.Executor != executor.Antigravity || h.SessionID == "" || h.Resume != executor.ResumeNone || h.Version == "" || h.Version == "agy unknown" {
		return false
	}
	if q.Conversation == "" || strings.HasPrefix(q.Conversation, "-") || strings.ContainsFunc(q.Conversation, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) || q.Totals == nil {
		return false
	}
	for _, n := range []*int{q.Totals.Input, q.Totals.Output, q.Totals.Cached, q.Totals.Reasoning} {
		if n != nil && *n < 0 {
			return false
		}
	}
	return true
}

func (s *session) QuestionCheckpoint() (json.RawMessage, error) {
	q := questionCheckpoint{bindQuestion(s.task), s.handle, s.conversation, &s.totals}
	if !q.valid(s.task) {
		return nil, executor.Fail(executor.ReasonProtocol, "no valid agy Shape question checkpoint")
	}
	return json.Marshal(q)
}

// ResumeQuestion restores only the conversation selected by Shape. It does
// not start a session or send the answer. Shape supplies it as round feedback.
func (a adapter) ResumeQuestion(ctx context.Context, task executor.Task, emit executor.Sink, raw json.RawMessage) (executor.Session, error) {
	var q questionCheckpoint
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if !json.Valid(raw) || decoder.Decode(&q) != nil || !q.valid(task) {
		return nil, executor.Fail(executor.ReasonProtocol, "agy Shape question checkpoint does not match the task")
	}
	if !task.Deadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, task.Deadline)
		defer cancel()
	}
	version, err := exec.CommandContext(ctx, "agy", "--version").Output()
	if ctx.Err() != nil {
		return nil, contextError(ctx)
	}
	if err != nil || "agy "+strings.TrimSpace(string(version)) != q.Handle.Version {
		return nil, executor.Fail(executor.ReasonUnavailable, "saved agy version unavailable")
	}
	cmd := exec.CommandContext(ctx, "agy", "conversations", "list", "--limit", "0")
	cmd.Dir = task.Root
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, contextError(ctx)
	}
	if err != nil {
		return nil, executor.Fail(executor.ReasonUnavailable, "could not list saved agy conversations")
	}
	for line := range bytes.Lines(out) {
		fields := bytes.Fields(line)
		if len(fields) != 0 && string(fields[0]) == q.Conversation {
			return &session{adapter: a, emit: emit, conversation: q.Conversation, totals: *q.Totals, task: task, handle: q.Handle}, nil
		}
	}
	return nil, executor.Fail(executor.ReasonUnavailable, "saved agy Shape conversation unavailable")
}
