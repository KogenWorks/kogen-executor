# Check both pretool paths

Slug: exec-hook-check-notebook-path-with-file-path
Model: not applicable — each pretool decision and its log record depend on one payload and a fixed checkout policy, not on a sequence of calls
Acceptance:
- .kogen/intents/exec-hook-check-notebook-path-with-file-path/acceptance.feature
- features/steps/exec-hook-check-notebook-path-with-file-path__steps.js
- features/steps/exec-hook-check-notebook-path-with-file-path__driver/main.go

Fix `claudecode.RunHook(args []string, stdin io.Reader, stdout, stderr io.Writer) int` in `executor/claudecode/hook.go`. For `pretool --policy FILE`, replace the first-path-only decision when `tool_input` supplies both non-empty string fields `file_path` and `notebook_path`: allow the call only if both paths pass the existing policy. Either path can veto the call. Keep the existing path resolution and authorization rules; a deny sentinel names the resolved path that caused the denial. Preserve behavior for single-path or no-path calls, posttool, and hook errors. Leave adapter target observation unchanged. (evidence: executor/claudecode/hook.go; executor/claudecode/stream.go)

For a policy denial, exit `0` with empty stderr and one JSON response on stdout, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"Kogen: <policy reason>"}}`. For an allowed call, exit `0` with empty stdout and stderr. Append one JSONL pretool sentinel to the policy's `log` per call, before responding, with `decision` equal to `deny` or `allow` and the existing correlation fields. On denial `path` is the resolved absolute path of the denied target. (evidence: executor/claudecode/hook.go)

## Decisions
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)
- [kogen] No hard limits on time, size or tries: No hard limits on time, size or tries anywhere in Kogen; only soft targets. Reason: a limit that suits a small repository blocks a large one. Decided by Almir in chat on 10 Dec 2026. (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)
- For dual-path calls keep `file_path` precedence for the reported denial if both paths are denied and keep the existing allow sentinel path otherwise; do not add a second record. (evidence: executor/claudecode/hook.go) (source: request)

## Source comparison
- Addressed: Wanted 1 maps to “Deny a protected notebook alongside an allowed file”. The scenario submits the exact supplied `NotebookEdit` JSON from `TestReproNotebookBypass` at `c15fade`. It checks exit `0`, the PreToolUse deny JSON and a `deny` sentinel naming the resolved notebook path. Superseded: the reported silent allow and the first-path-only policy decision at `executor/claudecode/hook.go:122-129`.
- Addressed: Wanted 2 maps to the outside-checkout and `.git` scenarios; each checks the same deny protocol and sentinel for its denied notebook target. The policy reasons come from `executor/claudecode/hook.go`. (evidence: executor/claudecode/hook.go)
- Addressed: Wanted 3 maps to “Deny a protected file alongside an allowed notebook”; a safe notebook cannot override a protected file. Wanted 4 maps to “Allow two permitted checkout paths”; mere presence of both fields is not a reason to deny. Both scenarios assert the recorded decision.
- Addressed: all three supplied decisions and the no-comments/no-fallbacks/no-options boundary appear in Decisions. The README's existing verification and the testing rules' regression coverage still apply. No requested outcome or literal is omitted or conflicting, and no required implementation file is protected.

## Tests
- A protected notebook target vetoes an otherwise allowed file target and is named in the deny sentinel: retain the exact reported payload in acceptance and add a dual-path `RunHook` regression case to the hook package tests (regression)
- Notebook targets outside the checkout or under `.git` veto an otherwise allowed file target: cover both notebook boundaries in the dual-path hook regression table and their acceptance scenarios (regression)
- A protected file target cannot be overridden by an allowed notebook target: cover the reverse field placement in the dual-path hook regression table and its acceptance scenario (regression)
- Two permitted paths result in a silent allow with an allow record: cover the allowed pair in the dual-path hook regression table and its acceptance scenario (regression)
- Ordinary single-path decisions and fail-closed no-path behavior are unchanged: `TestPreToolDecisions` in `executor/claudecode/hook_test.go` (evidence: executor/claudecode/hook_test.go) (existing)

## Feasibility
- Go 1.27.2, Node 24.21.0 and Cucumber 13.3.0 are available; the Go driver is gofmt-clean. The first offline Go test could not resolve uncached module dependencies; the normal Go test with dependencies provisioned passed `TestPreToolDecisions`. The hook fixture calls no Claude process, model, or network service. Application evidence comes from the real `RunHook` entry point, not from the Go compiler's status.
- The scratch implementation patches apply cleanly and use gofmt-clean Go. The final-byte observer good control accepted a real single-notebook denial and a real dual-path allow. The bad control rejected altered observations at the exit, output, record count, path and decision assertions, independent of the missing-feature scenarios.
- evidence: {"id":"pretool-observer","kind":"observer","inputs":["executor/claudecode/hook.go"],"observers":["features/steps/exec-hook-check-notebook-path-with-file-path__steps.js","features/steps/exec-hook-check-notebook-path-with-file-path__driver/main.go"],"checks":[{"name":"good","command":"node features/steps/exec-hook-check-notebook-path-with-file-path__steps.js good","exit":0,"output":"observer accepted known deny and allow hook observations\n"},{"name":"bad","command":"node features/steps/exec-hook-check-notebook-path-with-file-path__steps.js bad","exit":1,"output":"observer rejected each wrong hook observation\n"}]}
