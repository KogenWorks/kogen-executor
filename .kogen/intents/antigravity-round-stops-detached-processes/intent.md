# Stop detached processes of antigravity rounds

Slug: antigravity-round-stops-detached-processes
Model: not applicable — process cleanup and a record at the end of a round, with no new meaningful state
Acceptance:
- .kogen/intents/antigravity-round-stops-detached-processes/acceptance.feature
- features/steps/antigravity-round-stops-detached-processes__steps.js
- features/steps/antigravity-round-stops-detached-processes__driver/main.go

The executor in `executor/antigravity` ends a round by signalling only the agent program's process group, and only when the round is interrupted, past its deadline or silent. A command the agent started in another process group or session stays alive, running or stopped. This change makes the end of every round stop the agent program's descendants, and makes a silent round first record the live ones as evidence. Why such a command was stopped is not known; this change does not try to prevent or detect that during a round.

## Decisions
- When an `executor/antigravity` round ends for any reason (success, failure, interrupt, deadline, silence), every descendant of that round's agent program is stopped, including descendants in other process groups or sessions and stopped ones. (decision: D1, round 1) (evidence: executor/antigravity/antigravity.go) (source: request)
- Open limit: descendants are found by following parent process ids from the agent program while it runs, so a process whose parent chain to the agent program was already gone at every listing, or that was started after the last listing before its parent ended, is not found. (decision: D2, round 1) (evidence: executor/claudecode/descendants.go) (assumption: the user confirms that the same limit as the other executor's is acceptable) (source: request)
- On silence, interrupt and deadline the descendants are recorded before the group is killed and stopped right after it, without waiting for agy to be reaped; every other return after agy started stops them before Round returns. If the process listing cannot be read, today's group kill happens and the round does not fail for that reason. (decision: D4, round 1) (evidence: executor/antigravity/antigravity.go; executor/claudecode/descendants.go) (source: request)
- Processes the round did not start are never signalled. Results, failure reasons and messages, retries and the silent interval stay as they are, the other executor behaves as today, and there is no new setting or dependency. (decision: D6, round 1) (evidence: executor/silence.go; executor/antigravity/antigravity.go) (source: request)
- A process is stopped only when it was seen as a descendant of the round's agent program and is still that same process, so a reused process id is not signalled. How the tracking is implemented and where it lives is the Build's choice; the tracking in `executor/claudecode` may be reused, and that executor behaves as today. (decision: D7, round 1) (evidence: executor/claudecode/descendants.go) (revises: D3 because the request does not require reusing the other executor's tracker or adding an exported entry point) (source: request)
- Before a silent round's processes are ended, an event records each live descendant: process id, parent id, process group, session, state, wait channel where the system gives one, and command line with credentials masked. The event's name and shape, and how each value is read, are the Build's choice; the masking covers what this adapter's failure messages mask, including secret values of agy's environment. (decision: D8, round 1) (evidence: executor/antigravity/cause.go) (revises: D5 because the request asks for the recorded values and masking but not for an event name or the source of each value) (source: request)

## Source comparison
- Superseded: a successful or failed round signals nothing, and an interrupted or silent round signals only agy's process group (D1, D4).
- Addressed: acceptance items 1 to 6 are one scenario each, items 2 and 3 sharing one; the deadline ending named under Need has its own scenario.
- Addressed: the event's process id, parent id, process group, session, state, wait channel and masked command line (D8; scenario "A silent round records and stops a child that stopped itself").
- Addressed: unrelated processes are never signalled (D6; checked in the silent, successful and failed scenarios).
- Addressed: an unreadable process listing keeps today's group kill (D4; unit test).
- Unchanged: earlier Intents are history, the unit tests stay green, and no earlier acceptance assertion is made false.

## Proof size
The hand-written driver is needed because no existing step or fixture runs an `executor/antigravity` round against a fake agy that starts detached and stopped processes, controls the silence clock, and looks at those processes at the moment an event arrives and when the round returns. The driver binary is also the fake agy, so it needs no `setsid` program.

## Tests
- A silent round stops a running descendant and keeps its silent failure: scenario "A silent round stops a running child" (scenario)
- A silent round stops a descendant that stopped itself: scenario "A silent round records and stops a child that stopped itself" (scenario)
- A silent round records each live descendant, with credentials masked, before ending it: scenario "A silent round records and stops a child that stopped itself" (scenario)
- A successful round stops the descendants: scenario "A successful round stops the child" (scenario)
- A failed round stops the descendants and keeps its failure message: scenario "A failed round stops the child" (scenario)
- An interrupted round stops the descendants: scenario "An interrupted round stops the child" (scenario)
- A round past its deadline stops the descendants: scenario "A round past its deadline stops the child" (scenario)
- An unreadable process listing keeps the group kill and does not change the round's outcome: add a test in executor/antigravity with a failing process listing (integration)
- The other executor behaves as today: the tests of executor/claudecode pass unchanged (existing)

## Feasibility
- A copy of the driver run outside the checkout against the unchanged tree left the fake's processes alive after silent, successful, failed, interrupted and expired rounds, including the stopped ones. (probe 1: exit 0)
- With a trial implementation in a scratch copy every process was gone, the records were complete and early, and the tests of executor/antigravity and executor/claudecode passed. (probe 2: exit 0)
- On this Linux host `/proc/<pid>/wchan` of a self-stopped shell reads `do_signal_stop` and `ps` shows the shortened `do_sig`. (probe 3: exit 0)
