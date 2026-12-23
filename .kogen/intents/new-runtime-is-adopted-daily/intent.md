# Adopt a new Claude Code once a day

Slug: new-runtime-is-adopted-daily
Model: not applicable — each Start decides once, from the age of one record and one lock, whether the existing check runs
Acceptance:
- .kogen/intents/new-runtime-is-adopted-daily/acceptance.feature
- features/steps/new-runtime-is-adopted-daily__steps.js
- features/steps/new-runtime-is-adopted-daily__driver/main.go

`Start` in `executor/claudecode` installs the compiled version when it is missing and never looks for a newer one. Only the second copy of the adapter, in the kogen repository, looks once a day. `Update` already has the check; this change lets `Start` run it, so that copy can go later. All paths are under `Root(home)`.

1. The new option `DailyUpdate` of `Options`. With it, `Start` runs the check of `Update` before it chooses the version, when the check is due. A version that passes therefore runs in the same session. Without it, `Start` checks nothing.
2. Due means: `harness.json` is missing or unreadable, or its `checked_at` is missing, more than 24 hours old, or in the future.
3. When another process holds `install.lock`, `Start` skips the check and does not wait for it.
4. No problem of the check stops `Start`; the version in use stays. The check records the problem in `last_result` as it does for `Update`, for example beginning with `unreachable`. Only the caller's own cancellation ends `Start`.
5. When a new version passed or failed the hook test in this check, `Start` writes the same line as `Update` to the option `Stderr`, for example `kogen: Claude Code 2.1.319 passed Kogen's hook self-test; now active (was 2.1.318)`. In all other cases it writes nothing about the check: not for a version that is current or failed earlier, not for a problem, and no progress of the installation.
6. `docs/executor-contract.md` says when the check runs. Its two sentences that say that `Start` makes no check and that no version is looked up are corrected.

Unchanged: `Update`; the files and lines of the check; the parameters and results of all present exported functions; `Start` without `DailyUpdate`. The installation of a missing compiled version also stays as it is: it writes its progress and waits for `install.lock`.

The steps of earlier Intents find `testCandidate` by its types, so no other method of `adapter` may have the parameters `(context.Context, string)` and the results `(string, error)`.

## Decisions
- A new field DailyUpdate of Options, a bool: with it, Start runs the check of Update before it chooses the version, when the check is due; without it, Start checks nothing (decision: D1, round 1) (evidence: executor/claudecode/claudecode.go; executor/claudecode/update.go) (source: request)
- The check is due when harness.json is missing or unreadable, or its checked_at is missing, more than 24 hours old, or in the future (decision: D2, round 1) (constraint: 24 hours is a fixed value and no option) (evidence: executor/claudecode/update.go) (assumption: a checked_at that is not a time counts as missing) (source: request)
- When another process holds install.lock, Start skips the check and does not wait for it; whether the check is due is read again under the lock, so a start that comes just after the check of another process does not repeat it (decision: D3, round 1) (evidence: executor/claudecode/update.go; executor/claudecode/runtime.go) (source: request)
- No problem of the check stops Start; the version in use stays; only the caller's own cancellation ends Start, with the present error of a cancelled start (decision: D4, round 1) (evidence: executor/claudecode/claudecode.go; executor/claudecode/update.go) (source: request)
- When a new version passed or failed the hook test in this check, Start writes the same line as Update to Stderr; in all other cases it writes nothing about the check (decision: D5, round 1) (constraint: the progress of an installation that the check makes is never written, because it comes before the result is known) (evidence: executor/claudecode/runtime.go; executor/claudecode/update.go) (assumption: the progress of the check stays silent also when the new version then passes) (source: request)

## Source comparison
- Addressed: Need 1 to 6 are the numbered rules above. Acceptance items 1 to 5 are the scenarios for a version that passes, the due check, a check without a hook test result with its case of refused connections, the lock, and the option.
- Addressed beyond the listed acceptance items, from the text of the Need: a version that fails the hook test, a harness.json that is unreadable or has no checked_at, other problems of the check, the caller's cancellation, and the documentation.
- Omitted: removing the second copy of the adapter in the kogen repository, which is not part of this request.

## Proof size
No existing step starts a session that makes a check. One driver program plays the origin, the runtimes and the hook test through the public API. It repeats the scripted session of an earlier driver, because the files of another Intent may not be used. It sets `DailyUpdate` by name, so it also compiles before the option exists.

## Tests
- With DailyUpdate and no harness.json, Start runs a version that passes and writes the line to Stderr; one that fails does not run and its line is written: add tests in executor/claudecode/update_test.go with a loopback origin and scripted runtimes (integration)
- The check is due by the age of checked_at, 25 hours, 23 hours and one hour in the future, and the next Start sends no request: a table in the same test file (integration)
- An origin that refuses connections leaves Start successful with the compiled version, and last_result begins with unreachable: a test in the same file (integration)
- While the test holds install.lock and the compiled version is installed, Start succeeds with the compiled version and sends no request: a test in the same file (integration)
- In the same home with a checked_at 25 hours old, Start without DailyUpdate sends no request and Start with it sends one: one test in the same file (integration)
- A caller that cancels during the check gets the error of a cancelled start: a test in the same file (integration)
- DailyUpdate is part of the API that kogen uses: name it in contract/claudecode_runtime_test.go (unit)
- Update keeps its lines, files and errors: the present tests of executor/claudecode/update_test.go (existing)
- docs/executor-contract.md says when the check runs: the last scenario of the acceptance (scenario)

## Feasibility
- evidence: {"id":"daily-observer","kind":"observer","inputs":["features/steps/new-runtime-is-adopted-daily__steps.js"],"observers":["features/steps/new-runtime-is-adopted-daily__steps.js"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/new-runtime-is-adopted-daily__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/new-runtime-is-adopted-daily__steps.js bad","exit":1,"output":"observer rejected each defect\n"}]}
