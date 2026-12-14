# Redact sensitive attached and proxy headers

Slug: exec-redact-attached-h-proxy-hdr
Model: not applicable — redaction is a stateless string transformation
Acceptance:
- .kogen/intents/exec-redact-attached-h-proxy-hdr/acceptance.feature
- features/steps/exec-redact-attached-h-proxy-hdr__steps.js
- features/steps/exec-redact-attached-h-proxy-hdr__driver/redact_test.go.txt

Close the leak of sensitive header values from logged command text. The behavior under test is `redactSecrets(command, nil)` in `executor/claudecode/arguments.go`: it takes the command text with no supplied environment-derived secrets and returns the resulting string. Acceptance compares the complete returned string; neither curl nor a model is invoked. Existing redaction behavior outside the named flag forms remains supported.

## Decisions
- Apply the existing header sensitivity rules to single- and double-quoted arguments immediately attached to `-H` and to single- and double-quoted `--proxy-header` arguments separated by whitespace or `=`. Replace the entire sensitive value with `[redacted]`, retaining the flag, separator, header name, colon, leading header-value whitespace, quote style and surrounding text. (decision: D1, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (source: request)
- Non-sensitive headers in these forms remain unredacted; independent redaction rules for other secrets are unchanged. (source: request)
- [all components] Every model call goes through kogen-executor: Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. Reason: kogen-doctor was built calling OpenAI's API with a key and cannot run on any host. Decided by Almir in chat on 9 Dec 2026, restated 11 Dec 2026. (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)

## Source comparison
- Addressed: The Problem identifies `reHeader` at `executor/claudecode/arguments.go:123`; the checkout confirms the short flag's whitespace requirement and absence of the proxy flag (evidence: executor/claudecode/arguments.go). The three double-quoted sensitive rows in `acceptance.feature` retain verbatim the reproducing command strings reported on `main` (`62662d2`) with `go test ./executor/claudecode -run TestReproExec -v`. `TestReproExec` names the historical reproduction, not a required package test name.
- Addressed: Wanted 1's `-H"..."` and `-H'...'` forms and both `--proxy-header` forms are covered by D1 and the sensitive rows of all four scenarios; each uses `X-Custom-Auth` with a value containing a space. Wanted 2 is checked by the `Accept: application/json` rows for each flag form and quote style, using full returned-string equality. Wanted 3 is carried by the focused package unit-test requirements below; acceptance exercises the redactor independently of the Build's tests.
- Addressed: The three owner decisions and the Not wanted boundary are retained in Decisions. The fix and unit coverage belong in the unprotected `executor/claudecode` package; the Intent does not retire a supported form or widen the redaction policy. No requested behavior is omitted, conflicting or superseded.

## Tests
- Sensitive headers redact for both attached short quote styles and both proxy separators: unit coverage in `executor/claudecode` verifies the complete returned strings for the reported inputs and the single-quoted forms (regression)
- Non-sensitive headers remain unchanged for the same forms: unit coverage in `executor/claudecode` verifies the complete unchanged returned strings for the `Accept` cases (unit)
- Existing quoted `-H` and `--header` forms still redact or preserve values as before: retain `TestToolArgumentsRedactionRules` (evidence: executor/claudecode/arguments_test.go) (existing)

## Feasibility
- Go 1.27.2 and Node 24.21.0 are available, and the existing `TestRedactDottedSecretNames` ran and passed. The proof overlays are scoped to the existing redactor. The test helper is added to the package through a temporary Go overlay and reports an ordered JSON array; an absent output file fails even if the binary exits successfully. A focused observer check reached the comparison and rejected a wrong expectation in the last row.
- evidence: {"id":"header-redaction-observer","kind":"observer","inputs":["executor/claudecode/arguments.go"],"observers":["features/steps/exec-redact-attached-h-proxy-hdr__steps.js","features/steps/exec-redact-attached-h-proxy-hdr__driver/redact_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/exec-redact-attached-h-proxy-hdr__steps.js '[{\"input\":\"curl --header=\\\"X-Custom-Auth: secret val\\\"\",\"want\":\"curl --header=\\\"X-Custom-Auth: [redacted]\\\"\"},{\"input\":\"curl --proxy-header=\\\"Accept: application/json\\\"\",\"want\":\"curl --proxy-header=\\\"Accept: application/json\\\"\"}]'","exit":0,"output":"matched redacted commands\n"},{"name":"bad","command":"node features/steps/exec-redact-attached-h-proxy-hdr__steps.js '[{\"input\":\"curl --header=\\\"X-Custom-Auth: secret val\\\"\",\"want\":\"curl --header=\\\"X-Custom-Auth: [redacted]\\\"\"},{\"input\":\"curl --proxy-header=\\\"Accept: application/json\\\"\",\"want\":\"curl --proxy-header=\\\"Accept: [redacted]\\\"\"}]'","exit":1,"output":"./executor/claudecode TestAttachedAndProxyHeadersAcceptance:\n\"curl --proxy-header=\\\"Accept: application/json\\\"\": got \"curl --proxy-header=\\\"Accept: application/json\\\"\", want \"curl --proxy-header=\\\"Accept: [redacted]\\\"\"\n"}]}
