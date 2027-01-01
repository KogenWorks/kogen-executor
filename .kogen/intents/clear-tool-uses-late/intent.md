# Clear old tool results in build sessions

Slug: clear-tool-uses-late
Model: not applicable — ClearToolUses is a pure non-mutating transformation over a slice of provider-owned conversation items with no persistent state or multi-step protocol
Acceptance:
- .kogen/intents/clear-tool-uses-late/acceptance.feature
- features/steps/clear-tool-uses-late__steps.js

In `kogen-executor`, add late clearing of old tool results (`clear_tool_uses`) for build sessions, replacing held item `6471c733` with a self-contained specification.

For build sessions (`executor.RoleBuild`), stale `tool_result` outputs in provider-owned `anthropic_message` items are pruned in order of appearance so that only the most recent results retain their full content, reducing context size across rounds. Matching `tool_use` and `tool_result` blocks and their `tool_use_id` values remain in place so provider API pairing invariants hold. Non-build sessions (including `shape` and `review`) return items unchanged, preserving existing executor contracts. Input items, message maps, content slices, and block maps are never mutated. Plain non-`anthropic_message` items and non-`tool_result` blocks (`text`, `tool_use`) remain unchanged.

No existing `executor`, `claudecode`, `antigravity`, `agent`, `core`, or `contract` behavior is changed or removed.

## Decisions
- Place `clear_tool_uses` in package `thinking` alongside `thinking.Strip` because `thinking` is the repository package that transforms kept provider-owned `anthropic_message` items without mutating input (evidence: thinking/thinking.go; thinking/thinking_test.go; contract/thinking_test.go) (source: request)
- Name the new pruning helper `thinking.ClearToolUses` and its placeholder constant `thinking.ClearedToolResult` as the Shaper choice for the new code (assumption: exported names `thinking.ClearToolUses` and `thinking.ClearedToolResult` with a compact placeholder string are acceptable) (source: request)
- Gate pruning on `role == executor.RoleBuild` so only build sessions clear stale tool results and existing contracts for non-build sessions (`shape`, `review`, and others) remain unchanged (evidence: executor/executor.go) (source: request)
- Preserve `tool_use` and `tool_result` pairing invariants required by the provider API by keeping both blocks and their `tool_use_id` fields in place and replacing only stale `tool_result` content with the cleared placeholder (source: request)
- Do not mutate the input slice or any nested maps or slices when clearing, matching `thinking.Strip` (evidence: thinking/thinking.go) (source: request)
- Leave external CLI adapters `executor/claudecode` and `executor/antigravity` unchanged because they run external subprocesses and do not hold provider `tool_use`/`tool_result` arrays across rounds (evidence: executor/claudecode/args.go; executor/claudecode/session.go; executor/antigravity/antigravity.go) (source: request)

## Source comparison
- `kogen-executor`: addressed as the target repository and Go module.
- `clear_tool_uses`: addressed by the new late tool-result clearing helper in package `thinking`.
- `6471c733`: replaced by this self-contained specification, acceptance scenarios, and tests.
- Only apply to build sessions; preserve existing executor contracts for non-build sessions: addressed by skipping pruning whenever `role != executor.RoleBuild` and by the non-build scenario.
- Preserve tool-use / tool-result pairing invariants required by the provider API: addressed by keeping every `tool_use` and `tool_result` block and `tool_use_id` intact while replacing only stale `tool_result` content.
- All unit and contract tests in `kogen-executor` pass: addressed by adding unit tests in `thinking/clear_tool_uses_test.go` and contract tests in `contract/clear_tool_uses_test.go` without altering existing contract tests.

## Tests
- Build sessions prune stale tool_result contents while keeping the most recent results: TestClearToolUsesPrunesStaleBuildResults in thinking/clear_tool_uses_test.go (unit)
- Tool-use and tool-result pairing invariants and non-mutation are preserved: TestClearToolUsesPreservesPairingAndInput in thinking/clear_tool_uses_test.go (unit)
- Non-build sessions leave tool_result contents unchanged: TestClearToolUsesSkipsNonBuildRoles in thinking/clear_tool_uses_test.go (unit)
- Plain items and non-tool_result blocks remain untouched: TestClearToolUsesPreservesOtherBlocks in thinking/clear_tool_uses_test.go (unit)
- Consumer contract for thinking.ClearToolUses is pinned alongside thinking.Strip: TestClearToolUses in contract/clear_tool_uses_test.go (integration)
- Existing executor and thinking contracts remain unchanged: TestThinkingStrip in contract/thinking_test.go and contract package tests (existing)

## Proof size
- No persistent Go driver file is committed under `features/steps/` because `go build ./...` compiles all Go files in the checkout; instead `features/steps/clear-tool-uses-late__steps.js` writes and compiles a temporary Go probe in `os.tmpdir()` against the repository's `thinking` package and executes the built binary.

## Feasibility
- none
