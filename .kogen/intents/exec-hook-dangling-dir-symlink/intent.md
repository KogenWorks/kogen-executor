# Resolve dangling links from the real parent

Slug: exec-hook-dangling-dir-symlink
Model: not applicable — resolution and the write decision are calls over a fixed filesystem snapshot, not state transitions
Acceptance:
- .kogen/intents/exec-hook-dangling-dir-symlink/acceptance.feature
- features/steps/exec-hook-dangling-dir-symlink__steps.js
- features/steps/exec-hook-dangling-dir-symlink__driver/hook_test.go.txt

Fix `resolveReal(p string) string` in `executor/claudecode/hook.go` so a dangling symlink reached through a symlinked directory is resolved relative to its real parent rather than its lexical parent. The existing hook policy must deny a write to the resulting protected path and report that path. Limit product changes to the resolver fix and the requested Go unit coverage in `executor/claudecode`.

## Decisions
- Resolve the parent directory with `filepath.EvalSymlinks` before joining a relative dangling target. (source: request)
- Do not add comments, fallbacks, options, or changes beyond these outcomes. (source: request)

## Source comparison
- Addressed: the first scenario retains its exact requested name and checks the absolute result of `resolveReal` for the supplied alias and target. The feature fixture creates both symlinks but leaves the target absent.
- Superseded: the request's `<real-root>/protected/new.txt` counterexample is the old lexical-parent result. The first and second scenarios both require `<real-root>/deep/protected/new.txt`. The lexical-parent control is required to reject the old result.
- Addressed: the second scenario retains its exact requested name and calls `decide(pol policy, cwd, raw string) (allow bool, reason, resolved string)` with the supplied relative path and protected directory. It compares `allow=false` and the absolute path. Protection rules and reason are not changed (evidence: executor/claudecode/hook.go). The package unit test is required separately; acceptance uses its own test driver.
- Addressed: the third scenario retains its exact requested name and covers ordinary relative and absolute dangling-target resolution, appending a missing suffix to the resolved existing prefix, and returning the unresolved path for a self-loop as on the unchanged tree (evidence: executor/claudecode/hook.go; ran `node features/steps/exec-hook-dangling-dir-symlink__steps.js good`). The configured Go check runs `go test ./...` with `GOFLAGS=-trimpath` (evidence: .kogen/project.yaml). Nothing is omitted; no product edits are needed to protected paths.

## Tests
- Relative dangling symlinks inside symlinked directories resolve from the real parent directory: test `resolveReal` in `executor/claudecode` (regression)
- Protected writes through the relative dangling symlink are denied: create a unit test in `/home/lanes/work.noindex/loops/kogen-executor/executor/claudecode` that calls `decide` for `link/escape` with `deep/protected` protected (regression)
- Symlink resolution regression cases pass: create unit tests in `executor/claudecode` for relative and absolute dangling symlinks, non-existent paths, and symlink loops (unit)

## Feasibility
- Go 1.27.2, Node 24.21.0 and the configured Cucumber runner are available (toolchain probe: exit 0). The overlay driver is gofmt-clean and `TestPreToolDecisions` passed unchanged (format and baseline package probe: exit 0).
- The acceptance step injects a temporary Go overlay test, calls the real resolver or write policy on `t.TempDir()` fixtures, and reads the resulting JSON, not the test runner's summary. It never writes to the target. Observer controls ran the same bytes against the unchanged tree using the preserved cases and a protected path reached without the directory alias. Good accepted the real results; bad independently rejected every wrong path and an incorrect allow decision. The separate implementation-control patches applied cleanly in scratch (patch generation probe: exit 0).
- evidence: {"id":"hook-result-observer","kind":"observer","inputs":["executor/claudecode/hook.go"],"observers":["features/steps/exec-hook-dangling-dir-symlink__steps.js","features/steps/exec-hook-dangling-dir-symlink__driver/hook_test.go.txt"],"checks":[{"name":"good","command":"node features/steps/exec-hook-dangling-dir-symlink__steps.js good","exit":0,"output":"matched known hook results\n"},{"name":"bad","command":"node features/steps/exec-hook-dangling-dir-symlink__steps.js bad","exit":1,"output":"rejected each wrong hook result\n"}]}
