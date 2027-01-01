# Write claudecode test executables under ForkLock

Slug: repair-main-9721c0da
Model: not applicable — tests only guard executable writes with syscall.ForkLock
Acceptance:
- .kogen/intents/repair-main-9721c0da/acceptance.feature
- features/steps/repair-main-9721c0da__steps.js
- features/steps/repair-main-9721c0da__driver/main.go

Route every remaining executable `os.WriteFile` call in `executor/claudecode/*_test.go` through the existing `writeExecutable` helper in `executor/claudecode/fake_test.go` so that executable test files are written while holding `syscall.ForkLock.RLock()`. No production code changes.

The 7 affected test files are:
- `executor/claudecode/persistence_test.go` (4 calls)
- `executor/claudecode/preflight_process_test.go` (1 call)
- `executor/claudecode/runtime_test.go` (3 calls)
- `executor/claudecode/runtime_verify_test.go` (4 calls)
- `executor/claudecode/session_quint_replay_test.go` (1 call)
- `executor/claudecode/token_transport_test.go` (3 calls)
- `executor/claudecode/update_test.go` (1 call)

## Decisions
- Reuse the existing `writeExecutable` helper in `executor/claudecode/fake_test.go` that holds `syscall.ForkLock.RLock()` and defers `syscall.ForkLock.RUnlock()` around `os.WriteFile` (evidence: executor/claudecode/fake_test.go) (source: request)
- Keep all remaining `os` package imports in the 7 updated `executor/claudecode/*_test.go` files because each file still references other `os` functions or types (evidence: executor/claudecode/persistence_test.go; executor/claudecode/preflight_process_test.go; executor/claudecode/runtime_test.go; executor/claudecode/runtime_verify_test.go; executor/claudecode/session_quint_replay_test.go; executor/claudecode/token_transport_test.go; executor/claudecode/update_test.go) (source: request)
- Repair the unguarded executable test writes in `executor/claudecode` as the remaining instance of the `syscall.ForkLock` fix pattern already applied to `testkit/clauderuntime/fixture.go` and `executor/claudecode/fake_test.go` (evidence: testkit/clauderuntime/fixture.go; executor/claudecode/fake_test.go) (assumption: the request log for `GOFLAGS=-trimpath go test ./...` on `9721c0da5a5883e4a4a9a6b0d833e0f9d29a1ba5` is truncated before `features/steps/runtime_cache_driver`, and on this `darwin/arm64` checkout every package passes on `HEAD` `210b541ca10128bde8d31df45f306887f3e4f310`, with `executor/claudecode` taking 115.321s) (source: request)

## Source comparison
- Request commit and target: `9721c0da5a5883e4a4a9a6b0d833e0f9d29a1ba5` on `KogenWorks/kogen-executor` `main`
- Declared check named in request: `GOFLAGS=-trimpath go test ./...` (evidence: .kogen/project.yaml)
- Retained truncated tail from request:
  - `hub.com/KogenAI/kogen-executor/features/steps/runtime_cache_driver	[no test files]`
  - `?   	github.com/KogenAI/kogen-executor/internal/golden	[no test files]`
  - `ok  	github.com/KogenAI/kogen-executor/spec	19.212s`
  - `ok  	github.com/KogenAI/kogen-executor/testkit/clauderuntime	1.791s`
  - `ok  	github.com/KogenAI/kogen-executor/testproc	(cached)`
  - `ok  	github.com/KogenAI/kogen-executor/thinking	(cached)`
  - `FAIL`
  - `exit 1`
- The failing package name is truncated above `features/steps/runtime_cache_driver`; this Intent fixes the 17 remaining unguarded executable `os.WriteFile` calls in `executor/claudecode/*_test.go` and does not change `.kogen/project.yaml` or production code.

## Proof size
`features/steps/repair-main-9721c0da__driver/main.go` parses `executor/claudecode/*_test.go` with Go's standard `go/parser` and `go/ast` packages so the acceptance step checks executable `os.WriteFile` calls and `writeExecutable`'s `syscall.ForkLock` guard structurally instead of using regexes.

## Tests
- Every executable `os.WriteFile` call in `executor/claudecode/*_test.go` goes through `writeExecutable`: Every claudecode test executable is written under ForkLock (scenario)
- `writeExecutable` holds `syscall.ForkLock.RLock()` and defers `syscall.ForkLock.RUnlock()` around `os.WriteFile`: Every claudecode test executable is written under ForkLock (scenario)
- Existing `executor/claudecode` tests continue to compile and pass: `GOFLAGS=-trimpath go test ./...` configured check (existing)

## Feasibility
- none
