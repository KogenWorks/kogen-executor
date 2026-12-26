# kogen-executor specification

`kogen-executor` owns Kogen's external executor contract v2 (`executor`), its Claude Code adapter (`executor/claudecode`), its Antigravity headless adapter (`executor/antigravity`), and the shared phase helpers (`agent`, `core`, `thinking`).

## Structure

- [Contract and shared helpers](prose/contract-and-shared-helpers.md) — executor v2 descriptors and role validation, adapter capabilities, number-preserving JSON decoding and display, thinking-block stripping, Build/Review response budget classification, shared prompt templates and tool definitions, and secret redaction.
- [Claude Code adapter](prose/claudecode-adapter.md) — preflight validation, environment scrubbing, fd-3 token delivery, role framing and lean sessions, repeated-failure and terminal-session stops, PreToolUse/PostToolUse hook enforcement, stream protocol gates and hook liveness, usage accounting and error classification, transcript retention and open-session protection, and runtime adoption and updates.
- [Antigravity adapter](prose/antigravity-adapter.md) — stream-JSON rounds, cumulative usage deltas and conversation continuation, lean Build/Review agents and deny settings, Shape question checkpoints and resume, non-stream JSON validation, cancellation/deadline/missing-binary handling, and conversation ID and prompt size validation.
- Executable Gherkin features live under `spec/features/` and run through `spec/spec_test.go`.

## Checking it

Run `sh spec/check.sh` from the repository root (runs `GOFLAGS=-trimpath go test ./spec`).

`spec/check.sh` runs no separate Quint model. `executor/claudecode/session_quint_replay_test.go` already replays recorded Quint session lifecycle traces against the real `claudecode` adapter during `go test`, and the 21 executable Gherkin scenarios verify session, hook, stream, update, and adapter invariants directly against the real packages without Quint startup overhead or missing-`quint` failures on hosts where `quint` is not on `PATH`.

## Outside this offline spec

Live provider and CLI runs (`executor/live`), real 1–8 minute retry backoffs and 30-minute silence intervals, interactive TTY `claude setup-token` flows, and remote download-origin network calls are outside this offline spec.
