# Handle refused organization and max-turns claim

Slug: refused-organization-ends-the-round
Model: not applicable — the change classifies one error result and updates one claim string; it adds no state, transition or retry rule
Acceptance:
- .kogen/intents/refused-organization-ends-the-round/acceptance.feature
- features/steps/refused-organization-ends-the-round__steps.js

In `executor/claudecode`, handle the `oauth_org_not_allowed` assistant error on error results and update the `error_max_turns` claim to remove the obsolete 150-turn limit wording:

1. When an assistant event of the round had the error `oauth_org_not_allowed` and the result has `is_error` true, `roundRun.finish` in `executor/claudecode/stream.go` fails the round with reason `auth_refused` (`executor/auth_refused`). This is decided before every other reading of an error result (blocked provider, sign-in, context budget, usage limit and provider trouble).
2. The detail is `The organization disabled Claude subscription access for Claude Code (oauth_org_not_allowed). Ask the organization administrator to review access.` Nothing of the result text is in it, and it gives no advice to sign in again, even when a stored token is configured.
3. The round is not run again: the agent program is started for one round only and no `executor_round_retry` event is emitted.
4. For a result with subtype `error_max_turns`, the ending stays `no_call` and the claim is `Claude Code reported a turn limit for this round.`, replacing the old claim that cited a 150-turn limit. Update `TestMaxTurnsIsNoCallClaim` in `executor/claudecode/adapter_test.go` to expect the new claim.
5. The "Provider failures" section of `docs/executor-contract.md` names the refused organization and states that it is not run again.

Unchanged: the class and detail of every other failure (including `api_error_status` 503 without `oauth_org_not_allowed` staying `executor/provider_unavailable`); the ending `no_call` for `error_max_turns`; the usage and events of a failed round; a round with `oauth_org_not_allowed` whose result is a success (`is_error` false) stays a success; and all other executors.

## Decisions
- When an assistant event of the round carries error oauth_org_not_allowed and the result has is_error true, finish in executor/claudecode/stream.go fails the round with executor/auth_refused before every other error-result classification (blocked provider, sign-in, context budget, usage limit and provider trouble) (decision: D1, round 1) (evidence: executor/claudecode/stream.go) (source: request)
- The refused-organization detail is the exact string "The organization disabled Claude subscription access for Claude Code (oauth_org_not_allowed). Ask the organization administrator to review access." with nothing from the result text and no sign-in advice, even when a stored token is set (decision: D2, round 1) (evidence: executor/claudecode/stream.go; executor/claudecode/claudecode.go) (source: request)
- A refused-organization round is not run again because executor/auth_refused is not retried by retryReason in executor/claudecode/session.go, and a round with oauth_org_not_allowed whose result has is_error false stays a success (decision: D3, round 1) (evidence: executor/claudecode/session.go; executor/claudecode/stream.go) (source: request)
- For subtype error_max_turns, finish keeps ending no_call and returns the exact claim "Claude Code reported a turn limit for this round.", updating TestMaxTurnsIsNoCallClaim in executor/claudecode/adapter_test.go (decision: D4, round 1) (evidence: executor/claudecode/stream.go; executor/claudecode/adapter_test.go) (source: request)
- The "Provider failures" section of docs/executor-contract.md names the refused organization and states that it is not run again (decision: D5, round 1) (evidence: docs/executor-contract.md) (source: request)
- No earlier Intent asserts the old error_max_turns claim or an error result after oauth_org_not_allowed, so no earlier Intent file is changed (decision: D6, round 1) (evidence: features/steps/k-exec-unanswered-guarded-call-at-result__steps.js; executor/claudecode/provider_unavailable_test.go) (source: request)

## Source comparison
- Addressed: Need 1 to 5 are specified above and in D1 to D5, preserving the exact required detail and claim strings unchanged.
- Addressed: Unchanged behaviors (other failure classes and details, `no_call` ending, failed-round usage and events, success result after `oauth_org_not_allowed`, and all other executors) and updating `TestMaxTurnsIsNoCallClaim` in `executor/claudecode/adapter_test.go` are specified.
- Addressed: Acceptance items 1, 2, 3 and the kept `api_error_status` 503 case are covered in `acceptance.feature` using Go tests in package `claudecode` with `newHarness` and `fakeConfig` without sign-in or network, plus precedence and success-result scenarios.
- Omitted: nothing.

## Proof size
The step file embeds one small Go test that runs `Round` against the package's stand-in agent program. It is needed because `newHarness`, `roleHarness`, `fakeConfig` and `fastBackoff` are unexported inside package `claudecode`, and the steps of other Intents may not be used here. The step adds the test with `go test -overlay`, so nothing is written in the checkout.

## Tests
- An assistant event with oauth_org_not_allowed followed by an error result fails with auth_refused and the refused-organization detail across shape, build and review, before all other error-result readings: add a table test in executor/claudecode/org_refused_test.go using newHarness and fakeConfig (regression)
- A refused organization with a retryable status is not retried and emits no executor_round_retry event: case in executor/claudecode/org_refused_test.go (regression)
- A round with oauth_org_not_allowed whose result is a success stays a success: case in executor/claudecode/org_refused_test.go (regression)
- A turn-limit result ends with no_call and the updated claim: update TestMaxTurnsIsNoCallClaim in executor/claudecode/adapter_test.go (regression)
- A retryable status without oauth_org_not_allowed stays provider_unavailable and other failure classes and usage reporting stay unchanged: existing tests in executor/claudecode/provider_unavailable_test.go, executor/claudecode/usage_limit_test.go, executor/claudecode/provider_blocked_test.go and executor/claudecode/failed_round_usage_test.go (existing)
- The "Provider failures" section of docs/executor-contract.md names the refused organization and that it is not run again: reviewed documentation edit, no executable behavior (existing)

## Feasibility
- evidence: {"id":"refused-org-observer","kind":"observer","inputs":["features/steps/refused-organization-ends-the-round__steps.js"],"observers":["features/steps/refused-organization-ends-the-round__steps.js"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/refused-organization-ends-the-round__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/refused-organization-ends-the-round__steps.js bad","exit":1,"output":"observer rejected mutations\n"}]}
