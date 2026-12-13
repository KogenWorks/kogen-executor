# Catch misreported token counts in conformance

Slug: conformance-catch-misreported-token-counts
Model: not applicable — this is stateless checking of one round's reported counts against a script
Acceptance:
- .kogen/intents/conformance-catch-misreported-token-counts/acceptance.feature
- features/steps/conformance-catch-misreported-token-counts__steps.js
- features/steps/conformance-catch-misreported-token-counts__driver/main.go

The shared conformance runner (`conformance.Run`) must fail an executor that invents token counts for unknown usage or that omits or misreports the counts of a complete round. Unknown usage passes only with all five counts (input, cached, cache_write, output, reasoning) absent; any non-null count, including a reported zero, fails. For a round whose script gives input, cached and output counts and whose usage is complete, each of those three reported counts must be present and equal to that round's own scripted value; an explicit zero is valid when the script expects zero, an omission is not. The existing cache-write assertion stays; counts the script does not give (reasoning, and cache_write where unscripted) stay optional. A run with several wrong counts reports every offending field and its round in one run: each failure line names the round as `round <n>` (the existing convention) and only the offending field, by its usage name (`input`, `cached`, `cache_write`, `output`, `reasoning`; the existing cache-write line may keep reading `cache write`). The change stays in the conformance test tooling (`executor/conformance/conformance.go` and its tests); public driver contracts, the actual executors, usage aggregation and phase behavior are unchanged, no embedded script is changed, and nothing needs a live provider or a sign-in. Acceptance exercises it offline with a fake executor in an isolated copy, with no deadline on any step, hook, child command or subprocess.

## Decisions
- Unknown usage passes only when input, cached, cache_write, output and reasoning are all absent; any non-null count, including a reported zero, fails, and every non-null count is reported. (decision: D1, round 1) (evidence: executor/conformance/conformance.go; docs/executor-contract.md; executor/executor.go) (source: request)
- A round is checked against its own scripted values when its script gives usage (input, cached, output) and the expectation names usage state complete or the executor reports complete; an omitted count or a differing value fails, an explicit zero equal to a scripted zero passes. (decision: D2, round 1) (evidence: executor/conformance/conformance.go; executor/conformance/scripts/usage_cache_write.json; executor/conformance/scripts_test.go) (assumption: the check applies when either the script's expectation or the executor's reported state is complete, so scripts without a usage_state expectation are covered; confirm this is the intended meaning of a complete round) (source: request)
- The existing cache-write assertion is kept unchanged and counts the script does not give stay optional. (decision: D3, round 1) (evidence: executor/conformance/conformance.go; executor/conformance/scripts/usage_cache_write.json) (source: request)
- One run names every offending field and the affected round, and no correct field, so each failure line carries `round <n>` and one offending field name. (decision: D4, round 1) (evidence: executor/conformance/conformance.go) (assumption: the exact message wording is not fixed by the request; the `round <n>` convention is taken from the existing messages) (source: request)
- The change is limited to conformance test tooling (executor/conformance/conformance.go and its tests): the Driver interface, the executors, usage aggregation, embedded scripts and phase behavior are unchanged, and no live provider or sign-in is used. (decision: D5, round 1) (evidence: executor/conformance/conformance.go; README.md) (source: request)
- No hard deadlines in new or changed acceptance drivers: every new step registration disables its timeout, and the fake-executor build and run use no timeout in any child command or subprocess call. (decision: D6, round 1) (evidence: features/steps/conformance-reject-trailing-script-json__steps.js) (source: request)
- No comments, fallbacks, options or settings are added. (decision: D7, round 1) (source: request)

## Source comparison
- Addressed: Wanted 1 is the unknown-usage rule; scenarios cover all five counts absent passing, each of input (1 and 0), cached 0, cache_write 99, output 0 and reasoning 2 failing, and cached 0 with cache_write 99 and reasoning 2 reported together.
- Addressed: Wanted 2 is the complete-round rule; scenarios cover the matching round, all three counts absent, differing values (10/0/999 against 1010/700/5 with cache_write 300), each single wrong or omitted count including a wrong cache_write, explicit zeros expected and omitted, unscripted optional counts, and per-round matching with a later round reporting an earlier round's values.
- Addressed: Wanted 3 correct controls pass, and a multi-offender run names all offending fields and rounds; usage_unknown and usage_cache_write run offline against the fake executor.
- Addressed: Wanted 4 scope is kept by D5; Wanted 5 by D6.
- Superseded: the current check at executor/conformance/conformance.go that inspects only input and output of unknown usage and never compares complete-round counts is replaced by the rules above.
- Omitted: the Antigravity adapter report (factory-status r460) is a separate defect and is not addressed here.

## Tests
- Unknown usage with any non-null count fails and names each such field, all absent passes: a regression test in executor/conformance driven through conformance.Run with a fake executor (regression)
- A complete round's input, cached and output must be present and equal to the round's own scripted values, zeros valid when expected, optional counts optional: a regression test in executor/conformance driven through conformance.Run with a fake executor (regression)
- The real adapters keep passing the shared conformance scripts: the existing TestConformance tests of executor/claudecode and executor/antigravity (existing)
- none: the change checks one round's reported counts and does not process a collection with per-record data-store or external-service work.

## Feasibility
- evidence: {"id":"usage-observer","kind":"observer","inputs":["features/steps/conformance-catch-misreported-token-counts__steps.js","features/steps/conformance-catch-misreported-token-counts__driver/main.go"],"observers":["features/steps/conformance-catch-misreported-token-counts__steps.js","features/steps/conformance-catch-misreported-token-counts__driver/main.go"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/conformance-catch-misreported-token-counts__steps.js good","exit":0,"output":"observer good\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/conformance-catch-misreported-token-counts__steps.js bad","exit":1,"output":"observer rejected bad controls\n"}]}
