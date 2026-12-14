# Reject invalid Antigravity Build submissions

Slug: exec-antigravity-strict-build-submission
Model: not applicable — validation of one submission adds no state or lifecycle behavior.
Acceptance:
- .kogen/intents/exec-antigravity-strict-build-submission/acceptance.feature
- features/steps/exec-antigravity-strict-build-submission__steps.js
- features/steps/exec-antigravity-strict-build-submission__driver/submission_test.go.txt

In `executor/antigravity/submission.go`, make `session.submission([]byte) (executor.RoundResult, error)` enforce the three requested Build schema constraints on the `structured_output` object of an otherwise valid successful agy submission. For `executor.RoleBuild`, only the exact top-level keys `summary` and `blocker` are allowed. A present non-null `summary` must be a JSON string. A non-null blocker must not contain duplicate decoded path strings. Return an executor error with `executor.ReasonProtocol` for each of these violations; duplicate paths have detail `invalid agy blocker`, including in the reported submission that also has an unknown key. The diagnostic detail for a key or summary violation alone is unspecified.

This replaces the successful acceptance of those invalid Build objects only. Omitted or null optional fields, string summaries (including the empty string), and valid blockers still work. Keep the existing blocker checks; preserve the valid claim's strings and path order, and the existing finish, no-call and blocker outcomes. Build still leaves `RoundResult.Structured` empty. Review and Shape still return their `structured_output` via `RoundResult.Structured` without these Build restrictions. No comments, no fallbacks, no options, nothing beyond the outcomes above. No protected implementation edit is required.

## Decisions
- For executor.RoleBuild, session.submission rejects structured_output containing any top-level key other than summary and blocker with executor.ReasonProtocol. (evidence: executor/antigravity/submission.go; executor/executor.go) (source: request)
- For executor.RoleBuild, session.submission rejects a non-null summary field whose JSON value is not a string with executor.ReasonProtocol. (evidence: executor/antigravity/submission.go; executor/executor.go) (source: request)
- For executor.RoleBuild, session.submission rejects blocker.paths containing duplicate path entries with executor.ReasonProtocol (`invalid agy blocker`). Compare decoded paths as exact strings, without path normalization. (evidence: executor/antigravity/submission.go; executor/executor.go) (source: request)
- Valid RoleBuild submissions with optional string summary and/or valid unique blocker paths continue to succeed unchanged, and RoleReview/RoleShape submissions stay unchanged. Preserve omission and explicit null for the optional fields and the existing handling of endings and result fields. (evidence: executor/antigravity/submission.go; executor/antigravity/submission_test.go; executor/executor.go) (source: request)
- Shaper choice (acceptance fixture only): `"Summary"` is an example of a disallowed top-level key, not another product field. The case checks that the exact key restriction does not become case-insensitive. (source: request)
- [all components] Every model call goes through kogen-executor: Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. Reason: kogen-doctor was built calling OpenAI's API with a key and cannot run on any host. Decided by Almir in chat on 9 Dec 2026, restated 11 Dec 2026. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)

## Source comparison
- Addressed — Request Problem and Wanted 1–3 map to the first three Decisions and the rejection rows of `acceptance.feature`, including both exact reported `structured_output` objects and independent cases that cannot pass merely by rejecting the other violation. The reported `go test -v -run TestReproAgySubmission ./executor/antigravity` on `aea43e3` observed `ending=blocker err=<nil>` and `ending=finish err=<nil>` respectively; this is historical failure evidence, not a test presumed to exist in the acceptance checkout.
- Addressed — Wanted 4 maps to the preservation Decision and the positive Build, Review and Shape rows. The three owner Decisions and Not wanted limits are carried intact. The proof uses local fixtures and does not change model access or require credentials.
- Superseded — only successful acceptance of the three invalid Build submission forms. Omitted — no requested outcome or reproducer. Conflicting — none.

## Tests
- Reject unknown Build keys independently of blocker validation: add table-driven cases to `executor/antigravity/submission_test.go` for the unknown key and reported combined defect (regression)
- Reject non-null, non-string Build summaries: add table-driven cases to `executor/antigravity/submission_test.go` for all non-string, non-null JSON types, including the reported example (regression)
- Reject repeated paths in otherwise-valid Build blockers with the exact structured diagnostic: add table-driven cases to `executor/antigravity/submission_test.go` for repeated paths, including a nonadjacent repeat of the same decoded string (regression)
- Accept the supported optional Build fields and preserve the valid result and full blocker claim: cover omission, null, strings and valid claims in the same focused submission tests (unit)
- Keep Build validation out of Review and Shape: extend the role cases of `TestSubmission` to cover passthrough of objects that a Build would reject (unit)
- Keep the existing blocker checks: retain `TestSubmissionBlankBlocker` in `executor/antigravity/submission_test.go` (existing)
- Exercise the complete submission boundary without a provider: Reject invalid Build objects and preserve valid submissions (scenario)

## Feasibility
- Go 1.27.2 and Node v24.21.0 were present (exit 0); `go test -count=1 ./executor/antigravity` passed on the unchanged tree (exit 0, 14.0 s). No external capability or provider lookup is needed for local JSON validation.
- The Cucumber table supplies the role, raw `structured_output`, and literal expected result for each fresh session. The scoped Go overlay wraps the input with `status: SUCCESS` and `conversation_id: one` and calls the real submission method. It reports either structured error fields or the observable ending, blocker and structured result. The protected steps use the configured Cucumber runner and temp directory; no live agy, model call, credentials or Git history is needed.
- The final observer accepted the known-good local fixture and rejected the independent corruptions (exit 0 and expected exit 1, 7.8 s and 7.7 s). An intermediate control-generation probe found a syntax error in a scratch-only overlay (exit 1, 0.2 s); the regenerated correct overlay formatted cleanly and every wrong patch applied against it in scratch (exit 0, 0.1 s).
- evidence: {"id":"strict-build-observer","kind":"observer","inputs":["go.mod","executor/antigravity/submission.go","executor/executor.go"],"observers":["features/steps/exec-antigravity-strict-build-submission__steps.js","features/steps/exec-antigravity-strict-build-submission__driver/submission_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/exec-antigravity-strict-build-submission__steps.js good","exit":0,"output":"observer accepted real protocol, finish, blocker and passthrough outcomes\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/exec-antigravity-strict-build-submission__steps.js bad","exit":1,"output":"observer rejected each corrupt error, ending, blocker and passthrough outcome\n"}]}
