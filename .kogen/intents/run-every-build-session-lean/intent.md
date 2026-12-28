# Run every build session lean

Slug: run-every-build-session-lean
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### run-every-build-session-lean

### Problem

Only a brief marked lean runs a lean session. Every other Claude Code Build and every Antigravity Build and Review load the harness's default system prompt and tools, so each opens far larger than it needs. Lab experiments builder-prompt-climb-20261224 and tiny-kogen-on-gemini-20261224 measured the lean sessions.

### Need

Fetch branch `lab/passed-results` (one commit on c64f5cd6927e1af0bae4c76ee646e582145c5263, root tree `790aba96cb18f9855365af1bdb91fb2bd742a103`) and apply its changes to the working tree, uncommitted, with `git diff --binary c64f5cd6927e1af0bae4c76ee646e582145c5263 FETCH_HEAD | git apply`; write nothing else. The commit:

- makes every Claude Code Build session lean: the role constraints go once as the system prompt, not also in the first prompt, with the four tools and no slash commands; other roles stay as their brief says;
- runs every Antigravity Build and Review as a Kogen agent with its own five tools, no default components, and the role rules in the agent file instead of the prompt;
- uses the same lean session in the candidate test;
- updates the living spec and the tests to match.

It changes these 20 files: `contract/claudecode_rounds_test.go`; under `executor/antigravity/`: `antigravity.go`, `env_test.go`, `lean_test.go`, `stream.go`, `stream_test.go`; under `executor/claudecode/`: `adapter_test.go`, `args.go`, `candidate.go`, `claudecode.go`, `image_reading_test.go`, `lean_test.go`, `lineup_test.go`, `session.go`, `wakeup_test.go`; `spec/features/antigravity-adapter.feature`, `spec/features/claudecode-adapter.feature`, `spec/prose/antigravity-adapter.md`, `spec/prose/claudecode-adapter.md`, `spec/spec_test.go`.

For Shape: do not write files in the checkout and do not submit a blocked report. The diff is above the 8-file limit. Defer the controls: in controls.json give a "deferred" reason naming that size and `lab/passed-results`, omit "correct", and list every scenario of acceptance.feature under "unproven" with needs `executor/claudecode/args.go`.

Unchanged: Shape sessions, the structured results, the protected-path rules and the public names. Earlier Intents are history; the unit tests stay green.

Evidence: Lab experiment builder-prompt-climb-20261224 (product kogen), step confirm-whole-build: one whole Build per task of the built change landed all 5 tasks, each Build session cheaper than the stored stock session (4 small tasks 0.396 USD against 0.748). Lab experiment tiny-kogen-on-gemini-20261224, step confirm-built-change: 8 of 8 tasks passed, 20 of 22 planted faults stopped, 0 of 5 correct changes blocked.

### Acceptance

Each fails on main and passes after, run from the repository root.

```sh
grep -q 'func leanSession(role string, brief executor.Brief) bool' executor/claudecode/args.go
grep -q 'func leanSession(role string) bool' executor/antigravity/antigravity.go
grep -qF 'excludeDefaultComponents: true' executor/antigravity/antigravity.go
```
