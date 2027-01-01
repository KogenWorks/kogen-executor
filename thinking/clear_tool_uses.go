package thinking

import (
	"maps"
	"slices"

	"github.com/KogenAI/kogen-executor/executor"
)

const ClearedToolResult = "[cleared]"

func ClearToolUses(role string, items []any, keep int) []any {
	if role != executor.RoleBuild {
		return slices.Clone(items)
	}
	if keep < 0 {
		keep = 0
	}
	total := countToolResults(items)
	clearCount := total - keep
	if clearCount <= 0 {
		return slices.Clone(items)
	}
	out := make([]any, len(items))
	seen := 0
	for i, it := range items {
		out[i] = it
		m, _ := it.(map[string]any)
		am, ok := m["anthropic_message"].(map[string]any)
		if !ok || seen >= clearCount {
			continue
		}
		blocks, _ := am["content"].([]any)
		var nextBlocks []any
		changed := false
		for j, bl := range blocks {
			bm, _ := bl.(map[string]any)
			if bm["type"] != "tool_result" {
				continue
			}
			if seen < clearCount {
				if !changed {
					nextBlocks = slices.Clone(blocks)
					changed = true
				}
				nextBlock := maps.Clone(bm)
				nextBlock["content"] = ClearedToolResult
				nextBlocks[j] = nextBlock
			}
			seen++
		}
		if changed {
			item := maps.Clone(m)
			msg := maps.Clone(am)
			msg["content"] = nextBlocks
			item["anthropic_message"] = msg
			out[i] = item
		}
	}
	return out
}

func countToolResults(items []any) int {
	total := 0
	for _, it := range items {
		m, _ := it.(map[string]any)
		am, ok := m["anthropic_message"].(map[string]any)
		if !ok {
			continue
		}
		blocks, _ := am["content"].([]any)
		for _, bl := range blocks {
			if bm, _ := bl.(map[string]any); bm["type"] == "tool_result" {
				total++
			}
		}
	}
	return total
}
