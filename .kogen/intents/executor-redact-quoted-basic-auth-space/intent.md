# Redact quoted basic-auth usernames with spaces

Slug: executor-redact-quoted-basic-auth-space
Model: not applicable — redactSecrets is a stateless string transformation
Acceptance:
- .kogen/intents/executor-redact-quoted-basic-auth-space/acceptance.feature
- features/steps/executor-redact-quoted-basic-auth-space__steps.js

`reBasicAuth` in `executor/claudecode/arguments.go:123` forbids whitespace inside quoted `--user` / `-u` usernames (`[^"\s:]+:` and `[^'\s:]+:`), so `redactSecrets` on `kogen-executor` main (`8847343d`) returns `curl --user "admin user:s3cr3tpass" https://example.com` and `curl -u 'my user:s3cr3tpass' https://example.com` unchanged and the basic-auth password is left unredacted.

`redactSecrets` must redact the password portion of double-quoted and single-quoted `-u`, `--user ` and `--user=` basic-auth arguments even when the username before the colon contains spaces: `curl --user "admin user:s3cr3tpass"` becomes `curl --user "admin user:[redacted]"` and `curl -u 'my user:s3cr3tpass'` becomes `curl -u 'my user:[redacted]'`. Existing unquoted and single-word quoted redaction stays as it is, and non-credential arguments are not altered. Go tests in `executor/claudecode` cover double-quoted and single-quoted usernames containing spaces with `-u`, `--user ` and `--user=`. Nothing else is added: no comments, fallbacks or options.

## Decisions
- `redactSecrets` redacts the password of double-quoted and single-quoted `-u`, `--user ` and `--user=` basic-auth arguments whose username contains spaces, keeping the username and its quotes: `curl --user "admin user:s3cr3tpass" https://example.com` gives `curl --user "admin user:[redacted]" https://example.com`. (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (source: request)
- Existing unquoted and single-word quoted `-u` / `--user` redaction behaves exactly as before, and arguments that are not credentials, such as a quoted value with no colon, are not altered. (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (source: request)
- Go tests in `executor/claudecode` cover double-quoted and single-quoted usernames with spaces for `-u`, `--user ` and `--user=`, and fail on the unfixed code. (decision: D3, round 1) (evidence: executor/claudecode/arguments_test.go) (source: request)
- No comments, fallbacks, options or settings are added, and nothing beyond the requested outcomes. (decision: D4, round 1) (assumption: Stated by the request's Not wanted line; no repository file decides it.) (source: request)
- Acceptance observes the real `arguments.go` by compiling a copy of it with a small driver in a temp module outside the checkout and comparing `redactSecrets` output for each input row. (decision: D5, round 1) (evidence: features/steps/executor-redact-writer-empty-secret__steps.js; executor/claudecode/arguments.go) (assumption: A scratch run outside the checkout of the changed pattern and this driver gave the expected output for every row; not retained by Kogen.) (source: request)
- Allow whitespace in the username of quoted -u/--user basic-auth arguments in reBasicAuth (username is any run of non-quote, non-colon characters), keeping username and quotes and redacting only the password. (decision: D1, round 1) (constraint: No comments, fallbacks or options) (evidence: executor/claudecode/arguments.go; executor/claudecode/arguments_test.go) (assumption: A scratch run outside the checkout of the changed pattern gave expected output for all rows; not retained by Kogen.) (source: request)
- Acceptance compiles a copy of arguments.go with stubs for redactMark, isRuneStart and session in a temp module and compares redactSecrets output per table row. (decision: D2, round 1) (evidence: features/steps/executor-redact-writer-empty-secret__steps.js; executor/claudecode/arguments.go) (assumption: Stub signatures mirror claudecode.go:224 and :830; arguments.go referencing further package symbols would break the driver build.) (source: request)

## Source comparison
- Addressed: Wanted 1 (quoted usernames with spaces redacted for `-u`, `--user `, `--user=`) by scenarios "Double-quoted usernames containing spaces are redacted" and "Single-quoted usernames containing spaces are redacted", which include the request's two example commands; the `[^"\s:]+:` and `[^'\s:]+:` username restrictions at `executor/claudecode/arguments.go:123` are replaced.
- Addressed: Wanted 2 (existing behaviour intact, non-credential arguments unaltered) by scenarios "Existing basic-auth redaction is unchanged" and "Non-credential arguments are not altered".
- Addressed: Wanted 3 by the Go unit tests listed in Tests, run through the configured `go-test` check.

## Tests
- Quoted usernames containing spaces are redacted for `-u`, `--user ` and `--user=` with double and single quotes, and keep username and quotes: new cases in the redaction table tests of executor/claudecode/arguments_test.go (unit)
- Unquoted and single-word quoted basic-auth redaction and non-credential arguments are unchanged: the existing redaction cases in executor/claudecode/arguments_test.go plus the acceptance scenarios (existing)
- none: the operation is a string transformation and does not process a collection with per-record data-store or external-service work.

## Feasibility
- none
