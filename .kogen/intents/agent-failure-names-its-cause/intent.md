# Name agy's own message in failed rounds

Slug: agent-failure-names-its-cause
Model: not applicable — the change adds text to two existing failure details and keeps no state beyond one round
Acceptance:
- .kogen/intents/agent-failure-names-its-cause/acceptance.feature
- features/steps/agent-failure-names-its-cause__steps.js
- features/steps/agent-failure-names-its-cause__driver/main.go

A failed round of the `antigravity` executor names the message of the external program `agy` after the existing text: `agy exited unsuccessfully: exit status 3: <message>` and `agy did not finish successfully: <message>`. Today `executor/antigravity/antigravity.go` never sets `cmd.Stderr` and always reports `agy exited unsuccessfully: exit status N`, in the streamed and in the plain path, and `submission.go` answers a result whose status is not `SUCCESS` with `agy did not finish successfully` and ignores the text of that result.

Two runs show the loss. `executor/failed: agy exited unsuccessfully: exit status 1` hid `invalid model selection (...): --effort is not supported for model "..."`, and `executor/failed: agy exited unsuccessfully: exit status 3` hid `run ended with error and no response: There was a network issue connecting to the server, please try again.` It was not observed whether `agy` writes these messages to its standard error output, to its result event or to both, so the change uses whichever carries text.

Unchanged: the class and reason `executor/failed`, what a failed round does to the session and its usage, the existing fields of the `executor_round_failed` event, successful rounds (their standard error output is not reported), time-outs and interruptions, and the behavior of the other executor. No retry is added.

## Decisions
- A failed round names the program's own message after the existing text, in the streamed and in the plain path, both after a non-zero exit and for a result whose status is not SUCCESS with exit 0 (decision: D1, round 1) (constraint: when there is no message the text stays exactly as it is today) (constraint: class and reason stay executor/failed) (evidence: executor/antigravity/antigravity.go; executor/antigravity/submission.go) (source: request)
- When the round has a result event whose status is not SUCCESS, the message is that event's error (a text, or an object with a text message), or else its response text; when that gives nothing, or there is no such event, it is the last non-empty line of the standard error output (decision: D2, round 1) (constraint: the response of a SUCCESS result is never used as the message) (constraint: a plain round has no result event, so its message comes from the standard error output) (constraint: a result event in a stream the adapter rejects as invalid stays rejected as today and gives no message) (evidence: executor/antigravity/antigravity.go; executor/antigravity/submission.go; executor/antigravity/stream.go) (source: request)
- The message is one line without control characters, at most 300 characters, and is masked before it is cut so that a cut leaves no part of a secret (decision: D3, round 1) (constraint: line breaks and other control characters become spaces) (evidence: executor/claudecode/arguments.go; executor/claudecode/claudecode.go) (source: request)
- The masking is the existing redactSecrets with secretEnvValues of the child's environment, made callable for this adapter by one exported function of executor/claudecode; its rules are not copied or changed (decision: D4, round 1) (constraint: redactSecrets keeps its name and signature, which acceptance drivers of earlier Intents call) (evidence: executor/claudecode/arguments.go; executor/claudecode/silence.go) (source: request)
- A large standard error output neither blocks the program nor is kept whole in memory: it is read to its end while the round runs and only a bounded last line is kept (decision: D5, round 1) (constraint: a child that agy leaves behind with standard error open does not delay the end of the round until that child ends, as today) (evidence: executor/antigravity/antigravity.go) (source: request)

## Source comparison
- Addressed: Need 1 and 4 by D1; scenarios "The last line of standard error names the cause", "The error of an unsuccessful result names the cause" and the rows without a message in "The message comes from the first source with text".
- Addressed: Need 2 by D2; scenario "The message comes from the first source with text".
- Addressed: Need 3 by D3 and D4; scenarios "Secrets in the message are masked" and "A long message becomes one bounded line and is masked before it is cut".
- Addressed: Need 5 by D5; scenarios "A large standard error output neither blocks agy nor stays in memory" and "A child that agy leaves behind does not hold the round".
- Addressed: the request's five acceptance cases with their literals `warming up`, `network issue connecting to the server`, `agy exited unsuccessfully: exit status 3: network issue connecting to the server`, status `ERROR`, `error` `model not available`, `agy exited unsuccessfully: exit status 1: model not available`, `agy did not finish successfully: model not available`, `quota lookup failed`, `request failed: Authorization: Bearer abc123def456`, `request failed` and `abc123def456`, each run against a stand-in named `agy` on `PATH` without sign-in or network. The result fields read are `error`, its `message`, and `response`.
- Addressed: `exec-agy-failed-exit-state` stays true and its files are not changed.
- Superseded: only the bare failure text where a message exists. No earlier Intent's scenario or step asserts that text.

## Proof size
A small Go driver is needed because no existing step can run a round through the executor's public API with chosen standard error output and measure the memory held while `agy` is still running. The seven wrong implementations in controls.json each fail at the named step of the same step file and driver, and the correct one passes them all.

## Tests
- A non-zero exit names the last non-empty standard error line in the streamed and in the plain path: add a table test in executor/antigravity/round_test.go (regression)
- An unsuccessful result names its error, error message or response before standard error, with exit 1 and with exit 0: cover in the same table (regression)
- Without a message both texts stay as today, and a successful round does not report its standard error output: cover in the same table (integration)
- The message is one line, at most 300 characters, and masked before it is cut, including the value of a secret-named environment variable: add a table test in executor/antigravity (unit)
- Of a large standard error output only a bounded last line is kept, also when that line has no line break or arrives in pieces: add a test in executor/antigravity (unit)
- A child left behind with standard error open does not hold the round: acceptance.feature (scenario)
- A failed exit after a valid result keeps the session, usage and event fields: TestNonzeroExitRejectsValidOutput in executor/antigravity/round_test.go (existing)

## Feasibility
- none
