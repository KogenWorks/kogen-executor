# Mask every login form in command summaries

Slug: every-login-form-is-masked
Model: not applicable — masking is a stateless transformation of one string
Acceptance:
- .kogen/intents/every-login-form-is-masked/acceptance.feature
- features/steps/every-login-form-is-masked__steps.js

The claude-code adapter masks passwords in the commands it writes to the run log. `redactSecrets` in `executor/claudecode/arguments.go` leaves three forms readable that the adapter copy in the kogen repository masks. This change masks them, so that this adapter can replace the copy without putting passwords into run logs:

1. A login whose quotes stand around the whole word, flag included: `-u`, `--user=`, `-U` and `--proxy-user` (also with `=`), with single or double quotes. The flag, the user name and the quotes stay readable. An escaped quote inside double quotes does not end the value.
2. A login glued to `--proxy-user` without a space or an equals sign, unquoted or quoted after the flag.
3. An unquoted header after `--header=` or `--proxy-header=` whose value continues over escaped spaces, by the same rule as after `-H` today: the whole value of a secret header is masked, any other header stays readable.

Unchanged: every form that is masked today and its exact output; text that is readable today and is not one of the three forms; the masking of the stored token; the event fields and size limits; and `RedactSecrets` for the other adapter, which keeps using the same rules. Nothing is removed and no option is added.

## Decisions
- A login whose single or double quotes stand around the whole word, flag included, is masked after the first colon that ends the user name, for -u, --user=, -U and --proxy-user with or without an equals sign; the flag, the user name and both quotes stay readable and an escaped quote inside double quotes does not end the value (decision: D1, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/basic_auth_test.go; executor/claudecode/proxy_auth_test.go) (source: request)
- --user counts as a login flag inside the quotes only when an equals sign follows it, so a quoted user-agent option stays readable (decision: D2, round 1) (evidence: executor/claudecode/arguments.go) (source: request)
- A login glued to --proxy-user without a space or an equals sign is masked in the same unquoted and quoted value forms that are masked after -U today (decision: D3, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/proxy_auth_test.go) (source: request)
- An unquoted header after --header= or --proxy-header= whose value continues over escaped spaces follows the rule of -H, with the same test of which header names are secret (decision: D4, round 1) (evidence: executor/claudecode/arguments.go; executor/claudecode/unquoted_attached_headers_test.go) (source: request)
- An unquoted header after --header= or --proxy-header= without an escaped space is not one of the three forms and keeps its exact output of today, because applying the -H rule there would make a token after an unescaped space readable that is masked today (decision: D5, round 1) (constraint: the output for a header value without an escaped space does not change) (evidence: executor/claudecode/arguments.go; executor/claudecode/quoted_auth_credential_test.go) (source: request)
- The rules stay inside redactSecrets, so RedactSecrets gives the other adapter the same result (decision: D6, round 1) (evidence: executor/claudecode/arguments.go; executor/antigravity/cause.go) (source: request)
- No earlier Intent asserts that one of the three forms stays readable, so no earlier Intent file changes (decision: D7, round 1) (evidence: features/steps/exec-redact-attached-user-flags__steps.js; features/steps/mask-escaped-header-and-cookie-values__steps.js) (source: request)

## Source comparison
- Addressed: Need 1 is scenario 1 with D1 and D2, Need 2 is scenario 2 with D3, and Need 3 is scenario 3 with D4 and D5. All nine numbered acceptance items and the three kept commands are rows of `acceptance.feature` with their exact outputs, together with the readable Accept header of the Unchanged paragraph.
- Addressed: the request asks for a Go table test in package `claudecode` over `redactSecrets`. Build adds it as listed in Tests; the acceptance runs the same function itself and does not depend on the name of that test.
- Omitted: the kogen repository's own copy of the adapter is background and is not changed here.
- Open limit: forms the request does not list stay as they are today, for example an ANSI-C quoted whole word, or an unquoted header separated from its flag by a space.

## Proof size
The step file embeds one small Go test that calls `redactSecrets` and `RedactSecrets` for every row of a table. It is needed because `redactSecrets` is unexported and the steps of other Intents may not be used here. It is added with `go test -overlay`, so nothing is written in the checkout.

## Tests
- A login quoted together with its flag is masked for every listed flag, with single and double quotes and with an escaped quote: add a table test over redactSecrets in executor/claudecode with acceptance items 1 to 5 and 8 (regression)
- A login glued to --proxy-user is masked unquoted and quoted: rows with acceptance items 6 and 7 in the same table test (regression)
- A secret header after --header= or --proxy-header= is masked over escaped spaces and any other header stays readable: rows with acceptance item 9 and a header that is not secret in the same table test (regression)
- The kept commands of the request keep their exact output: rows in the same table test (regression)
- Every other form masked or readable today keeps its output: TestRedactBasicAuth, TestProxyBasicAuthRedaction, TestRedactAttachedAndProxyHeaders, TestRedactUnquotedAttachedHeaders, TestQuotedAuthorizationCredential and TestToolArgumentsRedactionRules in executor/claudecode, unchanged (existing)

## Feasibility
- evidence: {"id":"login-forms-observer","kind":"observer","inputs":["features/steps/every-login-form-is-masked__steps.js"],"observers":["features/steps/every-login-form-is-masked__steps.js"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/every-login-form-is-masked__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/every-login-form-is-masked__steps.js bad","exit":1,"output":"observer rejected each wrong summary\n"}]}
