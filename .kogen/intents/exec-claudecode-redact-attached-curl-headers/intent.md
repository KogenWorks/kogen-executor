# Redact unquoted attached curl headers

Slug: exec-claudecode-redact-attached-curl-headers
Model: not applicable — redaction is a stateless string transformation
Acceptance:
- .kogen/intents/exec-claudecode-redact-attached-curl-headers/acceptance.feature
- features/steps/exec-claudecode-redact-attached-curl-headers__steps.js
- features/steps/exec-claudecode-redact-attached-curl-headers__driver/redact_test.go.txt

Fix redaction of unquoted curl headers immediately attached to `-H` in Claude Code tool arguments. The interface under test is `redactSecrets(command, nil)` in `executor/claudecode/arguments.go`: it accepts the command as text, with no supplied environment-derived secret values, and returns a string (evidence: executor/claudecode/arguments.go). The command is not executed. Replace only the behavior that leaks the attached header value or redacts the next argument. No other flag forms or redaction rules change.

## Decisions
- For the requested unquoted attached `-H` headers, apply the existing header sensitivity policy and replace the sensitive value with `[redacted]`, preserving the flag, header name, colon and following URL. The escaped space in the reported Bearer value is part of that value, not the end of the argument. None of the four sensitive cases may retain the supplied credential, and all must preserve the URL. (evidence: executor/claudecode/arguments.go; executor/claudecode/attached_proxy_headers_test.go) (source: request)
- Keep the non-secret attached header unchanged. Keep existing quoted-header redaction behavior unchanged. (evidence: executor/claudecode/attached_proxy_headers_test.go; executor/claudecode/arguments_test.go) (source: request)
- Add unit tests for the five requested unquoted attached-header cases in a new test file under `executor/claudecode/`. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)
- [kogen] No hard limits on time, size or tries: No hard limits on time, size or tries anywhere in Kogen; only soft targets. Reason: a limit that suits a small repository blocks a large one. Decided by Almir in chat on 10 Dec 2026. (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)

## Source comparison
- Addressed: The Problem reports that `reHeader` at `executor/claudecode/arguments.go:123` misses unquoted attached values, so generic pair and option redaction can leak the credential or mask the URL. The quoted-only matcher and later passes are present in the checkout (evidence: executor/claudecode/arguments.go). The first two acceptance rows execute the exact repro inputs from `9f8cb3d` and assert the corrected output rather than the historical leak and URL corruption. `go test -v ./executor/claudecode -run TestReproAttachedHeader` is the historical reproduction command, not the required name of the new unit test.
- Addressed: Wanted 1 and 2 are the first four acceptance rows (escaped-space Bearer, plain Authorization, Token, Secret). Full-string comparison checks both removal of the credential and preservation of `https://example.com`. Wanted 3 is the byte-for-byte Accept row. Wanted 4 is covered by the new-file requirement in Decisions and Tests, plus the quoted acceptance rows and retained quoted unit coverage.
- Addressed: Decisions carry the three owner decisions and all Not wanted restrictions. The edit and new unit file belong in the unprotected `executor/claudecode/` package. No requested outcome is omitted, conflicting or superseded; no protected project configuration edit is needed.

## Tests
- Escaped-space Authorization redacts the whole value and preserves the URL: add a case to the new `executor/claudecode/` test file calling `redactSecrets` with the acceptance input and checking the complete returned string (regression)
- Plain Authorization, Token and Secret redact the value and preserve the URL: add one case per header to the same new unit test file, checking each complete returned string (regression)
- Non-secret attached Accept is unchanged: include its acceptance input in the same new unit test file and check byte-for-byte identity (unit)
- Quoted header handling does not change: retain `TestToolArgumentsRedactionRules` and `TestRedactAttachedAndProxyHeaders` (evidence: executor/claudecode/arguments_test.go; executor/claudecode/attached_proxy_headers_test.go) (existing)

## Feasibility
- Go 1.27.2 and Node 24.21.0 are available, and both existing quoted-header tests passed (probe exit 0). The acceptance helper calls the real redactor through a same-package Go test overlay in the configured Cucumber run (evidence: .kogen/project.yaml). It passes command text as JSON and requires a results file from the executed test.
- A first scratch control generator had a Python syntax error; the next produced an invalid regexp. The corrected scratch overlay compiled, formatted cleanly, and passed the new focused regression and both existing coverage tests (probe exit 0). These overlays are proof fixtures, not a delivered implementation.
- The final observer bytes accepted the known-good public and quoted cases on the baseline and rejected a wrong expectation in the later quoted row (good exit 0, bad exit 1), independent of the missing unquoted redaction.
- evidence: {"id":"attached-header-observer","kind":"observer","inputs":["executor/claudecode/arguments.go"],"observers":["features/steps/exec-claudecode-redact-attached-curl-headers__steps.js","features/steps/exec-claudecode-redact-attached-curl-headers__driver/redact_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/exec-claudecode-redact-attached-curl-headers__steps.js '[{\"input\":\"curl -HAccept:application/json https://example.com\",\"want\":\"curl -HAccept:application/json https://example.com\"},{\"input\":\"curl --header=\\\"X-Auth: fixtureTail\\\" h\",\"want\":\"curl --header=\\\"X-Auth: [redacted]\\\" h\"}]'","exit":0,"output":"matched redacted commands\n"},{"name":"bad","command":"node features/steps/exec-claudecode-redact-attached-curl-headers__steps.js '[{\"input\":\"curl -HAccept:application/json https://example.com\",\"want\":\"curl -HAccept:application/json https://example.com\"},{\"input\":\"curl --header=\\\"X-Auth: fixtureTail\\\" h\",\"want\":\"curl --header=\\\"X-Auth: fixtureTail\\\" h\"}]'","exit":1,"output":"./executor/claudecode TestAttachedCurlHeadersAcceptance:\n\"curl --header=\\\"X-Auth: fixtureTail\\\" h\": got \"curl --header=\\\"X-Auth: [redacted]\\\" h\", want \"curl --header=\\\"X-Auth: fixtureTail\\\" h\"\n"}]}
