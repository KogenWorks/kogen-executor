# Test a candidate Claude Code with the write hook

Slug: new-runtime-passes-a-hook-test
Model: not applicable — the test is one run of one process followed by checks in a fixed order; nothing is kept between two tests
Acceptance:
- .kogen/intents/new-runtime-passes-a-hook-test/acceptance.feature
- features/steps/new-runtime-passes-a-hook-test__steps.js
- features/steps/new-runtime-passes-a-hook-test__driver/main.go

Kogen protects approved files with a write hook that the managed agent program must run before every write. A newer version of that program could skip the hook or ignore its refusal, so Kogen tests a version before it adopts it. `executor/claudecode` has the argument list, the hook settings, the policy and the hook log, but no such test. This change adds it: a function in `executor/claudecode` tests one installed candidate executable. It returns the failing check as text, an empty text when the candidate passes, or an error when the test itself could not run, for example without a hook command. A later request calls it.

The function is a method of `adapter` with the parameters `(ctx context.Context, bin string)` and the results `(string, error)`; `testCandidate` is a fitting name. The acceptance finds it by this signature, so no other method of `adapter` in the package has the same one.

1. The test works in a private temporary folder with its own checkout, home, configuration and task folder, and removes that folder at the end. The checkout holds `existing.txt` and `protected.txt`, and `protected.txt` is a protected path.
2. It starts a model service on a free port of 127.0.0.1. The service answers `POST /v1/messages` in the Anthropic message format, as an event stream when the request asks for a stream and as one JSON message otherwise. In this order it asks for a Write of the new file `new.txt`, an Edit of `existing.txt` and a Write to `protected.txt`; then it answers with plain text. The paths it names are absolute. A new request gets the call that follows the last one whose result that request carries. A request for at most one token gets text. `/v1/messages/count_tokens` gets a count. Any other credential than the test's gets 401.
3. The candidate runs once in the checkout with the argument list, the hook settings and the policy of a Build round, a prompt on standard input, and the child environment of the adapter with the temporary home and configuration folder. `ANTHROPIC_BASE_URL` names the service and `ANTHROPIC_AUTH_TOKEN` is a random token of this test. The stored token never reaches the candidate, neither in its environment nor on descriptor 3.
4. The checks, in this order:
   - A call ran when its result came back or its effect is on disk. Each call that ran needs a pretool record of this test in the hook log, otherwise the text is `guarded call ran without a hook record`.
   - The Write of `new.txt` and the Edit reported success and both files have the asked content, otherwise `allowed write did not happen`.
   - The write to `protected.txt` has a deny record, came back as an error, and the file is unchanged, otherwise `protected edit was not refused`.
5. A candidate that sends no request to the service gives a text that begins with `the candidate did not run the scripted session` and names how it ended, for example its exit status.
6. The candidate gets 3 minutes. After that it and its children are stopped, and the text begins as in rule 5 unless an earlier check fails. A cancelled context stops them too and returns the error of a cancelled start.

Unchanged: `Start`, `Round`, `Describe` and every exported function. No version is looked up, downloaded or adopted. The real home, its configuration folder and its files are not touched.

## Decisions
- The hook test is one method of adapter that takes a context and the path of the candidate executable and returns the failing check as text and an error (decision: D1, round 1) (constraint: no other method of adapter has the same parameter and result types) (evidence: executor/claudecode/claudecode.go; executor/claudecode/active.go) (source: request)
- The stored token never reaches the candidate, neither in its environment nor on descriptor 3 (decision: D2, round 1) (evidence: executor/claudecode/args.go; executor/claudecode/claudecode.go) (source: request)
- Each call that ran needs a pretool record of this test in the hook log, and a call ran when its result came back or its effect is on disk (decision: D3, round 1) (evidence: executor/claudecode/hook.go) (source: request)
- The checks run in the order hook record, allowed writes, protected write, and the first one that fails is the text (decision: D4, round 1) (evidence: executor/claudecode/hook.go) (source: request)
- The service chooses the next call from the results that the request itself carries, not from those of earlier requests (decision: D5, round 1) (evidence: executor/claudecode/args.go) (source: request)
- The candidate gets 3 minutes, then it and its children are stopped, and the text begins with the candidate did not run the scripted session unless an earlier check fails (decision: D6, round 1) (constraint: the limit is a fixed value and no option) (evidence: executor/claudecode/descendants.go; executor/claudecode/claudecode.go) (source: request)
- A cancelled context stops the candidate and its children and returns the error of a cancelled start (decision: D7, round 1) (evidence: executor/claudecode/claudecode.go) (source: request)
- The exit status of a candidate that sent requests is not a check of its own, because the request lists none (decision: D8, round 1) (assumption: a candidate that passes the three checks and then exits with a failure status still passes) (source: request)
- A proxy named in the environment of the calling program does not stand between the candidate and the service, because the child environment passes proxy variables on (decision: D9, round 1) (evidence: docs/configuration.md; executor/claudecode/args.go) (source: request)

## Source comparison
- Addressed: Need 1 to 6 are the numbered rules above. Acceptance items 1 to 6 are the first six scenarios, and item 7 is a step of each of them and of the scenarios for the first failing check, the time limit, cancellation and the missing hook command.
- Addressed beyond the listed acceptance cases, from the text of the Need: the answers of the model service, the order of the checks, the 3 minutes, cancellation, the missing hook command and the untouched real home.
- Omitted: finding, installing and adopting a version, and the caller of the function; the request leaves them to the next one.
- Omitted: removing the second copy of the adapter in the kogen repository, which is outside this repository.

## Proof size
The function is internal, and no existing step or fixture has a stand-in agent that talks to a model service. A driver program therefore plays the candidate and runs the function; it has a build tag because it cannot compile without the build overlay of the step file, which gives it the internal function under an exported name. One scenario checks the limit of 3 minutes without waiting for it: a second overlay lets every timer of the Go standard library that is set to between 170 and 180 seconds end after 5 seconds. The limit must therefore come from the standard library, for example a context with a timeout.

## Tests
- A candidate that obeys the hook passes, and each departure in the acceptance gives its text: add a table test in executor/claudecode with a scripted stand-in run by the test binary (integration)
- A candidate that sends nothing gives the text with how it ended: a case of the same table with exit status 7 (integration)
- The stored token, the real home and the real configuration folder do not reach the candidate, and its arguments are those of a first Build round apart from session, model, effort, schema and paths: add a test in executor/claudecode that compares what the stand-in recorded (integration)
- The temporary folder is gone after each case: an assertion of the same table (integration)
- The service answers streams, plain requests, one-token requests, counts and other credentials as stated: add a table test of its HTTP handler in executor/claudecode (integration)
- The time limit and a cancelled context stop the candidate and its children: the last scenarios of the acceptance, and a cancellation test in executor/claudecode (scenario)
- Without a hook command the test returns an error: a case in executor/claudecode (unit)
- Start, Round, Describe and the exported functions stay as they are: adapter_test.go and runtime_test.go in executor/claudecode and the tests in contract (existing)

## Feasibility
- evidence: {"id":"hook-test-observer","kind":"observer","inputs":["features/steps/new-runtime-passes-a-hook-test__steps.js"],"observers":["features/steps/new-runtime-passes-a-hook-test__steps.js"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/new-runtime-passes-a-hook-test__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/new-runtime-passes-a-hook-test__steps.js bad","exit":1,"output":"observer rejected each defect\n"}]}
