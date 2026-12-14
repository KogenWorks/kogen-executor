# Redact proxy basic-auth passwords

Slug: executor-redact-proxy-user-basic-auth
Model: not applicable — redaction is a stateless string transformation
Acceptance:
- .kogen/intents/executor-redact-proxy-user-basic-auth/acceptance.feature
- features/steps/executor-redact-proxy-user-basic-auth__steps.js
- features/steps/executor-redact-proxy-user-basic-auth__driver/driver_test.go.txt

Claude Code's tool-argument redaction leaves proxy basic-auth passwords in the displayed command. Extend `redactSecrets` so proxy credentials retain the option spelling, separator, username, colon and any enclosing quotes, while the entire password becomes `[redacted]`. This changes only redacted text, not the command that runs. No comments, no fallbacks, no options, and nothing beyond the requested outcomes.

## Decisions
- `redactSecrets` redacts the password in space-separated `-U` and `--proxy-user` credentials and in the equals forms `--proxy-user=` and `-U=`. These are forms of the command text, not a change to curl option parsing. (evidence: executor/claudecode/arguments.go) (source: request)
- The credential can be unquoted or single- or double-quoted. Quoted credentials may contain spaces and backslash-escaped quotes; inner escaped quotes are not closing delimiters. Keep the username as written and replace only the password with `[redacted]`, without changing the enclosing quotes or adjacent command text. (source: request)
- Existing `-u` / `--user` redaction behavior remains unchanged, including `--user=`. (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (source: request)
- Reusable modules inside a codebase come before extracting a library. No `AGENTS.md` or `GEMINI.md` files. No comments, no fallbacks, no options, nothing beyond the requested outcomes. (source: request)

## Source comparison
- Addressed: The Problem's report from main `a096763` (`go test ./executor/claudecode -run TestReproURL -v`) identifies the `reBasicAuth` replacement in `executor/claudecode/arguments.go:180-189`. The first row of “Quoted proxy credentials with spaces” keeps the exact command and specifies the corrected output. The historical test command is context, not a dependency on an untracked test.
- Addressed: Wanted 1 is covered by the first four scenarios, which compare the full command across flags, whitespace and equals separators, and all three quoting styles. “Escaped quotes inside proxy credentials” distinguishes complete password redaction from redaction that stops at an escaped quote and leaves a visible tail.
- Addressed: Wanted 2 is covered by “Existing origin basic-auth redaction” and the existing rules tests. Wanted 3 is carried by the new Go unit coverage under `executor/claudecode` in Tests; the acceptance driver independently calls the redactor and is not a substitute for those unit tests.
- Addressed: Decisions and Not wanted constrain the fix to the existing redaction surface and scoped tests, with no added comments, fallbacks, product options, or repository instruction files. No behavior is retired or replaced apart from the reported proxy password leak; no requested outcome is omitted.

## Tests
- Redact proxy passwords in unquoted, single-quoted, double-quoted with spaces, and equals forms of `-U` and `--proxy-user`, including complete redaction around escaped quotes: add focused Go unit cases under `executor/claudecode` against `redactSecrets` with literal expected strings (unit)
- Reported long-option quoted password with spaces is left visible on the unfixed tree: include the supplied command as a regression case in the Go unit coverage and in “Quoted proxy credentials with spaces” (regression)
- Origin basic-auth redaction is unchanged: keep `TestToolArgumentsRedactionRules` in `executor/claudecode/arguments_test.go` unchanged and exercise representative origin forms in acceptance (existing)

## Feasibility
- Go 1.27.2 and Node run in the scratch environment (`go.mod` and `.kogen/project.yaml` identify the toolchain requirement and configured runner). The isolated package driver calls `redactSecrets(command, nil)` for each synthetic command, and acceptance compares the resulting strings exactly, in order. Curl is not executed and there are no live credentials or provider calls.
- The focused Cucumber run on the unchanged tree reached the quoted proxy scenario and reported the original command unchanged, including the visible synthetic password (exit 1). The independent origin fixture establishes that the same observer can accept a correct output and reject a mismatched full string on the unchanged tree.
- evidence: {"id":"proxy-output-observer","kind":"observer","inputs":["executor/claudecode/arguments.go"],"observers":["features/steps/executor-redact-proxy-user-basic-auth__steps.js","features/steps/executor-redact-proxy-user-basic-auth__driver/driver_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/executor-redact-proxy-user-basic-auth__steps.js 'curl -u admin:secret; echo ok' 'curl -u admin:[redacted]; echo ok'","exit":0,"output":"matched command\n"},{"name":"bad","command":"node features/steps/executor-redact-proxy-user-basic-auth__steps.js 'curl -u admin:secret; echo ok' 'curl -u admin:secret; echo ok'","exit":1,"output":"curl -u admin:secret; echo ok: got curl -u admin:[redacted]; echo ok, want curl -u admin:secret; echo ok\n"}]}
