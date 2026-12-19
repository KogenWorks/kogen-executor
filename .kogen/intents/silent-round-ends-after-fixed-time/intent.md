# End silent agent rounds after a fixed time

Slug: silent-round-ends-after-fixed-time
Model: not applicable — the change adds one resettable per-round silence timer, open-tool tracking and its failure classification to the existing stream-reading loops; it introduces no new session state machine
Acceptance:
- .kogen/intents/silent-round-ends-after-fixed-time/acceptance.feature
- features/steps/silent-round-ends-after-fixed-time__steps.js
- features/steps/silent-round-ends-after-fixed-time__driver/main.go

An external agent round that produces no stream event for 30 minutes is ended by this component through shared code in package `executor`, applied to every executor in this repository that reads an agent event stream (`executor/claudecode` and `executor/antigravity`). When the silent interval expires, the agent program and every process it started are stopped, and `Round` fails with its own `executor` error reason (distinct from `deadline`) whose message states the 30-minute silent time and names the last tool call that was started and not finished, including the command or path passed to it, when there is one. Any event from the agent restarts the silent interval, so a round that keeps emitting events is never ended by this rule, however long it runs. The 30-minute interval is one fixed constant in code with no setting, flag or environment variable. The task deadline keeps working as today and keeps its own `executor/deadline` reason.

## Decisions
- End a silent agent round after a fixed 30-minute silent interval in code with no setting, flag or environment variable, and restart the count on any event from the agent so a round that keeps emitting events is never ended by this rule, however long it runs (decision: D1, round 1) (constraint: the silent timeout is fixed at 30 minutes with no setting, flag or environment variable) (constraint: any event from the agent restarts the count so a round that keeps emitting events is never ended by this rule, however long it runs) (evidence: executor/executor.go; executor/claudecode/session.go; executor/antigravity/antigravity.go) (source: request)
- Implement the silent-round watch once in shared package executor and wire it into every executor in this repository that reads an agent event stream (executor/claudecode and executor/antigravity), stopping the agent program and every process it started on expiry (decision: D2, round 1) (constraint: shared silence-watching code in package executor is used by both executor/claudecode and executor/antigravity rather than duplicated per executor) (constraint: when the silent interval expires, the agent program and every process it started are stopped before Round returns) (evidence: executor/executor.go; executor/claudecode/session.go; executor/claudecode/stream.go; executor/claudecode/descendants.go; executor/antigravity/antigravity.go; executor/antigravity/stream.go) (source: request)
- Fail a silent round with its own executor error reason (distinct from deadline) whose detail states the 30-minute silent time and names the last tool call that was started and not finished, including the command or path passed to it, when there is one (decision: D3, round 1) (constraint: the failure reason is a distinct executor reason, not deadline, interrupted, failed or protocol) (constraint: the failure message states the silent time and names the last tool call that was started and not finished, including the command or path passed to it, when there is one) (evidence: executor/executor.go; executor/claudecode/stream.go; executor/claudecode/arguments.go; executor/antigravity/stream.go) (source: request)
- Keep task deadline behavior and its executor/deadline reason unchanged for every executor (decision: D4, round 1) (constraint: a round whose task deadline passes while it is still emitting events fails with executor/deadline as today) (constraint: deadline classification takes precedence when the round context deadline has expired) (evidence: executor/executor.go; executor/claudecode/claudecode.go; executor/claudecode/session.go; executor/antigravity/antigravity.go; executor/conformance/scripts/deadline.json) (source: request)
- Provide a context-scoped executor.Clock interface and executor.WithClock helper so tests using the existing agent stand-ins control the silence timer deterministically without waiting real minutes (decision: D5, round 1) (constraint: no test waits real minutes) (constraint: no setting, flag, environment variable or package-level mutable state is added for the test clock) (evidence: executor/executor.go; executor/claudecode/fake_test.go; executor/claudecode/runtime.go; executor/antigravity/conformance_test.go) (assumption: scratch verification in an external copy of the repository showed all five acceptance modes passing in ~1.5 s using executor.WithClock and executor.Clock) (source: request)

## Source comparison
- Addressed: silent round ends after fixed 30 minutes with no setting, flag or environment variable, stopping stand-in and child processes with a reason distinct from deadline (D1, D2, D3; scenario "A silent round is ended").
- Addressed: failure message states the silent time and names the last open tool call including the command or path passed to it, ignoring earlier finished tool calls (D3; scenario "The failure says what it was waiting on").
- Addressed: any event restarts the silent count so a busy round emitting events at shorter intervals completes even past 30 minutes total (D1; scenario "A busy round is left alone").
- Addressed: shared silence-watch code covers every stream-reading executor in this repository (`executor/claudecode` and `executor/antigravity`) (D2; scenario "Every executor is covered").
- Addressed: task deadline keeps working as today with `executor/deadline` when events continue arriving (D4; scenario "The deadline behaves as before").
- Addressed: tests use the agent stand-ins and a test-controlled clock without waiting real minutes (D5).

## Proof size
`features/steps/silent-round-ends-after-fixed-time__driver/main.go` is justified because no existing step file or conformance script can attach a test-controlled clock to both `executor/claudecode` and `executor/antigravity` and synchronize stand-in event streams with deterministic fake-clock advances to verify the 30-minute silent timeout without waiting real minutes.

## Tests
- Shared silence watch resets on every event, expires after 30 minutes and reports the last open tool call and its command or path (or no tool when none is open): add table-driven tests in executor/silence_test.go (unit)
- Claude Code silent round stops the stand-in and its child processes with the silent reason and open tool detail, while busy rounds complete past 30 minutes and task deadlines keep executor/deadline: add fake-claude tests in executor/claudecode/ (integration)
- Antigravity stream round stops the stand-in and its child processes with the same silent reason and open tool detail, while busy rounds complete past 30 minutes and task deadlines keep executor/deadline: add fake-agy tests in executor/antigravity/ (integration)
- All five acceptance scenarios hold end to end across both executors on a test-controlled clock: acceptance.feature via silent-round-ends-after-fixed-time__driver (scenario)
- Existing conformance deadline, interrupt and stream behaviors stay unchanged: keep executor/conformance and existing package tests (existing)

## Feasibility
- none
