# Preserve Antigravity state on failed exit

Slug: exec-agy-failed-exit-state
Model: .kogen/intents/exec-agy-failed-exit-state/model.qnt invariants=FailedExitPreservesState,CheckpointRequiresSuccess,SuccessCommits,FailureStillReports seed=1 samples=100 steps=8
Acceptance:
- .kogen/intents/exec-agy-failed-exit-state/acceptance.feature
- features/steps/exec-agy-failed-exit-state__steps.js
- features/steps/exec-agy-failed-exit-state__driver/driver_test.go.txt

In `executor/antigravity/antigravity.go`, a streamed `Round(ctx, executor.Input)` with a valid `result` event followed by a non-zero `agy` exit (`waitErr != nil`) must report failure without accepting the submission or advancing the session. `s.conversation` and every field of `s.totals` keep their pre-round values. This replaces accepting the result into session state before returning the process error. `QuestionCheckpoint() (json.RawMessage, error)` after a first failed exit returns no checkpoint and an `executor/protocol` error. A failure still returns the parsed round usage and session handle and emits `executor_round_failed` with that usage, role, executor and session ID. It returns the existing `executor/failed` error for the non-zero exit.

The process exit wins over `SUCCESS` in the result for committing state, not for reporting usage. In a new session the failed round reports the parsed counters; in an established session it reports the delta against the last successful cumulative counters. Successful rounds still establish and advance the baseline and make valid Shape checkpoints possible. No change to other failure paths, non-stream execution, public interfaces or checkpoint format. No comments, no fallbacks, no options, nothing beyond these outcomes.

## Decisions
- When agy exits non-zero in stream mode after a valid result event, Round does not mutate s.conversation or s.totals; QuestionCheckpoint() after a first such round fails without returning checkpoint data. (decision: D1, round 1) (evidence: executor/antigravity/antigravity.go; executor/antigravity/submission.go; executor/antigravity/question.go) (source: request)
- The failed round still returns the round's parsed usage and emits executor_round_failed as before, retaining the existing delta behavior when a successful baseline already exists. (decision: D2, round 1) (evidence: executor/antigravity/antigravity.go; executor/antigravity/submission.go) (source: request)
- Extend the existing in-package Go regression for a non-zero exit after a valid result, keep the successful checkpoint and continuation coverage, and require go test ./... to pass without changing the configured checks. (decision: D3, round 1) (evidence: executor/antigravity/round_test.go; executor/antigravity/question_test.go; .kogen/project.yaml) (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)
- [all components] Every model call goes through kogen-executor: Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. Reason: kogen-doctor was built calling OpenAI's API with a key and cannot run on any host. Decided by Almir in chat on 9 Dec 2026, restated 11 Dec 2026. (source: request)

## Source comparison
- Addressed — The request's reproduction on `main` (`a99a354`) with `go test -v -run TestReproNonZeroExitMutatesConversation ./executor/antigravity` is historical evidence, not an assumed checked-in test. The first acceptance scenario replays the supplied `SUCCESS` result, exit `1`, and `conv-failed-exit` and rejects the observed leak on the Shape checkout.
- Addressed — Wanted 1–2: D1 and both scenarios cover state preservation before and after an accepted round; the first scenario distinguishes actual checkpoint refusal from merely returning a round error. The model captures when a baseline and checkpoint can be established.
- Addressed — Wanted 3: D2 and both scenarios assert literal round usage and the matching `executor_round_failed` event. The later scenario distinguishes cumulative totals from the round's delta.
- Addressed — Wanted 4: D3 and Tests name the Go regression to extend and the existing full Go test gate. Acceptance uses its own pre-existing-at-Build driver, not the proposed regression test.
- Superseded — Only the failed exit's ability to commit a conversation and cumulative counters is removed. Omitted — no requested behavior or settled non-secret reproducing literal. Conflicting — none. The request's owner decisions and no-comments/no-fallbacks/no-options scope remain in force.

## Tests
- First failed exit leaves both state fields at their initial values and refuses QuestionCheckpoint without payload: extend TestNonzeroExitRejectsValidOutput in executor/antigravity/round_test.go (regression)
- Later failed exit preserves the previously committed conversation and all cumulative counters: cover the established session in TestNonzeroExitRejectsValidOutput (regression)
- Failed exits preserve the parsed usage and failure event for both a first and a later round: assert returned usage and sink output in TestNonzeroExitRejectsValidOutput (regression)
- A zero-exit result still establishes a checkpoint and a resumed round keeps its usage semantics: TestResumeShapeQuestion in executor/antigravity/question_test.go (existing)
- The requested behavior is exercised through New().Start, Round and QuestionCheckpoint with a local fake agy: A first failed exit cannot create a checkpoint; A later failed exit preserves the last successful baseline (scenario)
- The package regressions and existing repository tests all pass: go test ./... via the configured go-test check (existing)

## Feasibility
- The local runtime has Go 1.27.2 and the configured Node/Cucumber runner. The driver uses the documented module toolchain, `/bin/sh`, `/bin/cat`, and a temporary executable on `PATH`; it does not sign in, call a provider, or use an installed `agy`. The baseline Antigravity package passed (probe: exit 0, 8.8 s); the existing TestNonzeroExitRejectsValidOutput passed while observing only the round error (probe: exit 0, 3.8 s). The unchanged full `go test ./...` passed (probe: exit 0, 192.2 s).
- The focused first-round Cucumber probe reached the intended failure assertion: `conversation: got "conv-failed-exit", want ""` (probe: exit 1, 4.4 s). `gofmt` reported no difference in the Go driver. The final model typechecked and passed all four conjoined invariants for 100 TypeScript traces at 8 steps with seed 1 (probe: exit 0, 6.9 s). It abstracts only valid results, monotone usage and exit outcomes; the feature exercises actual counters and event fields.
- The generated controls are scratch-only fixtures. The final observer bytes reach all first-round assertions on a good control and reject a missing event on a bad control after the state, checkpoint and usage assertions pass (probes: good exit 0, 7.4 s; bad exit 1, 4.8 s).
- evidence: {"id":"failed-exit-observer","kind":"observer","inputs":[".kogen/intents/exec-agy-failed-exit-state/observer-control.cjs",".kogen/intents/exec-agy-failed-exit-state/controls.json",".kogen/intents/exec-agy-failed-exit-state/acceptance.feature"],"observers":["features/steps/exec-agy-failed-exit-state__steps.js","features/steps/exec-agy-failed-exit-state__driver/driver_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" .kogen/intents/exec-agy-failed-exit-state/observer-control.cjs good","exit":0,"output":"first failed round: observer accepted retained state, rejected checkpoint, usage and event\n"},{"name":"bad","command":"\"$KOGEN_NODE\" .kogen/intents/exec-agy-failed-exit-state/observer-control.cjs bad","exit":1,"output":"first failed round: observer rejected missing failure event after checking usage\n"}]}
