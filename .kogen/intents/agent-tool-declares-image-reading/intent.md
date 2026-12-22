# Declare image reading for Claude Code

Slug: agent-tool-declares-image-reading
Model: not applicable — static capability values, a fixed text and one counted event field; there is no state or transition
Acceptance:
- .kogen/intents/agent-tool-declares-image-reading/acceptance.feature
- features/steps/agent-tool-declares-image-reading__steps.js
- features/steps/agent-tool-declares-image-reading__driver/main.go

The Claude Code executor (`executor/claudecode`) declares that its models cannot receive images. They can: the agent tool's own Read opens a PNG, JPEG, GIF or WebP file and the model receives the picture. Because of the wrong declaration, Review refuses to judge a screen with an approved picture on this executor. The shared testing rules in each prompt also say that file reading is text-only and that only `view_image` delivers pixels. That is true for Kogen's native tools, not for this tool, and nothing tells its model so.

After this change:

1. `Describe` reports `Images` true in `Capabilities` and in `RoleCapabilities` for shape, build and review.
2. In each role the limitation about typed images says how images are opened. It replaces the old one.
3. `Constraints`, `ShapeConstraints` and `ReviewConstraints` in `executor/claudecode/args.go` each contain the image reading text. Its exact wording is in the scenario "Every role is told that its Read shows images".
4. The `executor_tool` event of a completed call has the field `result_images`, the number of content blocks of type image in its result, when there is at least one. So the run log shows whether a picture reached the model or only its path was read.
5. `TestLiveImages` in `executor/live` also has a case for this executor.

These do not change: all other capabilities and limitations; how a session starts, with its other arguments, environment and hooks; every other event and field; the other executors; `agent/prompts/testing-rules.md`, of which other repositories hold a copy.

Three Go tests expect the new value: `TestDescribe` in `executor/claudecode/adapter_test.go`, `TestDescribe` in `contract/claudecode_runtime_test.go` and `TestClaudeLineupRoleProtocol` in `executor/claudecode/lineup_test.go`.

## Decisions
- Describe reports Images true in Capabilities and in RoleCapabilities for shape, build and review; all other capabilities stay as they are (decision: D1, round 1) (evidence: executor/claudecode/claudecode.go; executor/executor.go) (assumption: the request gives its evidence for version 2.1.355 of the agent tool, while the Version constant in executor/claudecode/runtime.go of this checkout is 2.1.318; this change does not touch that constant) (source: request)
- In each role the limitation about typed images reads "images are opened by the agent tool's own Read, not as Kogen-custodied typed images" and replaces the old one; all other limitations stay as they are (decision: D2, round 1) (evidence: executor/claudecode/claudecode.go; executor/claudecode/lineup_test.go) (source: request)
- Constraints, ShapeConstraints and ReviewConstraints each contain the image reading text word for word (decision: D7, round 1) (constraint: for each role the prompt on standard input and the value of --append-system-prompt contain it) (constraint: the present wording of the three texts, all other arguments, the environment and the hooks of a session stay as they are) (evidence: executor/claudecode/args.go; contract/claudecode_rounds_test.go) (revises: D3 because the request does not state a position for the text or one shared constant, so both are left to the Build) (source: request)
- The executor_tool event of a completed call whose result has content blocks of type image has a field result_images with their number; without such a block the event has no such field; the image data never enters the event (decision: D4, round 1) (constraint: this holds for every executor_tool event that reports a result) (constraint: every other event and field stays as it is) (evidence: executor/claudecode/stream.go) (source: request)
- TestLiveImages also has a case for this executor, named claude-code like its entry in the agents table, behind the present switch KOGEN_LIVE_EXECUTORS (decision: D5, round 1) (evidence: executor/live/live_test.go) (assumption: only a live run with the switch set proves that the model names what a picture shows; it is not part of this acceptance) (source: request)
- Two earlier Intents change where this request makes them false: external-tool-review-sees-images expects Images true for the Claude Code executor, and k-exec-tool-result-size expects result_images 1 in its two examples whose result has an image block (decision: D6, round 1) (constraint: all other assertions of both stay as strict as they are) (evidence: .kogen/intents/external-tool-review-sees-images/acceptance.feature; features/steps/external-tool-review-sees-images__steps.js; .kogen/intents/k-exec-tool-result-size/acceptance.feature; features/steps/k-exec-tool-result-size__steps.js) (assumption: the request names only the first of the two; the second checks the exact fields of an event with an image result, so the new field contradicts it) (source: request)

## Source comparison
- Addressed: Need 1 to 5 are the numbered rules above and the first five Decisions; each of the five acceptance items has one scenario. The case "a Read whose result is text" is the third row of the event scenario.
- Addressed: the request wants the cases as Go tests with the scripted agent tool; the Tests section names them for the Build.
- Known and left alone: the scenario "Build framing does not change" of k-exec-nonbuild-wakeup-denied compares the whole Build text and already lacks the sentence with the targets, so it does not match before this change either.
- Known and left alone: the driver of k-exec-tool-result-size installs a stand-in without the pinned size, which the adapter refuses, so its scenarios stop before their checks today. Only its expectations change here.

## Proof size
The module has no program of its own, and other Intents' steps are not reused. No single existing fixture returns the descriptor, the prompt and system prompt of all three roles, and the events of scripted Read results. A small Go driver therefore does this through the public API, with itself as the scripted agent tool.

## Tests
- Describe reports Images true in Capabilities: update TestDescribe in executor/claudecode/adapter_test.go and TestDescribe in contract/claudecode_runtime_test.go (unit)
- Describe reports Images true through For in each role, and the limitations of each role contain the new sentence: update TestClaudeLineupRoleProtocol in executor/claudecode/lineup_test.go (unit)
- For each role the prompt on standard input and the value of --append-system-prompt contain the image reading text, written out in the test: add a table test by role in executor/claudecode with the scripted agent tool (integration)
- The event of a Read with image blocks has their number in result_images and no event contains the image data, and the event of a Read with a text result has no such field: add a table test in executor/claudecode with the scripted agent tool (integration)
- The live image test has a case for this executor and skips it without the switch: add the case to TestLiveImages in executor/live/live_test.go (integration)
- The other arguments, the environment and the hooks of a session are unchanged: the tests in executor/claudecode/adapter_test.go (existing)

## Feasibility
- evidence: {"id":"image-reading-observer","kind":"observer","inputs":["executor/claudecode/claudecode.go","executor/claudecode/args.go","executor/claudecode/stream.go","executor/live/live_test.go"],"observers":["features/steps/agent-tool-declares-image-reading__steps.js","features/steps/agent-tool-declares-image-reading__driver/main.go"],"checks":[{"name":"good","command":"\"$KOGEN_NODE\" features/steps/agent-tool-declares-image-reading__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"\"$KOGEN_NODE\" features/steps/agent-tool-declares-image-reading__steps.js bad","exit":1,"output":"observer rejected\n"}]}
