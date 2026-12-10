# Add a make check entry point

Slug: executor-make-check-entry
Model: not applicable — the change adds a build-file target and a README sentence; there is no state to model
Acceptance:
- .kogen/intents/executor-make-check-entry/acceptance.feature
- features/steps/executor-make-check-entry__steps.js

The repository gets one command that runs its checks: a `Makefile` at the repository root with a `check` target, declared `.PHONY`. The target runs exactly these commands, in this order, and stops at the first failure (make runs no later command and itself exits non-zero; make's own status, not the failing command's code):

1. `test -z "$(gofmt -l .)"`
2. `go build ./...`
3. `go vet ./...`
4. `GOFLAGS=-trimpath go test ./...`

README.md tells the reader to run `make check` before a change is finished. `.kogen/project.yaml` stays as it is; no checks are added, no commands are changed and no tests are touched. Nothing is replaced or removed.

## Decisions
- The `Makefile` at the repository root declares `.PHONY: check` and has one `check` target whose recipe is exactly the four commands above, in that order, as separate recipe lines; the `$` of `$(gofmt -l .)` is written `$$` in the Makefile so that make passes `$(gofmt -l .)` to the shell and `make -n check` prints the command as listed (evidence: .kogen/project.yaml) (source: request)
- The target stops at the first failure: make runs no later command and itself exits non-zero, make's own status, not the failing command's code; the exact non-zero value is not checked. The default make behavior is kept: no `-` prefix, no `.IGNORE`, no command chaining that hides a failure (evidence: .kogen/project.yaml) (source: request)
- README.md gets one paragraph at the start of its Testing section that says to run `make check` before a change is finished; the existing race-detector command and the rest of the README are left as they are (evidence: README.md) (source: request)
- `.kogen/project.yaml` is kept byte-for-byte; acceptance compares its SHA-256, 5f4240670f46fa1b97fe56053f83183748783decaaf648ddb58562e34e5af0ba, taken from the base commit (evidence: .kogen/project.yaml) (source: request)
- Acceptance runs make in scratch directories with recording stand-ins for `gofmt` and `go` placed first on PATH, so it observes which commands make ran, with which GOFLAGS, and make's exit status, without running the real Go toolchain; it uses the GNU make already installed (assumption: GNU make is installed where acceptance runs) (source: request)
- Makefile at repository root with .PHONY: check and one check target running exactly the four listed commands in order, `$` doubled in the first command (decision: D1, round 1) (evidence: .kogen/project.yaml) (assumption: GNU make behavior of printing the recipe under make -n was not probed in this session) (source: request)
- The target stops at the first failure: make runs no later command and itself exits non-zero (make's own status), by keeping make's default recipe behavior (decision: D2, round 1) (evidence: .kogen/project.yaml) (source: request)
- README.md gets a paragraph at the start of its Testing section telling the reader to run make check before a change is finished (decision: D3, round 1) (evidence: README.md) (source: request)
- project.yaml stays byte-for-byte; acceptance compares its SHA-256 5f4240670f46fa1b97fe56053f83183748783decaaf648ddb58562e34e5af0ba (decision: D4, round 1) (evidence: .kogen/project.yaml) (source: request)
- Acceptance runs make with recording gofmt and go stand-ins in scratch directories and uses installed GNU make (decision: D5, round 1) (assumption: GNU make is installed where acceptance runs) (source: request)

## Source comparison
- Makefile `check` target with `.PHONY`, four commands in the listed order: addressed by the first and second scenarios of acceptance.feature (`make -n check` output; recorded commands in a scratch directory).
- Stops at the first failure, non-zero exit of make, no later command run: addressed by the second scenario (a failing first command and a failing `go vet`).
- README.md names `make check` as the command to run before finishing a change: addressed by the third scenario.
- `.kogen/project.yaml` unchanged, no checks added, no commands changed, no tests touched: addressed by the fourth scenario (SHA-256 of the file); no test file is edited by this Intent.
- The exact non-zero exit value of make: omitted on purpose; only non-zero is checked.

## Tests
- `make check` runs the four commands in the listed order, and is not defeated by an existing file named check: the first scenario of acceptance.feature (scenario)
- It runs no later command after the first failure and make exits non-zero, while a fully passing run exits zero and runs all four with their GOFLAGS: the second scenario (scenario)
- README.md tells the reader to run `make check` before finishing a change: the third scenario (scenario)
- `.kogen/project.yaml` is unchanged: the fourth scenario (scenario)

## Feasibility
- none
