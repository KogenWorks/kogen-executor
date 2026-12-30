# Antigravity adapter

## Stream-JSON rounds, usage deltas, and continuation
- With `Task.Schema` set, `Round` invokes `agy` with `--input-format stream-json`, `--output-format stream-json`, and `--json-schema`, sends the prompt on stdin, sets `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1` when unset and `$HOME/.gemini/antigravity-cli/antigravity-oauth-token` exists as a regular file (leaving it unset when absent and passing caller-set values unchanged), verifies init `permission_mode` is `always-proceed`, returns `Structured` for `shape`/`review` and `EndFinish` for `build`, computes cumulative usage deltas on follow-up rounds, and passes `--conversation` after round 1.

## Build and Review agents
- For `build` and `review`, `Start` writes `<Home>/.gemini/config/agents/kogen-<role>.md` declaring `excludeDefaultComponents: true`, the fixed 5-tool list (`read_file`, `edit_file`, `write_file`, `run_command`, `finish`), and `Round` passes `--agent kogen-<role>`, `--disable-slash-commands`, and `--settings` denying `write_file(<path>)` and `edit_file(<path>)` for every protected path. The prompt carries no copy of the role framing.

## Shape question checkpoint and resume
- After a Shape round, `QuestionCheckpoint` encodes an opaque checkpoint bound to task root, model, effort, run ID, schema hash, handle version, and conversation ID.
- `ResumeQuestion` restores the session only when the checkpoint matches the task, `agy --version`, and an exact ID from `agy conversations list --limit 0`, refusing mismatched tasks with `executor/protocol` and version or conversation misses with `executor/unavailable`, and subsequent rounds report only new usage deltas.

## Non-stream JSON mode and malformed input refusal
- Without `Task.Schema`, `Round` runs `agy --output-format json -p=... --disable-slash-commands`, accepts valid JSON objects and `ending: "no_call"`, and refuses invalid JSON, non-object JSON, or negative usage counters with `executor/protocol`.

## Cancellation, deadline, missing binary, and exit errors
- A cancelled context stops `agy` and returns `executor/interrupted`, an expired deadline returns `executor/deadline`, a missing `agy` binary returns `executor/unavailable`, and a non-zero exit returns `executor/failed` with redacted stderr cause.

## Conversation ID and prompt size validation
- `Round` refuses a stream result whose `conversation_id` starts with `-` or contains whitespace, or whose conversation ID changes across rounds, and refuses a stream prompt exceeding the prompt byte limit, all with `executor/protocol`.
