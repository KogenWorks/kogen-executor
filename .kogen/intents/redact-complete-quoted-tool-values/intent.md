# Redact complete quoted tool values

Slug: redact-complete-quoted-tool-values
Model: not applicable — rendering a tool argument string for the log is a stateless transformation of one string
Acceptance:
- .kogen/intents/redact-complete-quoted-tool-values/acceptance.feature
- features/steps/redact-complete-quoted-tool-values__steps.js

Claude tool argument display must not leave the tail of a quoted value visible and must redact the two equals-form credentials. A double-quoted value that contains a backslash-escaped quote is redacted whole, both as the value of a secret-named assignment (`TOKEN="abc\"fixtureTail" next` renders `TOKEN=[redacted] next`) and as the value of a secret-named option (`tool --token "abc\"fixtureTail" run` renders `tool --token [redacted] run`); adjacent ordinary arguments are preserved. The equals forms `--user=NAME:PASSWORD` and `--header="NAME: VALUE"` are redacted exactly like their space-separated forms: `curl --user=admin:fixtureTail h` renders `curl --user=admin:[redacted] h` and `curl --header="X-Auth: fixtureTail" h` renders `curl --header="X-Auth: [redacted]" h`, keeping the user name, header name, separators and closing quote. `curl --header="Content-Type: text/plain" h` and `tool --token-count 35 run` render unchanged. This changes log rendering only (`redactSecrets` in `executor/claudecode/arguments.go`): the actual argument values sent to the process, model calls and phase behavior are unchanged, and all existing tests keep passing. Acceptance uses synthetic strings only, with no network or credentials.

## Decisions
- A double-quoted value is read up to its closing unescaped quote, so a backslash-escaped quote inside it no longer ends the value early; this applies to the value of a secret-named assignment and of a secret-named option, and the whole value is rendered as [redacted]. (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (source: request)
- `--user=` and `--header=` are redacted like `--user ` and `--header ` (and `-u `, `-H `): only the password after the first colon, or the value of a secret header, becomes [redacted]; user names, header names, separators, the `=` and closing quotes stay, and a non-secret header such as Content-Type stays unchanged. (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (assumption: only the long options take the equals form; `-u=` and `-H=` are not equals-forms of those short options and are not changed) (source: request)
- Existing redaction rules, existing tests and the argument values actually sent to the process are unchanged; `--token-count 35` stays unchanged because it is not secret-named. (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (source: request)
- Acceptance renders synthetic commands offline through the logged tool-argument form in a temporary copy of the sources, runs it with no child timeout, disables the deadline of every new step, and declares its one helper (the step file) under Acceptance. (evidence: features/steps/conformance-catch-misreported-token-counts__steps.js) (source: request)
- No comments, fallbacks, options or settings are added, and nothing beyond the listed outcomes; the change edits only the existing patterns in `redactSecrets`'s file. (evidence: executor/claudecode/arguments.go) (source: request)
- A double-quoted value is read up to its closing unescaped quote, so a backslash-escaped quote inside it no longer ends the value early; applies to secret-named assignments and options, whole value rendered [redacted]. (decision: D1, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (assumption: Probed in a scratch copy only: the fix passed existing TestToolArguments* tests there; Kogen readiness runs the real checks.) (source: request)
- --user= and --header= are redacted like their space-separated forms, keeping user name, header name, separators, = and closing quote; non-secret headers unchanged. (decision: D2, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (assumption: Only the long options take the equals form; -u= and -H= are not changed.) (source: request)
- Existing redaction rules, existing tests and argument values sent to the process are unchanged; --token-count 35 stays unchanged. (decision: D3, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (source: request)
- Acceptance renders synthetic commands offline through the logged tool-argument form in a temporary copy, no child timeout, every new step has its deadline disabled, one declared helper. (decision: D4, round 1) (evidence: features/steps/conformance-catch-misreported-token-counts__steps.js) (source: request)
- No comments, fallbacks, options or settings are added, and nothing beyond the listed outcomes; the change edits only the existing patterns in redactSecrets's file. (decision: D5, round 1) (evidence: executor/claudecode/arguments.go) (source: request)

## Source comparison
- Addressed: Wanted 1 — scenarios for `TOKEN="abc\"fixtureTail" next` and `tool --token "abc\"fixtureTail" run`, rendered `TOKEN=[redacted] next` and `tool --token [redacted] run`.
- Addressed: Wanted 2 — scenarios for `curl --user=admin:fixtureTail h` and `curl --header="X-Auth: fixtureTail" h`, plus a scenario keeping the space-separated forms redacted.
- Addressed: Wanted 3 — scenarios keeping `curl --header="Content-Type: text/plain" h` and `tool --token-count 35 run` unchanged; existing tests and sent values stay unchanged by D3.
- Addressed: Wanted 4 — D4: one declared step file, `{timeout: -1}` on every step, no child timeout (the test binary runs with `-test.timeout 0`), no hooks.
- Omitted: the four of eight cases that already passed (r482 leads) need no change beyond being preserved by the existing tests.
- Omitted: the Room decisions quoted in the request (modules before library, no AGENTS.md or GEMINI.md, no hard limits) require no change in this Intent.

## Tests
- A quoted assignment or option value containing an escaped quote is redacted whole: add the two cases to the redaction cases of `TestToolArgumentsRedactionRules` in `executor/claudecode/arguments_test.go` (regression)
- `--user=` and `--header=` equals forms are redacted and Content-Type and `--token-count` stay unchanged: add the cases to `TestToolArgumentsRedactionRules` in `executor/claudecode/arguments_test.go` (regression)
- The logged tool command shows each requested rendering end to end: the acceptance scenarios (scenario)
- Every other redaction rule keeps working: the existing tests of `executor/claudecode/arguments_test.go` (existing)
- none: collection scale — the change renders one string and does no per-record work against a data store or external service.

## Feasibility
- evidence: {"id":"logged-command-observer","kind":"observer","inputs":["features/steps/redact-complete-quoted-tool-values__steps.js"],"observers":["features/steps/redact-complete-quoted-tool-values__steps.js"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/redact-complete-quoted-tool-values__steps.js good","exit":0,"output":"observer good\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/redact-complete-quoted-tool-values__steps.js bad","exit":1,"output":"observer rejected bad controls\n"}]}
