# Redact quoted Authorization credentials

Slug: executor-redact-quoted-auth-credential
Model: not applicable — redactSecrets is a stateless string transformation
Acceptance:
- .kogen/intents/executor-redact-quoted-auth-credential/acceptance.feature
- features/steps/executor-redact-quoted-auth-credential__steps.js

`redactSecrets` in `executor/claudecode/arguments.go:153-231` leaves a quoted credential after an `Authorization:` scheme unredacted (reproduced on main `a096763`): `Authorization: Bearer "my secret token"` becomes `Authorization: [redacted] "my secret token"` (the scheme is redacted and the secret stays), and the same happens with single quotes and with `Authorization: Token`. Unquoted `Authorization: Bearer my-token` already gives `Authorization: Bearer [redacted]`.

`redactSecrets` must redact double-quoted and single-quoted credential values, including values with spaces or escaped quotes, after any `Authorization: <scheme>` header, keeping the scheme name: the result is `Authorization: Bearer [redacted]` with none of the secret text remaining. Unquoted `Authorization: <scheme> <credential>` keeps redacting to `Authorization: <scheme> [redacted]`. Non-secret text after the closing quote of an `Authorization: <scheme> "..."` or `'...'` value is preserved. Go unit tests under `executor/claudecode` cover double-quoted, single-quoted and space-containing credentials after `Authorization: Bearer` and `Authorization: Token`. Nothing else is added: no comments, fallbacks or options.

## Decisions
- A double-quoted or single-quoted credential after `Authorization: <scheme>`, including one with spaces or escaped quotes (a backslash followed by the quote character), is redacted as a whole to `Authorization: <scheme> [redacted]`, with the scheme name kept and no secret text remaining. (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (assumption: The request allows either `Bearer [redacted]` or `Bearer "[redacted]"`; the unquoted form `Bearer [redacted]` is chosen so the result is the same for quoted and unquoted credentials. A scratch run outside the checkout gave the expected output for every acceptance row; not retained by Kogen.) (source: request)
- Unquoted `Authorization: <scheme> <credential>` redaction and the existing `-H` header, JSON `"authorization"` pair and other redaction rules are unchanged. (decision: D2, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (assumption: The existing Argument/Redact/Secret tests of executor/claudecode passed in a scratch copy with the change; not retained by Kogen.) (source: request)
- Text after the closing quote of an `Authorization: <scheme> "..."` or `'...'` value (for example ` and more` or `; echo ok`) is preserved exactly. (decision: D3, round 1) (evidence: executor/claudecode/arguments.go) (source: request)
- Go unit tests in `executor/claudecode` cover double-quoted, single-quoted and space-containing credentials after `Authorization: Bearer` and `Authorization: Token`, and fail on the unfixed code. (decision: D4, round 1) (evidence: executor/claudecode/arguments_test.go) (source: request)
- No comments, fallbacks, options or settings are added, and nothing beyond the requested outcomes. (decision: D5, round 1) (assumption: Stated by the request's Not wanted line; no repository file decides it.) (source: request)
- Acceptance observes the real `arguments.go` by compiling a copy of it with small stubs for `redactMark`, `isRuneStart` and `session` and a driver in a temp module outside the checkout, and comparing `redactSecrets` output for each table row. (decision: D6, round 1) (evidence: features/steps/executor-redact-quoted-basic-auth-space__steps.js; executor/claudecode/arguments.go) (assumption: The stub signatures mirror the existing step file of another Intent; arguments.go referencing further package symbols would break the driver build.) (source: request)
- Extend reAuthHeader's value pattern in arguments.go to accept double-quoted and single-quoted values (with backslash escapes) besides unquoted ones; replacement stays scheme + [redacted]. (decision: D1, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (assumption: Scratch run outside the checkout (not retained by Kogen) showed expected outputs for all acceptance rows and the existing Argument/Redact/Secret tests passing with the change; unterminated quotes are not handled (not requested).) (source: request)

## Source comparison
- Addressed: Wanted 1 (double- and single-quoted credentials, including spaces and escaped quotes, redacted after `Authorization: <scheme>` with the scheme kept) by scenarios "Double-quoted credentials are redacted" and "Single-quoted credentials are redacted", which include the reproduced `Bearer` and `Token` examples; the `[^\s'"]+` value pattern of `reAuthHeader` at `executor/claudecode/arguments.go:126` (within `redactSecrets`, `executor/claudecode/arguments.go:153-231`) is replaced.
- Addressed: Wanted 2 (unquoted values still redact to `Authorization: <scheme> [redacted]`) by scenario "Unquoted credentials are still redacted".
- Addressed: Wanted 3 (text after the closing quote of a `"..."` or `'...'` value preserved) by scenario "Text after the closing quote is preserved".
- Addressed: Wanted 4 by the Go unit tests listed in Tests, run through the configured `go-test` check.

## Tests
- Double-quoted, single-quoted and space-containing credentials after `Authorization: Bearer` and `Authorization: Token` are redacted with the scheme kept, and text after the closing quote is preserved: new cases in the redaction table test `TestToolArgumentsNewRules` of executor/claudecode/arguments_test.go (unit)
- Unquoted `Authorization: <scheme> <credential>` redaction is unchanged: the existing case `Authorization: Bearer abc.def` in executor/claudecode/arguments_test.go plus the acceptance scenario (existing)
- none: the operation is a string transformation and does not process a collection with per-record data-store or external-service work.

## Feasibility
- none
