# Write the fake Claude runtime under the fork lock

Slug: repair-main-c794dc11
Model: not applicable — the change only makes one test file write take an existing standard-library lock
Acceptance:
- .kogen/intents/repair-main-c794dc11/acceptance.feature
- features/steps/repair-main-c794dc11__steps.js

Repair the repository so every declared check passes on `main`. Commit `c794dc117a36c11b25160f215e515e25b395c710` on `KogenWorks/kogen-executor` `main` failed `GOFLAGS=-trimpath go test ./...`.

The retained log is cut off before the failing package and test. The same command passed on macOS while shaping, and the log's timings suggest a Linux host. One race that Linux reports as "text file busy" is present: `clauderuntime.Install` in `testkit/clauderuntime/fixture.go` writes the fake `claude` script with a plain `os.WriteFile`, while parallel tests in `contract/` install and start such scripts, which forks processes. A forked child can inherit the open write descriptor, and running that script then fails. The executor tests already avoid this with `writeExecutable` in `executor/claudecode/fake_test.go`.

Write that script while holding `syscall.ForkLock` for reading, around opening, writing and closing it. The installed file keeps its path, content, pinned platform size and mode. No production package changes.

Run `GOFLAGS=-trimpath go test ./...` on the Build host. A failure it shows is part of this change and is repaired without skipping, excluding or loosening a test.

## Decisions
- Repair the repository so every declared check passes on `main`, with no test skipped, excluded or loosened (decision: D1, round 1) (evidence: .kogen/project.yaml) (source: request)
- The shared fake runtime installer writes its claude script while holding syscall.ForkLock for reading, and keeps the path, content, pinned size and mode (decision: D2, round 1) (evidence: testkit/clauderuntime/fixture.go; contract/claudecode_rounds_test.go; executor/claudecode/fake_test.go) (assumption: that the failed run hit this Linux text-file-busy race, because the retained log names no failing test and the race was not reproduced) (source: request)
- Any other failure the Build host shows in a declared check is repaired in the same change (decision: D3, round 1) (evidence: .kogen/project.yaml) (source: request)

## Source comparison
- addressed: commit `c794dc117a36c11b25160f215e515e25b395c710`, repository `KogenWorks/kogen-executor`, branch `main`, and the command `GOFLAGS=-trimpath go test ./...`.
- addressed: the failed output, unchanged:

```
github.com/KogenAI/kogen-executor/features/steps/runtime_cache_driver	[no test files]
?   	github.com/KogenAI/kogen-executor/internal/golden	[no test files]
ok  	github.com/KogenAI/kogen-executor/spec	5.901s
ok  	github.com/KogenAI/kogen-executor/testkit/clauderuntime	0.132s
ok  	github.com/KogenAI/kogen-executor/testproc	0.044s
ok  	github.com/KogenAI/kogen-executor/thinking	0.002s
FAIL

exit 1
```

## Tests
- The fake runtime script is written only after an active fork finishes, at the pinned size and executable: scenario "Fake runtime installation waits for active forks" (scenario)
- The installed fake is still accepted by the production runtime path: testkit/clauderuntime/fixture_test.go and the contract/ tests (existing)
- Every declared check passes: the configured checks (existing)

## Proof size
No existing test observes whether the write takes the fork lock, and the busy-file failure is intermittent and Linux-only. The step file therefore carries one small probe test, added with `go test -overlay` without writing in the checkout.

## Feasibility
- A scratch run of the probe outside the checkout failed on the unchanged tree, passed with the lock added, and failed when the lock was taken after the write or the size was one byte short. (probe 1: macOS, Go 1.27.2)
