# Reject null Antigravity stream results

Slug: exec-antigravity-reject-null-result
Model: not applicable — this changes terminal payload validation, not stream ordering or state transitions.
Acceptance:
- .kogen/intents/exec-antigravity-reject-null-result/acceptance.feature
- features/steps/exec-antigravity-reject-null-result__steps.js
- features/steps/exec-antigravity-reject-null-result__driver/stream_test.go.txt

In `executor/antigravity/stream.go`, `finalResult(src io.Reader, emit executor.Sink) (json.RawMessage, error)` must return a nil result and an error with `executor.ReasonProtocol` when a terminal `result` event has the JSON value `null` in its `result` field, with or without surrounding JSON whitespace. Replace the behavior that returns this payload with no error. Keep returning valid non-null result objects with no error, and keep rejecting streams with no result event, result events with no payload, duplicate result events, and events or malformed data after the result. Do not broaden payload validation or change step update handling, callers, or provider behavior. No comments, no fallbacks, no options, nothing beyond these outcomes and their tests.

## Decisions
- Reject JSON null in the terminal result payload regardless of JSON whitespace, using the existing protocol failure contract; leave non-null payload handling and stream ordering unchanged. (decision: D1, round 1) (evidence: executor/antigravity/stream.go; executor/antigravity/stream_test.go; executor/executor.go) (source: request)
- [all components] Every model call goes through kogen-executor: Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. (source: request)
- [all repositories] Commits carry his real identity and are signed by a plain git commit; no AI attribution: Every commit is authored as Almir Sarajcic (no diacritics), signed with his GitHub-enrolled GPG key, and shows Verified on GitHub. A plain git commit does the signing (commit.gpgsign set in every checkout on every host); no special flags, no amend, re-sign or rewrite workarounds. No AI or Claude attribution, ever. (source: request)

## Source comparison
- Addressed — Problem and Wanted 1: D1 and the `compact_null` and `padded_null` acceptance rows specify the protocol failure and no returned payload. The supplied `go test -v -run ^TestReproNullResult$ ./executor/antigravity` was the reported reproduction command, not an existing test dependency. The protected scenario replays the exact reported stream through `finalResult`.
- Addressed — Wanted 2: the remaining acceptance rows preserve non-null objects and the existing stream failures for missing and empty results, duplicates, and trailing events or data (evidence: executor/antigravity/stream.go; executor/antigravity/stream_test.go). An absent payload is distinct from an empty JSON object, which the parser already returns without error; downstream submission validation is unchanged (evidence: executor/antigravity/submission.go).
- Superseded — Only the successful return of a JSON null result is replaced. Omitted — no requested outcome or settled decision. Conflicting — none. The scope paragraph carries the no-comments/no-fallbacks/no-options restriction; Decisions carries all four repository rules. The implementation and regression test paths are outside the protected baseline, and the existing project configuration and checks remain in force (evidence: .kogen/project.yaml; README.md).

## Tests
- A terminal JSON null result fails with the protocol reason regardless of JSON whitespace: add compact and padded cases to `TestStream` (evidence: executor/antigravity/stream_test.go) (regression)
- Valid non-null result objects and the rejection of missing, empty, duplicate, or trailing events remain unchanged: retain `TestStream` coverage (evidence: executor/antigravity/stream_test.go) (existing)
- The decoder returns the listed object or protocol failure for actual stream input: run the terminal-result acceptance scenario (scenario)

## Feasibility
- Go 1.27.2 and Node 24.21.0 were present with the configured Cucumber runner (version probe: exit 0, under one second). The scenario uses local streams only; no Antigravity process, credentials, or model calls are needed.
- The unchanged `TestStream` passed under the Go test runner (exit 0, 2.1 s). The overlay test source was already formatted, and both JS files passed syntax checks (exit 0, 0.2 s).
- Generated `controls.json` from the baseline source and the exact scenario and step (exit 0, 0.1 s). These are scratch implementation controls, not production edits.
- The protected observer accepted the baseline-compatible rows (exit 0, 7.0 s) and rejected independently wrong object and error-reason expectations (exit 1, 4.0 s).
- evidence: {"id":"terminal-result-observer","kind":"observer","inputs":[".kogen/intents/exec-antigravity-reject-null-result/observer-control.cjs",".kogen/intents/exec-antigravity-reject-null-result/acceptance.feature"],"observers":["features/steps/exec-antigravity-reject-null-result__steps.js","features/steps/exec-antigravity-reject-null-result__driver/stream_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" .kogen/intents/exec-antigravity-reject-null-result/observer-control.cjs good","exit":0,"output":"TestAntigravityTerminalResultAcceptance observer accepted baseline result objects and protocol errors\n"},{"name":"bad","command":"\"$KOGEN_NODE\" .kogen/intents/exec-antigravity-reject-null-result/observer-control.cjs bad","exit":1,"output":"TestAntigravityTerminalResultAcceptance observer rejected a wrong object and a wrong error reason\n"}]}
