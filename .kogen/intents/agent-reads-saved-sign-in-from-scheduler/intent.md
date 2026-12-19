# Force file token storage for agy rounds

Slug: agent-reads-saved-sign-in-from-scheduler
Model: not applicable — setting one default child environment variable has no state transitions
Acceptance:
- .kogen/intents/agent-reads-saved-sign-in-from-scheduler/acceptance.feature
- features/steps/agent-reads-saved-sign-in-from-scheduler__steps.js
- features/steps/agent-reads-saved-sign-in-from-scheduler__driver/main.go

When `executor/antigravity` starts `agy` for a round in `session.Round` (`executor/antigravity/antigravity.go`, currently `exec.Command("agy", args...)` without `cmd.Env`), set `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1` in the child environment unless Kogen's own environment already sets `AGY_CLI_FORCE_FILE_TOKEN_STORAGE`, in which case pass the caller's value through unchanged. This fixes macOS scheduler runs (cron and launchd) where `agy` otherwise checks the macOS keychain instead of its saved sign-in file and fails with a sign-in error, while changing nothing on Linux. Nothing else in the child environment or command-line arguments changes, `Describe()` and `question.go` are unchanged, and `executor/claudecode` is not given `AGY_CLI_FORCE_FILE_TOKEN_STORAGE`.

## Decisions
- Set AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 on the agy child process started by executor/antigravity session.Round when Kogen's environment does not already define AGY_CLI_FORCE_FILE_TOKEN_STORAGE (decision: D1, round 1) (constraint: Apply to Shape, Build and Review rounds in executor/antigravity/antigravity.go) (constraint: Preserve any caller-supplied value of AGY_CLI_FORCE_FILE_TOKEN_STORAGE unchanged, including 0 or empty string) (constraint: Add no setting, flag or environment variable to disable or override this default) (evidence: executor/antigravity/antigravity.go) (source: request)
- Leave all other child environment variables, all agy command-line arguments, Describe and question.go subcommands, and executor/claudecode unchanged (decision: D2, round 1) (constraint: Do not add AGY_CLI_FORCE_FILE_TOKEN_STORAGE to executor/claudecode) (constraint: Keep all existing argument tests in executor/antigravity unchanged) (evidence: executor/antigravity/antigravity.go; executor/antigravity/question.go; executor/claudecode/args.go; executor/antigravity/stream_test.go; executor/antigravity/question_test.go) (source: request)
- Add focused unit and fake-binary integration tests for the round environment in a new test file under executor/antigravity/ (decision: D3, round 1) (constraint: Do not edit existing argument tests in executor/antigravity) (evidence: executor/antigravity/round_test.go; executor/antigravity/stream_test.go; executor/antigravity/question_test.go) (source: request)

## Source comparison
- Addressed: Problem (Issue a85d0f55-56b1-4ff0-952a-b018c7459e3b) and Need are captured in the prose and D1–D2. Under cron on macOS, `agy usage --json` failed with `Error: Please sign in to view account usage. Launch the CLI without arguments to sign in.`, whereas setting `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1` restored file-based token storage. `executor/antigravity/antigravity.go` currently starts `agy` in `session.Round` with `exec.Command("agy", args...)` without setting `cmd.Env`, so `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1` is added only when Kogen's own environment does not set `AGY_CLI_FORCE_FILE_TOKEN_STORAGE`, and any preset value is passed through unchanged. `Describe()` (`agy --version`), `question.go` (`agy conversations list`), and `executor/claudecode` remain untouched.
- Addressed: All five Acceptance items are mapped one-to-one to the five required scenarios in `acceptance.feature` (`Environment set in every role`, `Caller value kept`, `Rest unchanged`, `Other executor untouched`, `Existing tests unchanged`) using a local fake binary driver with no network or model calls.
- Omitted (explicitly optional in Request): `executor/live` live contract test is noted as optional and not required by the Request.

## Tests
- Round child environment adds the file-token-storage default when unset across every role: add a table-driven test in a new `executor/antigravity/` test file running a fake `agy` binary through Shape, Build and Review rounds (regression)
- Caller-supplied value of the file-token-storage variable is preserved unchanged: add unit and fake-binary cases covering preset values including empty string in the new `executor/antigravity/` test file (unit)
- Other child environment variables and round arguments stay unchanged: verify exact environment difference and baseline arguments in the new `executor/antigravity/` test file (integration)
- Claude Code executor does not receive the Antigravity variable: covered by the acceptance scenario exercising `executor/claudecode` with its fake binary (scenario)
- Existing Antigravity argument tests pass without edits: retain `TestLongPromptAndFailedUsage` and `TestResumeShapeQuestion` unchanged (evidence: executor/antigravity/stream_test.go; executor/antigravity/question_test.go) (existing)

## Feasibility
- evidence: {"id":"antigravity-round-env-observer","kind":"observer","inputs":["executor/antigravity/antigravity.go","executor/antigravity/stream_test.go","executor/antigravity/question_test.go"],"observers":["features/steps/agent-reads-saved-sign-in-from-scheduler__steps.js","features/steps/agent-reads-saved-sign-in-from-scheduler__driver/main.go"],"checks":[{"name":"good","command":"node features/steps/agent-reads-saved-sign-in-from-scheduler__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"node features/steps/agent-reads-saved-sign-in-from-scheduler__steps.js bad","exit":1,"output":"observer rejected\n"}]}
