# Stopped command does not hang a round

Slug: stopped-command-does-not-hang-a-round
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### stopped-command-does-not-hang-a-round

### Problem

During an executor round, a command tool can launch a subprocess under timeout or in a new session or process group whose processes enter the stopped (T) state shortly after start. Because a stopped process never triggers its own time limit and never exits, the agent waits for the background command and emits no further events. The round then stalls for the full 30-minute silence interval (`executor.SilentInterval`) before failing as silent. On kogen-executor main, both `executor/antigravity` and `executor/claudecode` clean up detached descendants after a round ends, but neither monitors and terminates stopped (T) command descendants during an active round.

### Need

Add active-round monitoring of stopped (T) command descendants for both shipped executors (`executor/antigravity` across all `Round` invocations and `executor/claudecode`):

- While a round is running, periodically inspect descendants started by the round (using the existing descendant discovery that spans process groups and sessions). If a descendant remains in the stopped (`T`) state continuously for the stopped-command limit (default 2 minutes), terminate it with `SIGKILL` so the agent unblocks and can finish the round.
- Only terminate stopped descendant processes (or a separate process group created by a stopped descendant, never the agent's own process group and never any process not started by the round).
- Emit an executor event naming the stopped command, passing the command line through the existing secret redaction used for `executor_silent_processes`.
- A descendant that is stopped briefly and resumed (`SIGCONT`) before the limit expires is not terminated.
- Unrelated external processes (running or stopped) not started by the round are never touched.
- Expose a separate context clock/ticker option for the stopped-command monitor so unit tests run fast and deterministically without wall-clock sleeps and without sharing or altering `executor.WithClock` (`executor.Clock`, which stays dedicated to `executor.Silence`).
- Add unit tests in both `executor/antigravity` and `executor/claudecode` covering:
  1. `TestStoppedChildDoesNotHangRound`: fake agent starts a child in a new session that stops itself (`SIGSTOP`), waits for it, then emits a success result; once injected stopped-command time passes the limit, the round succeeds, the child is gone, and an emitted event names the stopped command.
  2. `TestBrieflyStoppedChildNotEnded`: a child stopped briefly and continued (`SIGCONT`) before the limit is not ended and exits normally.
  3. `TestUnrelatedStoppedProcessLeftUntouched`: an unrelated stopped external process not started by the round remains alive after the round ends.

Unchanged: `executor.SilentInterval` (30 minutes), `executor.WithClock` / `executor.Silence` callback semantics, `executor.ReasonSilent`, `executor_silent_processes` evidence on silence, existing round-end detached descendant cleanup, normal round result parsing, and lean build behaviour. Earlier Intents are history; existing unit tests stay green.

### Acceptance

Each command runs from the repository root with fake agent scripts (no real network or model calls), fails on main today, and passes after the change:

1. `TestStoppedChildDoesNotHangRound` passes in both `executor/antigravity` and `executor/claudecode`:
   `test "$(go test ./executor/antigravity ./executor/claudecode -run '^TestStoppedChildDoesNotHangRound$' -count=1 -v | grep -c '^--- PASS: TestStoppedChildDoesNotHangRound ')" -eq 2`
2. `TestBrieflyStoppedChildNotEnded` passes in both `executor/antigravity` and `executor/claudecode`:
   `test "$(go test ./executor/antigravity ./executor/claudecode -run '^TestBrieflyStoppedChildNotEnded$' -count=1 -v | grep -c '^--- PASS: TestBrieflyStoppedChildNotEnded ')" -eq 2`
3. `TestUnrelatedStoppedProcessLeftUntouched` passes in both `executor/antigravity` and `executor/claudecode`:
   `test "$(go test ./executor/antigravity ./executor/claudecode -run '^TestUnrelatedStoppedProcessLeftUntouched$' -count=1 -v | grep -c '^--- PASS: TestUnrelatedStoppedProcessLeftUntouched ')" -eq 2`
