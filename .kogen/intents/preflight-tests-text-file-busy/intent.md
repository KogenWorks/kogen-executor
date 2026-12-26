# Write test executables under the fork lock

Slug: preflight-tests-text-file-busy
Model: not applicable — the change only makes test file writes take an existing standard-library lock; it adds no state
Acceptance:
- .kogen/intents/preflight-tests-text-file-busy/acceptance.feature
- features/steps/preflight-tests-text-file-busy__steps.js

Running the tests in parallel on Linux sometimes fails with "text file busy": one goroutine writes an executable script or stand-in binary while another test forks a child, and the child inherits the open write descriptor.

Add one shared executable-writing test helper in `executor/claudecode/fake_test.go`. It holds `syscall.ForkLock` for reading around opening, writing and closing the file, with the permissions the caller supplies. Route these writes through it:

- `preflightScript` in `executor/claudecode/preflight_failure_test.go`.
- The initial script write of `writeStandIn` in `executor/claudecode/fake_test.go`. The platform-pinned size and the requested mode are still applied afterwards.
- The write of a non-compiled version in `writeVersion` in `executor/claudecode/active_test.go`. The compiled version still goes through `writeStandIn`.

Only test files change. Remove imports that the change leaves unused.

## Decisions
- One shared helper in executor/claudecode/fake_test.go holds syscall.ForkLock for reading around opening, writing and closing an executable file written with the caller-supplied permissions (decision: D1, round 1) (evidence: executor/claudecode/fake_test.go) (source: request)
- The size and mode changes writeStandIn applies after its write stay after the shared helper and outside the lock, because they open no file descriptor (decision: D2, round 1) (evidence: executor/claudecode/fake_test.go) (source: request)
- Only the executable writes the request names in preflight_failure_test.go, fake_test.go and active_test.go go through the helper; no production file and no other test file changes (decision: D3, round 1) (evidence: executor/claudecode/preflight_failure_test.go; executor/claudecode/fake_test.go; executor/claudecode/active_test.go) (source: request)
- Acceptance observes the lock with a probe test added by go test -overlay that calls the existing helpers preflightScript, writeStandIn and writeVersion (decision: D4, round 1) (constraint: preflightScript, writeStandIn and writeVersion keep their names and signatures) (constraint: the claudecode test package declares no function whose name starts with probe or TestPreflightBusyProbe) (evidence: executor/claudecode/preflight_failure_test.go; executor/claudecode/fake_test.go; executor/claudecode/active_test.go) (source: request)

## Source comparison
- Shared helper, read lock and caller-supplied permissions: addressed in the prose and D1; the version scenario observes that the lock is shared by readers and held while the file is open and being written.
- Preflight scenario: addressed by the first scenario, which runs the five named tests of preflight_failure_test.go 20 times.
- Stand-in scenario: addressed by the second scenario, with the pinned size, mode 0755 and TestInitGateFailures run 10 times.
- Version scenario: addressed by the third scenario. The request says five parallel active-version tests; the file has five such tests, of which TestAdoptedVersionInstallsNothing does not call t.Parallel. All five run by name and none is changed to become parallel.

## Tests
- The preflight script write waits while the fork lock is held for writing: scenario "Preflight script creation waits for active forks" (scenario)
- The stand-in write waits for the lock and keeps the pinned size and requested mode: scenario "Stand-in runtime creation waits for active forks" (scenario)
- The non-compiled version write waits for the lock, and holds it for reading while the file is open and written: scenario "Non-compiled version binaries wait for active forks" (scenario)
- The preflight failure, initialization-gate and active-version behaviour is unchanged: the existing tests in preflight_failure_test.go, adapter_test.go and active_test.go (existing)

## Proof size
No existing step or test can observe whether a write takes the fork lock, and the busy-text-file failure is intermittent. One step file therefore carries a small probe test. `go test -overlay` adds it to the package without writing in the checkout.

## Feasibility
- A scratch run of the probe outside the checkout on linux/amd64 with Go 1.27.2 failed all four probe tests on the unchanged tree and passed them with the lock added; the three scenarios then passed.
