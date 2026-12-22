# Run the adopted Claude Code version

Slug: adopted-runtime-version-is-used
Model: not applicable — which executable runs is one decision at Start over files on disk, and the session already keeps the path it was given; there is no interacting state
Acceptance:
- .kogen/intents/adopted-runtime-version-is-used/acceptance.feature
- features/steps/adopted-runtime-version-is-used__steps.js
- features/steps/adopted-runtime-version-is-used__driver/main.go
- features/steps/adopted-runtime-version-is-used__names/main.go

Kogen's program tests a newer version of the managed agent program once a day and, when that passes, writes its number into the file `active` under `Root(home)`. The claude-code adapter does not read that file: it always runs the compiled version (`Version` in `executor/claudecode/runtime.go`). So Kogen ships its own copy of the adapter for Shape, Build and Review, and `kogen init`, which uses this adapter, runs an older version than the other stages. This change replaces the rule "nothing selects another" in `executor/claudecode`:

1. The adopted version is the content of the file `active` in `Root(home)`, without surrounding white space. It counts only when it is three numbers joined by dots, each of 1 to 6 digits, and is newer than `Version`. The numbers are compared as numbers, not as text.
2. `Start` and `Describe` run the executable `claude` in the folder of that version under `Root(home)` when it passes the checks the compiled version has (regular file, not empty, executable, owner and mode of file and folders) and the first word of its `--version` answer is that version. The fixed size applies only to the compiled version.
3. In every other case they run the compiled version, exactly as today, and `Start` installs it when it is missing. When the adopted version is used, nothing is installed.
4. A session keeps the executable it started with in all its rounds, also when `active` changes meanwhile.
5. When the adopted version is used, the `executor_started` event has a field `claude_code_source` with the value `updated`. For the compiled version the event has no such field. `claude_code_version` stays the answer of the executable that runs.
6. New exported names: `SourceUpdated` with the value `updated`; `SourcePinned` with the value `pinned`, which the calling program uses when the field is absent; `FirstField(answer)`, the first word of an answer or an empty string; `Active(home)`, which returns the version and the path of rule 2 as two strings without running anything: it needs a regular file with an execute bit, otherwise it returns the compiled version and its path; `ActiveFile` with the value `active`, the name of the file.
7. `docs/executor-contract.md` states the rule in a short section.

Unchanged: the names, parameters and results of all exported functions; `Version`, `Pinned`, `NotPinnedMessage`, `RuntimePath`, `RuntimeDir`, `Probe` and `SetupToken`, which keep meaning the compiled version; the download, its checks and lock; the hook; all other events; the refusal of an unsupported platform; and every home without a file `active`. No version is looked up or downloaded. The signatures of the internal functions `ensureRuntime`, `run`, `authStatus` and `childEnv` stay, because step drivers of earlier Intents call them. Go tests that call other changed internal functions change with them.

The daily test that writes `active`, and the copy of the adapter in the kogen repository, are not part of this change.

## Decisions
- The adopted version is the content of the file active in Root(home) without surrounding white space, and it counts only when it is three numbers joined by dots, each of 1 to 6 digits, and is newer than Version compared as numbers (decision: D1, round 1) (evidence: executor/claudecode/runtime.go) (source: request)
- Start and Describe run the executable claude in the folder of the adopted version under Root(home) when it passes the checks the compiled version has and the first word of its --version answer is that version; the fixed size applies only to the compiled version (decision: D2, round 1) (constraint: a link is followed and its target checked, as for the compiled version) (evidence: executor/claudecode/runtime.go; executor/claudecode/claudecode.go) (source: request)
- In every other case Start and Describe run the compiled version, exactly as today, and Start installs it when it is missing; when the adopted version is used, nothing is installed (decision: D3, round 1) (evidence: executor/claudecode/claudecode.go; executor/claudecode/runtime.go) (source: request)
- A session keeps the executable it started with in all its rounds, also when active changes meanwhile (decision: D4, round 1) (evidence: executor/claudecode/session.go) (source: request)
- The executor_started event has the field claude_code_source with the value updated when the adopted version is used and no such field for the compiled version; claude_code_version stays the answer of the executable that runs (decision: D5, round 1) (evidence: executor/claudecode/claudecode.go) (source: request)
- SourceUpdated, SourcePinned, FirstField, Active and ActiveFile are new exported names; Active returns the version and the path as two strings and runs nothing, so an adopted executable that answers another version is still named by Active while Start runs the compiled one (decision: D6, round 1) (evidence: executor/claudecode/runtime.go; contract/claudecode_runtime_test.go) (source: request)
- Version, Pinned, NotPinnedMessage, RuntimePath, RuntimeDir, Probe and SetupToken keep meaning the compiled version, and ensureRuntime, run, authStatus and childEnv keep their signatures (decision: D7, round 1) (evidence: executor/claudecode/runtime.go; executor/claudecode/setup_token.go; contract/claudecode_runtime_test.go) (source: request)
- No earlier Intent file changes: the scenarios of kogen-runs-unverified-claude-code-runtime have no file active and stay true (decision: D8, round 1) (evidence: executor/claudecode/version_observation_test.go; executor/claudecode/runtime_verify_test.go) (source: request)

## Source comparison
- Addressed: Need 1 to 7 are the numbered rules above; the seven acceptance items are the first seven scenarios, and the eighth checks the documentation of Need 7.
- Addressed beyond the listed acceptance cases, from the text of the Need: numeric comparison, the limit of 6 digits, an empty executable, write permission of file and folder for others than the owner, `FirstField`, and `Probe` keeping the compiled version.
- Superseded: the rule "nothing selects another" in the comment of `Version`, which is also the rule of the earlier Intent kogen-runs-unverified-claude-code-runtime for homes with a file `active`.
- Addressed: the request asks for Go tests in package `claudecode` with the package's stand-in agent; Tests lists them for the Build. The acceptance observes the same cases through the public API and does not depend on test names.
- Omitted: the daily test is a later request.

## Proof size
The module has no program of its own, the steps of other Intents may not be reused, and the shared stand-in runtime installs only the compiled version. A small Go driver therefore installs homes with two versions, itself as the stand-in agent, and runs `Describe`, `Start` and rounds through the public API. A second, very small program outside the package uses the new exported names. It has a build tag because it cannot compile before the change.

## Tests
- A session and Describe use the adopted version, its event says so, and the fixed size is not asked of it: add a test in executor/claudecode with the stand-in agent installed as both versions (integration)
- Nothing is installed when the adopted version is used: a case with the compiled version absent in the same test file (integration)
- Every other content of active and every failed check of the adopted executable runs the compiled version without the field: add a table test in executor/claudecode with the rows of the acceptance (integration)
- A session keeps its executable after active was removed: add a two-round test in executor/claudecode (integration)
- Active, ActiveFile, FirstField, SourceUpdated and SourcePinned have their stated results: add a table test in executor/claudecode, and use the names from outside the package in contract/claudecode_runtime_test.go (unit)
- The compiled version keeps its checks, its remembered answer, its messages and its installation: runtime_test.go, runtime_verify_test.go, version_observation_test.go and adapter_test.go in executor/claudecode (existing)
- docs/executor-contract.md states the rule: the last scenario of the acceptance (scenario)

## Feasibility
- evidence: {"id":"adopted-version-observer","kind":"observer","inputs":["features/steps/adopted-runtime-version-is-used__steps.js","features/steps/adopted-runtime-version-is-used__driver/main.go"],"observers":["features/steps/adopted-runtime-version-is-used__steps.js","features/steps/adopted-runtime-version-is-used__driver/main.go"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/adopted-runtime-version-is-used__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/adopted-runtime-version-is-used__steps.js bad","exit":1,"output":"observer rejected each defect\n"}]}
