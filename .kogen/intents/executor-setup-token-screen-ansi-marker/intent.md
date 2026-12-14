# Keep ANSI-styled setup tokens off the terminal

Slug: executor-setup-token-screen-ansi-marker
Model: .kogen/intents/executor-setup-token-screen-ansi-marker/model.qnt invariants=CutKeepsOnlyPrompt,CutKeepsCapture,NoMarkerFlushes seed=1 samples=100 steps=10
Acceptance:
- .kogen/intents/executor-setup-token-screen-ansi-marker/acceptance.feature
- features/steps/executor-setup-token-screen-ansi-marker__steps.js
- features/steps/executor-setup-token-screen-ansi-marker__driver/screen_test.go.txt

In `executor/claudecode/setup_token.go`, replace raw-only `tokenMarker` detection on `claude setup-token` stdout. An ANSI-styled success heading can currently bypass the screen filter even though `parseSetupToken` recognizes it. Match `"Your OAuth token"` in the text outside ANSI CSI and OSC sequences, even when writes split the heading or an escape. Preserve prompt and sign-in URL bytes as they arrive. Once the marker starts, it and the subsequent success output stay off the terminal, while capture still lets `parseSetupToken` return the token. If `flush()` runs without a marker, all remaining stdout goes to `out` unchanged.

This changes only setup-token stdout screening and its focused tests. Keep the existing capture contract, parser behavior, plain-marker handling, stderr and runtime behavior. Add no comments, fallbacks, options, or unrelated work. The model describes the visible-output cutoff, continued capture and the no-marker flush at the level of abstract stream pieces; Gherkin checks actual bytes and partitions.

## Decisions
- `tokenScreen` detects `tokenMarker` even when ANSI CSI or OSC escape sequences appear inside or around `Your OAuth token`, and stops forwarding bytes to `out` at or before the marker so the OAuth token is never written to `out` (including across arbitrary `Write` chunk boundaries). Use the CSI and OSC forms accepted by `parseSetupToken`, including both BEL and ESC-backslash OSC terminators. (decision: D1, round 1) (evidence: executor/claudecode/setup_token.go) (source: request)
- Output preceding the marker (prompts and sign-in URL) continues to be forwarded to `out` as before, and `parseSetupToken` keeps parsing the full captured token. Preserve the bytes of safe output, not a stripped rendering. (decision: D2, round 1) (evidence: executor/claudecode/setup_token.go; executor/claudecode/setup_token_test.go) (source: request)
- When no `tokenMarker` appears before `flush()`, all non-marker output is flushed to `out`. Text inside an OSC sequence does not count as a visible marker. (decision: D3, round 1) (evidence: executor/claudecode/setup_token.go; executor/claudecode/setup_token_test.go) (source: request)
- Preserve the supplied owner decisions: every model call goes through kogen-executor and its subscription sign-ins; no other component calls a provider API or reads a provider API key. No hard limits on time, size or tries; only soft targets. Reusable modules inside the codebase come before extracting a library. No AGENTS.md or GEMINI.md files. (source: request)
- Acceptance fixture choice only: run the Shape-owned overlay test `TestAcceptanceSetupTokenScreenANSI` and pass its JSON fixture in `TOKEN_SCREEN_ACCEPTANCE_INPUT`. Fixture keys `stdout`, `writes`, `prompt`, `beforeMarker`, and `token` define the synthetic stream, partition choice, required prompt, allowed output prefix and expected parser result. These are test harness names and data, not product interfaces, options or required Build test names; acceptance asserts only terminal and parser behavior. (evidence: executor/claudecode/setup_token.go; .kogen/project.yaml) (source: request)

## Source comparison
- Addressed: The report identifies `tokenScreen.Write` and `parseSetupToken` in `executor/claudecode/setup_token.go` and records `go test -v -run TestReproTokenScreenANSI ./executor/claudecode` as its reproducer. The first scenario feeds the identical CSI stream in one write and asserts the same parsed synthetic token but reverses the reported leak. The historical test name identifies the repro, not a new dependency.
- Addressed: Wanted 1 and 2 are covered by D1–D2 and the first two scenarios. The second scenario preserves a styled sign-in URL and tries every two-way byte split plus one-byte writes, including splits inside CSI and OSC syntax and separate token writes after cutoff. The screen may cut at a leading marker style escape instead of printing it; it cannot cut off the prompt or let the marker text through.
- Addressed: Wanted 3 is D3 and the final scenario, where an OSC payload is not visible marker text and a trailing partial marker still flushes in full. Wanted 4 is the explicit Go unit regression under Tests; the acceptance overlay exercises the actual writer, flush and parser independently of what the Build names its tests.
- Addressed: The no-comments, no-fallbacks, no-options exclusions and four owner decisions carry through without changing any wider behavior. Nothing requested is omitted or conflicts. The raw-only marker test in production is superseded; plain marker behavior remains supported.

## Tests
- CSI-styled marker in a single write and CSI/OSC-styled marker split across writes never reach `out` or expose the token, while the capture parses: extend `TestTokenScreenHoldsBackTheMarker` or add a focused table-driven regression beside it in `executor/claudecode/setup_token_test.go` (regression)
- Prompt and sign-in URL remain available before flush, unchanged: assert the forwarded prefix in the styled-marker unit regression (unit)
- No complete visible marker means no bytes are lost at flush, including a partial candidate: extend the existing no-marker coverage in `TestTokenScreenHoldsBackTheMarker` (unit)
- Existing plain marker and parse cases stay supported: `TestTokenScreenHoldsBackTheMarker` and `TestParseSetupToken` (existing)

## Feasibility
- Go 1.27.2 ran the existing named screen test with `-json -count=1`; its actual stream includes the selected test's `run` and `pass` events. The acceptance driver uses a Go overlay for its one named test and the configured Cucumber runner, with no live runtime, sign-in or provider call. (probe: exit 0)
- The first model typecheck found a reserved keyword; it was renamed. The final model typechecked and ran the three invariants together without a sampled violation. (probes: exits 1 then 0)
- Generated scratch-only implementation controls and checked Go formatting of the helper and overlay sources. They are proof fixtures, not a prescribed implementation. (probes: exit 0)
- Final-byte observer probes accepted the good overlay and rejected an otherwise correctly screened stream that lost its captured token after cutoff. (probes: exits 0 and 1)
- evidence: {"id":"screen-observer","kind":"observer","inputs":[".kogen/intents/executor-setup-token-screen-ansi-marker/controls.json"],"observers":["features/steps/executor-setup-token-screen-ansi-marker__steps.js","features/steps/executor-setup-token-screen-ansi-marker__driver/screen_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/executor-setup-token-screen-ansi-marker__steps.js good","exit":0,"output":"screen observer accepted intact capture\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/executor-setup-token-screen-ansi-marker__steps.js bad","exit":1,"output":"screen observer rejected lost capture\n"}]}
