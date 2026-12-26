# Run lean Build and Review sessions

Slug: run-lean-build-and-review-sessions
Model: not applicable — this change selects per-brief command-line flags, environment entries, settings, agent files and tool-event emission without introducing new session states.
Acceptance:
- .kogen/intents/run-lean-build-and-review-sessions/acceptance.feature
- features/steps/run-lean-build-and-review-sessions__steps.js
- features/steps/run-lean-build-and-review-sessions__driver/main.go

Add a `Lean` boolean field to `executor.Brief` so Claude Code and Antigravity sessions can run lean Build and Review sessions while keeping non-lean sessions unchanged.

When `Brief.Lean` is false, every Claude Code and Antigravity command line, environment, settings file and prompt remains unchanged.

When `Brief.Lean` is true for Claude Code:
- Every round passes the role's constraints text via `--system-prompt` and passes no `--append-system-prompt`.
- Every round passes `--tools Bash,Read,Edit,Write` and `--disable-slash-commands`.
- The child environment sets `CLAUDE_CODE_DISABLE_ATTACHMENTS=1` and `FORCE_PROMPT_CACHING_5M=1` once each (replacing any inherited values).
- The generated `--settings` JSON sets empty commit and pull request attribution (`"attribution": {"commit": "", "pr": ""}`).

When `Brief.Lean` is true for Antigravity:
- Streamed rounds pass `--disable-slash-commands`.
- Build and Review roles run as the named agent `kogen-build` or `kogen-review` (via `--agent`) whose definition is written to `.gemini/config/agents/<name>.md` under the user's home folder (`Task.Home` if set, otherwise `os.UserHomeDir()`), replacing any existing file of that name, declaring the five tools (`read_file`, `edit_file`, `write_file`, `run_command`, `finish`) and the role's constraints.
- The first streamed round sends the role constraints once with the brief (not repeated at the end) and later rounds send only the feedback; `FirstPromptBytes` reflects the lean first-round prompt length.
- Writes to protected paths (`Task.Protected`) are denied in `--settings` via `permissions.deny` rules (`write_file(...)` and `edit_file(...)`) alongside `"agentMode": ""`.

For Antigravity with any brief (lean or non-lean):
- Completed `edit_file`, `write_file` and `run_command` tool calls emit `executor_tool` events (`Edit`, `Write`, `Bash`) just as `read_file` already emits `Read`.

The Go test suite includes the required tests so both verification commands exit 0:
- `test "$(go test ./executor/claudecode -run '^TestLeanRoundArguments$|^TestOnlyALeanBriefGetsTheLeanSession$' -v | grep -c '^--- PASS')" -eq 2`
- `test "$(go test ./executor/antigravity -run '^TestLeanAgentAndProtectedSettings$|^TestStreamEmitsEditWriteAndCommandTools$|^TestOnlyALeanBriefGetsTheLeanAgent$' -v | grep -c '^--- PASS')" -eq 3`

## Proof size
A small Go acceptance driver (`features/steps/run-lean-build-and-review-sessions__driver/main.go`) is needed because `kogen-executor` is a Go library with no standalone CLI entry point and no existing Cucumber step invokes `claudecode.New` or `antigravity.New` with `executor.Brief`.

## Decisions
- Add Lean bool to executor.Brief so only briefs that opt in receive lean session settings (decision: D1, round 1) (constraint: executor.Brief has a Lean bool field (json:"lean,omitempty")) (constraint: When Lean is false, Claude Code and Antigravity keep their existing command lines, environments, settings files and prompts unchanged) (evidence: executor/executor.go; executor/claudecode/args.go; executor/antigravity/antigravity.go) (source: request)
- Configure lean Claude Code rounds, environment and attribution settings when Brief.Lean is true (decision: D2, round 1) (constraint: Every lean Claude Code round passes --system-prompt with the role constraints and omits --append-system-prompt) (constraint: Every lean Claude Code round passes --tools Bash,Read,Edit,Write and --disable-slash-commands) (constraint: The lean Claude Code child environment sets CLAUDE_CODE_DISABLE_ATTACHMENTS=1 and FORCE_PROMPT_CACHING_5M=1 once each) (constraint: The lean Claude Code settings file sets attribution.commit and attribution.pr to empty strings) (evidence: executor/claudecode/args.go; executor/claudecode/claudecode.go; executor/claudecode/session.go) (source: request)
- Configure lean Antigravity agent files, flags, prompts and protected-path deny rules when Brief.Lean is true (decision: D3, round 1) (constraint: Streamed lean Antigravity rounds pass --disable-slash-commands) (constraint: Lean Antigravity Build and Review sessions write kogen-build.md or kogen-review.md under .gemini/config/agents in the user home directory, replacing any existing file of that name, with the five tools read_file, edit_file, write_file, run_command and finish and the role constraints, and pass --agent with that agent name) (constraint: Lean Antigravity sends role constraints once with the brief on round 1 and only the feedback on later rounds, and FirstPromptBytes matches the lean first prompt length) (constraint: Lean Antigravity settings deny writes to protected paths via permissions.deny rules while keeping agentMode empty) (evidence: executor/antigravity/antigravity.go; executor/antigravity/stream.go; executor/antigravity/env_test.go) (assumption: Antigravity CLI v1.6.4 exposes --agent, --disable-slash-commands and --settings; custom agent markdown files under .gemini/config/agents use YAML frontmatter with tools and permissions.deny rules in settings JSON) (source: request)
- Emit normalized executor_tool events for edit, write and command calls in Antigravity streams for all briefs (decision: D4, round 1) (constraint: Completed edit_file, write_file and run_command tool calls emit executor_tool events with names Edit, Write and Bash alongside existing Read events for read_file) (constraint: Event emission applies to any Antigravity brief regardless of Brief.Lean) (evidence: executor/antigravity/stream.go; executor/antigravity/stream_test.go; contract/claudecode_rounds_test.go) (source: request)

## Source comparison
- Source commit `9caa990d6fa01daccfbcc431b5af62898070cac0` on branch `lab/tiny-kogen-20261225` is not present in this checkout; every requirement from `## Need` and `## Acceptance` is stated directly in this Intent so Build and Review can decide compliance from the checkout alone.
- `Brief.Lean` field and unchanged non-lean behavior for Claude Code and Antigravity: addressed in prose, D1, and acceptance scenario "Non-lean Claude Code and Antigravity sessions stay unchanged".
- Claude Code lean flags (`--system-prompt`, no `--append-system-prompt`, `--tools` `Bash,Read,Edit,Write`, `--disable-slash-commands`), environment (`CLAUDE_CODE_DISABLE_ATTACHMENTS=1`, `FORCE_PROMPT_CACHING_5M=1` once each), and empty commit/PR attribution settings: addressed in prose, D2, and acceptance scenario "Claude Code lean session uses lean flags, environment, and attribution settings".
- Antigravity lean streamed `--disable-slash-commands`, `kogen-build` / `kogen-review` agents under `.gemini/config/agents` with five tools and role constraints replacing existing files, single-preface round 1 and feedback-only later rounds, and protected-path write denials: addressed in prose, D3, and acceptance scenario "Antigravity lean session uses named agent, lean prompts, and protected path denials".
- Antigravity edit, write and command `executor_tool` events for any brief: addressed in prose, D4, and acceptance scenario "Antigravity emits tool events for edit, write, and command calls".
- Required request verification literal 1: `test "$(go test ./executor/claudecode -run '^TestLeanRoundArguments$|^TestOnlyALeanBriefGetsTheLeanSession$' -v | grep -c '^--- PASS')" -eq 2` (addressed in `## Tests`).
- Required request verification literal 2: `test "$(go test ./executor/antigravity -run '^TestLeanAgentAndProtectedSettings$|^TestStreamEmitsEditWriteAndCommandTools$|^TestOnlyALeanBriefGetsTheLeanAgent$' -v | grep -c '^--- PASS')" -eq 3` (addressed in `## Tests`).

## Tests
- Claude Code lean round arguments, environment deduplication, and empty attribution settings: add `TestLeanRoundArguments` in `executor/claudecode` verified by `test "$(go test ./executor/claudecode -run '^TestLeanRoundArguments$|^TestOnlyALeanBriefGetsTheLeanSession$' -v | grep -c '^--- PASS')" -eq 2` (integration)
- Non-lean Claude Code briefs keep stock arguments, environment, and settings: add `TestOnlyALeanBriefGetsTheLeanSession` in `executor/claudecode` (integration)
- Antigravity lean agent file replacement, streamed `--disable-slash-commands`, lean prompt layout, and protected path deny settings: add `TestLeanAgentAndProtectedSettings` in `executor/antigravity` verified by `test "$(go test ./executor/antigravity -run '^TestLeanAgentAndProtectedSettings$|^TestStreamEmitsEditWriteAndCommandTools$|^TestOnlyALeanBriefGetsTheLeanAgent$' -v | grep -c '^--- PASS')" -eq 3` (integration)
- Non-lean Antigravity briefs keep stock arguments, settings, prompts, and write no agent file: add `TestOnlyALeanBriefGetsTheLeanAgent` in `executor/antigravity` (integration)
- Antigravity stream emits `executor_tool` events for edit, write, and command tool calls alongside reads for any brief: add `TestStreamEmitsEditWriteAndCommandTools` in `executor/antigravity` (unit)
- End-to-end lean and non-lean behavior across both executors: `.kogen/intents/run-lean-build-and-review-sessions/acceptance.feature` (scenario)

## Feasibility
- none
