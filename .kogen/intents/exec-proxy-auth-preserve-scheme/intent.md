# Preserve Proxy-Authorization schemes

Slug: exec-proxy-auth-preserve-scheme
Model: not applicable — redaction is a stateless string transformation
Acceptance:
- .kogen/intents/exec-proxy-auth-preserve-scheme/acceptance.feature
- features/steps/exec-proxy-auth-preserve-scheme__steps.js
- features/steps/exec-proxy-auth-preserve-scheme__driver/redact_test.go.txt

Fix `redactSecrets(s string, envValues []string) string` in `executor/claudecode/arguments.go`. The acceptance cases pass the literal header as `s` and `nil` as `envValues` and compare the entire returned string. The text is not executed or sent anywhere.

## Decisions
- In the `rePair` callback, preserve an already redacted `<scheme> [redacted]` for the case-insensitive name `Proxy-Authorization` just as for `Authorization`. Preserve the original header spelling and scheme, and replace the credential with one `[redacted]`. This replaces the double redaction that drops the proxy scheme. (evidence: executor/claudecode/arguments.go) (source: request)
- A `Proxy-Authorization` value with a single-token credential and no scheme still redacts its value. Existing `Authorization` behavior and redaction outside this proxy-header exception stay unchanged. (evidence: executor/claudecode/arguments.go; executor/claudecode/quoted_auth_credential_test.go) (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)
- Reusable modules inside a codebase come before extracting a library. No library extraction is needed. (source: request)
- No AGENTS.md or GEMINI.md files. (source: request)
- Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. This text transformation makes no model calls. (source: request)

## Source comparison
- Addressed — the reported `main` (`e12f8cf`) `go test -v ./executor/claudecode -run TestWakeRepro` example is preserved in the first acceptance row, with the requested output replacing the historical loss of the scheme and double redaction. The remaining rows cover Basic, Token, mixed-case header spelling, no scheme, and unchanged Authorization (Wanted 1–3; Decisions and acceptance scenario).
- Addressed — the named package unit regression and continued `go test ./...` success are required in Tests (Wanted 4). The acceptance driver calls the same function independently of the unit test Build adds.
- Addressed — the request's three owner decisions and its explicit exclusions are carried in Decisions. No scope is omitted or conflicts with the request; only the reported double redaction is superseded.

## Tests
- Preserve the scheme while masking the credential for proxy Bearer, Basic and Token, including mixed-case header names: add table-driven cases to a focused `redactSecrets` test in `executor/claudecode` (regression)
- Mask the whole single-token proxy credential when the scheme is absent: add a no-scheme row to that same test (unit)
- Keep ordinary Authorization scheme redaction unchanged: `TestQuotedAuthorizationCredential` (existing)
- The package unit coverage passes in the full Go suite: `go test ./...` (existing)

## Feasibility
- Go 1.27.2 and the configured Node/Cucumber paths are available (toolchain probe: exit 0, 0.1 s). No external product or runtime capability is needed.
- On the unchanged tree, `go test ./...` passed and the protected Go driver was already gofmt-clean (probe: exit 0, 145.8 s).
- The exact Bearer input reached `redactSecrets` and reproduced the historical double redaction on this checkout (focused probe: exit 1, 11.2 s). The observer accepted a real matching output and rejected a wrong later row while the first row matched (controls: exit 0, 179.0 s cold; exit 1, 11.6 s warm for direct driver probes).
- evidence: {"id":"header-output-observer","kind":"observer","inputs":["executor/claudecode/arguments.go"],"observers":["features/steps/exec-proxy-auth-preserve-scheme__steps.js","features/steps/exec-proxy-auth-preserve-scheme__driver/redact_test.go.txt"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/exec-proxy-auth-preserve-scheme__steps.js '[{\"input\":\"Authorization: Bearer secret123\",\"want\":\"Authorization: Bearer [redacted]\"},{\"input\":\"Proxy-Authorization: secret123\",\"want\":\"Proxy-Authorization: [redacted]\"}]'","exit":0,"output":"matched redacted headers\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/exec-proxy-auth-preserve-scheme__steps.js '[{\"input\":\"Authorization: Bearer secret123\",\"want\":\"Authorization: Bearer [redacted]\"},{\"input\":\"Proxy-Authorization: secret123\",\"want\":\"Proxy-Authorization: secret123\"}]'","exit":1,"output":"TestExecProxyAuthPreserveSchemeAcceptance in ./executor/claudecode: got [\"Authorization: Bearer [redacted]\",\"Proxy-Authorization: [redacted]\"], want [\"Authorization: Bearer [redacted]\",\"Proxy-Authorization: secret123\"]\n"}]}
