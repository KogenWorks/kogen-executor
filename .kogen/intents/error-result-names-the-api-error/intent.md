# Name the API error in failed Claude Code rounds

Slug: error-result-names-the-api-error
Model: not applicable — the change adds text to the detail of one failure; it adds no state, transition or retry rule
Acceptance:
- .kogen/intents/error-result-names-the-api-error/acceptance.feature
- features/steps/error-result-names-the-api-error__steps.js

When the agent program behind the claude-code executor ends a round with an error result, it puts its message into the `result` text of its last line. The default branch of the switch on the result, in method `finish` of `executor/claudecode/stream.go`, builds the detail of the failure from the subtype, the terminal reason and the first entry of the `errors` list, and never adds that text. A lost connection, a refused request and a usage limit then all read `Claude Code reported an error result: subtype "success", terminal reason "api_error"`.

After this change, in that branch:

1. When it reports `executor/failed` or `executor/usage_limit`, the `errors` list has added nothing to the detail, and the `result` text begins with `API Error:` after leading white space is removed, the detail continues with `: ` and that text. The `errors` list adds nothing when it is missing, is empty, or has a first entry that is not a string.
2. The added text is one line: every run of white space, line breaks included, becomes one space. It is cut to 200 bytes by the existing function `bound` of the package, which appends `...` when it cuts.
3. Any other `result` text stays out of the detail, because it can be ordinary task output. This includes text that mentions `API Error:` only after other words.
4. The stored token stays masked as today: each line of the program is masked before it is read.

These do not change: the class and reason of every failure; which failures are retried; the details of `executor/provider_unavailable`, `executor/auth_refused`, `executor/provider_blocked` and `candidate/context_budget_exceeded`; a detail that already names an entry of the `errors` list; and the 400-byte limit of the detail in the `executor_round_failed` event. Nothing is removed.

## Decisions
- When the default branch reports executor/failed or executor/usage_limit, the errors list has added nothing to the detail, and the result text begins with API Error: after leading white space is removed, the detail continues with a colon, a space and that text (decision: D1, round 1) (evidence: executor/claudecode/stream.go) (source: request)
- The added text is one line in which every run of white space, line breaks included, becomes one space, and it is cut to 200 bytes by the existing bound function of the package, which appends ... when it cuts (decision: D2, round 1) (evidence: executor/claudecode/claudecode.go) (source: request)
- Any other result text stays out of the detail, because it can be ordinary task output (decision: D3, round 1) (evidence: executor/claudecode/stream.go) (source: request)
- The stored token stays masked as today, because each line of the program is masked before it is read (decision: D4, round 1) (evidence: executor/claudecode/session.go) (source: request)
- No earlier scenario expects a detail that this change alters, so no earlier file is changed (decision: D5, round 1) (evidence: .kogen/intents/k-exec-failed-round-usage/acceptance.feature; .kogen/intents/fix-k-exec-round-stream-write-failure/acceptance.feature; features/steps/fix-k-exec-round-stream-write-failure__steps.js; executor/claudecode/provider_unavailable_test.go) (source: request)

## Source comparison
- Addressed: Need 1 to 4 are the numbered rules above and D1 to D4; the unchanged list is kept in full.
- Addressed: each requested acceptance case, including the two that are true today, has a scenario. Further scenarios cover leading white space (Need 1), text that mentions an API error later (Need 3) and the masked token (Need 4).
- Addressed: the request asks for Go tests in package claudecode that run `Round` against the stand-in agent program. The scenarios run such a test, and the Build adds a table test to the package.
- Omitted: nothing.

## Proof size
The step file embeds one small Go test that runs `Round` against the package's stand-in agent program. It is needed because that program, `newHarness` and `fakeConfig` can only be used from inside package `claudecode`, and the steps of other Intents may not be used here. The step adds the test with `go test -overlay`, so nothing is written in the checkout.

## Tests
- The detail of a failed round and of a usage limit names the API error of the result text, in the error and in the event: add a table test in executor/claudecode/error_result_detail_test.go that runs Round against the stand-in agent program (regression)
- The added text is one line without leading white space and is cut to 200 bytes: cases of the same table test (regression)
- Other result text, and text that mentions an API error later, stays out of the detail: cases of the same table test (regression)
- A string entry of the errors list keeps its place in the detail, and a first entry that is not a string adds nothing: cases of the same table test (regression)
- The stored token stays masked in the added text: the scenario with a stored token (scenario)
- Classes, reasons, retries and the details of the other failures do not change: the existing tests in executor/claudecode/provider_unavailable_test.go, executor/claudecode/usage_limit_test.go and executor/claudecode/provider_blocked_test.go (existing)

## Feasibility
- evidence: {"id":"error-detail-observer","kind":"observer","inputs":["features/steps/error-result-names-the-api-error__steps.js"],"observers":["features/steps/error-result-names-the-api-error__steps.js"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/error-result-names-the-api-error__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/error-result-names-the-api-error__steps.js bad","exit":1,"output":"observer rejected mutations\n"}]}
