# Redact empty-username Basic Auth passwords

Slug: executor-redact-empty-user-basic-auth
Model: not applicable — redaction is a stateless string transformation
Acceptance:
- .kogen/intents/executor-redact-empty-user-basic-auth/acceptance.feature
- features/steps/executor-redact-empty-user-basic-auth__steps.js
- features/steps/executor-redact-empty-user-basic-auth__driver/driver_test.go.txt

Fix the password leak in Claude Code's tool-argument redaction. The contract is `redactSecrets(s string, envValues []string) string` in `executor/claudecode`: pass the literal input text as `s` and `nil` for `envValues` in the focused cases, and compare the entire returned string. This changes redacted text, not the command that runs.

## Decisions
- `redactSecrets` replaces the password with `[redacted]` for empty usernames with `-u` and `--user` in unquoted, double-quoted and single-quoted arguments and with the unquoted `--user=` form. Preserve the flag, separator, colon and surrounding quotes. (source: request)
- Existing non-empty-username Basic Auth forms continue to redact the password and preserve the username, including spaces in the double-quoted username. Other redaction behavior, including proxy authentication, is out of scope. (evidence: executor/claudecode/arguments.go) (source: request)
- No comments, no fallbacks, no options, nothing beyond the requested outcomes. (source: request)
- [all components] Every model call goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. (source: request)
- [kogen] No hard limits on time, size or tries anywhere in Kogen; only soft targets. (source: request)
- [all repositories] Reusable modules inside a codebase come before extracting a library. (source: request)
- [all repositories] No `AGENTS.md` or `GEMINI.md` files. (source: request)

## Source comparison
- Addressed: The Problem reports unchanged output on HEAD from `go test -v -run TestReproEmptyUserBasicAuth ./executor/claudecode`. `reBasicAuth` requires a non-empty username in `executor/claudecode/arguments.go`, unlike `reProxyAuth`. The feature table preserves all explicitly supplied `mysecret` reproductions; the historical reproducer name is not a dependency. Only the empty-username Basic Auth password leak is superseded.
- Addressed: Wanted 1's seven forms and Wanted 2's three existing non-empty forms are literal input and full-output pairs in the scenario. Wanted 3 is the in-package regression coverage in Tests; the protected acceptance driver independently calls the redactor and does not stand in for the Go unit tests.
- Addressed: The request's Decisions and Not wanted are carried above. No model or provider calls, other redaction changes, additional options, or repository instruction files are needed. No requested outcome is omitted or conflicts with protection: `executor/claudecode/arguments.go` and the package's unit tests are outside the protected acceptance and configuration paths.

## Tests
- Empty-username Basic Auth masks the password and retains delimiters: add focused table-driven cases under `executor/claudecode` covering the seven requested flag and quoting forms against `redactSecrets` with literal expected strings (regression)
- Non-empty-username Basic Auth still masks the password without altering usernames or quotes: cover the three requested preservation cases in the same unit coverage (unit)

## Feasibility
- Go 1.27.2 and Node are available, and the configured Cucumber entry point exists (toolchain probe: exit 0, 0.1 s). The acceptance driver invokes the real `redactSecrets` via an isolated Go test overlay and checks ordered output strings. No curl execution, credentials, network or provider calls are needed for the scenarios.
- The final observers compiled and ran the driver on unchanged source, accepted two correct existing outputs (good: exit 0, 84.3 s) and rejected a mismatch in the second row (bad: exit 1, 60.2 s). Bounded implementation overlays were generated from the checkout (generation: exit 0, 0.3 s).
- evidence: {"id":"basic-auth-output-observer","kind":"observer","inputs":["executor/claudecode/arguments.go"],"observers":["features/steps/executor-redact-empty-user-basic-auth__steps.js","features/steps/executor-redact-empty-user-basic-auth__driver/driver_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/executor-redact-empty-user-basic-auth__steps.js '[{\"input\":\"-u user:secret\",\"want\":\"-u user:[redacted]\"},{\"input\":\"--user '\\''bob:secret'\\''\",\"want\":\"--user '\\''bob:[redacted]'\\''\"}]'","exit":0,"output":"all inputs matched\n"},{"name":"bad","command":"node features/steps/executor-redact-empty-user-basic-auth__steps.js '[{\"input\":\"-u user:secret\",\"want\":\"-u user:[redacted]\"},{\"input\":\"--user '\\''bob:secret'\\''\",\"want\":\"--user '\\'':[redacted]'\\''\"}]'","exit":1,"output":"--user 'bob:secret': got --user 'bob:[redacted]', want --user ':[redacted]'\n"}]}
