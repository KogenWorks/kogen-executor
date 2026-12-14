# Redact passwords after escaped usernames

Slug: exec-basic-auth-escaped-quote
Model: not applicable — redaction is a stateless string transformation
Acceptance:
- .kogen/intents/exec-basic-auth-escaped-quote/acceptance.feature
- features/steps/exec-basic-auth-escaped-quote__steps.js
- features/steps/exec-basic-auth-escaped-quote__driver/redact_test.go.txt

Fix basic-auth redaction in `executor/claudecode`. For the affected command text, `redactSecrets(command, nil)` returns the entire command string with only the password replaced by `[redacted]`. The text is not executed. The only behavior change is how the double-quoted basic-auth username is matched.

## Decisions
- `reBasicAuth` handles escaped characters in double-quoted `-u` and `--user` usernames the same way `reProxyAuth` handles them, including escaped quotes and escaped backslashes. This also applies to the double-quoted `--user=...` form. Preserve the username and its escapes, the option and its separator, the colon, the enclosing quotes and the following arguments byte for byte. (evidence: executor/claudecode/arguments.go) (source: request)
- Existing `-u` and `--user` redaction continues to pass for unquoted, single-quoted, double-quoted, empty-username and `--user=...` credentials. Proxy and other redaction behavior is unchanged. (evidence: executor/claudecode/arguments.go; executor/claudecode/basic_auth_test.go; executor/claudecode/arguments_test.go) (source: request)
- Reusable modules inside a codebase come before extracting a library. (source: request)
- No AGENTS.md or GEMINI.md files. (source: request)
- Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)

## Source comparison
- Addressed: Wanted 1 and 2 and the `reBasicAuth` leak in `executor/claudecode/arguments.go:125` are covered by the first six rows of “Redact only the basic auth password.” The first row contains the exact reproducer and corrected output; the rest cover both escape types and both long-option spellings. The table compares complete command strings, so keeping the username spelling and following arguments is part of every comparison. The `reProxyAuth` reference on line 126 defines the requested username escape behavior, not a change to proxy authentication.
- Superseded: The reported unredacted return on `main` (`e12f8cf`) is the failure replaced by the first row's redacted result. The supplied `go test -v ./executor/claudecode -run TestWakeRepro` command describes historical reproduction, not a requirement for a new test with that name. The protected acceptance driver calls `redactSecrets` directly regardless of the Build's test names.
- Addressed: Wanted 3 is represented by the remaining rows and the retained cases named in Tests. Wanted 4 is covered by the new package unit regressions in Tests and the existing full `go test ./...` check in `.kogen/project.yaml`. The three repository decisions and all scope exclusions are carried in Decisions. No requested outcome is omitted, and no protected file needs an implementation edit.

## Tests
- Passwords redact after escaped quotes and escaped backslashes in double-quoted `-u`, `--user` and `--user=...` usernames without changing the rest of the text: full-output unit cases in `executor/claudecode`, including the exact reproducer, pass under `go test ./...` (regression)
- Existing unquoted, single-quoted, double-quoted, empty-username and equals-form redaction still works: retain the existing cases in `TestRedactBasicAuth` and `TestToolArgumentsRedactionRules` in `executor/claudecode/arguments_test.go` under `go test ./...` (existing)

## Feasibility
- Go 1.27.2 and Node 24.21.0 are available. The tracked `TestRedactBasicAuth` ran and passed all ten existing cases on the baseline. The acceptance step compiles a temporary in-package test binary with a Go overlay, feeds it an ordered JSON array of command strings, and compares its result file to the table's literal expected output. Both observer checks reached the comparison on the unchanged redactor: the good fixture matched and the bad fixture was rejected for dropping the URL in the second command.
- evidence: {"id":"basic-auth-command-observer","kind":"observer","inputs":["executor/claudecode/arguments.go"],"observers":["features/steps/exec-basic-auth-escaped-quote__steps.js","features/steps/exec-basic-auth-escaped-quote__driver/redact_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/exec-basic-auth-escaped-quote__steps.js '[{\"input\":\"curl -u admin:secret123 https://example.com\",\"want\":\"curl -u admin:[redacted] https://example.com\"},{\"input\":\"curl --user=:secret123 https://example.com\",\"want\":\"curl --user=:[redacted] https://example.com\"}]'","exit":0,"output":"matched redacted commands\n"},{"name":"bad","command":"node features/steps/exec-basic-auth-escaped-quote__steps.js '[{\"input\":\"curl -u admin:secret123 https://example.com\",\"want\":\"curl -u admin:[redacted] https://example.com\"},{\"input\":\"curl --user=:secret123 https://example.com\",\"want\":\"curl --user=:[redacted]\"}]'","exit":1,"output":"TestExecBasicAuthEscapedQuoteAcceptance in ./executor/claudecode: got [\"curl -u admin:[redacted] https://example.com\",\"curl --user=:[redacted] https://example.com\"], want [\"curl -u admin:[redacted] https://example.com\",\"curl --user=:[redacted]\"]\n"}]}
