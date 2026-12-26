# Contract and shared helpers

## Executor v2 contract and descriptors
- `executor.Descriptor.ValidateRole` accepts descriptors carrying `contract` `kogen.executor/v2` that serve the requested role (`shape`, `build`, `review`) and refuses mismatched contract versions or unserved roles with `executor/unavailable`.
- `Descriptor.For` falls back to aggregate `Capabilities` only for `build`; `executor.IsRole` accepts only `shape`, `build`, and `review`; `executor.RoundLimit` returns `candidate/executor_round_limit`.

## Adapter capability descriptors
- Both `claudecode.New` and `antigravity.New` report `contract` `kogen.executor/v2` and serve `shape`, `build`, and `review` with `Resume: none`, `Continuation: true`, `Usage: harness`, `Images: true`, `MaxRounds: 0`, `Blocker: true` for `build` only, and `Structured: true` for `shape` and `review`.
- Claude Code declares `pretool_hook_write_edit` prevention and non-empty limitations on every role.

## JSON decoding, encoding, and display
- `core.DecodeJSON` decodes one JSON value, rejects trailing JSON tokens, and keeps interface numbers as `json.Number` so `core.Display` preserves exact integer and decimal text while rendering `nil` as empty string.
- `core.EncodeJSON` omits HTML escaping and any trailing newline; `core.NonNil` converts nil slices to empty slices; `core.InspectString` escapes quotes, `#{`, control characters, and confusable codepoints.

## Stale thinking-block stripping
- `thinking.Strip` returns a non-mutating copy that removes every `thinking` and `redacted_thinking` block from `anthropic_message` content while keeping other blocks and items intact, and drops `anthropic_message` when no blocks remain.

## Build/Review response budget and origin hints
- `agent.ApplyBuildReview` sets the 10-minute `BuildReviewBudget` (`agent.BudgetEvent` reports `"10 minutes"` versus `"30 minutes"` by default).
- `agent.ClassifyResponseFailure` classifies `provider/unavailable` errors at `BuildReviewBudget` into `response_budget_expired` (naming whether stream bytes were received on budget expiry), `stream_idle_expired`, or `transport_failure` with last-attempt observations, leaving other budgets and errors unchanged.
- `agent.WithOriginHint` appends `agent.OriginRelogin` once on `provider/refused` errors whose detail contains `" key belongs to "`.

## Shared prompts and generic tool definitions
- `agent.Prompt(agent.TestingRules)` returns the shared testing rules matching `agent.Names()`, `agent.Render` substitutes `{{key}}` placeholders while leaving unknown keys unchanged, and `agent.Defs` returns generic tool definitions for requested names.

## Command secret redaction
- `claudecode.RedactSecrets` masks secret-named environment values (at least 8 bytes), PEM private keys, URL credentials, Basic and Proxy auth flags (`-u`, `-U`, `--user`, `--proxy-user`, including quoted forms), sensitive `-H` headers, `Authorization` and `Cookie` headers, known token prefixes, and dotted or camelCase secret assignments and options as `[redacted]`.
- Exempt suffixes (`_FILE`, `_PATH`, `_COUNT`, `_LIMIT`) and numeric `TOKENS` counts remain unmasked.
