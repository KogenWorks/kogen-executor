# Retry a stalled runtime download

Slug: download-stall-retried
Model: not applicable — the change flips one retry classification inside an existing bounded retry loop; there is no new state machine
Acceptance:
- .kogen/intents/download-stall-retried/acceptance.feature
- features/steps/download-stall-retried__steps.js
- features/steps/download-stall-retried__driver.js

In executor/claudecode/runtime.go, `downloadBinary` performs one download attempt of the pinned Claude Code binary. When the idle timer expired and the body ended with an error or too few bytes, it returns a non-retryable failure with the message `connection stalled`, so the install loop in `install` gives up after the first stalled attempt, although it retries a dropped connection, a silent server, an HTTP 429 and an HTTP 5xx. A stall is just as transient, so the attempt must now be reported as retryable. The install loop then pauses and tries again, up to its existing limit of three attempts (`downloadAttempts`). A stall that persists through every attempt still ends as an unavailable failure whose detail keeps the words `connection stalled`, names the binary URL and says `3 attempts`. Nothing else changes: a corrupted body (pin digest mismatch), a wrong size, local write failures and the context checks stay non-retryable, and a context that ends during the pause still stops the install with the context's interrupted/deadline classification. No new setting, constant, flag or environment variable is added.

The existing tests in executor/claudecode/runtime_test.go that encode the old single-attempt stall behavior are updated to the retried behavior: `TestDownloadLateEndAfterIdleExpiry` (its stalled cases currently require `retry == false` from `downloadBinary`; they now require `retry == true` and the `connection stalled` message, while the complete-body clean-end case still returns no error) and `TestDownloadIdleProgressAndStall` (its stalled cases now also require three binary requests and `3 attempts` in the detail).

## Decisions
- Only the `connection stalled` return of `downloadBinary` changes from non-retryable to retryable; the loop, the limit of three attempts, the pause and the `retry after pause` stderr line are reused unchanged. (evidence: executor/claudecode/runtime.go) (source: request)
- A stall that persists through every attempt ends as an unavailable failure whose detail keeps `connection stalled`, names the binary URL and says `3 attempts`; this follows from the loop's existing final-attempt message and is asserted, not re-implemented. (evidence: executor/claudecode/runtime.go) (source: request)
- A corrupted body is never retried: exactly one binary request, no `retry after pause` line, and the digest-mismatch failure. (evidence: executor/claudecode/runtime.go) (source: request)
- A context that ends during the pause stops the install without a further binary request, with the interrupted or deadline classification and not `connection stalled`; the existing select on the context is kept. (evidence: executor/claudecode/runtime.go; executor/claudecode/runtime_test.go) (source: request)
- Acceptance observes the real adapter (`ensureRuntime`) through a scripted loopback server using the existing test seams (`SeamEnv`, `setDownloadIdleTimeoutForTest`, `setDownloadRetryDelayForTest`) from a Go capture compiled through a go overlay, so no checkout file is touched; a 150 ms idle bound and a 20 ms pause keep it fast, and the cancellation scenario uses a 4 s pause to tell a pause that honours the context from one that ignores it. (evidence: executor/claudecode/runtime.go; features/steps/k-exec-install-download-transient-retry__driver.js) (assumption: the existing test-only seams on the adapter remain available to a test in package claudecode) (source: request)
- Only the connection stalled return of downloadBinary changes from non-retryable to retryable; the loop, three-attempt limit, pause and retry after pause line are reused (decision: D1, round 1) (constraint: corrupted body, size mismatch and local write failures stay non-retryable) (evidence: executor/claudecode/runtime.go) (source: request)
- A persistent stall ends as an unavailable failure keeping connection stalled, the binary URL and 3 attempts (decision: D2, round 1) (evidence: executor/claudecode/runtime.go) (source: request)
- A corrupted body is never retried (decision: D3, round 1) (evidence: executor/claudecode/runtime.go) (source: request)
- A context ending during the pause stops the install with interrupted or deadline classification and no further binary request (decision: D4, round 1) (evidence: executor/claudecode/runtime.go; executor/claudecode/runtime_test.go) (source: request)
- Acceptance drives the real adapter through a go overlay capture using existing test seams (decision: D5, round 1) (evidence: executor/claudecode/runtime.go; features/steps/k-exec-install-download-transient-retry__driver.js) (assumption: the existing test-only adapter seams must remain available to a test in package claudecode) (source: request)

## Source comparison
- Addressed: request outcome 1 (single stall retried, two binary requests, one `retry after pause` line, install succeeds) is scenario "A single stall is retried".
- Addressed: outcome 2 (persistent stall, three requests, two retry lines, unavailable error with `connection stalled`, the binary URL and `3 attempts`) is scenario "A persistent stall fails as unavailable".
- Addressed: outcome 3 (flipped byte, one request, no retry line, digest failure) is scenario "A corrupted body is not retried".
- Addressed: outcome 4 (context ends during the pause, no second binary request, interrupted/deadline error, not `connection stalled`) is scenario "Cancellation during the pause stops the install"; the caller's context is cancelled when the first `retry after pause` line is written, and the install must return well before the 4 s pause would end.
- Addressed: the request to update the existing single-attempt stall test is the Tests entry for `TestDownloadLateEndAfterIdleExpiry` and `TestDownloadIdleProgressAndStall`.
- Superseded: older approved intents (k-exec-install-download-stall, fix-k-exec-install-download-stall) recorded one request and no retry line for a stall; this request expressly replaces that behavior. Their feature files are not part of this Intent's acceptance.

## Tests
- A stall is retried and a single stall installs after two requests: scenario "A single stall is retried" (scenario)
- A persistent stall ends unavailable with `connection stalled`, the URL and `3 attempts` after three requests: scenario "A persistent stall fails as unavailable" (scenario)
- A corrupted body stays non-retryable: scenario "A corrupted body is not retried" (scenario)
- The pause honours the caller's context: scenario "Cancellation during the pause stops the install" (scenario)
- `downloadBinary` reports a stalled body as retryable while a complete body with a late clean end is still accepted: update `TestDownloadLateEndAfterIdleExpiry` in executor/claudecode/runtime_test.go (unit)
- A stalled install through the loop makes three requests and says `3 attempts`: update the stalled cases of `TestDownloadIdleProgressAndStall` in executor/claudecode/runtime_test.go (integration)
- Cancellation during an HTTP 503 pause, the 3-attempt retry timing and the other retry classifications are unchanged: `TestRetryPauseHoldsLockAndCancels`, `TestDownloadRetryTimingAndFreshBody` and the existing retry tests (existing)

## Feasibility
- Ran the capture against a scratch copy of HEAD: unchanged tree gave one request, zero retry lines and `connection stalled` for the stall modes; with the one-line fix it gave 2 requests/1 retry line/success, 3 requests/2 retry lines/`connection stalled; 3 attempts`, 1 request for the corrupted body, and an interrupted error in about 150 ms for the cancellation mode; with the pause ignoring the context the cancellation mode took about 4.1 s. (probe: external session, not retained by Kogen)
- evidence: {"id":"report-observer","kind":"observer","inputs":["features/steps/download-stall-retried__driver.js"],"observers":["features/steps/download-stall-retried__driver.js"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/download-stall-retried__driver.js good","exit":0,"output":"good reports accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/download-stall-retried__driver.js bad","exit":1,"output":"bad reports rejected\n"}]}
