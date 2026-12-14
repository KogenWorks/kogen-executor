# Reject malformed Antigravity conversation IDs

Slug: exec-antigravity-submission-reject-control-chars
Model: not applicable — this changes an input predicate, not the session lifecycle.
Acceptance:
- .kogen/intents/exec-antigravity-submission-reject-control-chars/acceptance.feature
- features/steps/exec-antigravity-submission-reject-control-chars__steps.js
- features/steps/exec-antigravity-submission-reject-control-chars__driver/submission_test.go.txt

Replace the five-character exclusion in `executor/antigravity/submission.go`; leave the rest of submission behavior unchanged. No comments, fallbacks or options.

## Decisions
- `session.submission` rejects any `conversation_id` containing any Unicode whitespace (`unicode.IsSpace`) or control character (`unicode.IsControl`) with `executor.ReasonProtocol` (`agy conversation id missing or changed`) without updating `s.conversation` (source: request)
- Valid conversation IDs keep their existing submission behavior. A nonempty ID may be set on the first successful submission and must match exactly thereafter; a leading `-` remains invalid (evidence: executor/antigravity/submission.go; executor/antigravity/submission_test.go) (source: request)
- Add no comments, fallbacks, options, or behavior beyond the requested outcomes (source: request)
- Reusable modules inside a codebase come before extracting a library (source: request)
- No AGENTS.md or GEMINI.md files (source: request)
- Every commit is authored as Almir Sarajcic (no diacritics), signed with his GitHub-enrolled GPG key and Verified on GitHub. A plain git commit does the signing with `commit.gpgsign` set in every checkout on every host; no special flags, no amend, re-sign or rewrite workarounds. No AI or Claude attribution, ever. A commit that shows Unverified or a test identity is removed from main at once (source: request)
- Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider API or reads a provider API key (source: request)
- No hard limits on time, size or tries anywhere in Kogen; only soft targets (source: request)
- Shaper choice for acceptance only: the delivered overlay test `TestSubmissionControlCharsAcceptance` reads JSON cases from `AGY_SUBMISSION_ID_CASES` and frames its observation with `AGY_SUBMISSION_ID`. These are internal fixture labels, not product inputs or outputs (evidence: ran `node features/steps/exec-antigravity-submission-reject-control-chars__steps.js good`) (source: request)

## Source comparison
- Addressed: Wanted 1 and 3 map to the first Decision, the regression in Tests and the first scenario in `acceptance.feature`, which includes the two IDs reported in the Problem on `08524512`. Wanted 2 maps to the valid-ID Decision and the second scenario.
- Superseded: the Problem's `strings.ContainsAny(env.ID, " \t\r\n\x00")` exclusion is replaced (evidence: executor/antigravity/submission.go). The Problem refers to `--resume`; the current adapter passes the stored ID as `--conversation`. Argument handling is out of scope (evidence: executor/antigravity/antigravity.go).
- Addressed: Not wanted and the five owner decisions are carried in Decisions. No product behavior is omitted. The implementation and unit test edits are outside protected paths.

## Tests
- Reject `\x1b`, `\v`, `\f`, `\x7f`, and `\u00a0` in IDs with `ReasonProtocol` without updating `s.conversation`: extend `TestSubmissionInvalidConversationID` in `executor/antigravity/submission_test.go` (regression)
- Reject Unicode whitespace and control characters with the exact protocol detail and unchanged conversation: `Reject whitespace or control characters without saving the ID` (scenario)
- Preserve valid submission behavior: `Keep accepting a valid new or matching ID` (scenario)
- Preserve existing invalid-ID boundaries and continuation usage: retain `TestSubmissionInvalidConversationID`, `TestSubmission`, and `TestContinuationUsage` (existing)

## Feasibility
- Go 1.27.2 and Node v24.21.0 were available, and `go test -count=1 -run '^TestSubmissionInvalidConversationID$' -v ./executor/antigravity` passed on the unchanged tree (exit 0, 14.1 s). The local acceptance observer calls the real `session.submission` with a successful JSON envelope containing `status`, `conversation_id` and `structured_output`; no agy process, credentials or provider call is needed.
- The final observer accepted the real leading-dash rejection and matching continuation (exit 0, 8.5 s), then rejected independently mismatched reason, detail, conversation and structured output expectations for those same real observations (exit 1, 8.1 s).
- evidence: {"id":"submission-observer","kind":"observer","inputs":["executor/antigravity/submission.go"],"observers":["features/steps/exec-antigravity-submission-reject-control-chars__steps.js","features/steps/exec-antigravity-submission-reject-control-chars__driver/submission_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/exec-antigravity-submission-reject-control-chars__steps.js good","exit":0,"output":"accepted real rejection and continuation\n"},{"name":"bad","command":"node features/steps/exec-antigravity-submission-reject-control-chars__steps.js bad","exit":1,"output":"rejected isolated reason, detail, conversation and structured mismatches\n"}]}
