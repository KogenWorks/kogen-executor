# State image reading to the Antigravity agent

Slug: image-reading-is-stated-to-the-agent
Model: not applicable — a fixed sentence is added to a prompt; there is no state or transition
Acceptance:
- .kogen/intents/image-reading-is-stated-to-the-agent/acceptance.feature
- features/steps/image-reading-is-stated-to-the-agent__steps.js
- features/steps/image-reading-is-stated-to-the-agent__driver/main.go

The Antigravity agent's own `read_file` opens an image and its model receives the pixels, and the executor declares images for every role. The shared testing rules in the same prompt say that `read_file` is text-only and that only `view_image` delivers pixels. That is true for Kogen's native tools, not for this agent, and the instructions that `render` in `executor/antigravity/stream.go` writes around the prompt do not say so.

After this change:

1. The instructions that `render` writes contain the image reading text for every role. Its exact wording is the text in the Background of `acceptance.feature`.
2. The text stands before the sentence that starts with "Submit the requested fields directly", with one space between them, so that this sentence stays last.
3. `FirstPromptBytes` still returns the exact size of the prompt that is sent.

These do not change: `agent/prompts/testing-rules.md` (other repositories compare their copy with it, and it is right for the native tools), every other executor and its prompts, the rest of the instructions, the prompt limit and the events.

## Decisions
- The instructions that render writes contain the image reading text for every role, before the sentence that starts with "Submit the requested fields directly" and with one space between them, so that this sentence stays last (decision: D1, round 1) (constraint: the text is the same for shape, build and review) (constraint: render writes the same instructions before and after the prompt, so both copies contain the text) (constraint: the rest of the instructions is unchanged) (evidence: executor/antigravity/stream.go) (source: request)
- FirstPromptBytes still returns the exact size of the prompt that is sent (decision: D2, round 1) (evidence: executor/antigravity/stream.go; executor/antigravity/antigravity.go; executor/executor.go) (source: request)
- agent/prompts/testing-rules.md, every other executor and its prompts, the prompt limit and the events stay unchanged (decision: D3, round 1) (evidence: agent/prompts/testing-rules.md; executor/antigravity/stream.go) (source: request)

## Source comparison
- Addressed: Need 1 to 3 are the numbered rules above, D1 and D2; the text is kept word for word in `acceptance.feature`.
- Addressed: each of the three acceptance items has one scenario over the roles shape, build and review. The second scenario also holds the "rest of the instructions" line of the unchanged list.
- Addressed: the request wants each case as a Go test in the package of this executor; the Tests section names them for the Build.
- Addressed: the other unchanged items are D3.

## Proof size
The module has no program of its own, and no existing step or fixture returns the prompt this executor sends for all three roles together with `FirstPromptBytes`. A small Go driver therefore runs one round per role through the public API against a scripted `agy` and prints both.

## Tests
- The prompt that agy receives on standard input contains the image reading text for shape, build and review: add a table test by role to executor/antigravity/stream_test.go with a scripted agy that records its standard input (integration)
- The text and one space stand directly before the last "Submit the requested fields directly": the same table test (integration)
- FirstPromptBytes for a brief with multi-byte characters is the byte length of the prompt that was sent, and that prompt contains the text: the same table test (integration)
- The prompt limit is unchanged: TestPromptLimit and TestLargeStreamPrompts in executor/antigravity/stream_test.go (existing)
- The events are unchanged: TestStreamReadEvidence in executor/antigravity/stream_test.go (existing)

## Feasibility
- evidence: {"id":"prompt-observer","kind":"observer","inputs":["executor/antigravity/stream.go","executor/antigravity/antigravity.go",".kogen/intents/image-reading-is-stated-to-the-agent/acceptance.feature"],"observers":["features/steps/image-reading-is-stated-to-the-agent__steps.js","features/steps/image-reading-is-stated-to-the-agent__driver/main.go"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/image-reading-is-stated-to-the-agent__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/image-reading-is-stated-to-the-agent__steps.js bad","exit":1,"output":"observer rejected\n"}]}
