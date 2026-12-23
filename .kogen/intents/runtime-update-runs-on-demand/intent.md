# Update the managed Claude Code on demand

Slug: runtime-update-runs-on-demand
Model: not applicable — one check runs from start to end under one lock, and what it does follows from the version numbers and the record it reads at its start
Acceptance:
- .kogen/intents/runtime-update-runs-on-demand/acceptance.feature
- features/steps/runtime-update-runs-on-demand__steps.js
- features/steps/runtime-update-runs-on-demand__driver/main.go

`executor/claudecode` runs the version that the file `active` names and can test a candidate with the write hook (`testCandidate`), but nothing in it looks for a newer version. Only the second copy of the adapter, in the kogen repository, does, and `kogen provider update` needs it. This change adds the check here, so that copy can go later. All paths are under `Root(home)`.

1. The new exported function `Update(ctx context.Context, opts Options, out io.Writer) error` waits for `install.lock` and runs one check at once.
2. The check, under `install.lock`, makes one GET of `/latest` at the present download origin (the test origin when `KOGEN_CLAUDE_CODE_URL` is set), at most 60 seconds. The answer, without surrounding white space, is a version of three numbers, in the form that `active` accepts.
   - Not newer than the version in use, or recorded as failed: nothing is downloaded.
   - Newer: it is installed into its own folder by the present download steps, with size and SHA-256 from `/<version>/manifest.json` of the origin. Then the hook test runs. If it passes, the version is written into `active`. If it fails, its folder is removed and the version is recorded as failed with the failing check.
3. `harness.json` is a JSON object with `checked_at` (UTC, RFC 3339), `last_result` (text) and `failed` (object, version to failing check). It is written when the check ends, also after a problem. When `/latest` gives no version, `last_result` begins with `unreachable` (the origin does not answer), `malformed answer` or `timeout`. Every other result or problem has a text of its own that says what happened. A check that ends without a file `active` writes the version in use into it. Both files are replaced whole: a reader sees the old file or the new one.
4. The text for a malformed answer ends with the answer in double quotes. An answer of more than 40 characters is cut to its first 40, followed by `...`. Characters are counted, not bytes, so no character is cut in half.
5. `Update` writes one line to `out`, with the real versions and check:
   - `kogen: Claude Code 2.1.319 passed Kogen's hook self-test; now active (was 2.1.318)`
   - `kogen: Claude Code 2.1.319 failed Kogen's hook self-test (protected edit was not refused); staying on 2.1.318`
   - `kogen: Claude Code 2.1.318 is current (latest is 2.1.318)`
   - `kogen: Claude Code 2.1.319 failed Kogen's hook self-test earlier (protected edit was not refused); staying on 2.1.318`

   A problem is returned as an error of class `environment` and reason `claude_code_update_unfinished` with exit 3. The progress of the installation goes to `Options.Stderr`, as today.
6. `docs/executor-contract.md` describes the check in one section.

The program in the kogen repository writes the same files and lines, so both can work on the same home.

Unchanged: `Start`, which still makes no check; the installation of the compiled version with its compiled size and SHA-256; folders of other versions; the parameters and results of all present exported functions. `Update` does not install the compiled version. The internal functions `ensureRuntime`, `run`, `authStatus` and `childEnv` keep their signatures, and `testCandidate` stays the only method of `adapter` with its parameter and result types, because the steps of earlier Intents rely on both. Messages of the download steps name the version that is installed. The requests go through Go's default HTTP client, as today.

## Decisions
- Update(ctx, options, out) waits for install.lock, holds it until the check has ended and runs one check at once, whatever the age of the last one (decision: D1, round 1) (evidence: executor/claudecode/runtime.go) (source: request)
- The check makes one GET of /latest at the present download origin; its only time limit is 60 seconds, which include the body (decision: D2, round 1) (constraint: the limit is a fixed value and no option) (evidence: executor/claudecode/runtime.go) (source: request)
- A newer version is installed by the present download steps, with size and SHA-256 from the manifest of the origin, also at the official origin; the compiled size and SHA-256 stay those of the compiled version only (decision: D3, round 1) (evidence: executor/claudecode/runtime.go) (source: request)
- The version in use is the one Start would run: the adopted one when its executable passes the checks, otherwise the compiled one; versions are compared as numbers (decision: D4, round 1) (evidence: executor/claudecode/active.go) (source: request)
- A version that does not pass is never what active names: when active already names the candidate, whose folder is then missing or unusable, the version in use is written into active before the installation (decision: D5, round 1) (evidence: executor/claudecode/active.go; executor/claudecode/candidate.go) (assumption: an unusable adopted version is installed and tested again like a new one) (source: request)
- What an interrupted check left in the folder of the candidate is removed before the installation (decision: D6, round 1) (evidence: executor/claudecode/runtime.go) (source: request)
- A failing check that has several lines is put on one line, in the line for out and in failed, because Update writes one line (decision: D7, round 1) (evidence: executor/claudecode/claudecode.go; executor/claudecode/candidate.go) (source: request)
- The answer, cut first when it has more than 40 characters, stands between double quotes at the end of last_result; how a quote or a control character inside it is written is left to the Build (decision: D14, round 1) (evidence: executor/claudecode/claudecode.go) (revises: D8 because the request states only that the text ends with the answer in double quotes and fixes no escaping) (source: request)
- An answer with another status than 200 counts as unreachable (decision: D9, round 1) (evidence: executor/claudecode/runtime.go) (assumption: the request names only an origin that does not answer) (source: request)
- A problem writes nothing to out, does not record the candidate as failed and leaves no folder of it; this includes a hook test that could not run and a file that could not be written (decision: D10, round 1) (evidence: executor/claudecode/candidate.go) (source: request)
- A cancelled caller gets the error of a cancelled start; no result is recorded, and no folder of the candidate stays (decision: D11, round 1) (evidence: executor/claudecode/claudecode.go) (assumption: a cancelled check counts as not ended) (source: request)
- An unsupported platform or a missing home gives the present refusal of Start, because no check begins (decision: D12, round 1) (evidence: executor/claudecode/runtime.go; executor/claudecode/claudecode.go) (source: request)
- A harness.json that is missing or cannot be read counts as an empty record; earlier entries of failed stay when a new record is written (decision: D13, round 1) (assumption: a damaged record is replaced by the next check) (source: request)

## Source comparison
- Addressed: Need 1 to 6 are the numbered rules above. Acceptance items 1 to 5 are the first five scenarios, and items 6 and 7 are the rows of the sixth.
- Addressed beyond the listed acceptance cases, from the text of the Need: the limit of 60 seconds, the comparison as numbers, the official origin, files replaced whole, the lock, and the documentation.
- Omitted: the daily check at the start of a session, which is the next request, and removing the second copy of the adapter in the kogen repository.

## Proof size
No existing step can observe an update: it needs an origin, a runtime that plays the hook test, and a home with several versions. One driver program plays all of them through the public API. It has a build tag because it cannot compile before `Update` exists. It replaces Go's default HTTP transport in its own process, so the official origin is checked without a network. The limit of 60 seconds is checked without waiting for it: a build overlay lets every timer of the Go standard library set to between 50 and 60 seconds end after 3 seconds. The limit must therefore come from the standard library, for example a context with a timeout.

## Tests
- A candidate that passes is adopted and the next Start runs it, and one that ignores the refusal is removed, recorded and not downloaded again: add tests in executor/claudecode with a loopback origin and scripted runtimes (integration)
- A version that is not newer writes the line of the current version, and versions are compared as numbers: a table in the same test file (integration)
- A wrong SHA-256, refused connections and malformed answers give the error, the text of last_result and no candidate run: a table in the same test file with the answers of the acceptance (integration)
- The answer is cut after 40 characters and not bytes: the rows of that table with 40 and 42 characters (integration)
- The hook test cannot run without a hook command, and a cancelled caller gets the error of a cancelled start; neither leaves a folder or an entry in failed: cases in the same test file (integration)
- The lookup ends after 60 seconds: the timeout scenario of the acceptance (scenario)
- The official origin, the lock and files replaced whole: the scenarios of the acceptance with these names (scenario)
- Update is part of the exported API that kogen calls: add it to contract/claudecode_runtime_test.go (unit)
- The compiled version keeps its installation, size and SHA-256: runtime_test.go and runtime_verify_test.go in executor/claudecode (existing)
- docs/executor-contract.md describes the check: the last scenario of the acceptance (scenario)

## Feasibility
- evidence: {"id":"update-observer","kind":"observer","inputs":["features/steps/runtime-update-runs-on-demand__steps.js"],"observers":["features/steps/runtime-update-runs-on-demand__steps.js"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/runtime-update-runs-on-demand__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/runtime-update-runs-on-demand__steps.js bad","exit":1,"output":"observer rejected each defect\n"}]}
