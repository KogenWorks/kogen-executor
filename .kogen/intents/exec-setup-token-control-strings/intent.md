# Ignore setup-token ANSI control strings

Slug: exec-setup-token-control-strings
Model: .kogen/intents/exec-setup-token-control-strings/model.qnt invariants=EndsAtST,CutsOnlyAtRealMarker,ShowsOnlySafeText,CapturesAcrossWrites seed=1 samples=100 steps=17
Acceptance:
- .kogen/intents/exec-setup-token-control-strings/acceptance.feature
- features/steps/exec-setup-token-control-strings__steps.js
- features/steps/exec-setup-token-control-strings__driver/screen_test.go.txt

In `executor/claudecode/setup_token.go`, treat complete ANSI DCS (`\x1bP...\x1b\\`), SOS (`\x1bX...\x1b\\`), PM (`\x1b^...\x1b\\`), and APC (`\x1b_...\x1b\\`) strings as non-visible text when extracting and screening a setup token. The success heading can cross a control string or a write boundary; neither the heading nor the token is forwarded to `out`. This changes only setup-token stdout recognition, not sign-in, stderr, or the token format. No comments, no fallbacks, no options, and nothing beyond the requested outcomes.

## Decisions
- `parseSetupToken(stdout string) string` ignores the entire specified control string, including its payload and ST, before finding `tokenMarker` and extracting the token; interrupted token text is returned intact. (decision: D1, round 1) (evidence: executor/claudecode/setup_token.go) (source: request)
- `tokenScreen.Write([]byte) (int, error)` skips the same control strings when scanning for `tokenMarker` (`Your OAuth token`), including when writes split an introducer, payload, or ST. Text in a control-string payload cannot complete or stand in for the marker; once the real marker starts, it and the subsequent success output stay hidden from `out`. (decision: D2, round 1) (evidence: executor/claudecode/setup_token.go; executor/claudecode/setup_token_test.go) (source: request)
- Preserve the original prompt bytes before the success heading and raw capture for parsing; this is filtering for recognition, not ANSI stripping of forwarded prompts. Preserve existing no-marker flush, plain, wrapped-token and existing escape behavior. (decision: D3, round 1) (evidence: executor/claudecode/setup_token.go; executor/claudecode/setup_token_test.go) (source: request)
- Reusable modules inside a codebase come before extracting a library. (source: request)
- No AGENTS.md or GEMINI.md files. (source: request)

## Source comparison
- Addressed: The report at `dbc9a85` cites `go test -v -run TestReproControlStringEscapes ./executor/claudecode` with `parseSetupToken("Your OAuth token (valid for 1 year):\n\nsk-ant-\x1b_apc=1\x1b\\oat01-SECRET12345\n")` and records `parseSetupToken got="" want="sk-ant-oat01-SECRET12345"`. The first scenario executes the reported stdout byte for byte and requires the exact synthetic token, not the empty result. The historical test name identifies the report, not a new test-run dependency.
- Addressed: Wanted 1 maps to D1 and the parser scenarios (APC, DCS, SOS and PM). Wanted 2 maps to D2 and D3 and the screen scenarios: whole and bytewise writes exercise all four introducers, both bytes of ST, prompt preservation, a false marker in a payload, and a real heading interrupted by a control string. Capture still yields the token. Wanted 3 maps to the APC and DCS regression additions under Tests.
- Superseded: For the four complete ST-terminated forms, the former short-escape treatment that could leave payload text in the scan or parse is replaced by recognition of the complete control string. No other path is retired. The no-comments, no-fallbacks, no-options scope and both repository decisions are carried unchanged. No requested outcome is omitted or conflicts with the contract.

## Tests
- Extract the exact token when APC or DCS interrupts token text, including the reported APC regression: extend `TestParseSetupToken` in `executor/claudecode/setup_token_test.go` (evidence: executor/claudecode/setup_token_test.go) (regression)
- Suppress the heading and token and preserve the prompt and capture when APC or DCS interrupts the marker across writes: extend `TestTokenScreenStyledMarker` in `executor/claudecode/setup_token_test.go` (evidence: executor/claudecode/setup_token_test.go) (regression)
- Preserve existing parsing and screening of plain, wrapped, CSI, OSC and other previously supported forms, including no-marker flush: `TestParseSetupToken`, `TestTokenScreenHoldsBackTheMarker` and `TestTokenScreenStyledMarker`, exercised by configured `go-test` (evidence: executor/claudecode/setup_token_test.go; .kogen/project.yaml) (existing)

## Feasibility
- Go 1.27.2 is available; `go test -json -count=1 -run '^TestParseSetupToken$' ./executor/claudecode` reported one named run and pass on the unchanged tree (probe: exit 0). The Node v24.21.0 tooling is available.
- The configured Cucumber runner passes feature docstrings as `SETUP_TOKEN_CONTROL_STRINGS_FIXTURE` to the Intent-owned Go test injected with a temporary overlay. That test calls the real parser and the real screen/capture/parser chain; it needs no provider, account, live Claude runtime, or Build-created test. Step syntax and helper formatting checked; the unchanged checkout reached the named parser test and failed with the reported empty result (probe: exit 1, missing behavior).
- Scratch controls were generated from the existing package and formatted (probe: exit 0). The final observer accepted the good DCS result (exit 0) and rejected a lost token after successful screening and unchanged capture (exit 1). Both use the real Go test output, not synthetic runner events.
- Quint typechecked and sampled the ST, marker, visible-text and capture invariants without finding a violation (probe: exit 0). The model abstracts the four introducers into the same control-string rule; acceptance checks the actual bytes and parser output.
- evidence: {"id":"control-string-observer","kind":"observer","inputs":[".kogen/intents/exec-setup-token-control-strings/controls.json"],"observers":["features/steps/exec-setup-token-control-strings__steps.js","features/steps/exec-setup-token-control-strings__driver/screen_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/exec-setup-token-control-strings__steps.js good","exit":0,"output":"observer accepted the screened and parsed token\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/exec-setup-token-control-strings__steps.js bad","exit":1,"output":"observer rejected the lost token after successful screening\n"}]}
