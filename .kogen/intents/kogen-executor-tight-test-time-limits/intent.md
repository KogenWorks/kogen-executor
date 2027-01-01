# Widen timing guards in token_transport_test.go

Slug: kogen-executor-tight-test-time-limits
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### Widen timing guards in token_transport_test.go

Slug: kogen-executor-tight-test-time-limits

### Problem
Two timing bounds in `executor/claudecode/token_transport_test.go` can fail on a loaded host:
- `token_transport_test.go:97`: `3s` `time.After` waiting for the child `marker` file before starting the 300ms deadline test (cancels with `context.Canceled` instead of `context.DeadlineExceeded` if startup is slow).
- `token_transport_test.go:105`: `> 3s` elapsed-time assertion around `s.Round` with a real child running `sleep 60`.

### Need
Give the child startup wait a generous hang guard that names what it waited for, and raise the `s.Round` upper bound so slow child startup cannot fail it while still proving `sleep 60` was stopped (highest safe: `30s`). Keep every behaviour check (error classification, token non-disclosure, child start/stop).

### Acceptance
1. Delayed child startup under heavy CPU load does not cause a false failure.
2. Line 105 still proves the `sleep 60` child was stopped (`<= 30s`).
3. All existing behaviour assertions remain intact and `go test ./...` passes.
