# Hand invalid agy Build blockers to Build

Slug: exec-antigravity-hand-invalid-blocker-to-build
Model: not applicable — the change decodes one submission and adds no state or lifecycle behavior.
Acceptance:
- .kogen/intents/exec-antigravity-hand-invalid-blocker-to-build/acceptance.feature
- features/steps/exec-antigravity-hand-invalid-blocker-to-build__steps.js
- features/steps/exec-antigravity-hand-invalid-blocker-to-build__driver/handoff_test.go.txt

## Problem

In `KogenWorks/kogen-executor`, `session.submission` in `executor/antigravity/submission.go` rejects a present non-null Build `blocker` with `executor.Fail(executor.ReasonProtocol, "invalid agy blocker")` when `paths` is empty or has blank or duplicate entries, `reason` or `evidence` is blank, or the JSON shape is malformed. `kogen-build` treats any `Round` error as fatal, so one schema-valid empty placeholder blocker aborts the Build with `outcome: "protocol"`, `passes: 0`, skips verification, drops the conversation and sends no feedback. This happened in Build `9feba4f3` (`load-sensitive-tests-are-reliable`, attempt 1) after `agy` sent `{"blocker":{"evidence":"","paths":[],"reason":""},"summary":"wait"}`. Lab experiment `agy-invalid-blocker-replay-20261226` has verdict `helps`: the control reproduced the stop, and the treatment landed the recorded payload on round 1 and repaired four invalid-blocker cases in the same conversation on round 2.

`executor/claudecode/stream.go` already hands every present non-null `blocker` to `kogen-build` as a `*executor.BlockerClaim` with `executor.EndBlocker` and a `nil` error. The Antigravity adapter must do the same.

## Required change

Update `session.submission([]byte) (executor.RoundResult, error)` in `executor/antigravity/submission.go` for `executor.RoleBuild`:

- For a present non-null `blocker`, set `r.Ending = executor.EndBlocker` and decode like `decodeBlocker` in `executor/claudecode/stream.go`: an object with exactly the keys `paths` (string array), `reason` (string) and `evidence` (string) decodes into `*executor.BlockerClaim`, preserving the original strings and path order. Any other shape (extra or missing key, wrong type, non-object) gives `&executor.BlockerClaim{}`.
- Remove all `executor.Fail(executor.ReasonProtocol, "invalid agy blocker")` rejections, so `session.submission` returns `r, nil` and saves `s.conversation` and `s.totals`.
- Keep unchanged: the top-level Build checks (a key other than exactly `summary` or `blocker`, such as `extra_field` or `Summary`, also beside a `blocker`, or a non-null non-string `summary`, still returns `executor.ReasonProtocol` with `invalid agy build submission`); valid blockers (`executor.EndBlocker`, strings and order preserved); normal finishes (omitted or null `blocker` gives `executor.EndFinish`, `r.Blocker == nil`, `r.Structured == nil`); `env.Ending == "no_call"` applies only when `r.Ending != executor.EndBlocker`; and `RoleReview` and `RoleShape` passthrough (`r.Structured = env.Object`, `r.Ending = executor.EndFinish`, `r.Blocker == nil`).

Build edits only `submission.go` and `submission_test.go`.

## Required tests

In `executor/antigravity/submission_test.go`:

- Replace `TestSubmissionBlankBlocker` with `TestSubmissionBuildBlockerPassesToBuild`, checking `err == nil`, `r.Ending == executor.EndBlocker`, `r.Structured == nil`, the decoded `r.Blocker` and the saved `s.conversation` and `s.totals` for:
  - the empty placeholder (empty `paths`, `reason`, `evidence`) with `"summary": "finished edits"`;
  - an empty path (`"pkg/demo.go"`, `""`), a whitespace path (`" \t\u00a0"`), a whitespace `reason` and a whitespace `evidence`;
  - an adjacent duplicate (`"pkg/demo.go"` twice) and a nonadjacent unicode-escaped repeat (`"\u0061.go"`);
  - an extra key, missing `evidence`, string `paths` and a non-object (`"none"`), each giving `&executor.BlockerClaim{}`;
  - a valid blocker (`paths` `"pkg/b.go"`, `"pkg/a.go"`, `" pkg/a.go "`, `reason` `" fixture conflict "`, `evidence` `"check exited 1"`), preserving strings and order.
- Update `TestSubmissionBuildValidation` to assert `executor.ReasonProtocol` with `invalid agy build submission` for unknown top-level keys, including the `combined defect` case (blocker plus `extra_field`), and for non-string `summary`; drop the retired duplicate-path cases.
- Keep `TestSubmission`, `TestSubmissionBuildValid`, `TestContinuationUsage` and `TestSubmissionInvalidConversationID` passing.

The request's two acceptance commands, run in `KogenWorks/kogen-executor`, each exit 0 after the Build:

1. `test "$(go test -count=1 -v ./executor/antigravity -run '^TestSubmissionBuildBlockerPassesToBuild$' | grep -c '^--- PASS: TestSubmissionBuildBlockerPassesToBuild ')" -eq 1`
2. `test "$(go test -count=1 -v ./executor/antigravity -run '^TestSubmissionBuildValidation$' | grep -c '^--- PASS: TestSubmissionBuildValidation ')" -eq 1 && ! grep -q 'invalid agy blocker' executor/antigravity/submission.go`

## Earlier Intents

`exec-antigravity-reject-blank-blocker` and `exec-antigravity-strict-build-submission` assert `invalid agy blocker` for blank or duplicate blockers. This package changes four of their protected files; their `intent.md`, `controls.json` and `__driver/submission_test.go.txt` files stay unchanged.

- `.kogen/intents/exec-antigravity-reject-blank-blocker/acceptance.feature`: the four blank cases now expect `ending: "blocker"` with the decoded `blocker`; the valid fifth case is unchanged.
- `features/steps/exec-antigravity-reject-blank-blocker__steps.js`: the `require.main === module` empty-`paths` check now expects `ending: "blocker"`; its Cucumber steps are unchanged.
- `.kogen/intents/exec-antigravity-strict-build-submission/acceptance.feature`: only the three `invalid agy blocker` rows change: `reported combined defect` expects `executor/protocol` without `invalid agy blocker`, while `duplicate paths alone` and `nonadjacent decoded repeat` expect `ending: "blocker"` with the decoded paths and `structured: null`. The other 14 rows are unchanged.
- `features/steps/exec-antigravity-strict-build-submission__steps.js`: the `require.main === module` `protocol` row uses an unknown top-level key (`invalid agy build submission`) instead of empty `paths`; its Cucumber steps are unchanged.

## Decisions
- For `executor.RoleBuild`, a present non-null `blocker` sets `r.Ending = executor.EndBlocker` and is decoded like `decodeBlocker`, and every `invalid agy blocker` rejection is removed, so `session.submission` returns `r, nil` and saves `s.conversation` and `s.totals` (decision: D1, round 1) (constraint: a null member among exactly the three keys decodes to its zero value, as decodeBlocker does) (evidence: executor/antigravity/submission.go; executor/claudecode/stream.go; executor/executor.go) (source: request)
- `kogen-build`, through `validBlocker` and `afterExternalRound`, owns validation: invalid claims never stop the Build or allow protected writes; verification runs so a green candidate lands, or invalid-blocker guidance is sent next round in the same conversation (decision: D2, round 1) (constraint: open limit: kogen-build is not in this repository, so the proof here covers the handoff of the claim and not what kogen-build does with it) (evidence: executor/executor.go) (source: request)
- The decoder is local to `executor/antigravity/submission.go` and `executor/claudecode/stream.go` stays unchanged, because the request limits Build edits to `submission.go` and `submission_test.go` (decision: D3, round 1) (evidence: executor/antigravity/submission.go; executor/claudecode/stream.go) (source: request)
- Top-level Build checks, normal finishes, the `no_call` ending and `RoleReview`/`RoleShape` passthrough stay unchanged (decision: D4, round 1) (evidence: executor/antigravity/submission.go; executor/antigravity/submission_test.go) (source: request)
- The four files of the two earlier Intents change only what this request makes false, and the console messages of their observers stay byte for byte, so the output recorded for those checks still matches (decision: D5, round 1) (evidence: features/steps/exec-antigravity-reject-blank-blocker__steps.js; features/steps/exec-antigravity-strict-build-submission__steps.js) (source: request)
- Acceptance observes the behaviour through its own Go overlay driver, because `TestSubmissionBuildBlockerPassesToBuild` does not exist before the Build; writing that test and keeping the request's two commands green are Build obligations (decision: D6, round 1) (evidence: executor/antigravity/submission_test.go) (source: request)

## One-time proofs
- invalid agy blocker rejection is removed: `test "$(go test -count=1 -v ./executor/antigravity -run '^TestSubmissionBuildValidation$' | grep -c '^--- PASS: TestSubmissionBuildValidation ')" -eq 1 && ! grep -q 'invalid agy blocker' executor/antigravity/submission.go`

## Source comparison
- Addressed: Need 1 maps to Required change, Decisions D1, D3 and D4, and both scenarios of acceptance.feature, including the recorded `9feba4f3` payload.
- Addressed: Need 2 maps to Required tests; acceptance item 1 is observed by the first scenario and item 2 by the second scenario and the one-time proof.
- Addressed: Need 3 maps to Earlier Intents and the four changed files.
- Superseded: only the Antigravity Build rejection of blank, duplicate and malformed blocker claims. Omitted: none. Conflicting: none.

## Proof size
The driver is needed because `session.submission` and the saved `s.conversation` and `s.totals` are unexported, so only Go code inside the package can observe them. This Intent's scenarios may not use the drivers or bindings of other Intents, and the named test the request asks for does not exist before the Build. The driver only calls the real method and reports its result and saved state.

## Tests
- Every present non-null Build blocker ends the round as a blocker claim with no error and saved session state: `TestSubmissionBuildBlockerPassesToBuild` in `executor/antigravity/submission_test.go` (regression)
- Unknown top-level keys and non-string summaries still return the protocol error: update `TestSubmissionBuildValidation` in `executor/antigravity/submission_test.go` (regression)
- Normal finishes and valid claims keep their results: `TestSubmissionBuildValid` and `TestSubmission` in `executor/antigravity/submission_test.go` (existing)
- The submission boundary hands claims over and keeps the other checks: Hand every non-null Build blocker to Build; Keep top-level Build validation, normal finishes and other roles (scenario)

## Feasibility
- In a scratch copy, both scenarios failed on the unchanged adapter and passed with the reference change, and each wrong implementation of controls.json failed its named scenario. The changed earlier scenarios passed with the reference change. No provider, network or agy run is needed.
- evidence: {"id":"handoff-observer","kind":"observer","inputs":["go.mod","executor/antigravity/submission.go","executor/executor.go"],"observers":["features/steps/exec-antigravity-hand-invalid-blocker-to-build__steps.js","features/steps/exec-antigravity-hand-invalid-blocker-to-build__driver/handoff_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/exec-antigravity-hand-invalid-blocker-to-build__steps.js good","exit":0,"output":"observer accepted real protocol, no_call, blocker and passthrough outcomes\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/exec-antigravity-hand-invalid-blocker-to-build__steps.js bad","exit":1,"output":"observer rejected each corrupt error, ending, blocker, state and passthrough outcome\n"}]}
