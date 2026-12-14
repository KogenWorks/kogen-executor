# Redact passwords attached to curl user flags

Slug: exec-redact-attached-user-flags
Model: not applicable — redaction is a stateless string transformation
Acceptance:
- .kogen/intents/exec-redact-attached-user-flags/acceptance.feature
- features/steps/exec-redact-attached-user-flags__steps.js
- features/steps/exec-redact-attached-user-flags__driver/redact_test.go.txt

Stop leaking plaintext passwords in logged curl command strings when a credential is attached directly to `-u` or `-U`. The behavior under test is `redactSecrets(command, nil)` in `executor/claudecode/arguments.go`: it accepts command text with no environment-derived secrets and returns the resulting string. The command text is never executed. Only the attached-credential leak is replaced; existing redaction forms stay supported.

## Decisions
- Attached short flags `-u` (basic auth) and `-U` (proxy auth) accept unquoted, double-quoted and single-quoted username/password credentials for redaction. Replace only the password with `[redacted]`, preserving the flag, username, colon, enclosing quotes and all surrounding text. (source: request)
- Non-credential flags that start with `-u` or `-U` without a colon are left unchanged. (source: request)
- Preserve existing space-separated short and long forms and existing equals-separated forms. (decision: D1, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/basic_auth_test.go; executor/claudecode/proxy_auth_test.go) (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)
- [kogen] No hard limits on time, size or tries: No hard limits on time, size or tries anywhere in Kogen; only soft targets. Reason: a limit that suits a small repository blocks a large one. Decided by Almir in chat on 10 Dec 2026. (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)

## Source comparison
- Addressed: The Problem names `reBasicAuth` and `reProxyAuth` in `executor/claudecode/arguments.go:125-126`; at this checkout the short basic matcher requires whitespace, and the short proxy matcher requires whitespace or `=`. Wanted 1 and 2 are covered by the basic-auth and proxy-auth scenarios and the unquoted basic-auth comparison row. All six flag and quote combinations compare the entire returned text to literal outputs, including `[redacted]` and preserved command text.
- Superseded: The request reports plaintext output on `main` (`dbc9a85`) from `go test -v -run TestReproWakeAttachedUserFlags ./executor/claudecode`. The first two rows of each auth scenario preserve the four historical command inputs and require the corrected outputs; the historical test invocation is evidence, not a required test name.
- Addressed: Wanted 3 is covered by the colon-free comparison rows for `-u`, `-U`, `-url` and `-UTF8`; both auth scenarios also verify that separated forms still redact. Wanted 4 is covered by the package regression cases specified in Tests; the protected acceptance observer does not depend on tests Build must add. The repository decisions and Not wanted constraints are carried in Decisions. No behavior is omitted, no scope is expanded, and the fix and unit cases belong in the unprotected `executor/claudecode` package.

## Tests
- Attached basic-auth credentials redact in all three quote forms: extend `TestRedactBasicAuth` in `executor/claudecode/basic_auth_test.go` with full returned-string expectations, including the reported unquoted and double-quoted inputs (regression)
- Attached proxy-auth credentials redact in all three quote forms: extend `TestProxyBasicAuthRedaction` in `executor/claudecode/proxy_auth_test.go` with full returned-string expectations, including the reported unquoted and single-quoted inputs (regression)
- Colon-free short and prefixed flags stay unchanged: add package unit cases for bare `-u`, bare `-U`, `-url` and `-UTF8` alongside the credential cases (unit)
- Existing separated credentials still redact: retain the existing space- and equals-separated cases in `TestRedactBasicAuth`, `TestProxyBasicAuthRedaction` and `TestToolArgumentsRedactionRules` in `executor/claudecode` (existing)

## Feasibility
- Go 1.27.2 and Node 24.21.0 are available. An exploratory test filter matched nothing; the subsequent focused Go command selecting the existing `TestRedactBasicAuth`, `TestProxyBasicAuthRedaction` and `TestToolArgumentsRedactionRules` passed. The protected Go overlay test calls the real redactor, writing the ordered results as JSON; the JavaScript step compares them with the feature table. The focused observer checks reached the comparison on the current checkout and distinguished correct results from a bad expectation in the last row.
- evidence: {"id":"attached-user-flags-observer","kind":"observer","inputs":["executor/claudecode/arguments.go"],"observers":["features/steps/exec-redact-attached-user-flags__steps.js","features/steps/exec-redact-attached-user-flags__driver/redact_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/exec-redact-attached-user-flags__steps.js '[{\"input\":\"curl -u user:secret\",\"want\":\"curl -u user:[redacted]\"},{\"input\":\"curl -U=\\\"proxy user:proxy pass\\\" https://example.com\",\"want\":\"curl -U=\\\"proxy user:[redacted]\\\" https://example.com\"},{\"input\":\"tool -UTF8\",\"want\":\"tool -UTF8\"}]'","exit":0,"output":"matched redacted commands\n"},{"name":"bad","command":"node features/steps/exec-redact-attached-user-flags__steps.js '[{\"input\":\"curl -u user:secret\",\"want\":\"curl -u user:[redacted]\"},{\"input\":\"curl -U=\\\"proxy user:proxy pass\\\" https://example.com\",\"want\":\"curl -U=\\\"proxy user:[redacted]\\\" https://example.com\"},{\"input\":\"tool -UTF8\",\"want\":\"tool -U[redacted]\"}]'","exit":1,"output":"TestAttachedUserFlagsAcceptance in ./executor/claudecode: got [\"curl -u user:[redacted]\",\"curl -U=\\\"proxy user:[redacted]\\\" https://example.com\",\"tool -UTF8\"], want [\"curl -u user:[redacted]\",\"curl -U=\\\"proxy user:[redacted]\\\" https://example.com\",\"tool -U[redacted]\"]\n"}]}
