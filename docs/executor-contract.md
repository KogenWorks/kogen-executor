# Claude Code executor environment contract

The Claude Code child environment, for every role and for the `--version` and `auth status` subcommands, removes these inherited variables:

- Credentials and routes: `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL`, `CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_VERTEX`, `CLAUDE_CODE_USE_FOUNDRY`, `CLAUDE_CODE_OAUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR`, `CLAUDE_CODE_API_KEY_FILE_DESCRIPTOR`, `ANTHROPIC_PROFILE`.
- Cloud credentials and profile selectors: `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, `AWS_SECURITY_TOKEN`, `AWS_PROFILE`, `AWS_DEFAULT_PROFILE`, `AWS_SHARED_CREDENTIALS_FILE`, `AWS_CONFIG_FILE`, `AWS_WEB_IDENTITY_TOKEN_FILE`, `AWS_BEARER_TOKEN_BEDROCK`, `GOOGLE_APPLICATION_CREDENTIALS`, `GOOGLE_CLOUD_ACCESS_TOKEN`, `ANTHROPIC_FOUNDRY_API_KEY`, `AZURE_CLIENT_SECRET`, `AZURE_CLIENT_CERTIFICATE_PATH`.
- Nested-session variables of a Claude Code that launched Kogen: `CLAUDECODE`, `CLAUDE_CODE_SESSION_ID`, `CLAUDE_CODE_CHILD_SESSION`, `CLAUDE_CODE_ENTRYPOINT`, `CLAUDE_CODE_MESSAGING_SOCKET`, `CLAUDE_CODE_MESSAGING_TOKEN`, `CLAUDE_CODE_SESSION_ATTENDED`, `CLAUDE_PID`, `CLAUDE_EFFORT`, `CLAUDE_CODE_EXECPATH`.
- Effort and environment scrub: `CLAUDE_CODE_EFFORT_LEVEL`, `CLAUDE_CODE_SUBPROCESS_ENV_SCRUB`.
- Configuration directory and updates (Kogen sets its own): `CLAUDE_CONFIG_DIR`, `DISABLE_UPDATES`.
- Model selectors: `ANTHROPIC_MODEL`, `ANTHROPIC_DEFAULT_MODEL`, `ANTHROPIC_DEFAULT_OPUS_MODEL`, `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_DEFAULT_HAIKU_MODEL`, `ANTHROPIC_DEFAULT_FABLE_MODEL`, `ANTHROPIC_SMALL_FAST_MODEL`, `CLAUDE_CODE_SUBAGENT_MODEL`, `CLAUDE_CODE_SUBAGENT_MODEL_FORCE`.
- Request shaping: `ANTHROPIC_CUSTOM_HEADERS`, `CLAUDE_CODE_EXTRA_BODY`, `ANTHROPIC_UNIX_SOCKET`.
- Cloud routes and authentication bypasses: `ANTHROPIC_BEDROCK_BASE_URL`, `ANTHROPIC_VERTEX_BASE_URL`, `ANTHROPIC_VERTEX_PROJECT_ID`, `ANTHROPIC_FOUNDRY_BASE_URL`, `ANTHROPIC_FOUNDRY_RESOURCE`, `CLAUDE_CODE_SKIP_BEDROCK_AUTH`, `CLAUDE_CODE_SKIP_VERTEX_AUTH`, `CLAUDE_CODE_SKIP_FOUNDRY_AUTH`.
- Git repository, index, object-store and namespace selectors: `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_COMMON_DIR`, `GIT_NAMESPACE`.
- Git configuration overrides: `GIT_CONFIG_COUNT`, `GIT_CONFIG_KEY_<n>` and `GIT_CONFIG_VALUE_<n>` (every variable with either prefix), `GIT_CONFIG_PARAMETERS`, `GIT_CONFIG_GLOBAL`, `GIT_CONFIG_SYSTEM`, `GIT_CONFIG_NOSYSTEM`.
- Claude Code behaviour: `MAX_THINKING_TOKENS`, `CLAUDE_CODE_MAX_OUTPUT_TOKENS`, `MAX_MCP_OUTPUT_TOKENS`, `BASH_DEFAULT_TIMEOUT_MS`, `BASH_MAX_TIMEOUT_MS`, `BASH_MAX_OUTPUT_LENGTH`, `CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR`, `DISABLE_PROMPT_CACHING`, `DISABLE_PROMPT_CACHING_HAIKU`, `DISABLE_PROMPT_CACHING_SONNET`, `DISABLE_PROMPT_CACHING_OPUS`, `DISABLE_PROMPT_CACHING_FABLE`.

Kogen's flags and runtime configuration directory determine model and route even without `--model`. Variables that choose no provider, model, repository or behaviour pass through unchanged: `PATH`, `HTTPS_PROXY`, `NO_PROXY`, `AWS_REGION`, `SSL_CERT_FILE`, `LANG`, `GIT_TERMINAL_PROMPT`, `GIT_SSH_COMMAND` and an inherited `GIT_OPTIONAL_LOCKS`. The child receives exactly one runtime `CLAUDE_CONFIG_DIR`, the supplied `HOME` and each managed value: `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1`, `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` and `DISABLE_UPDATES=1`; a stored token travels on file descriptor 3 (`CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR=3`). A Shape child gets exactly one `GIT_OPTIONAL_LOCKS=0`.

## Which Claude Code runs

Each Kogen release compiles in one version (`claudecode.Version`). The file `active` in
`~/.kogen/claude-code` can adopt a newer one: its content, without surrounding white space,
counts only when it is three numbers joined by dots, each of 1 to 6 digits, and is newer than
the compiled version, compared as numbers.

`Start` and `Describe` run `~/.kogen/claude-code/<version>/claude` for that version when it is a
regular, non-empty, executable file, it and its folders are owned by the user and not writable
by group or others, and the first word of its `--version` answer is that version. The pinned
size applies only to the compiled version. In every other case they run the compiled version,
and `Start` installs it when it is missing. The compiled version is not installed when the
adopted version is used. `Start` looks up and downloads a newer version only with
`Options.DailyUpdate`, when its check is due (below).

A session keeps the executable it started with in all its rounds. With the adopted version the
`executor_started` event has `claude_code_source` set to `updated`; with the compiled version
the field is absent. `Active` names the version and path without running or fully checking
them. `Probe`, `SetupToken`, `RuntimePath` and `RuntimeDir` always mean the compiled version.

## Updating Claude Code

`claudecode.Update(ctx, options, out)` looks for a newer Claude Code on demand. It waits for
`install.lock`, holds it until the check has ended and runs one check, whatever the age of the
last one. All files are in `~/.kogen/claude-code`.

With `Options.DailyUpdate`, `Start` runs the same check before it chooses the version, when the
check is due, so a version that passes runs in the same session. Without the option `Start`
checks nothing. The check is due when `harness.json` is missing or unreadable, or its
`checked_at` is missing, not a time, more than 24 hours old or in the future. When another
process holds `install.lock`, `Start` skips the check and does not wait; whether it is due is
read again under the lock. No problem of the check stops `Start`: the version in use stays, and
the problem is recorded in `last_result` as for `Update`. Only the caller's cancellation ends
`Start`, with the error of a cancelled start. When a new version passed or failed the hook test
in this check, `Start` writes the line of `Update` to `Options.Stderr`; otherwise it writes
nothing about the check, and no progress of its installation. The installation of a missing
compiled version still writes its progress and waits for `install.lock`.

The check makes one GET of `/latest` at the download origin (the test origin when
`KOGEN_CLAUDE_CODE_URL` is set), at most 60 seconds, the body included. The answer, without
surrounding white space, is a version in the form that `active` accepts. It is compared as
numbers with the version in use, which is the one `Start` would run. A version that is not
newer, or that is recorded as failed, is not downloaded. A newer one is installed into its own
folder, with size and SHA-256 from `/<version>/manifest.json` of the origin, also at the
official origin; then the hook test runs. A version that passes is written into `active`. The
folder of one that does not is removed, and the version is recorded as failed. `active` never
names a version that has not passed, and `Update` does not install the compiled version.

`harness.json` is a JSON object, written when the check ends, also after a problem:

- `checked_at`: the time, UTC, RFC 3339.
- `last_result`: what happened, as text. When `/latest` gives no version it begins with
  `unreachable` (the origin does not answer, or answers with another status than 200),
  `malformed answer` (the text ends with the answer in double quotes, cut after 40 characters
  and followed by `...`) or `timeout`.
- `failed`: an object from version to the failing check of its hook test. Entries stay.

A missing or unreadable `harness.json` counts as empty. A check that ends without a file
`active` writes the version in use into it. Both files are replaced whole: a reader sees the old
file or the new one.

`Update` writes one line to `out`, for example:

```
kogen: Claude Code 2.1.319 passed Kogen's hook self-test; now active (was 2.1.318)
kogen: Claude Code 2.1.319 failed Kogen's hook self-test (protected edit was not refused); staying on 2.1.318
kogen: Claude Code 2.1.318 is current (latest is 2.1.318)
kogen: Claude Code 2.1.319 failed Kogen's hook self-test earlier (protected edit was not refused); staying on 2.1.318
```

A problem (the lookup, the download, a hook test that could not run, a file that could not be
written) writes nothing to `out`, records no version as failed and leaves no folder of the
candidate. It is returned as `environment/claude_code_update_unfinished` with exit 3. A
cancelled caller gets the error of a cancelled start and no result is recorded. An unsupported
platform or a missing home gives the refusal of `Start`. The progress of the installation goes
to `Options.Stderr`.

## Provider failures

An error result reporting a provider overload, temporary unavailability, a 5xx API status, a lost API connection, a DNS lookup failure, a timeout or broken-pipe code
(`EAI_AGAIN`, `ENOTFOUND`, `ETIMEDOUT`, `EPIPE`) or `fetch failed` is
`executor/provider_unavailable`, distinct from startup `executor/unavailable`. Its
bounded, redacted detail identifies the provider diagnostic and is also reported in
`executor_round_failed`. A provider overload is run at most five times in all, with waits of
one, two, four and eight minutes before the later runs, like a Cloudflare challenge,
and is reported as `executor/provider_unavailable` only when it persists. The session
remains failed, cannot continue, and offers no exact resume; the adapter does not switch routes. A numeric API status of 408 or
429, like 500 to 599, is also `executor/provider_unavailable` and rerun when no
usage-limit or quota wording is present; existing text diagnostics take precedence.
A rate limit whose last
rate-limit event has a status other than `rejected`, and whose result text and errors
hold no usage-limit or quota wording, is likewise `executor/provider_unavailable`
(detail `rate limit (status <status>)`) and is rerun. A `rejected` last status is
also rerun when that event has a `resetsAt` in epoch seconds no more than 120
seconds after the wall clock at result handling (including a reset already in the
past), and the result text and errors contain none of `usage limit`, `usage_limit`
or `quota exceeded`. Its detail is `rate limit (status rejected)`. A `rejected`
status with no reset or a reset further away, no rate-limit event with a status,
or that usage-limit wording stays `executor/usage_limit` and is not rerun.
A refused organization (an assistant event with the error `oauth_org_not_allowed` and an
error result) is `executor/auth_refused`, decided before every other reading of an error
result, and is not run again.

## Round usage

`Usage` reports nullable token counts as `input`, `cached`, `cache_write`,
`output`, and `reasoning`; unreported counts are JSON null, including
`cache_write`. Cache writes are optional and are not required for complete usage
from every executor. Claude Code maps `cached` to cache reads and `cache_write`
to cache creation independently. Its `input` is the sum of fresh input, cache
reads and cache creation only when all three are reported. A creation-only
report is partial; no reported counts means unknown. An explicit zero remains
zero. Successful and failed terminal events include these counts when they
include usage. Cost remains the harness estimate, not a bill. With Claude Code,
a failed round returns the usage it reported together with its error.

### Claude Code round artifact persistence

Each round independently limits redacted payload persisted to `round-N.jsonl` and
`round-N.stderr`. The byte caps are fixed at 64 MiB (67108864) for the stream and
8 MiB (8388608) for stderr. These are observation limits, not execution limits. Stream lines
include their appended newline and are kept whole until the first overflow;
subsequent lines are counted but not saved. Stderr keeps its redacted byte prefix
and continues draining. An overflow appends one marker outside the payload cap:

```
{"type":"kogen_persistence_truncated","cap_bytes":4096,"unpersisted_lines":N,"unpersisted_bytes":B}

[kogen: stderr persistence stopped at cap_bytes=4096; unpersisted_bytes=B]
```

The stderr marker includes the leading separator newline. On either terminal
`executor_round_ended` or `executor_round_failed` event, overflow adds
`stream_persist_truncated: true` and `stream_persist_unpersisted_bytes`, or
`stderr_persist_truncated: true` and `stderr_persist_unpersisted_bytes`, for
the affected file only. The stderr fields also count stderr bytes that a failed or
short write to `round-N.stderr` did not persist, and stderr keeps draining after
such a failure. Under the cap and without a failed write these fields and markers
are absent.

A failed or short write to either artifact, including a truncation marker or the
final stderr redactor flush, fails a round that would otherwise succeed with
`executor/failed` rather than emitting `executor_round_ended`. When the round
already fails for another reason (for example a deadline, an interruption, a
protocol error, a usage limit or a missing structured submission), that
failure's reason and detail are kept. The terminal `executor_round_failed` event
has `artifact` (the basename `round-N.jsonl` or `round-N.stderr`) and
`kept_bytes` (the integer count actually written, including any marker bytes)
either way. The `executor/failed` error identifies only that basename and byte
count, not artifact content or the I/O error text. Stderr is drained and the
process group cleaned up before return.
This is not an fsync durability guarantee.
