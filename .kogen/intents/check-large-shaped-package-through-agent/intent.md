# Raise Antigravity prompt limit and report sizes

Slug: check-large-shaped-package-through-agent
Model: not applicable — this change documents and raises a stateless byte cap after establishing what it protects, and enriches one pre-flight error message without introducing state transitions
Acceptance:
- .kogen/intents/check-large-shaped-package-through-agent/acceptance.feature
- features/steps/check-large-shaped-package-through-agent__steps.js
- features/steps/check-large-shaped-package-through-agent__driver/main.go

First establish what the 131072-byte `promptLimit` in `executor/antigravity/stream.go` protects (a real limit of `agy`'s input, or only the largest size that was tested) and record the answer in a comment directly next to `promptLimit`'s definition; do not raise `promptLimit` without that evidence. Once established that `agy` accepts stream-json prompts up to Kogen's 524288-byte review ceiling (`tools.InputBudgetBytes`) plus framing, raise `promptLimit` to a size proven by a test at that size so shaped packages of 200000 bytes and up to Kogen's 524288-byte review ceiling complete through `executor/antigravity`. When a stream-json prompt still exceeds `promptLimit`, fail before starting `agy` with an `executor/protocol` error naming the role, session ID, actual prompt byte count and maximum byte count, and return no partial `RoundResult`. Preserve existing behavior for prompts under the old 131072-byte cap and update `TestPromptLimit` in `executor/antigravity/stream_test.go` to the new behavior.

## Decisions
- First establish what the 131072-byte cap in executor/antigravity/stream.go protects (a real limit of the agent's input, or only the largest size that was tested) and record the answer next to promptLimit's definition; do not raise promptLimit without that evidence, and once established that agy accepts prompts up to Kogen's 524288-byte review ceiling plus framing, raise promptLimit to a size proven by a test at that size (decision: D4, round 1) (constraint: do not raise promptLimit without evidence establishing what the 131072-byte cap protects) (constraint: a comment explaining what promptLimit protects must be placed directly next to its definition in executor/antigravity/stream.go) (constraint: once established, promptLimit must cover Kogen's 524288-byte review ceiling plus framing and be proven by a test at that size) (evidence: executor/antigravity/stream.go; executor/antigravity/antigravity.go; executor/antigravity/stream_test.go) (revises: D1 because the request forbids raising promptLimit without evidence establishing whether the 131072-byte cap protects a real limit of the agent's input) (source: request)
- Fail stream prompts exceeding promptLimit before starting agy with an executor/protocol error naming the role, session ID, actual prompt byte count and maximum byte count (constraint: no agy subprocess may be started when a prompt exceeds promptLimit) (constraint: no partial RoundResult may be returned when promptLimit is exceeded) (evidence: executor/antigravity/antigravity.go; executor/executor.go) (source: request)
- Preserve existing behavior for prompts under the old 131072-byte cap and keep this Intent scoped to kogen-executor without changing kogen-shaping callers (decision: D3, round 1) (constraint: prompts under the old 131072-byte cap must preserve existing stream-json framing, usage reporting and structured output behavior) (constraint: the non-stream invocation branch in executor/antigravity/antigravity.go stays unchanged) (evidence: executor/antigravity/antigravity.go; executor/antigravity/stream.go) (assumption: kogen-shaping is outside this repository; once the executor accepts prompts up to 16 MiB, single-prompt decisionCheck and literalCheck over packages up to Kogen's 524288-byte review ceiling succeed without splitting) (source: request)
- Fail stream prompts exceeding promptLimit before starting agy with an executor/protocol error naming the role, session ID, actual prompt byte count and maximum byte count (decision: D2, round 1) (constraint: no agy subprocess may be started when a stream prompt exceeds promptLimit) (constraint: no partial RoundResult may be returned when promptLimit is exceeded) (evidence: executor/antigravity/antigravity.go; executor/executor.go) (source: request)

## Source comparison
- Addressed: first establish what the 131072-byte `promptLimit` in `executor/antigravity/stream.go` protects and record the answer next to its definition without raising it absent that evidence (D4, Acceptance scenario 4).
- Addressed: allow shaped packages up to Kogen's 524288-byte review ceiling (`tools.InputBudgetBytes`) and the 200000-byte acceptance fixture to complete through `executor/antigravity` with a fake agent, proven by a test at that size (D4, Acceptance scenario 1).
- Addressed: fail prompts above the supported maximum before model work with one error naming role, session, actual size and maximum, with no partial result treated as a pass (D2, Acceptance scenario 2).
- Addressed: preserve behavior for packages under the old 131072-byte cap (D3, Acceptance scenario 3).
- Addressed: update `executor/antigravity/stream_test.go` (`TestPromptLimit`) to the new behavior (Tests, Acceptance scenario 4).
- Outside this repository: `kogen-shaping` (`shape/decision.go` `decisionCheck`, `shape/literal.go` `literalCheck`) is not in this checkout; once evidence establishes `promptLimit` can cover Kogen's 524288-byte review ceiling plus framing, those callers can check packages up to that ceiling without splitting (D4, D3).

## Tests
- Stream prompts above the old cap up to Kogen's review ceiling are delivered intact over stdin and return their structured result: add a fake-agent test in executor/antigravity/stream_test.go (integration)
- Prompts exceeding promptLimit fail before starting agy with executor/protocol naming role, session, prompt size and maximum and no partial result: update TestPromptLimit in executor/antigravity/stream_test.go (unit)
- Prompts under the old cap preserve existing stream-json framing, usage reporting and structured output: keep TestLongPromptAndFailedUsage in executor/antigravity/stream_test.go (existing)
- The reason for promptLimit is documented next to its definition and TestPromptLimit passes: verify in acceptance scenario and TestPromptLimit in executor/antigravity/stream_test.go (scenario)

## Feasibility
- none
