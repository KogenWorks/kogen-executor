# Return usage with failed Claude Code rounds

Slug: failed-rounds-return-their-usage
Model: not applicable — the change returns a value the failed round already reports in its event; no new state or transition
Acceptance:
- .kogen/intents/failed-rounds-return-their-usage/acceptance.feature
- features/steps/failed-rounds-return-their-usage__steps.js

When a round of the claude-code executor fails after the agent program has printed its result line, `Round` in `executor/claudecode/session.go` puts `usage` into the `executor_round_failed` event and then returns an empty `RoundResult` with the error. Build, Shape and Review add up the usage of the returned result, so a failed round is missing from their totals.

After this change, in `executor/claudecode`:

1. When a round fails and its `executor_round_failed` event carries `usage`, `Round` returns the error together with a `RoundResult` whose `Usage` holds the same values as that event: input, cached, cache write, output, reasoning, cost, state, source and model. This holds for every failure reason, for example `executor/failed` and `executor/usage_limit`.
2. When that event carries no `usage`, the returned `RoundResult` is empty, as today. An empty `Usage` has no counts, no cost, and an empty state, source and model; it is not a usage with state `unknown`.
3. The other fields of the returned `RoundResult` stay empty for a failed round: no ending, claim, structured submission, blocker or handle. A failed round still delivers nothing.
4. The section "Round usage" of `docs/executor-contract.md` says, in this wording: a failed round returns the usage it reported together with its error.

These do not change: every failure reason and detail, both terminal events, the session's cost baseline (a failed round does not move it), retries (when a run of the round is repeated, only the last run's usage is returned, as the event reports today), the refusal of further rounds after a failure, and the executor under `executor/antigravity`. The empty result that a failed round returned although its event had `usage` is replaced, with no option to restore it.

## Decisions
- When a round fails and its executor_round_failed event carries usage, Round returns the error together with a RoundResult whose Usage holds the same values as that event (decision: D7, round 1) (constraint: this holds for every failure reason) (evidence: executor/claudecode/session.go; executor/claudecode/stream.go) (revises: D1 because the request asks only for the same values as the event and does not fix how they are derived) (source: request)
- When that event carries no usage, the returned RoundResult is empty, as today (decision: D2, round 1) (constraint: this covers both a stream without a result line and a result line that reports neither usage nor cost) (evidence: executor/claudecode/stream.go; executor/claudecode/failed_round_usage_test.go) (source: request)
- The other fields of the returned RoundResult stay empty for a failed round: no ending, claim, structured submission, blocker or handle (decision: D3, round 1) (evidence: executor/executor.go) (source: request)
- When a run of the round is repeated, only the last run's usage is returned, as the event reports today, and a failed round does not move the session's cost baseline (decision: D4, round 1) (evidence: executor/claudecode/session.go; executor/claudecode/stream.go) (source: request)
- The section Round usage of docs/executor-contract.md says that a failed round returns the usage it reported together with its error (decision: D5, round 1) (evidence: docs/executor-contract.md) (source: request)
- No earlier scenario or contract case expects an empty result from a failed round that reported usage, so no earlier file is changed (decision: D6, round 1) (evidence: .kogen/intents/k-exec-failed-round-usage/acceptance.feature; features/steps/failed_round_usage.js; contract/claudecode_rounds_test.go) (source: request)

## Source comparison
- Addressed: Need 1 to 4 are the numbered rules above and D7, D2, D3 and D5; the unchanged list is kept in full and D4 fixes its retry and cost rules.
- Addressed: each requested acceptance case has a scenario, including the stream without a result line. Further scenarios cover a result line without usage (Need 2), the cost of a later round and the repeated round (unchanged list), and the documentation (Need 4).
- Addressed: the requested cases "error result" and "the same result line" after a `rate_limit` assistant message use one result line with subtype `success`, `is_error` true and terminal reason `api_error`, because only that form is classified as `executor/usage_limit` after such a message.
- Omitted: the returned handle of the antigravity executor is not copied, because Need 3 excludes it.

## Proof size
The step file embeds one small Go test that runs `Round` against the package's stand-in agent program. It is needed because that program and `newHarness` can only be used from inside package `claudecode`, and the existing step for failed rounds observes only the events. The step adds the test with `go test -overlay`, so nothing is written in the checkout.

## Tests
- A failed round whose event carries usage returns the same usage with its error, for a failed, a usage-limit and a partly reported result: add a table test to executor/claudecode/failed_round_usage_test.go that runs Round against the stand-in agent program (regression)
- A failed round returns no ending, claim, structured submission, blocker or handle: checked in every case of the same table test (regression)
- A failed round whose event carries no usage returns an empty result, with and without a result line: two cases of the same table test (regression)
- A repeated round returns only the last run's usage: add a test to executor/claudecode/failed_round_usage_test.go with a shortened backoff and a different cost per run (regression)
- A failed later round returns its own cost and does not move the cost baseline: add a test to executor/claudecode/failed_round_usage_test.go that runs a successful and then a failed round (regression)
- The terminal events, failure reasons and the refusal of further rounds do not change: the existing tests in executor/claudecode/failed_round_usage_test.go, executor/claudecode/usage_limit_test.go and contract/claudecode_rounds_test.go (existing)
- The executor contract documents the returned usage: the scenario on docs/executor-contract.md (scenario)

## Feasibility
- evidence: {"id":"returned-result-observer","kind":"observer","inputs":["features/steps/failed-rounds-return-their-usage__steps.js"],"observers":["features/steps/failed-rounds-return-their-usage__steps.js"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/failed-rounds-return-their-usage__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/failed-rounds-return-their-usage__steps.js bad","exit":1,"output":"observer rejected mutations\n"}]}
