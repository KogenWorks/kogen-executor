package contract_test

import (
	"reflect"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/thinking"
)

func TestClearToolUses(t *testing.T) {
	t.Parallel()
	plain := map[string]any{"role": "user", "content": "u"}
	text := map[string]any{"type": "text", "text": "note"}
	use1 := map[string]any{"type": "tool_use", "id": "t1", "name": "read_file", "input": map[string]any{"path": "a"}}
	use2 := map[string]any{"type": "tool_use", "id": "t2", "name": "read_file", "input": map[string]any{"path": "b"}}
	res1 := map[string]any{"type": "tool_result", "tool_use_id": "t1", "content": "stale-result-content"}
	res2 := map[string]any{"type": "tool_result", "tool_use_id": "t2", "content": "fresh-result-content"}
	items := []any{
		plain,
		map[string]any{
			"type":    "message",
			"role":    "assistant",
			"content": "a1",
			"anthropic_message": map[string]any{
				"role":    "assistant",
				"content": []any{text, use1},
			},
		},
		map[string]any{
			"type":    "message",
			"role":    "user",
			"content": "u1",
			"anthropic_message": map[string]any{
				"role":    "user",
				"content": []any{res1},
			},
		},
		map[string]any{
			"type":    "message",
			"role":    "assistant",
			"content": "a2",
			"anthropic_message": map[string]any{
				"role":    "assistant",
				"content": []any{use2},
			},
		},
		map[string]any{
			"type":    "message",
			"role":    "user",
			"content": "u2",
			"anthropic_message": map[string]any{
				"role":    "user",
				"content": []any{res2},
			},
		},
	}
	before := mustJSON(t, items)

	t.Run("build prunes stale tool results without mutating input", func(t *testing.T) {
		t.Parallel()
		got := thinking.ClearToolUses(executor.RoleBuild, items, 1)
		eq(t, "input not mutated", mustJSON(t, items), before)
		if !reflect.DeepEqual(got[0], plain) {
			t.Fatalf("plain item changed: got %v, want %v", got[0], plain)
		}
		gotRes1 := got[2].(map[string]any)["anthropic_message"].(map[string]any)["content"].([]any)[0].(map[string]any)
		gotRes2 := got[4].(map[string]any)["anthropic_message"].(map[string]any)["content"].([]any)[0].(map[string]any)
		eq(t, "oldest tool_result cleared", gotRes1["content"], any(thinking.ClearedToolResult))
		eq(t, "oldest tool_result id preserved", gotRes1["tool_use_id"], any("t1"))
		eq(t, "newest tool_result kept", gotRes2["content"], any("fresh-result-content"))
		eq(t, "newest tool_result id preserved", gotRes2["tool_use_id"], any("t2"))
	})

	for _, role := range []string{executor.RoleShape, executor.RoleReview} {
		t.Run("non-build role "+role+" unchanged", func(t *testing.T) {
			t.Parallel()
			got := thinking.ClearToolUses(role, items, 1)
			eq(t, "non-build items unchanged", mustJSON(t, got), before)
		})
	}
}
