# Reject blank Antigravity Build blocker claims

Slug: exec-antigravity-reject-blank-blocker
Model: not applicable — this change validates the contents of one claim without adding a state transition.
Acceptance:
- .kogen/intents/exec-antigravity-reject-blank-blocker/acceptance.feature
- features/steps/exec-antigravity-reject-blank-blocker__steps.js
- features/steps/exec-antigravity-reject-blank-blocker__driver/submission_test.go.txt

`session.submission([]byte) (executor.RoundResult, error)` in `executor/antigravity/submission.go` must reject a Build `blocker` claim when any entry in `paths` is empty or whitespace-only, or when `reason` or `evidence` is empty or whitespace-only. Return `executor.ReasonProtocol` with detail `invalid agy blocker`, not a successful blocker ending. A valid claim still returns `executor.EndBlocker` with a populated `r.Blocker` containing the original strings and path order. Whitespace around non-whitespace content is not grounds for rejection or normalization. This replaces only the acceptance of blank fields; existing claim shape, empty-list rejection and non-Build behavior are unchanged. No comments, no fallbacks, no options, nothing beyond these outcomes.

The scenario supplies each JSON claim to a fresh `executor.RoleBuild` session's `submission` method, as `structured_output.blocker` within an otherwise valid successful submission. The local Go observer reports the structured executor error on rejection, or the returned ending and blocker on success. It does not start agy or use a provider. No production interface, transport or configuration changes are needed.

## Decisions
- Reject a Build blocker with executor.ReasonProtocol and detail “invalid agy blocker” when any entry in paths is empty or whitespace-only, or when reason or evidence is whitespace-only. (evidence: executor/antigravity/submission.go; executor/executor.go) (source: request)
- Valid Build blocker claims still return executor.EndBlocker with r.Blocker populated and unchanged. Preserve the existing empty-list and empty-field rejections. (evidence: executor/antigravity/submission.go; executor/antigravity/submission_test.go) (source: request)
- Shaper choice for the acceptance harness only: `TestBuildBlockerAcceptance` reads its fixture through `AGY_BLOCKER_ACCEPTANCE_CLAIMS` and prefixes its report with `AGY_BLOCKER_OUTCOMES`. These names belong only to the protected observer, not to the adapter; acceptance compares the actual submission outcomes, not a production setting or output format. (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)
- [all components] Every model call goes through kogen-executor: Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. Reason: kogen-doctor was built calling OpenAI's API with a key and cannot run on any host. Decided by Almir in chat on 9 Dec 2026, restated 11 Dec 2026. (source: request)

## Source comparison
- Addressed — Request problem and Wanted 1: the first four acceptance rows cover the three reported failures and the separately requested whitespace-only path entry. Path cases include a preceding valid path so checking only the first element is insufficient. All four expect the exact structured protocol reason and detail. The report from main (`d0b1264c`), `go test -v -run TestReproBlankBlockerAccepted ./executor/antigravity`, is historical evidence of acceptance as `ending=blocker`, not a test presumed present in this checkout.
- Addressed — Wanted 2: the final acceptance row expects the valid claim's blocker ending and full original contents; the existing positive test is retained.
- Addressed — Wanted 3: Tests requires each of the four negative cases in `executor/antigravity/submission_test.go`, separately from the protected behavior observer. The three owner decisions and Not wanted limits are carried intact.
- Superseded — Only successful acceptance of blank blocker fields in the Build submission branch. Omitted — no requested outcome or reported reproducing case. Conflicting — none.

## Tests
- An empty path entry, whitespace-only path entry, whitespace-only reason and whitespace-only evidence each return `executor.ReasonProtocol`: add table-driven cases in `executor/antigravity/submission_test.go` and check the structured reason and detail for each (regression)
- A valid Build blocker returns `executor.EndBlocker` with the blocker populated: retain `TestSubmission` in `executor/antigravity/submission_test.go` (existing)
- The Build submission boundary rejects blank claim fields and preserves a valid claim: Reject blank blocker fields and preserve a valid claim (scenario)

## Feasibility
- Go 1.27.2 was available and the existing `TestSubmission` passed (probe: exit 0, 14.8 s). The formatted Go observer ran through the configured Node runtime and distinguished the existing protocol error and valid claim from independent corruptions (probe: exit 0 for the combined good and expected-bad check, 13.2 s). All bounded control patches applied in scratch against the intended baselines (probe: exit 0, 0.4 s).
- evidence: {"id":"build-blocker-observer","kind":"observer","inputs":["go.mod","executor/antigravity/submission.go","executor/executor.go"],"observers":["features/steps/exec-antigravity-reject-blank-blocker__steps.js","features/steps/exec-antigravity-reject-blank-blocker__driver/submission_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/exec-antigravity-reject-blank-blocker__steps.js good","exit":0,"output":"observer accepted the real protocol error and valid claim\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/exec-antigravity-reject-blank-blocker__steps.js bad","exit":1,"output":"observer rejected corrupt error, ending and claim outcomes independently\n"}]}
