# Reject non-object Antigravity JSON output

Slug: exec-antigravity-nonstream-json-object
Model: not applicable — validation depends only on the current stdout, not on session transitions
Acceptance:
- .kogen/intents/exec-antigravity-nonstream-json-object/acceptance.feature
- features/steps/exec-antigravity-nonstream-json-object__steps.js
- features/steps/exec-antigravity-nonstream-json-object__driver/main.go

In `executor/antigravity/antigravity.go`, when `len(s.task.Schema) == 0`, `Round` uses `agy --output-format json`. After a successful child exit, stdout must be a complete JSON object. A valid JSON value of any other top-level type returns an executor error with `executor.ReasonProtocol`, not a successful `EndFinish`. A valid object still succeeds, including an empty object, and retains the current interpretation of ending and usage. Change only this stdout validation and the corresponding tests.

## Decisions
- [all components] Every model call goes through kogen-executor: Every model call in every Kogen component goes through kogen-executor and its subscription sign-ins. No component other than kogen-executor calls a model provider's API or reads a provider API key. (source: request)
- [all repositories] Reusable modules come before extracting a library: Reusable modules inside a codebase come before extracting a library. (source: request)
- [all repositories] No AGENTS.md or GEMINI.md files: No AGENTS.md or GEMINI.md files. (source: request)
- [all repositories] Commits carry his real identity and are signed by a plain git commit; no AI attribution: Every commit is authored as Almir Sarajcic (no diacritics), signed with his GitHub-enrolled GPG key, and shows Verified on GitHub. A plain git commit does the signing (commit.gpgsign set in every checkout on every host); no special flags, no amend, re-sign or rewrite workarounds. No AI or Claude attribution, ever. (source: request)
- No comments, no fallbacks, no options, nothing beyond the outcomes above. (source: request)
- Keep existing object semantics: `executor.EndFinish` unless the ending is `no_call` (`executor.EndNoCall`); usage is `executor.UsageComplete` from `executor.UsageHarness` when all three token counts are present and decoded, otherwise `executor.UsageUnknown` from `executor.UsageNone`. Do not change validation of fields within objects, structured results by role, malformed JSON rejection, process-error handling or streaming rounds. (evidence: executor/antigravity/antigravity.go; executor/executor.go; executor/antigravity/round_test.go) (source: request)

## Source comparison
- Addressed — Request Problem and Wanted 1: the reported `go test -v -run TestReproNonStreamNullOutput ./executor/antigravity` used a stub `agy` printing `null` and observed `res.Ending="finish" err=<nil>`. The **Reject non-object JSON output** scenario reproduces that stdout through the public adapter without depending on the reported test name. It also checks arrays, strings, numbers and booleans. The local stub requires the `--output-format json` invocation and exits successfully when emitting stdout; the assertion checks the executor error reason rather than the diagnostic text.
- Addressed — Wanted 2: **Accept an empty object** checks the default ending and unreported usage; **Preserve the ending and usage from an object** checks `no_call` and the reported token counts, usage state and source. Both require no error.
- Superseded — the old acceptance of arrays and `null` in `TestRoundOutput` is replaced by protocol rejection; keep its still-valid cases and revise the conflicting expectations. No other supported behavior is retired. (evidence: executor/antigravity/round_test.go)
- Addressed — Request Decisions and Not wanted are carried in Decisions. Streaming and changes to provider access, configuration or protected project files are outside the requested scope. The local fixture makes no model call. No requested behavior is omitted.

## Tests
- Reject non-object stdout as a protocol error in schema-free rounds: update `TestRoundOutput` and cover each requested JSON type in **Reject non-object JSON output** (regression)
- Keep object success with default ending and unknown usage when fields are absent: **Accept an empty object** (integration)
- Keep parsed ending and reported usage for objects: **Preserve the ending and usage from an object** (integration)
- Preserve malformed or empty stdout rejection: retain those cases in `TestRoundOutput` (existing)

## Feasibility
- `go test -count=1 -run '^TestRoundOutput$' ./executor/antigravity` passed on the unchanged tree, including the expectations this Intent replaces. Go 1.27.2, Node v24.21.0, `/bin/sh` support and the configured Cucumber runner were available in the probe environment.
- The acceptance steps build the local Go driver, which uses `antigravity.New().Start(context.Background(), executor.Task{Role: role, Root: tempDir}, nil)` with an empty schema, then `Session.Round(ctx, executor.Input{})` and `Session.Close()`. The driver alone sets its PATH to the temporary stub and observes `executor.RoundResult` and the typed executor error. The controls use existing malformed-output rejection and successful objects to qualify both assertion paths independently of the missing non-object rejection.
- evidence: {"id":"nonstream-round-observer","kind":"observer","inputs":["executor/antigravity/antigravity.go","executor/executor.go"],"observers":["features/steps/exec-antigravity-nonstream-json-object__steps.js","features/steps/exec-antigravity-nonstream-json-object__driver/main.go"],"checks":[{"name":"good","command":"node features/steps/exec-antigravity-nonstream-json-object__steps.js good","exit":0,"output":"observer accepted known-good outcomes\n"},{"name":"bad","command":"node features/steps/exec-antigravity-nonstream-json-object__steps.js bad","exit":1,"output":"observer rejected known-bad outcomes\n"}]}
