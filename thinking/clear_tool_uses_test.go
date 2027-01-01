package thinking

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

func sampleToolPairs(count int) ([]any, []string) {
	items := make([]any, 0, count*2)
	ids := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		id := fmt.Sprintf("call_%d", i)
		ids = append(ids, id)
		items = append(items,
			map[string]any{
				"type":    "message",
				"role":    "assistant",
				"content": fmt.Sprintf("use-%d", i),
				"anthropic_message": map[string]any{
					"role": "assistant",
					"content": []any{
						map[string]any{"type": "tool_use", "id": id, "name": "read_file", "input": map[string]any{"path": fmt.Sprintf("file_%d.go", i)}},
					},
				},
			},
			map[string]any{
				"type":    "message",
				"role":    "user",
				"content": fmt.Sprintf("res-%d", i),
				"anthropic_message": map[string]any{
					"role": "user",
					"content": []any{
						map[string]any{"type": "tool_result", "tool_use_id": id, "content": fmt.Sprintf("output-%d-%s", i, strings.Repeat("x", 40)), "is_error": false},
					},
				},
			},
		)
	}
	return items, ids
}

func blocksOfType(items []any, blockType string) []map[string]any {
	var found []map[string]any
	for _, it := range items {
		m, _ := it.(map[string]any)
		am, ok := m["anthropic_message"].(map[string]any)
		if !ok {
			continue
		}
		blocks, _ := am["content"].([]any)
		for _, bl := range blocks {
			if bm, ok := bl.(map[string]any); ok && bm["type"] == blockType {
				found = append(found, bm)
			}
		}
	}
	return found
}

func TestClearToolUsesPrunesStaleBuildResults(t *testing.T) {
	cases := []struct {
		name         string
		pairs        int
		keep         int
		clearedCount int
	}{
		{name: "five pairs keep two", pairs: 5, keep: 2, clearedCount: 3},
		{name: "two pairs keep two", pairs: 2, keep: 2, clearedCount: 0},
		{name: "two pairs keep five", pairs: 2, keep: 5, clearedCount: 0},
		{name: "three pairs keep zero", pairs: 3, keep: 0, clearedCount: 3},
		{name: "three pairs negative keep", pairs: 3, keep: -1, clearedCount: 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			items, _ := sampleToolPairs(tc.pairs)
			got := ClearToolUses(executor.RoleBuild, items, tc.keep)
			results := blocksOfType(got, "tool_result")
			if len(results) != tc.pairs {
				t.Fatalf("got %d tool_result blocks, want %d", len(results), tc.pairs)
			}
			for i := 0; i < tc.pairs; i++ {
				want := fmt.Sprintf("output-%d-%s", i+1, strings.Repeat("x", 40))
				if i < tc.clearedCount {
					want = ClearedToolResult
				}
				if gotContent := results[i]["content"]; gotContent != want {
					t.Errorf("tool_result %d content: got %q, want %q", i, gotContent, want)
				}
			}
		})
	}
}

func TestClearToolUsesPreservesPairingAndInput(t *testing.T) {
	items, ids := sampleToolPairs(5)
	before := js(items)

	got := ClearToolUses(executor.RoleBuild, items, 2)
	if after := js(items); after != before {
		t.Fatalf("input mutated: got %s, want %s", after, before)
	}
	uses := blocksOfType(got, "tool_use")
	results := blocksOfType(got, "tool_result")
	if len(uses) != len(ids) || len(results) != len(ids) {
		t.Fatalf("got %d tool_use and %d tool_result blocks, want %d each", len(uses), len(results), len(ids))
	}
	for i, id := range ids {
		if gotID := uses[i]["id"]; gotID != id {
			t.Errorf("tool_use %d id: got %v, want %q", i, gotID, id)
		}
		if gotID := results[i]["tool_use_id"]; gotID != id {
			t.Errorf("tool_result %d tool_use_id: got %v, want %q", i, gotID, id)
		}
		if gotErr := results[i]["is_error"]; gotErr != false {
			t.Errorf("tool_result %d is_error: got %v, want false", i, gotErr)
		}
	}
}

func TestClearToolUsesSkipsNonBuildRoles(t *testing.T) {
	roles := []struct {
		name string
		role string
	}{
		{name: "shape", role: executor.RoleShape},
		{name: "review", role: executor.RoleReview},
		{name: "empty", role: ""},
		{name: "other", role: "other"},
	}
	for _, tc := range roles {
		t.Run(tc.name, func(t *testing.T) {
			items, _ := sampleToolPairs(5)
			before := js(items)
			got := ClearToolUses(tc.role, items, 2)
			if after := js(got); after != before {
				t.Errorf("role %q changed items: got %s, want %s", tc.role, after, before)
			}
			if after := js(items); after != before {
				t.Errorf("role %q mutated input: got %s, want %s", tc.role, after, before)
			}
		})
	}
}

func TestClearToolUsesPreservesOtherBlocks(t *testing.T) {
	plain := map[string]any{"role": "user", "content": "plain-user-item"}
	firstText := map[string]any{"type": "text", "text": "first-note"}
	followUpText := map[string]any{"type": "text", "text": "follow-up-note"}
	use1 := map[string]any{"type": "tool_use", "id": "m1", "name": "read_file", "input": map[string]any{"path": "one.go"}}
	use2 := map[string]any{"type": "tool_use", "id": "m2", "name": "read_file", "input": map[string]any{"path": "two.go"}}
	oldContent := "old-output-" + strings.Repeat("y", 40)
	newContent := "new-output-" + strings.Repeat("z", 40)
	items := []any{
		plain,
		map[string]any{
			"type":    "message",
			"role":    "assistant",
			"content": "a1",
			"anthropic_message": map[string]any{
				"role":    "assistant",
				"content": []any{firstText, use1},
			},
		},
		map[string]any{
			"type":    "message",
			"role":    "user",
			"content": "u1",
			"anthropic_message": map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{"type": "tool_result", "tool_use_id": "m1", "content": oldContent},
					followUpText,
				},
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
				"role": "user",
				"content": []any{
					map[string]any{"type": "tool_result", "tool_use_id": "m2", "content": newContent},
				},
			},
		},
	}
	before := js(items)

	got := ClearToolUses(executor.RoleBuild, items, 1)
	if after := js(items); after != before {
		t.Fatalf("input mutated: got %s, want %s", after, before)
	}
	if !reflect.DeepEqual(got[0], plain) {
		t.Errorf("plain item: got %v, want %v", got[0], plain)
	}
	texts := blocksOfType(got, "text")
	wantTexts := []map[string]any{firstText, followUpText}
	if !reflect.DeepEqual(texts, wantTexts) {
		t.Errorf("text blocks: got %v, want %v", texts, wantTexts)
	}
	results := blocksOfType(got, "tool_result")
	if len(results) != 2 {
		t.Fatalf("got %d tool_result blocks, want 2", len(results))
	}
	if gotContent := results[0]["content"]; gotContent != ClearedToolResult {
		t.Errorf("oldest tool_result content: got %q, want %q", gotContent, ClearedToolResult)
	}
	if gotContent := results[1]["content"]; gotContent != newContent {
		t.Errorf("newest tool_result content: got %q, want %q", gotContent, newContent)
	}
}
