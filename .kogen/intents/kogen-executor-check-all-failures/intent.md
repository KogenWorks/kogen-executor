# Report every failing check in one run

Slug: kogen-executor-check-all-failures
Model: not applicable — the change is a build-file recipe and one shell script that runs a fixed list of commands once; there is no state to model
Acceptance:
- .kogen/intents/kogen-executor-check-all-failures/acceptance.feature
- features/steps/kogen-executor-check-all-failures__steps.js

`make check` runs the same four commands in the same order as today, but no longer stops at the first failing command. A runner script under `scripts/` runs every command, then prints one summary. The commands are, in this order:

1. `test -z "$(gofmt -l .)"`
2. `go build ./...`
3. `go vet ./...`
4. `GOFLAGS=-trimpath go test ./...`

The runner is a POSIX shell script, `scripts/check.sh`, that the `Makefile` `check` recipe calls as `sh scripts/check.sh` with the four commands as its arguments, one shell command per argument (the `$` of `$(gofmt -l .)` is written `$$` in the Makefile). The script takes any number of command arguments, runs each one with `sh -c`, from the directory it was started in, in the order given, and always runs all of them. It writes everything to standard output:

- For each failed command, in order, a line `== FAIL <command>` followed by the full output of that command (standard output and standard error together). Every such block comes before the summary. A failed command whose output lacks a final newline still leaves the summary starting on its own line.
- After the last command, the summary: the line `check summary:` and then one line per command, in the order given, `PASS <command>` or `FAIL <command>`, with nothing after them.
- Exit status zero when every command passed, non-zero when any command failed.

The output of commands that passed is not printed. `.kogen/project.yaml` stays as it is and no new dependency is added. The earlier behavior of `make check`, which stops at the first failing command, is replaced; nothing else is removed.

## Decisions
- `make check` runs every command it runs today, in the same order, and keeps going after a command fails (decision: D1, round 1) (evidence: Makefile; .kogen/project.yaml) (source: request)
- After the last command the runner prints one summary block that starts with the line `check summary:` and then one line per command, `PASS <command>` or `FAIL <command>`; the full output of each failed command appears above the summary under a line `== FAIL <command>` (decision: D2, round 1) (evidence: Makefile) (source: request)
- `make check` exits non-zero when any command failed and zero when all passed (decision: D3, round 1) (evidence: Makefile) (source: request)
- The runner lives in this repository as a POSIX shell script under `scripts/`, called from the Makefile, with no new dependency (decision: D4, round 1) (evidence: Makefile; README.md) (source: request)
- The runner is named `scripts/check.sh` and takes its commands as arguments, one shell command per argument; this interface is chosen here because the request leaves it open, and acceptance finds the script through the path the Makefile names under `scripts/` and runs it with `sh` (decision: D5, round 1) (evidence: Makefile) (assumption: the script name and the one-command-per-argument convention are chosen here, not stated by the request) (source: request)
- The runner writes the failed-command output and the summary to standard output, merges a command's standard error into its output, and does not print the output of passing commands, because the request asks only for the output of failed commands (decision: D6, round 1) (assumption: passing commands' output is hidden; the request only requires failed output) (source: request)
- Acceptance runs the runner and the Makefile in scratch directories with recording stand-ins for `gofmt` and `go` first on PATH, so the repository's own tests are not run and need not fail; the GNU make already installed is used (decision: D7, round 1) (evidence: .kogen/intents/executor-make-check-entry/intent.md; .kogen/project.yaml) (assumption: GNU make is installed where acceptance runs) (source: request)

## Source comparison
- Item 1, every command runs in the same order and the run continues after a failure: addressed by the first scenario (recorded commands in order, all PASS) and the third scenario (first command fails, every later command still runs and is listed).
- Item 2, summary block, `PASS`/`FAIL` lines, failed output above the summary under `== FAIL <command>`: addressed by the second scenario (two failing commands with standard output, standard error and an output without a final newline) and by the summary lines in the first and third scenarios.
- Item 3, exit status: addressed by the exit-status steps of all three scenarios.
- Item 4, runner under `scripts/` called from the Makefile, no new dependency: addressed because acceptance finds the script through the Makefile and runs it with `sh`; no dependency is added.
- Acceptance 1 (all pass) is the first scenario, run with stand-ins on the repository's Makefile and script rather than the real Go toolchain, as the check notes allow; acceptance 2 is the second scenario, run on the runner with its own command list; acceptance 3 is the third scenario.
- `.kogen/project.yaml` checks pass unchanged: the file is not edited.
- Superseded: the earlier Intent executor-make-check-entry required `make check` to stop at the first failure and `make -n check` to print the four commands. This request replaces that behavior; that Intent's own files are left untouched.

## Tests
- `make check` runs the four commands in order and exits zero with four `PASS` lines when all pass: the first scenario of acceptance.feature (scenario)
- Two failing commands are both listed as `FAIL`, with their full output above the summary under `== FAIL <command>`, passing commands listed as `PASS`, and the exit status is non-zero: the second scenario (scenario)
- When the first command fails, every later command still runs and is listed in the summary: the third scenario (scenario)

## Feasibility
- none
