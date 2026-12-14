# Keep setup tokens private with ANSI nF escapes

Slug: exec-setup-token-nf-escapes
Model: .kogen/intents/exec-setup-token-nf-escapes/model.qnt invariants=EscapeWaitsForFinal,TerminalKeepsSuccessPrivate,MarkerCutsAtCompletion,CaptureKeepsEveryByte seed=1 samples=100 steps=10
Acceptance:
- .kogen/intents/exec-setup-token-nf-escapes/acceptance.feature
- features/steps/exec-setup-token-nf-escapes__steps.js
- features/steps/exec-setup-token-nf-escapes__driver/screen_test.go.txt

In `executor/claudecode/setup_token.go`, replace the single-intermediate limit in setup-token stdout screening and parsing so nF escapes cannot prevent marker recognition or token recovery. Keep the change local to those outcomes and their regression tests. No new comments, fallbacks, options, or unrelated work.

## Decisions
- `tokenScreen.Write` consumes ANSI nF escape sequences for marker matching: ESC, one or more intermediate bytes (`0x20..0x2F`), then one final byte (`0x30..0x7E`). It holds incomplete trailing nF sequences across chunk boundaries. It preserves safe prompt bytes as received and leaves capture unchanged. (decision: D1, round 1) (evidence: executor/claudecode/setup_token.go) (source: request)
- `terminalEscapes` strips nF sequences matching `\x1b[ -/]+[0-~]` so `parseSetupToken` extracts the exact token when such escapes appear in the marker or token lines. CSI, OSC, short escapes, and the other parsing rules stay unchanged. (decision: D2, round 1) (evidence: executor/claudecode/setup_token.go; executor/claudecode/setup_token_test.go) (source: request)
- Feeding the reported transcript, both in one write and split across writes inside the escape, never writes the token to `out`, and `parseSetupToken` returns the exact token. (decision: D3, round 1) (evidence: executor/claudecode/setup_token.go) (source: request)
- Reusable modules inside a codebase come before extracting a library. (source: request)
- No AGENTS.md or GEMINI.md files. (source: request)
- Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. (source: request)
- Shaper choice for acceptance only: `writes` supplies the input chunks; `outAfterWrites`, `outAfterFlush`, and `token` describe expected writer and parser results in the fixture. `SETUP_TOKEN_NF_FIXTURES` carries the fixtures to the Intent-owned `TestAcceptanceSetupTokenNF` observer. These names are local to the acceptance harness, not product fields, settings, or Build requirements. The assertions compare only the observed output and token. (source: request)

## Source comparison
- Addressed: The report records a leak (`leaked=true`) and an empty parse result on `main` (`df2eaef`) in `go test ./executor/claudecode`. The first two scenarios use the identical synthetic transcript, with `\x1b$(B` in `Your OAuth token`, and require the opposite result: `out` contains only the prompt, and the returned token is exactly `sk-oat01-secret123`. The second scenario splits inside the escape before and between intermediates and before its final byte.
- Addressed: Wanted 1 maps to D1 and the split and unfinished-sequence scenarios, including a run of more than two intermediates. Wanted 2 maps to D2, the marker scenarios and the token-line scenario, which requires exact recovery when only the token contains an escape. Wanted 3 maps to D3 and the first two scenarios. Wanted 4 maps to the package unit regressions and `go test ./...` in Tests.
- Superseded: Only the single-intermediate limit in `tokenScreen.Write` and `terminalEscapes` is replaced. Single-intermediate sequences remain valid. The three owner decisions and the request's no-comments, no-fallbacks, no-options scope are retained. The README suite and configured checks remain in force; no protected configuration edit is needed.

## Tests
- nF in the success marker never leaks the reported token in whole or split writes, and incomplete nF stays buffered until its final byte: add regression cases to `TestTokenScreenStyledMarker` for the report and the incomplete prompt escape (evidence: executor/claudecode/setup_token_test.go) (regression)
- nF in the marker or token lines does not alter the parsed token: add cases to `TestParseSetupToken` covering both positions (evidence: executor/claudecode/setup_token_test.go) (unit)
- Existing escape and no-marker behavior remains intact and the package regressions pass under `go test ./...`: retain the existing tests and configured `go-test` check (evidence: executor/claudecode/setup_token_test.go; .kogen/project.yaml) (existing)

## Feasibility
- `executor/claudecode/setup_token.go` and `executor/claudecode/setup_token_test.go` are outside the protected baseline. The fix needs no change to `SetupToken`, stderr, runtime installation, provider sign-in, or configuration (evidence: executor/claudecode/setup_token.go; executor/claudecode/setup_token_test.go; .kogen/project.yaml).
- The acceptance step decodes the JSON docstring and passes the ordered `writes`, `outAfterWrites`, `outAfterFlush` and `token` to the Intent-owned test using `SETUP_TOKEN_NF_FIXTURES`. It runs `go test -json -overlay <temporary-overlay> -count=1 -run '^TestAcceptanceSetupTokenNF$' ./executor/claudecode`; the unchanged package plus the overlay exposes `(*tokenScreen).Write([]byte) (int, error)`, `(*tokenScreen).flush()`, and `parseSetupToken(string) string` to the test. The step requires one named run and pass with no skip. Only synthetic stdout is used, not a live runtime or sign-in.
- Go 1.27.2 and Node v24.21.0 were available. The existing focused Go tests passed, and a real `go test -json` run of `TestTokenScreenStyledMarker` emitted named run and pass events (probes 1–2: exit 0). The configured `GOFLAGS=-trimpath go test ./...` passed on the unchanged tree (probe 7: exit 0).
- The control map was generated from the current `setup_token.go` for the correct behavior and independently wrong screen, hold, intermediate count and parser behavior (probe 3: exit 0). The Go helper was gofmt-clean, the JS parsed, and the Quint model typechecked and sampled with no violation (probe 4: exit 0). The model abstracts the styled marker's chunk transitions; the scenarios check exact stdout and token text.
- The final observer accepted the good transcripts (probe 5: exit 0) and independently rejected premature terminal output and a parsing failure after successful screening (probe 6: exit 1 as expected).
- evidence: {"id":"nf-observer","kind":"observer","inputs":[".kogen/intents/exec-setup-token-nf-escapes/acceptance.feature",".kogen/intents/exec-setup-token-nf-escapes/controls.json"],"observers":["features/steps/exec-setup-token-nf-escapes__steps.js","features/steps/exec-setup-token-nf-escapes__driver/screen_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/exec-setup-token-nf-escapes__steps.js good","exit":0,"output":"observer accepted the screened and parsed transcripts\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/exec-setup-token-nf-escapes__steps.js bad","exit":1,"output":"observer rejected premature output and token loss independently\n"}]}
