# Make the adopted version test pass on a Mac

Slug: kogen-executor-adopted-version-test-on-mac
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### Make the adopted version test pass on a Mac

Slug: kogen-executor-adopted-version-test-on-mac

### Problem
The declared test check of Kogen Executor fails on a Mac. On 30 Dec 2026, on a busy 10 core Mac, the test TestAdoptedVersionInstallsNothing failed in two separate full runs of commit 9b9a8ee or its parent with: Describe version: got "claude-code unknown", want "claude-code 2.1.319 (Claude Code)". It passed in the same check on a Linux host. In the same Mac run the Claude Code adapter's tests also exceeded the 10 minute limit that Go gives a package by default.

Once no failing check is forgiven, this stops every change to the repository.

### Need
The verdict of this test does not depend on the host or how busy it is. If the product itself reports the version as unknown where it should know it, for example because asking the adopted program for its version is given too little time, the product is repaired; if only the test is at fault, the test is. The declared test check as a whole ends well within Go's default limit on a busy Mac, or the repository states the longer limit it needs, without dropping or skipping any test.

### Acceptance
1. With the adopted program answering its version question 10 seconds late, the test passes.
2. A program that never answers is still reported as unknown after a bounded wait.
3. The declared test check passes on a Mac with all tests run.
