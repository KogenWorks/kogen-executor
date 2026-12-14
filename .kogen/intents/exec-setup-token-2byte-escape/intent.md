# Hide setup tokens with two-byte escapes

Slug: exec-setup-token-2byte-escape
Model: .kogen/intents/exec-setup-token-2byte-escape/model.qnt invariants=TerminalKeepsSuccessPrivate,MarkerCutsAtCompletion,CaptureKeepsEveryByte seed=1 samples=100 steps=8
Acceptance:
- .kogen/intents/exec-setup-token-2byte-escape/acceptance.feature
- features/steps/exec-setup-token-2byte-escape__steps.js
- features/steps/exec-setup-token-2byte-escape__driver/screen_test.go.txt

In `executor/claudecode/setup_token.go`, recognize two-byte ESC sequences in `claude setup-token` stdout so terminal styling cannot break heading recognition or token recovery. Preserve the original prompt bytes on the terminal and the raw stdout in capture. No new comments, fallbacks, options, or unrelated changes.

## Decisions
- `tokenScreen.Write` ignores ESC followed by one final byte in `'0'..'~'`, except `'['` and `']'`, when matching `tokenMarker` (`Your OAuth token`), including when ESC arrives at the end of a write chunk. The marker and subsequent success output stay off `out`. Preserve the preceding stdout bytes and continue capturing the full stream as before. (evidence: executor/claudecode/setup_token.go) (source: request)
- `parseSetupToken` strips the same two-byte ESC sequences from captured stdout before matching the heading and reading the token. Return the exact token even when those escapes surround or interrupt it, with no change to existing token parsing rules. CSI, OSC, and nF (`ESC [ -/][0-~]`) keep their existing handling in both paths; CSI and OSC introducers are not short escapes. (evidence: executor/claudecode/setup_token.go; executor/claudecode/setup_token_test.go) (source: request)
- For the reported stdout in the first scenario, writing through `tokenScreen` never writes `sk-ant-oat01-secret123` to `out`, and `parseSetupToken` returns `sk-ant-oat01-secret123`. (source: request)
- Reusable modules inside a codebase come before extracting a library. (source: request)
- No AGENTS.md or GEMINI.md files. (source: request)
- Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. (source: request)

## Source comparison
- Addressed: The problem report on `main` (`5cdc029`, `go test -v -run TestReproSetupTokenTwoByteEscape ./executor/claudecode`) says the token leaked and parsing returned empty. The first scenario uses the exact reported stdout, with `\x1b7` and `\x1b8`, and requires the inverse result: no leak and the exact returned token. The historical test name is provenance, not a prerequisite.
- Addressed: Wanted 1–3 map to the two scenarios and the first three decisions. The first scenario tests the original stream in one write, at every single split, and byte by byte, including between ESC and its final in the heading and token. The second scenario checks range boundaries, the exclusion of CSI and OSC introducers from the short form, and exact recovery when escapes interrupt wrapped token text. Wanted 4 maps to regression cases in the package tests and `go test ./...` under Tests.
- Superseded: The omission of two-byte sequences from heading matching and from `terminalEscapes` is replaced in these two paths. Existing handling for CSI, OSC and nF remains. The three owner decisions and the no-comments, no-fallbacks, no-options boundary carry forward without scope changes.

## Tests
- Keep the reported token off `out` with two-byte escapes in the marker and around the token, including splits after ESC; retain prompt bytes and recover the exact token from capture: extend the cases in `TestTokenScreenStyledMarker` (evidence: executor/claudecode/setup_token_test.go) (regression)
- Recover the exact token when shorter ESC sequences interrupt the marker and wrap or interrupt token text, including final-byte range boundaries: extend the cases in `TestParseSetupToken` (evidence: executor/claudecode/setup_token_test.go) (regression)
- Preserve the plain, CSI, OSC and nF cases and no-marker flush; the suite passes under `go test ./...`: retain existing focused tests and configured `go-test` (evidence: executor/claudecode/setup_token_test.go; .kogen/project.yaml) (existing)

## Feasibility
- The production defect is local to the stdout writer and parser; neither `executor/claudecode/setup_token.go` nor its unit tests are protected. No change to the sign-in flow, runtime, provider, stderr or configured checks is needed (evidence: executor/claudecode/setup_token.go; executor/claudecode/setup_token_test.go; .kogen/project.yaml).
- Cucumber passes each JSON docstring to the Intent-owned Go test through `SETUP_TOKEN_TWO_BYTE_FIXTURE`; `go test -json -overlay` compiles the helper into `executor/claudecode`. It feeds bytes to `tokenScreen.Write`, drains with `flush()`, compares original terminal bytes, and calls `parseSetupToken(string) string` with the captured stdout. Only the synthetic transcript is needed. With Go 1.27.2 and Node v24.21.0, the existing named test produced `run` and `pass` events, the configured Go suite passed on the unchanged tree, the feature's JSON decoded to the exact reported bytes, and the final helper formatting and JS syntax passed.
- The Quint model typechecked and sampled all three invariants with no violation. It abstracts a prompt, a split styled heading and private output; the scenarios check actual bytes and token text.
- The initial correct overlay failed to compile due to a generated branch outside the final-byte variable's scope. After correction, the final observer accepted the properly hidden and parsed token (exit 0) and specifically rejected the lost parsed token after successful screening (exit 1).
- evidence: {"id":"two-byte-observer","kind":"observer","inputs":[".kogen/intents/exec-setup-token-2byte-escape/controls.json"],"observers":["features/steps/exec-setup-token-2byte-escape__steps.js","features/steps/exec-setup-token-2byte-escape__driver/screen_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/exec-setup-token-2byte-escape__steps.js good","exit":0,"output":"observer accepted the hidden and parsed token\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/exec-setup-token-2byte-escape__steps.js bad","exit":1,"output":"observer rejected the unparsed token after successful screening\n"}]}
