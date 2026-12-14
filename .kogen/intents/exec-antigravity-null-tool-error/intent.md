# Preserve Antigravity Read evidence for null errors

Slug: exec-antigravity-null-tool-error
Model: not applicable — the change classifies one field on each tool update without changing stream state transitions.
Acceptance:
- .kogen/intents/exec-antigravity-null-tool-error/acceptance.feature
- features/steps/exec-antigravity-null-tool-error__steps.js
- features/steps/exec-antigravity-null-tool-error__driver/stream_test.go.txt

In `executor/antigravity/stream.go`, `finalResult(src io.Reader, emit executor.Sink) (json.RawMessage, error)` emits the existing `executor_tool` `Read` event for a qualifying completed `read_file` `step_update` when `tool_info.error` is omitted or JSON `null`. Any non-null JSON value in `tool_info.error` suppresses the event. Preserve all other eligibility checks: a non-nil sink, event `step_update`, step type `tool`, state `DONE`, tool name `read_file`, matching `tool_info.name`, and nonempty `tool_info.parameters.Path`. Preserve the existing sink payload: `event`, `executor`, `name`, `arguments.file_path` from `Path`, `denied: false`, and `result_error: false`. Stream decoding and terminal `result` handling do not change. No comments, no fallbacks, no options, nothing beyond these outcomes and their tests.

## Decisions
- Treat omitted and JSON null tool_info.error as equivalent only for Read evidence; any non-null JSON value suppresses the Read event and all other event eligibility and payload rules remain unchanged. (decision: D1, round 1) (evidence: executor/antigravity/stream.go; executor/antigravity/stream_test.go) (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)

## Source comparison
- Addressed — Wanted 1 and 2: D1 and all three scenarios distinguish omitted, explicit `null`, and non-null `tool_info.error` on a completed `read_file` step. The negative stream includes the requested string and object counterexamples and the other non-null JSON types. Both success cases assert the existing event payload.
- Addressed — Wanted 3: Tests requires Go unit coverage for `"error": null` emission and non-null suppression in `executor/antigravity`, independent of the protected scenario driver. The request's `go test -v -run TestReproNullError ./executor/antigravity` and `expected 1 Read event with error:null, got 0` are historical evidence on `main` (`dbc9a85`), not a checked-in test dependency. The null scenario replays the reported wire condition through `finalResult`.
- Superseded — Only the omission-only error predicate in `executor/antigravity/stream.go` is replaced. Omitted — no requested behavior or settled non-secret literal. Conflicting — none. The two repository decisions and the request's no-comments/no-fallbacks/no-options scope remain in force.

## Tests
- A completed read with JSON null error emits the successful Read event: extend TestStreamReadEvidence in executor/antigravity/stream_test.go with an independent explicit-null case (regression)
- A completed read with a non-null error emits no Read event: extend TestStreamReadEvidence with independent non-null cases including string and object (unit)
- Omitted error still emits Read evidence and nonqualifying steps are not reported: preserve the relevant cases in TestStreamReadEvidence (existing)
- Literal event payload or absence for omitted, null, and non-null errors: run the feature against the actual finalResult stream decoder and sink (scenario)

## Feasibility
- Go 1.27.2 and the configured Node/Cucumber runner are installed; the unchanged TestStreamReadEvidence passed (exit 0, 27.6 s). No Antigravity binary, model call, credentials or provider connection is needed.
- Initial overlay probes found that `go test` did not pass stdin to the named test and the Cucumber summary orders passed before failed steps. The driver now receives the fixture through test-only `AGY_NULL_TOOL_ERROR_STREAM`. The final Go observer was formatted (exit 0, 0.1 s).
- The final observer accepted the omitted-error event (exit 0, 21.0 s) and rejected the same actual event against a wrong expected path at the sink comparison (exit 1, 26.2 s). The protected package is exercised with local fixtures; `controls.json` contains separate scratch implementation controls.
- evidence: {"id":"read-event-observer","kind":"observer","inputs":[".kogen/intents/exec-antigravity-null-tool-error/observer-control.cjs",".kogen/intents/exec-antigravity-null-tool-error/acceptance.feature"],"observers":["features/steps/exec-antigravity-null-tool-error__steps.js","features/steps/exec-antigravity-null-tool-error__driver/stream_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" .kogen/intents/exec-antigravity-null-tool-error/observer-control.cjs good","exit":0,"output":"observer accepted the actual Read event\n"},{"name":"bad","command":"\"$KOGEN_NODE\" .kogen/intents/exec-antigravity-null-tool-error/observer-control.cjs bad","exit":1,"output":"observer rejected an incorrect Read event path\n"}]}
