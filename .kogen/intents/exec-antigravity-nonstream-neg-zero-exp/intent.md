# Accept exponent-form Antigravity negative zero

Slug: exec-antigravity-nonstream-neg-zero-exp
Model: not applicable — the sign check depends only on the current non-stream JSON usage, not on session history
Acceptance:
- .kogen/intents/exec-antigravity-nonstream-neg-zero-exp/acceptance.feature
- features/steps/exec-antigravity-nonstream-neg-zero-exp__steps.js
- features/steps/exec-antigravity-nonstream-neg-zero-exp__driver/main.go

In `executor/antigravity/antigravity.go`, validate the raw JSON numbers in `usage.input`, `usage.cached`, and `usage.output` of a successful schema-free Antigravity response. Replace the split on the literal `"eE"`: for a minus-prefixed number, split at the first `'e'` or `'E'` and consider only the mantissa when looking for non-zero digits. Reject a genuinely negative count in any of the three fields with `executor.ReasonProtocol` and detail `negative agy usage`, even if the count cannot be represented as an integer or other counts are missing. An all-zero mantissa does not cause this error. Do not change which usage values the adapter reports as decoded integer counts or change stream behavior.

## Decisions
- [all components] Every model call goes through kogen-executor: Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. Decided by Almir in chat on 9 Dec 2026, restated 11 Dec 2026. (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)
- [kogen] No hard limits on time, size or tries: No hard limits on time, size or tries anywhere in Kogen; only soft targets. Decided by Almir in chat on 10 Dec 2026. (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)
- Exponent-form negative zero succeeds without turning the usage into integer counts: the existing integer decode still leaves usage unknown with source none and no counts when it cannot decode the usage. Complete integer usage is unchanged. (evidence: executor/antigravity/antigravity.go; executor/antigravity/nonstream_usage_test.go) (source: request)

## Source comparison
- Addressed — Request Problem and Wanted 1: **Accept lowercase exponent negative zero** exercises the exact JSON from the report on `main` at `89c6fa36` (`go test -run TestReproNegZeroExp ./executor/antigravity`). The uppercase-exponent and fractional-mantissa scenarios cover the other requested spellings. The outcome replaces the false `negative agy usage` rejection without changing integer decoding.
- Addressed — Wanted 2: the six **Reject** scenarios cover each field in isolation and include the large exponent, the nonzero fractional mantissa, and the out-of-range integer. All require the typed protocol reason and exact detail; a repair that ignores the whole exponent-form number is not sufficient.
- Addressed — Wanted 3: Tests requires updating `executor/antigravity/nonstream_usage_test.go` to distinguish scientific-notation negative zero from genuinely negative usage, while retaining the existing useful cases.
- Addressed — Request Decisions and Not wanted are preserved above. The scope neither changes provider calls nor adds comments, options, fallbacks, or a new validation rule.

## Tests
- Accept scientific-notation negative zero without changing integer decoding: extend `TestNonstreamUsage` in `executor/antigravity/nonstream_usage_test.go` with lowercase and uppercase exponent forms and a fractional zero mantissa (regression)
- Reject a genuine negative count in any field, including fractional mantissas, large exponents and integer overflow: extend the existing `TestNonstreamUsage` cases with the negative fractional mantissa and retain the field, incomplete, exponent and overflow cases and their reason and detail assertions (unit)
- Preserve complete integer usage: retain the complete case of `TestNonstreamUsage` (existing)

## Feasibility
- With Go 1.27.2 and Node 24.21.0 available, the unchanged `TestNonstreamUsage` passed (exit 0, 8.1 s). The formatted driver reproduced the report as a typed protocol error on the current checkout (exit 0, 4.4 s); the helper exit reports transport success, not round success.
- The acceptance helper takes the raw JSON text verbatim and installs a temporary local `agy` on its own PATH. The stub exits successfully with that text for `--output-format json`. The driver calls `antigravity.New().Start` with a Build task and no schema, then `Session.Round` with an empty `executor.Input` and closes the session. It emits one JSON object containing either the selected usage fields or the typed error reason and detail. No provider or clock dependency is exercised.
- Scratch-only overlays were generated (exit 0, 0.2 s); the correct patch and each reversible wrong patch applied, and the configured Cucumber runner passed the focused lowercase scenario on the correct overlay (exit 0, 6.5 s). Earlier observer runs passed the good control and rejected the bad control but included Go download progress; the final observer captures successful tool stderr separately. With the final observer bytes, the good check accepted both observed outcomes (exit 0, 4.6 s) and the bad check rejected mistaking genuine negative usage for unknown usage (exit 1, 4.5 s).
- evidence: {"id":"nonstream-usage-observer","kind":"observer","inputs":["executor/antigravity/antigravity.go","executor/executor.go"],"observers":["features/steps/exec-antigravity-nonstream-neg-zero-exp__steps.js","features/steps/exec-antigravity-nonstream-neg-zero-exp__driver/main.go"],"checks":[{"name":"good","command":"node features/steps/exec-antigravity-nonstream-neg-zero-exp__steps.js '{\"usage\":{\"input\":-0e0,\"cached\":0,\"output\":0}}' '{\"usage\":{\"input\":null,\"cached\":null,\"output\":null,\"state\":\"unknown\",\"source\":\"none\"}}' && node features/steps/exec-antigravity-nonstream-neg-zero-exp__steps.js '{\"usage\":{\"input\":-1,\"cached\":0,\"output\":0}}' '{\"error\":{\"reason\":\"protocol\",\"detail\":\"negative agy usage\"}}'","exit":0,"output":""},{"name":"bad","command":"node features/steps/exec-antigravity-nonstream-neg-zero-exp__steps.js '{\"usage\":{\"input\":-1,\"cached\":0,\"output\":0}}' '{\"usage\":{\"input\":null,\"cached\":null,\"output\":null,\"state\":\"unknown\",\"source\":\"none\"}}'","exit":1,"output":"agy stdout {\"usage\":{\"input\":-1,\"cached\":0,\"output\":0}}: got {\"error\":{\"detail\":\"negative agy usage\",\"reason\":\"protocol\"}}, want {\"usage\":{\"input\":null,\"cached\":null,\"output\":null,\"state\":\"unknown\",\"source\":\"none\"}}\n"}]}
