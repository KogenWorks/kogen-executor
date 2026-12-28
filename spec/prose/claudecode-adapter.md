# Claude Code adapter

## Preflight validation, environment scrubbing, and token delivery
- `Start` refuses unknown roles, non-object JSON schemas, and missing `HookCommand` with `executor/unavailable`, and refuses unsigned-in, non-subscription, or non-`firstParty` `auth status --json` answers with `executor/auth_refused`.
- Child processes strip inherited provider, cloud, nested-session, model-override, Git-override, and Claude behaviour variables while preserving benign variables (`PATH`, `HTTPS_PROXY`, `LANG`), setting `CLAUDE_CONFIG_DIR`, `DISABLE_UPDATES=1`, `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1`, `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`, and `GIT_OPTIONAL_LOCKS=0` for `shape`.
- A stored `Options.Token` travels exclusively on file descriptor 3 (`CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR=3`) and is redacted from persisted round streams, stderr, and emitted events.

## Role framing, targets, continuation, and lean sessions
- Round 1 passes `--session-id`, `--json-schema`, `--disallowedTools ScheduleWakeup`, and role constraints naming `6 rounds`, `150 turns`, and `target` without `--max-turns`; later rounds pass `--resume`; `FirstPromptBytes` equals the exact stdin prompt length of round 1.
- Every `build` session, and any other role whose brief sets `Brief.Lean`, passes the role constraints only as `--system-prompt` (with no `--append-system-prompt` and no copy in the prompt), `--tools Bash,Read,Edit,Write`, `--disable-slash-commands`, `CLAUDE_CODE_DISABLE_ATTACHMENTS=1`, `FORCE_PROMPT_CACHING_5M=1`, and empty attribution in settings.

## Repeated-failure stops and terminal session states
- A round after round 1 receiving feedback byte-identical to the previous round stops before starting Claude Code with `executor/repeated_failure` naming the feedback, while alternating distinct feedbacks continue across rounds.
- Empty feedback on round 2+ fails with `executor/failed`, and any round after a failed or closed session fails with `executor/failed` without launching a process.

## Hook enforcement and observation
- `claudecode.RunHook` `pretool` denies edits to protected files, files under protected directories, hard links to protected files, `.git` components, paths escaping the checkout (including via symlinks), the executor artifact directory, missing file paths, or any path in read-only (Shape) mode, logging a sentinel record before emitting PreToolUse deny JSON, and allows ordinary in-checkout files.
- `pretool` exits 2 on invalid policy or input; `posttool` logs `observed` and always exits 0.

## Stream protocol gates, hook liveness, structured output, and blockers
- `Round` refuses init events with non-`"none"` `apiKeySource` (`executor/auth_refused`), mismatched `session_id`, wrong `permissionMode`, non-empty `mcp_servers`, or wrong `cwd` (`executor/protocol`).
- A guarded write tool result without a matching hook sentinel or that succeeded after a hook denial stops the round with `executor/protocol`.
- Build blocker objects decode into `EndBlocker` with typed `BlockerClaim`; Shape and Review return `Structured` JSON and refuse missing `structured_output` with `executor/protocol`.

## Usage accounting and error classification
- `Round` computes `Usage.Input` as the sum of fresh input, cache read, and cache creation tokens only when all three are present (tracking `Cached`, `CacheWrite`, and `Output` independently, setting `State` to `complete`, `partial`, or `unknown`), and reports per-round `CostUSD` deltas.
- `oauth_org_not_allowed` classifies as `executor/auth_refused` ahead of other errors, `Prompt is too long` / `blocking_limit` as `candidate/context_budget_exceeded`, hard usage limits as `executor/usage_limit`, and 5xx/overload/connection diagnostics as `executor/provider_unavailable`.

## Transcript retention and open-session protection
- By default `Start` removes regular `<uuid>.jsonl` transcripts under `config/projects` older than 24 hours while preserving recent transcripts, non-transcript files, symlinks, and transcripts belonging to open sessions sharing the resolved config directory; `Close` releases that protection so a later `Start` prunes the old transcript.
- A non-positive `Options.TranscriptRetention` skips pruning without emitting a `transcripts` report.

## Adopted runtime selection and updates
- `claudecode.Update` queries `<origin>/latest` (via `KOGEN_CLAUDE_CODE_URL`), skips non-newer or previously failed versions, verifies manifest size and SHA-256, runs the hook self-test, writes `active` only on pass, removes failed candidates while recording them in `harness.json` `failed` without updating `active`, and returns `environment/claude_code_update_unfinished` (exit 3) on malformed or unreachable origin answers.
- `claudecode.Active` reports an adopted newer version when its executable is present; `Start` with `Options.DailyUpdate` runs the check only when `harness.json` is missing or older than 24 hours and never fails `Start` on update errors.
