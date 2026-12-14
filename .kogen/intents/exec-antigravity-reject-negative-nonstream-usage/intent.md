# Reject negative non-stream Antigravity usage

Slug: exec-antigravity-reject-negative-nonstream-usage
Model: not applicable — validation depends only on the current stdout, not on session transitions
Acceptance:
- .kogen/intents/exec-antigravity-reject-negative-nonstream-usage/acceptance.feature
- features/steps/exec-antigravity-reject-negative-nonstream-usage__steps.js
- features/steps/exec-antigravity-reject-negative-nonstream-usage__driver/main.go

In `executor/antigravity/antigravity.go`, when a schema-free `Round` receives a JSON object from a successful `agy --output-format json` invocation, reject any present negative `usage.input`, `usage.cached`, or `usage.output` count. Return an `executor.ReasonProtocol` error with detail `negative agy usage` instead of succeeding. Complete non-negative usage keeps all three reported values, `executor.UsageComplete`, and `executor.UsageHarness`.

## Decisions
- [all components] Every model call goes through kogen-executor: Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)
- Reject any present negative count even if other counts are absent or null; completeness is not a precondition for rejection. (decision: D1, round 1) (evidence: executor/antigravity/antigravity.go; executor/antigravity/submission.go; executor/antigravity/round_test.go) (source: request)
- Preserve existing usage handling when no negative count is present, including unknown usage for incomplete reports. Keep stream behavior, process errors, JSON object checks, endings, and structured results unchanged. (evidence: executor/antigravity/antigravity.go; executor/antigravity/submission.go; executor/antigravity/round_test.go) (source: request)

## Source comparison
- Addressed — Request Problem and Wanted 1: the **Reject negative input** scenario runs the exact reported stdout (from `main` at `f31da43`, command `go test -v -run TestReproNegUsageNonStream .` in `executor/antigravity/`) through the real schema-free `Round`, independently of the reported test name. The cached and output scenarios isolate each other negative field. The incomplete object scenario covers “any present” even without a complete report. All assert the typed reason `protocol` and exact detail `negative agy usage`, matching the stream diagnostic.
- Superseded — non-stream success with negative usage (reported `err=<nil> state=complete input=-1`) is replaced by rejection. Stream rejection is unchanged. (evidence: executor/antigravity/antigravity.go; executor/antigravity/submission.go)
- Addressed — Wanted 2 and 3: **Preserve complete non-negative usage** checks success, all three values (including zero), `complete`, and `harness`. Tests requires the new `executor/antigravity/nonstream_usage_test.go` with the requested rejection and acceptance cases.
- Addressed — Request Decisions and Not wanted are carried above. The acceptance stub uses no provider or sign-in, and no new provider behavior or options are in scope. No requested outcome is omitted.

## Tests
- Reject each negative usage field independently, including a negative count in incomplete usage: add cases in `executor/antigravity/nonstream_usage_test.go`; the four rejection scenarios exercise `Round` with local JSON stdout (regression)
- Preserve reported values, complete state, and harness source with non-negative counts: add the valid case in `executor/antigravity/nonstream_usage_test.go`; **Preserve complete non-negative usage** verifies the same public outcome (unit)
- Retain non-negative incomplete usage and existing stdout and ending behavior: keep `TestRoundOutput` (existing)

## Feasibility
- `go version && go test ./executor/antigravity -run '^TestRoundOutput$' && go doc github.com/KogenAI/kogen-loop/sys.Error && node --version` confirmed Go 1.27.2, Node v24.21.0, the green existing test, and the typed error fields (exit 0, 23.5 s).
- The formatted driver reproduced the reported negative input success on the unchanged tree and the configured Cucumber entry point was present (exit 0, 29.6 s). The driver starts `antigravity.New().Start(context.Background(), executor.Task{Role: executor.RoleBuild, Root: tempDir}, nil)` with an empty schema, calls `Session.Round(ctx, executor.Input{})`, and closes the session. A temporary `/bin/sh` stub emits the supplied stdout only for JSON mode; the outcome is either the typed error class, reason and detail or the three returned usage values with state and source.
- The controls use known malformed stdout rejection and known complete usage success independently of the missing negative-usage validation. With the final observer bytes, `good` accepted both (exit 0, 29.6 s) and `bad` rejected mismatched outcomes and fields (exit 1, 34.0 s). Scratch implementation overlays were generated separately for the acceptance checks (exit 0, 0.1 s).
- evidence: {"id":"nonstream-usage-observer","kind":"observer","inputs":["executor/antigravity/antigravity.go","executor/executor.go"],"observers":["features/steps/exec-antigravity-reject-negative-nonstream-usage__steps.js","features/steps/exec-antigravity-reject-negative-nonstream-usage__driver/main.go"],"checks":[{"name":"good","command":"node features/steps/exec-antigravity-reject-negative-nonstream-usage__steps.js good","exit":0,"output":""},{"name":"bad","command":"node features/steps/exec-antigravity-reject-negative-nonstream-usage__steps.js bad","exit":1,"output":"observer rejected known-bad outcomes\n"}]}
