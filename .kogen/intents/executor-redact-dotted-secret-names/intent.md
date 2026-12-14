# Redact values of dotted secret names

Slug: executor-redact-dotted-secret-names
Model: not applicable — redaction is a stateless string transformation
Acceptance:
- .kogen/intents/executor-redact-dotted-secret-names/acceptance.feature
- features/steps/executor-redact-dotted-secret-names__steps.js
- features/steps/executor-redact-dotted-secret-names__driver/driver_test.go.txt

Fix leaking values and false redaction for dotted names in Claude Code tool arguments. The contract is `redactSecrets(s string, envValues []string) string` in `executor/claudecode/arguments.go`. The focused cases use the literal input text as `s` and `nil` as `envValues`; the outcome is the entire returned string, not a change to any executed command.

## Decisions
- Classify the full dotted name in assignments, space-separated options and colon pairs under the existing secret-name rules. For a secret name, replace the value with `[redacted]` while preserving the name and separator. (source: request)
- Keep the existing `NO` prefix exemption when the name is dotted. Preserve non-dotted redaction behavior and keep the existing `go test ./...` tests passing. (source: request)
- No comments, no fallbacks, no options, nothing beyond the requested outcomes. (source: request)
- [all components] Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. (source: request)
- [all repositories] Reusable modules inside a codebase come before extracting a library. (source: request)
- [all repositories] No `AGENTS.md` or `GEMINI.md` files. (source: request)
- [kogen] No hard limits on time, size or tries anywhere in Kogen; only soft targets. (source: request)

## Source comparison
- Addressed and superseded: the Problem reports four failures from `go test -v -run TestReproDottedSecretNames ./executor/claudecode` on main. In `executor/claudecode/arguments.go`, `isNameSeparator` already recognizes dots, but `isNameByte`, `reOption` and `rePair` do not. This makes the full name unavailable for classification. The feature table retains every reproducing input, replaces the three leaking outputs and the wrongly masked public output, and includes the two additional dotted assignment examples from Wanted 1. The historical repro name is not an acceptance dependency.
- Addressed: Wanted 5 is covered by the existing suite and by representative non-dotted redaction and exemption rows in the feature. The configured `go-test` check runs `GOFLAGS=-trimpath go test ./...` (.kogen/project.yaml); existing name-rule coverage is in `executor/claudecode/arguments_test.go`. The Decisions and Not wanted remain in force. No requested outcome is omitted or conflicts with protection: the redactor and its package tests are outside the protected Intent, acceptance and configuration files.

## Tests
- Dotted assignments redact secret values: add focused table-driven cases to `executor/claudecode/arguments_test.go` for the three requested assignment examples, calling `redactSecrets` with nil environment values and checking the full literal output (regression)
- Space-separated dotted options redact secret values: cover the reported option in the same focused Go test (regression)
- Dotted colon pairs redact secret values: cover the reported colon pair in the same focused Go test (regression)
- The dotted `NO` prefix exempts a public value: cover the reported unchanged assignment in the same focused Go test (regression)
- Non-dotted behavior stays unchanged: retain `TestToolArgumentsRedactionRules` and `TestToolArgumentsNonsecretNames` in `executor/claudecode/arguments_test.go` and the existing full Go suite (existing)

## Feasibility
- Go 1.27.2, Node v24.21.0 and the configured Cucumber paths were present; an existing focused package test ran successfully (toolchain probe: exit 0, 44.8 s). The acceptance driver invokes the real function in an isolated Go test overlay; it does not execute the input strings or contact a model.
- The submitted observer accepted both known-good non-dotted results and rejected a wrong expectation in the second row on unchanged source (good: exit 0, 51.5 s; bad: exit 1, 56.4 s). The bounded implementation controls were generated from the checkout (generation: exit 0, 0.1 s).
- evidence: {"id":"dotted-name-output-observer","kind":"observer","inputs":["executor/claudecode/arguments.go"],"observers":["features/steps/executor-redact-dotted-secret-names__steps.js","features/steps/executor-redact-dotted-secret-names__driver/driver_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/executor-redact-dotted-secret-names__steps.js '[{\"input\":\"tool --PaSsWoRd value run\",\"want\":\"tool --PaSsWoRd [redacted] run\"},{\"input\":\"NO_PASSWORD=value tool\",\"want\":\"NO_PASSWORD=value tool\"}]'","exit":0,"output":"all inputs matched\n"},{"name":"bad","command":"node features/steps/executor-redact-dotted-secret-names__steps.js '[{\"input\":\"tool --PaSsWoRd value run\",\"want\":\"tool --PaSsWoRd [redacted] run\"},{\"input\":\"NO_PASSWORD=value tool\",\"want\":\"NO_PASSWORD=[redacted] tool\"}]'","exit":1,"output":"TestDottedSecretNamesAcceptanceDriver in ./executor/claudecode:\nNO_PASSWORD=value tool: got NO_PASSWORD=value tool, want NO_PASSWORD=[redacted] tool\n"}]}
