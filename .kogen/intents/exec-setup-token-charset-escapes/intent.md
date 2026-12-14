# Hide charset-styled Claude Code setup tokens

Slug: exec-setup-token-charset-escapes
Model: .kogen/intents/exec-setup-token-charset-escapes/model.qnt invariants=KeepsSuccessScreenPrivate,CapturesAcrossSplits seed=1 samples=100 steps=8
Acceptance:
- .kogen/intents/exec-setup-token-charset-escapes/acceptance.feature
- features/steps/exec-setup-token-charset-escapes__steps.js
- features/steps/exec-setup-token-charset-escapes__driver/screen_test.go.txt

In `executor/claudecode/setup_token.go`, extend the setup-token stdout screen and parser beyond CSI and OSC to recognize three-byte intermediate ESC sequences. A charset reset inside the success heading must not prevent the screen from suppressing the heading and everything after it. The token remains recoverable from capture even when the token text wraps across lines and contains charset resets. Leave the sign-in flow, stderr, and existing stdout behavior outside this fix unchanged. Add no comments, fallbacks, or options.

## Decisions
- In tokenScreen.Write, recognize the visible tokenMarker through three-byte intermediate ESC sequences even when a write splits the sequence. For the reproducer, out does not contain "Your", "OAuth", or "SECRET_TOKEN_VALUE". Preserve the preceding prompt bytes and keep capturing the success screen for parsing. (decision: D1, round 1) (evidence: executor/claudecode/setup_token.go; executor/claudecode/setup_token_test.go) (source: request)
- In parseSetupToken, strip three-byte intermediate ESC sequences throughout setup-token stdout before recognizing the heading and joining token text across lines; return the exact token. Keep existing CSI, OSC, plain and wrapped parsing behavior. (decision: D2, round 1) (evidence: executor/claudecode/setup_token.go; executor/claudecode/setup_token_test.go) (source: request)
- Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. (source: request)
- Reusable modules inside a codebase come before extracting a library. (source: request)
- No AGENTS.md or GEMINI.md files. (source: request)
- No hard limits on time, size or tries anywhere in Kogen; only soft targets. (source: request)

## Source comparison
- Addressed: The report on `main` at `fe400ea` cites `go test -v -run TestReproSetupTokenCharsetEscape ./executor/claudecode`: the success transcript was forwarded and the parse result was empty. The first scenario executes the same synthetic stdout bytes, including `\x1b(B` between `Your ` and `OAuth token`, and checks that only the original prompt is forwarded and the capture yields the exact `sk-ant-oat01-SECRET_TOKEN_VALUE`. The cited test name describes the historical reproduction, not a Build or acceptance dependency.
- Addressed: Wanted 1 maps to D1 and the first two scenarios; the split scenario tests both boundaries inside the three-byte escape. Wanted 2 maps to D2 and the parse result in those scenarios. Wanted 3 maps to D2 and the third scenario, where escapes surround and interrupt a two-line token. Wanted 4 maps to the existing Go suite under Tests.
- Superseded: The CSI/OSC-only recognition in the two named paths no longer defines which bytes are ignored for heading and token recognition. Existing CSI/OSC, plain input, no-marker flush and sign-in behavior are retained, not replaced. No scope change, conflict or omitted requested outcome: the four owner decisions and no-comments, no-fallbacks, no-options boundaries carry through.

## Tests
- Forward the prompt but suppress the charset-styled heading and secret in one write and across both splits in the escape; recover the token from capture: extend `TestTokenScreenStyledMarker` in `executor/claudecode/setup_token_test.go` (regression)
- Recover the exact token when charset resets appear in the marker or in and around the wrapped token body: extend `TestParseSetupToken` in `executor/claudecode/setup_token_test.go` (regression)
- Preserve plain and CSI/OSC behavior, including no-marker flush, and keep `go test ./...` passing: existing `TestTokenScreenHoldsBackTheMarker`, `TestTokenScreenStyledMarker`, `TestParseSetupToken` and configured `go-test` (evidence: executor/claudecode/setup_token_test.go; .kogen/project.yaml) (existing)

## Feasibility
- Go 1.27.2 and Node v24.21.0 were available. The configured Go suite passed on the unchanged tree (probe: exit 0). The real `go test -json -count=1` stream for the existing named `TestTokenScreenStyledMarker` showed its `run` and `pass` events; unchanged Go formatting also passed (probe: exit 0).
- Acceptance calls the real `tokenScreen.Write`, `flush` and `parseSetupToken` through the Shape-owned `TestAcceptanceSetupTokenCharsetEscapes` Go test injected by a scratch overlay. The configured Cucumber runner passes the feature docstring as `SETUP_TOKEN_CHARSET_FIXTURE`. Nothing needs a Claude runtime, a provider, an account, or a Build-created test name. Diagnostics contain only synthetic fixture values. Scratch implementation controls were generated and formatted, and the helper formatting and step syntax were checked (probes: exit 0).
- The Quint probe found a reserved name initially; the corrected model typechecked and sampled both invariants with no violation. The model abstracts the write partitions, prompt and capture; the acceptance checks actual terminal bytes and parsing.
- The final observer accepted the good local transcript result and rejected a wrapped token lost specifically at parsing after successful screening (probes: exits 0 and 1).
- evidence: {"id":"charset-observer","kind":"observer","inputs":[".kogen/intents/exec-setup-token-charset-escapes/controls.json"],"observers":["features/steps/exec-setup-token-charset-escapes__steps.js","features/steps/exec-setup-token-charset-escapes__driver/screen_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/exec-setup-token-charset-escapes__steps.js good","exit":0,"output":"observer accepted the screened and parsed token\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/exec-setup-token-charset-escapes__steps.js bad","exit":1,"output":"observer rejected a lost wrapped token after successful screening\n"}]}
