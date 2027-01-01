# Resolve python3 binary in stopped child tests

Slug: repair-main-210b541c
Model: not applicable — this test-only change repairs stopped-child test execution under overridden HOME and introduces no state machine or interacting rules
Acceptance:
- .kogen/intents/repair-main-210b541c/acceptance.feature
- features/steps/repair-main-210b541c__steps.js

On `KogenWorks/kogen-executor` `main` at `210b541ca10128bde8d31df45f306887f3e4f310`, `GOFLAGS=-trimpath go test ./...` fails in `executor/claudecode` because `TestStoppedChildDoesNotHangRound` and `TestBrieflyStoppedChildNotEnded` time out waiting 120 seconds for `child.pid`. The fake Claude script invokes bare `python3`, which on this host resolves to a mise shim. When `claudecode` overrides `HOME` to the session's temporary `task.Home`, the shim prompts interactively instead of running `child.py`.

Repair both stopped-child tests in `executor/claudecode/stopped_command_test.go` so they execute `child.py` with a Python interpreter that works under the overridden `HOME` instead of hanging on a version-manager shim. Do not change production code or relax assertions.

## Decisions
- Ensure TestStoppedChildDoesNotHangRound and TestBrieflyStoppedChildNotEnded invoke a Python interpreter that runs cleanly when claudecode overrides HOME to task.Home (decision: D2, round 3) (evidence: executor/claudecode/stopped_command_test.go; executor/claudecode/fake_test.go)  (revises: D1 because the Request does not prescribe a specific resolution mechanism or environment variable name) (assumption: Other hosts using a different version manager shim for python3 behave the same way when HOME is overridden) (source: request)
- Resolve the python3 executable inside the test process via sys.executable before claudecode overrides HOME to task.Home (decision: D1, round 1) (evidence: executor/claudecode/stopped_command_test.go; executor/claudecode/fake_test.go) (assumption: Other hosts using a different version manager shim for python3 behave the same way when HOME is overridden; resolving sys.executable in the parent test process avoids the shim without hardcoding /usr/bin/python3) (source: request)

## Source comparison
- Request target: `KogenWorks/kogen-executor` `main` at `210b541ca10128bde8d31df45f306887f3e4f310`, failing check `GOFLAGS=-trimpath go test ./...` (`exit 1`, `FAIL`).
- Request output tail preserved verbatim:
  - `b.com/KogenAI/kogen-executor/features/steps/runtime_cache_driver	[no test files]`
  - `?   	github.com/KogenAI/kogen-executor/internal/golden	[no test files]`
  - `ok  	github.com/KogenAI/kogen-executor/spec	24.619s`
  - `ok  	github.com/KogenAI/kogen-executor/testkit/clauderuntime	(cached)`
  - `ok  	github.com/KogenAI/kogen-executor/testproc	(cached)`
  - `ok  	github.com/KogenAI/kogen-executor/thinking	(cached)`
- Addressed failure: `TestStoppedChildDoesNotHangRound` and `TestBrieflyStoppedChildNotEnded` in `executor/claudecode/stopped_command_test.go`.

## Tests
- Stopped child round termination succeeds when HOME is overridden: TestStoppedChildDoesNotHangRound in executor/claudecode/stopped_command_test.go (regression)
- Briefly stopped child is not ended when HOME is overridden: TestBrieflyStoppedChildNotEnded in executor/claudecode/stopped_command_test.go (regression)
- Full declared test suite passes with the fix: GOFLAGS=-trimpath go test ./... (existing)

## Feasibility
- none
