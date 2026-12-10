# Expose Claude Code transcript retention

Slug: expose-transcript-retention-in-claude-code
Model: not applicable — this wires an option into the existing age filter without changing session lifecycle or introducing meaningful new state
Acceptance:
- .kogen/intents/expose-transcript-retention-in-claude-code/acceptance.feature
- features/steps/expose-transcript-retention-in-claude-code__steps.js
- features/steps/expose-transcript-retention-in-claude-code__driver/main.go

Expose transcript retention through the public Claude Code adapter options in executor/claudecode/claudecode.go. Omission keeps the default 24 hour age policy; a supplied positive duration selects that age policy; explicit disabling makes Start skip pruning. This replaces the unconditional use of the fixed policy, not the underlying pruning algorithm. Document the option and its default/disabled meanings in the option comment and the README's Claude Code configuration section. Do not add a CLI flag or environment variable.

## Decisions
- Use claudecode.Options.TranscriptRetention *time.Duration: nil retains the default 24 hour age policy, positive durations replace it, and an explicit non-positive duration disables pruning. (decision: D1, round 1) (evidence: features/steps/claude-transcripts-grow-without-bound__steps.js; executor/claudecode/claudecode.go) (source: request)
- When it explicitly disables retention, Start skips transcript pruning. (decision: D2, round 1) (evidence: features/steps/claude-transcripts-grow-without-bound__steps.js) (source: request)
- Keep open-session registration and release independent of the chosen pruning policy; existing protections, traversal bounds, and symlink handling remain unchanged. Symlinks and other configuration files are never touched. (decision: D3, round 1) (evidence: executor/claudecode/transcripts.go; executor/claudecode/transcripts_test.go) (source: request)

- every check listed in .kogen/project.yaml passes. (decision: D4, round 1) (evidence: .kogen/project.yaml) (source: request)

## Source comparison
- Addressed — Request Build 1 and Background: add the public options setting in executor/claudecode/claudecode.go. The current Start calls protectTranscripts, which applies the fixed constant in executor/claudecode/transcripts.go; update that actual wiring, rather than relying on the approximate line references. Decisions D1–D2 and the first three acceptance scenarios cover the default, override, and disabled meanings. The referenced older step file is discovery evidence only; this Intent neither changes it nor uses its bindings.
- Addressed — Request Acceptance 1: the exactly named Default age policy scenario omits the option and observes deletion of an older transcript through New followed by Start. A wrong omitted-as-disabled policy is controlled in controls.json.
- Addressed — Request Acceptance 2: the exactly named Supplied retention period scenario preserves the supplied duration and reproducing age literally in acceptance.feature, rejects the fixed default, and also checks deletion beyond the supplied age policy so disabling all positive policies cannot pass.
- Addressed — Request Acceptance 3: the exactly named Retention disabled scenario explicitly supplies zero, keeps a many-days-old transcript, and observes no pruning report. The absence of that existing report distinguishes skipping pruning from a pass that merely keeps files. Existing report semantics are in executor/claudecode/transcripts.go.
- Addressed — Request Acceptance 4 and .kogen/project.yaml: every check listed in .kogen/project.yaml passes. The exactly named Project checks scenario verifies the unchanged complete command contract; Kogen's mandatory configured verification executes format, compile, vet, and go-test on the candidate tree. Execution is delegated to that existing gate, not omitted: duplicating the full go-test suite inside the separately bounded Cucumber command is not viable and adds no distinct behavior coverage. No check may be skipped, narrowed, substituted, or weakened.
- Addressed — Request artifact and protection instructions: use the exact requested slug, owned prefixed step sentences, directly owned JavaScript steps and a listed Go helper under features/steps/expose-transcript-retention-in-claude-code__driver/. No implementation edit requires a protected path. Preserve the supported session protections and useful tests described by README.md and transcripts_test.go; update README.md's unconditional policy wording to describe the default and option instead.
- Omitted — no requested behavior. No unrelated runtime, authentication, provider, or pruning-algorithm changes are authorized. This is configuration wiring, not a new bulk operation or scalability contract.

## Tests
- Default age policy: keep TestStartPrunesTranscripts/default is 24 hours in executor/claudecode/transcripts_test.go and exercise the mandated Default age policy public-Start scenario (integration)
- Supplied retention period: extend the existing Start pruning integration coverage for the option and run Supplied retention period through public New and Start with real aged files (integration)
- Retention disabled: extend the existing Start pruning integration coverage for explicit disabling and run Retention disabled through public New and Start with a real aged file (integration)
- Project checks: require every .kogen/project.yaml check to pass through Kogen's existing configured verification, verify their complete command list in Project checks, and retain useful existing coverage, including TestStartProtectsOpenTranscripts and TestStartProtectsTranscriptsThroughConfigAlias (existing)

## Feasibility
- Initial local project checks passed. Sequential and overlapping duplicate go-test invocations in Cucumber exceeded its time budget. A focused runtime investigation with GOMAXPROCS=2 passed in 266.4 seconds, including 182.091 seconds in executor/claudecode; limiting worker count did not solve it. The final harness therefore relies on mandatory configured verification for the full check execution and does not duplicate that suite inside acceptance. These timings are observations, not product limits.
- The local preflight-only fixture uses the adapter's public Version, RuntimePath, RuntimeDir, RuntimeSize, and ConfigDir APIs; it copies its own executable and sparsely extends it to the pinned size, following the existing protect-open-claude-code-transcripts fixture convention. It makes no model calls and requires no credentials or external protocol change.
- evidence: {"id":"retention-observer","kind":"observer","inputs":["features/steps/expose-transcript-retention-in-claude-code__driver/main.go"],"observers":["features/steps/expose-transcript-retention-in-claude-code__steps.js","features/steps/expose-transcript-retention-in-claude-code__driver/main.go"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/expose-transcript-retention-in-claude-code__steps.js good","exit":0,"output":"retention observer good\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/expose-transcript-retention-in-claude-code__steps.js bad","exit":1,"output":"retention observer rejected bad controls\n"}]}
