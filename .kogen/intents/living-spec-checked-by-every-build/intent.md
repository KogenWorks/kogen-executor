# Add living specification checked by every build

Slug: living-spec-checked-by-every-build
Model: not applicable — static specification files, a Go test runner, and a project check entry introduce no stateful transition system beyond the existing session model
Acceptance:
- .kogen/intents/living-spec-checked-by-every-build/acceptance.feature
- features/steps/living-spec-checked-by-every-build__steps.js

Add a zero-dependency living behavioral specification under `spec/` for `kogen-executor` and register it as a `spec` check in `.kogen/project.yaml` so every Build runs `sh spec/check.sh`.

Fetch branch `lab/living-spec` of this repository and apply its single commit's files under `spec/` to the working tree, uncommitted (`.kogen/project.yaml` changes only through `.kogen/intents/living-spec-checked-by-every-build/protected-changes.json`). Whether or not `lab/living-spec` is reachable, deliver all 9 files under `spec/` with no new Go module dependencies, no changes outside `spec/`, `.kogen/project.yaml`, and this Intent's own files, and no inline comments, docstrings, or TODOs in code:

- `spec/README.md` mapping `kogen-executor`, the spec layout, and `sh spec/check.sh`, and explaining why `spec/check.sh` runs no separate `quint` model: `executor/claudecode/session_quint_replay_test.go` already replays recorded Quint session traces during `go test`, and the executable Gherkin scenarios check the remaining invariants directly without Quint startup overhead or missing-`quint` failures.
- Three prose topic files under `spec/prose/`: `spec/prose/contract-and-shared-helpers.md`, `spec/prose/claudecode-adapter.md`, and `spec/prose/antigravity-adapter.md`.
- 21 executable Gherkin scenarios across three feature files:
  - `spec/features/contract-and-shared-helpers.feature` (7 scenarios: v2 descriptors with build-only aggregate fallback and roles, zero-cap adapter capabilities, `core` JSON/display/escaping, `thinking.Strip`, `agent` response budgets with stream-bytes expiry direction and origin hints, shared prompts and tools, `RedactSecrets` including camelCase splitting and non-secret env preservation).
  - `spec/features/claudecode-adapter.feature` (8 scenarios: preflight/env scrub/fd-3 token and emitted-event model redaction, framing/targets/lean sessions with non-empty `--system-prompt` across rounds, repeated-failure and closed or executed-failed terminal stops without launching, `RunHook` `PreToolUse` deny JSON and `posttool`, stream init gates/hook liveness across `Write`/`Edit`/`MultiEdit`/`NotebookEdit`/blockers/structured output, usage 3-of-3 input and `UsageComplete` rules plus error classification, transcript retention with `transcripts` report and open-session protection, `Update` `active` preservation on failed hook tests/`Active` missing-executable fallback/`DailyUpdate`).
  - `spec/features/antigravity-adapter.feature` (6 scenarios: stream-JSON rounds with round-2 stdin feedback and usage deltas, lean 5-tool agents and deny settings, `QuestionCheckpoint` and `ResumeQuestion`, non-stream JSON validation, cancel kill/deadline/missing binary/redacted stderr, conversation ID and prompt size validation).
- Native Go runner `spec/spec_test.go` and executable `spec/check.sh` (mode 0755) running `GOFLAGS=-trimpath go test ./spec`. `spec/spec_test.go` imports `executor`, `executor/claudecode`, `executor/antigravity`, `agent`, `core`, and `thinking` so Go's test cache invalidates on source or feature edits, parses every feature strictly (failing on unexpected lines, invalid steps, missing `Then`, unbound steps, unused bindings, or broken assertions), passes `go vet`, is `gofmt`-formatted, and runs offline using the test binary as hook and scripted fake runtimes.

Wire `.kogen/project.yaml` exclusively via `.kogen/intents/living-spec-checked-by-every-build/protected-changes.json` (an array of `path`, `before`, `after` base64 entries), keeping every existing line byte for byte and inserting only `- name: spec` and `run: 'sh spec/check.sh'` directly after `run: 'GOFLAGS=-trimpath go test ./...'` of `go-test`.

Do not modify production source under `executor`, `agent`, `core`, or `thinking`, nor `go.mod`, `go.sum`, `Makefile`, or existing files under `features/steps`. Executor contract v2, adapters, shared helpers, and existing unit and contract tests remain unchanged and green.

## Decisions
- Register the spec check in .kogen/project.yaml via .kogen/intents/living-spec-checked-by-every-build/protected-changes.json by inserting `- name: spec` and `run: 'sh spec/check.sh'` directly after `run: 'GOFLAGS=-trimpath go test ./...'` of go-test, keeping every existing line byte for byte (decision: D1, round 1) (constraint: Only .kogen/project.yaml changes through protected-changes.json; Shape does not edit it or submit a blocked report) (evidence: .kogen/project.yaml) (source: request)
- Add the zero-dependency living specification under spec/ (spec/README.md, three prose files under spec/prose/, 21 executable Gherkin scenarios across three feature files under spec/features/, spec/spec_test.go, and executable spec/check.sh running `GOFLAGS=-trimpath go test ./spec`), applying lab/living-spec files under spec/ when reachable and satisfying every requirement regardless (decision: D2, round 1) (constraint: No new Go module dependencies in go.mod or go.sum) (constraint: No changes outside spec/, .kogen/project.yaml, and this Intent's own files) (constraint: No inline comments, docstrings, or TODOs in code) (evidence: go.mod) (source: request)
- Run no separate quint model in spec/check.sh because executor/claudecode/session_quint_replay_test.go already replays recorded Quint session traces during go test and the Gherkin scenarios check the remaining invariants directly (decision: D3, round 1) (constraint: spec/README.md explains why spec/check.sh runs no separate Quint model and cites executor/claudecode/session_quint_replay_test.go) (evidence: executor/claudecode/session_quint_replay_test.go) (source: request)
- Defer controls.json without correct because the 9 files added under spec/ from lab/living-spec total 145,444 bytes, exceeding Shape's 8-file and 65,536-byte limit for a correct implementation (decision: D4, round 1) (constraint: controls.json sets deferred naming 145,444 bytes and lab/living-spec, omits correct, and lists every scenario of acceptance.feature under unproven with needs .kogen/project.yaml) (evidence: .kogen/project.yaml) (source: request)

## Source comparison
- Addressed: living specification layout under `spec/` (`spec/README.md`, three prose files under `spec/prose/`, 21 scenarios across three feature files under `spec/features/`, `spec/spec_test.go`, and executable `spec/check.sh`) and `lab/living-spec` sourcing preserved in Intent prose and Decisions; all five request acceptance commands verified in `acceptance.feature`.
- Addressed: `.kogen/project.yaml` registration of `- name: spec` and `run: 'sh spec/check.sh'` after `go-test` carried in `.kogen/intents/living-spec-checked-by-every-build/protected-changes.json` with exact `path`, `before`, and `after` base64 entries.
- Addressed: deferred `controls.json` naming the 145,444-byte size and `lab/living-spec`, omitting `correct`, and listing every scenario under `unproven` with `needs` set to `.kogen/project.yaml`.
- Omitted, conflicting, or superseded: none.

## Tests
- Executable living specification script runs 21 Gherkin scenarios across the three feature files and passes: `sh spec/check.sh` and `living-spec-checked-by-every-build` acceptance scenarios (scenario)
- Native Go runner imports all six target packages, parses features strictly offline, is formatted, and passes `go vet`: `spec/spec_test.go` via `go vet ./spec` and `GOFLAGS=-trimpath go test ./spec` (integration)
- Project configuration registers the `spec` check without altering existing checks or packages: `.kogen/project.yaml` acceptance scenario and existing `go-test` suite (existing)

## Feasibility
- none
