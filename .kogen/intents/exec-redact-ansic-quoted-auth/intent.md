# Redact ANSI-C quoted auth passwords

Slug: exec-redact-ansic-quoted-auth
Model: not applicable — redaction is a stateless string transformation
Acceptance:
- .kogen/intents/exec-redact-ansic-quoted-auth/acceptance.feature
- features/steps/exec-redact-ansic-quoted-auth__steps.js
- features/steps/exec-redact-ansic-quoted-auth__driver/redact_test.go.txt

Close the password leak in logged tool arguments by fixing `redactSecrets` in `executor/claudecode/arguments.go`. The fix replaces plaintext ANSI-C quoted passwords in logged output; it does not change executed commands or retire other credential forms. The package function `redactSecrets(command, nil)` accepts command text and returns redacted text. Acceptance observes the `command` string in the object returned by `toolArguments` for a single-field input object with key `command` and a nil environment. The configured Cucumber runner uses the repository Go toolchain; the table supplies synthetic strings and their literal expected outputs.

## Decisions
- Redact the password portion of ANSI-C quoted `$'user:password'` credentials passed with `-u`, `--user`, `-U`, and `--proxy-user`, both space-separated and `=`-attached forms, and attached `-u$'...'` and `-U$'...'`. An escaped single quote (`\'`) inside the password is not its closing quote. (source: request)
- Keep the username and surrounding quoting structure readable while no password text remains. Replace only the password with `[redacted]`, preserving the option, separator, colon, `$'` opener, closing quote and surrounding command text. (source: request)
- Observe the logged command through toolArguments with no environment-derived secrets, without executing the command text. (decision: D1, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/stream.go) (source: request)
- Keep existing double-quoted, single-quoted and unquoted credential redaction unchanged. (evidence: executor/claudecode/arguments.go; executor/claudecode/basic_auth_test.go; executor/claudecode/proxy_auth_test.go) (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. Decided by Almir in chat on 10 Dec 2026. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. Decided by Almir in chat on 11 Dec 2026. (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)

## Source comparison
- Addressed: The Problem identifies `reBasicAuth` and `reProxyAuth` in `executor/claudecode/arguments.go:125-126`; current patterns omit ANSI-C quoting even though `argValue` accepts it at line 120. Wanted 1 maps to all ten flag and separator forms in the executable table. All four verbatim inputs from the reported `main` (`622a8ef`) reproduction, `go test -v ./executor/claudecode -run TestReproAnsiCQuotedAuthRedaction`, are the first four rows. The historical test invocation is evidence, not a required test name.
- Addressed: Wanted 2 maps to full command equality in every row, including the requested `curl` example and rows with an escaped single quote and password text on both sides of it. Expected strings retain the username, raw delimiters and surrounding text; neither reported plaintext password is present in any expected output.
- Addressed: Wanted 3 maps to focused regressions in the existing basic- and proxy-auth unit tests under `executor/claudecode/`; they include escaped quotes for all four flags. Decisions carries both owner decisions and the Not wanted boundaries. No requested behavior is omitted, conflicted with or superseded; only the currently leaking output is replaced. No implementation or unit test needs a protected path edit.

## Tests
- ANSI-C quoted basic-auth passwords are fully replaced without changing the rest of the text: extend `TestRedactBasicAuth` in `executor/claudecode/basic_auth_test.go` to cover `-u` and `--user` in the requested forms, including escaped single quotes in passwords for both options (regression)
- ANSI-C quoted proxy-auth passwords are fully replaced without changing the rest of the text: extend `TestProxyBasicAuthRedaction` in `executor/claudecode/proxy_auth_test.go` to cover `-U` and `--proxy-user` in the requested forms, including escaped single quotes in passwords for both options (regression)
- Existing double-quoted, single-quoted and unquoted redaction remains: retain the existing cases of `TestRedactBasicAuth` and `TestProxyBasicAuthRedaction` (existing)

## Feasibility
- Go 1.27.2 and Node 24.21.0 were available. The focused existing redaction tests passed on the unchanged implementation. The protected overlay test compiled and exercised the real logging transform: on a matching basic/proxy control the full comparison passed, and changing the last expected command to leave a password visible made it fail at that comparison. The implementation control patches are proof artifacts only.
- evidence: {"id":"ansic-auth-observer","kind":"observer","inputs":["executor/claudecode/arguments.go"],"observers":["features/steps/exec-redact-ansic-quoted-auth__steps.js","features/steps/exec-redact-ansic-quoted-auth__driver/redact_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/exec-redact-ansic-quoted-auth__steps.js '[{\"input\":\"curl -u \\\"alice:fixture\\\" https://example.com\",\"want\":\"curl -u \\\"alice:[redacted]\\\" https://example.com\"},{\"input\":\"curl -U=proxyuser:fixture\",\"want\":\"curl -U=proxyuser:[redacted]\"}]'","exit":0,"output":"matched redacted commands\n"},{"name":"bad","command":"node features/steps/exec-redact-ansic-quoted-auth__steps.js '[{\"input\":\"curl -u \\\"alice:fixture\\\" https://example.com\",\"want\":\"curl -u \\\"alice:[redacted]\\\" https://example.com\"},{\"input\":\"curl -U=proxyuser:fixture\",\"want\":\"curl -U=proxyuser:fixture\"}]'","exit":1,"output":"TestANSICQuotedAuthAcceptance in ./executor/claudecode: got [\"curl -u \\\"alice:[redacted]\\\" https://example.com\",\"curl -U=proxyuser:[redacted]\"], want [\"curl -u \\\"alice:[redacted]\\\" https://example.com\",\"curl -U=proxyuser:fixture\"]\n"}]}
