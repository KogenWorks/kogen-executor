# Preserve arguments after proxy credentials

Slug: exec-proxy-auth-single-quote
Model: not applicable — redaction is a stateless string transformation
Acceptance:
- .kogen/intents/exec-proxy-auth-single-quote/acceptance.feature
- features/steps/exec-proxy-auth-single-quote__steps.js
- features/steps/exec-proxy-auth-single-quote__driver/driver_test.go.txt

Fix `redactSecrets(command, nil)` in `executor/claudecode` so a trailing literal backslash in a single-quoted proxy password does not cause redaction to swallow following arguments. The result is the command text with only the password replaced by `[redacted]`. The command is not executed.

## Decisions
- For `-U`, `--proxy-user` and `--proxy-user=`, a single quote closes a single-quoted credential even after a backslash. A trailing backslash is part of the password. Preserve the option, separator, username, colon, enclosing quotes and following text byte for byte in the requested cases. (source: request)
- Preserve password redaction for double-quoted proxy credentials containing escaped double quotes and for unquoted proxy credentials. (evidence: executor/claudecode/arguments.go; executor/claudecode/proxy_auth_test.go) (source: request)
- Reusable modules inside a codebase come before extracting a library. (source: request)
- No AGENTS.md or GEMINI.md files. (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)

## Source comparison
- Addressed: The reported `reProxyAuth` overmatch in `executor/claudecode/arguments.go:126` and Wanted 1 and 2 map to the first three rows of “Redact only the proxy password.” They carry the exact reproducing command and both long-option forms, comparing the entire output, including the untouched URL and data argument. The reported `go test -v -run TestReproProxyAuthSingleQuote .` invocation is historical reproduction context, not a requirement for a separately named test.
- Addressed: Wanted 3 maps to the final two rows, including the supplied escaped-double-quote input and an existing unquoted example (`executor/claudecode/proxy_auth_test.go`). Wanted 4 maps to the regression coverage in Tests and the repository's full `go test ./...` check (`.kogen/project.yaml`). The acceptance driver is independent of the implementation's regression tests.
- Superseded: The previous `executor-redact-proxy-user-basic-auth` Intent's “Escaped quotes inside proxy credentials” single-quote expectations and the `escaped single` unit case in `executor/claudecode/proxy_auth_test.go` assume a backslash escapes a quote within single quotes. That expectation conflicts with the corrected single-quote boundary. Replace the obsolete unit case with the requested regression coverage; leave the historical Intent artifacts intact. Double-quote escape behavior and the other proxy cases remain supported.
- Addressed: Both repository decisions and all exclusions are explicit in Decisions. The fix and unit coverage stay in `executor/claudecode`; unrelated redaction and configuration are out of scope. No requested outcome is omitted.

## Tests
- A trailing backslash in a single-quoted proxy password is redacted without consuming later arguments for all three requested option forms: replace the superseded `escaped single` case in `TestProxyBasicAuthRedaction` with the three full-output cases from acceptance (regression)
- Escaped double quotes in double-quoted passwords and unquoted proxy passwords still redact: keep the existing output cases in `TestProxyBasicAuthRedaction` (existing)

## Feasibility
- Go 1.27.2 and Node are available. An initial guessed test selector ran no tests; the exact tracked `TestProxyBasicAuthRedaction` selector ran and passed on the baseline, including the superseded single-quote case. The correct scratch control and updated unit cases passed `go test ./...`.
- The isolated Go fixture is compiled into a temporary test binary and passes command strings to the real redactor with nil environment values. Node reads the result and compares the ordered strings exactly. The observer controls exercise preserved behavior independently of the missing-feature rows; the final observer emits just the comparison result, not dependency-download output or the assertion library's diff.
- evidence: {"id":"proxy-command-observer","kind":"observer","inputs":["executor/claudecode/arguments.go"],"observers":["features/steps/exec-proxy-auth-single-quote__steps.js","features/steps/exec-proxy-auth-single-quote__driver/driver_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/exec-proxy-auth-single-quote__steps.js '[{\"input\":\"curl -U \\\"user:pa\\\\\\\"ss\\\"\",\"want\":\"curl -U \\\"user:[redacted]\\\"\"},{\"input\":\"curl -U user:pass https://example.com\",\"want\":\"curl -U user:[redacted] https://example.com\"}]'","exit":0,"output":"matched commands\n"},{"name":"bad","command":"node features/steps/exec-proxy-auth-single-quote__steps.js '[{\"input\":\"curl -U \\\"user:pa\\\\\\\"ss\\\"\",\"want\":\"curl -U \\\"user:[redacted]\\\"\"},{\"input\":\"curl -U user:pass https://example.com\",\"want\":\"curl -U user:pass https://example.com\"}]'","exit":1,"output":"TestExecProxyAuthSingleQuoteAcceptance in ./executor/claudecode: got [\"curl -U \\\"user:[redacted]\\\"\",\"curl -U user:[redacted] https://example.com\"] want [\"curl -U \\\"user:[redacted]\\\"\",\"curl -U user:pass https://example.com\"]\n"}]}
