# Ignore unknown system events before init

Slug: unknown-startup-events-are-ignored
Model: not applicable — one more case in the existing check of the events before init; no new state or transition
Acceptance:
- .kogen/intents/unknown-startup-events-are-ignored/acceptance.feature
- features/steps/unknown-startup-events-are-ignored__steps.js

A round through the `claude-code` executor ends when the agent program prints a `system` event that Kogen does not know before its `system` `init` event. `lineReceived` in `executor/claudecode/stream.go` accepts only `hook_started`, `hook_response` and `plugin_install` before init. It fails every other first event with reason `protocol` and the detail `the first event was "<type>/<subtype>", not system/init`. A newer agent program that prints a `system` event with subtype `dev_intent` first therefore stops every round with `executor/protocol: the first event was "system/dev_intent", not system/init`.

After this change, before init:

1. `hook_started`, `hook_response` and `plugin_install` keep their present handling: accepted and not counted.
2. A `system` event with any other subtype except `init` is ignored and counted in `ignored_events` of the round's terminal event, under the same key as after init (for example `system/dev_intent`). The round goes on and still waits for `init`.
3. An event whose type is not `system`, for example `assistant`, still fails the round with reason `protocol` and the present detail text, which ends with `not system/init`. This also holds when ignored events came first.

The checks made on the `init` event, events after the result, malformed lines, the limits on the ignored-event record and every other executor do not change. The refusal of an unknown `system` event before init is removed, with no option to restore it.

## Decisions
- Before init, a system event with any subtype other than init, hook_started, hook_response and plugin_install is ignored and counted in ignored_events under the same key as after init, and the round goes on and still waits for init (decision: D1, round 1) (constraint: use the existing ignored-event record with its present key form and limits) (constraint: any other subtype includes compact_boundary, which before init is only ignored and counted) (evidence: executor/claudecode/stream.go) (source: request)
- hook_started, hook_response and plugin_install before init keep their present handling: accepted and not counted (decision: D2, round 1) (evidence: executor/claudecode/stream.go; executor/claudecode/stream_profile_test.go) (source: request)
- init is still required before any event whose type is not system: such an event fails with reason protocol and the present detail text, and the checks made on the init event itself do not change (decision: D3, round 1) (evidence: executor/claudecode/stream.go; executor/claudecode/adapter_test.go) (source: request)
- No earlier feature, step file or Go test expects the first-event refusal for a system event with an unknown subtype, so no earlier file is changed; TestInitNotFirst expects it for a non-system event and stays (decision: D4, round 1) (evidence: .kogen/intents/k-exec-stream-profile/acceptance.feature; features/steps/stream_profile.js; executor/claudecode/adapter_test.go) (source: request)

## Source comparison
- Addressed: Need 1 to 3 are the numbered rules above and D1 to D3.
- Addressed: each of the four requested acceptance cases has its own scenario. Two further scenarios cover Need 1 (the known startup events are not counted) and Need 3 after an ignored event.
- Addressed: the search of earlier scenarios asked for by the request found nothing to replace (D4).
- Superseded: the Intent `k-exec-stream-profile` describes ignored events as those after init. A `system` event with an unknown subtype before init is now counted too. Its two rules named in the request stay true: such an event is counted as ignored, and lines rejected by the protocol checks are not counted.

## Proof size
The step file embeds one small Go test that runs a round of the real adapter against the scripted agent program of the executor's tests. It is needed because that program can only be started from inside package `claudecode` and always prints `init` first. The step adds the test with `go test -overlay`, so nothing is written in the checkout.

## Tests
- A system event with an unknown subtype before init is ignored and counted under its own key, and the round succeeds: add a table test in executor/claudecode/adapter_test.go that runs rounds against the scripted agent program, which gets a way to emit events before init (regression)
- The known startup events before init are accepted and not counted: a case of the same table test (regression)
- A non-system event before init fails with reason protocol and the present detail, as the first event and after an ignored event: cases of the same table test, and TestInitNotFirst unchanged (regression)
- A stream that ends after an unknown system event without init does not succeed: a case of the same table test (regression)
- The checks on init, events after the result, malformed lines and the limits on the ignored-event record do not change: the existing tests in executor/claudecode/adapter_test.go and executor/claudecode/stream_profile_test.go (existing)

## Feasibility
- evidence: {"id":"startup-events-observer","kind":"observer","inputs":["features/steps/unknown-startup-events-are-ignored__steps.js"],"observers":["features/steps/unknown-startup-events-are-ignored__steps.js"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/unknown-startup-events-are-ignored__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/unknown-startup-events-are-ignored__steps.js bad","exit":1,"output":"observer rejected mutations\n"}]}
