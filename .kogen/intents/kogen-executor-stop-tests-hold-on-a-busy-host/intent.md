# Make the stopped command tests ignore host load

Slug: kogen-executor-stop-tests-hold-on-a-busy-host
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### Make the stopped command tests ignore host load

Slug: kogen-executor-stop-tests-hold-on-a-busy-host

### Problem
The declared test check of Kogen Executor fails at random on a busy host, for a change that has nothing to do with it. On 30 Dec 2026, on a 4 core Linux host at load 5 to 11, two tests of the Claude Code adapter failed in both of two full runs of the check: TestStoppedChildDoesNotHangRound and TestBrieflyStoppedChildNotEnded, each with "timed out waiting for pid file ... child.pid". Run alone on the same host right after, at load 7, both passed in under 2 seconds. Each test gives the whole round a fixed 20 seconds, which includes starting the session, the shell and the child that writes the file.

Once no failing check is forgiven, this stops every change to the repository.

### Need
The verdict of these tests, and of any other test of the stopped command behaviour in the repository that waits the same way, does not depend on how busy the host is: the time allowed for the child to start is not the same short limit that guards the behaviour under test. A test that hangs still ends by itself with a message naming what it waited for. The product's behaviour is unchanged.

### Acceptance
1. With the child's start delayed by 30 seconds, both tests pass.
2. A child that never starts makes each test fail after a bounded wait, saying so.
3. The tests still fail if a stopped child is not ended within the product's limit, or a briefly stopped one is ended.
