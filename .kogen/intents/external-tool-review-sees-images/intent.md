# Report image support for Antigravity executor

Slug: external-tool-review-sees-images
Model: not applicable — updating static capability metadata and adding a gated live test has no state transitions
Acceptance:
- .kogen/intents/external-tool-review-sees-images/acceptance.feature
- features/steps/external-tool-review-sees-images__steps.js
- features/steps/external-tool-review-sees-images__driver/main.go

Update `executor/antigravity/antigravity.go` so `antigravity.New().Describe()` reports `Images` true in `RoleCapabilities` for every role it serves (`shape`, `build` and `review`, so `For(executor.RoleReview)` returns `Images` true) and in the summary `Capabilities`. Review previously refused to start with `candidate/review_images_unsupported` (`review/design_reference.go` reads `Images` of the review role) because `Describe` reported `Images` false even though the Antigravity agent opens an image file from disk with `read_file` using the same arguments `Start` builds and the model receives the pixels.

Update the comment on `Images` in `executor/executor.go` to state what it means for an external executor: the agent tool can open an image file under the working directory and the model receives it. Leave the `claudecode` executor unchanged (`Images` false for review and all other roles). Make no change to how an Antigravity session is started, to its arguments or to its stream handling.

Add a live test case in `executor/live` gated by its existing enable switch (`KOGEN_LIVE_EXECUTORS`, never run in the configured checks) that gives an Antigravity session a picture generated in the test whose content cannot be known from its name or from any other file, passes only when the answer names its content, and fails reporting the answer it got. `go vet ./executor/live` passes and `go test ./executor/live` without the enable switch skips the new case.

## Proof size
This repository is a Go library with no CLI binary of its own, so observing `antigravity.New().Describe()`, `For(executor.RoleReview)` and the `claudecode` descriptor from Cucumber requires a small Go driver program (`features/steps/external-tool-review-sees-images__driver/main.go`).

## Decisions
- Report Images true in antigravity.New().Describe() for RoleCapabilities across shape, build and review and for the summary Capabilities in executor/antigravity/antigravity.go, and update the comment on Images in executor/executor.go for external executors (decision: D1, round 1) (constraint: antigravity.New().Describe().Capabilities.Images is true) (constraint: antigravity.New().Describe().RoleCapabilities has Images true for shape, build and review, and For(executor.RoleReview) returns Images true) (constraint: The comment on Images in executor/executor.go states what it means for an external executor: the agent tool can open an image file under the working directory and the model receives it) (constraint: No change to how a session is started, to its arguments or to the stream handling) (evidence: executor/antigravity/antigravity.go; executor/executor.go) (source: request)
- Keep the claudecode executor descriptor unchanged with Images false for review and all other roles (decision: D2, round 1) (constraint: claudecode continues to report Images false in Capabilities and in RoleCapabilities for shape, build and review including For(executor.RoleReview)) (evidence: executor/claudecode/claudecode.go; executor/claudecode/adapter_test.go; executor/claudecode/lineup_test.go) (source: request)
- Add a live image case in executor/live gated by the existing KOGEN_LIVE_EXECUTORS enable switch that generates a picture whose content cannot be known from its name or other files, passes only when the Antigravity session answer names its content, and fails with the answer it got (decision: D3, round 1) (constraint: go vet ./executor/live passes) (constraint: go test ./executor/live without KOGEN_LIVE_EXECUTORS skips the new live image case alongside the existing live subtests) (constraint: No new enable switch, flag or option is added for the live image case) (evidence: executor/live/live_test.go) (source: request)

## Source comparison
- Addressed: Problem (`candidate/review_images_unsupported`, `review/design_reference.go`, `executor/antigravity/antigravity.go` `Describe`, `Start`, `read_file`, `executor/executor.go` `Images`) and Need items are preserved in prose and D1-D3.
- Addressed: All three Acceptance items (`antigravity.New().Describe()` `Images` true for shape, build and review and `For(executor.RoleReview)`; `claudecode` descriptor `Images` false for review; `go vet ./executor/live` and `go test ./executor/live` skipping the new case without the enable switch) are covered by `acceptance.feature` and the Build's Go tests.
- Unchanged: `claudecode` remains `Images` false; Antigravity session startup, arguments and stream handling are unchanged.

## Tests
- Antigravity descriptor reports Images true for shape, build and review and in summary Capabilities, and For(executor.RoleReview) returns it: add a Go unit test in `executor/antigravity/` checking `antigravity.New().Describe()` and `For(executor.RoleReview)` (unit)
- Claude Code descriptor keeps Images false for review and aggregate Capabilities: covered by existing `TestDescribe` and `TestClaudeLineupRoleProtocol` in `executor/claudecode/` plus the acceptance scenario (evidence: executor/claudecode/adapter_test.go; executor/claudecode/lineup_test.go) (existing)
- Live image check in `executor/live` compiles, vets cleanly and skips when `KOGEN_LIVE_EXECUTORS` is unset: add the gated live test in `executor/live` verified by `go vet ./executor/live` and `go test ./executor/live` (integration)
- Antigravity session startup, arguments and stream handling remain unchanged: covered by existing `executor/antigravity` tests in `go-test` (evidence: executor/antigravity/conformance_test.go; executor/antigravity/stream_test.go; executor/antigravity/round_test.go) (existing)

## Feasibility
- evidence: {"id":"external-tool-review-sees-images-observer","kind":"observer","inputs":["executor/antigravity/antigravity.go","executor/claudecode/claudecode.go","executor/live/live_test.go"],"observers":["features/steps/external-tool-review-sees-images__steps.js","features/steps/external-tool-review-sees-images__driver/main.go"],"checks":[{"name":"good","command":"node features/steps/external-tool-review-sees-images__steps.js good","exit":0,"output":"observer accepted\n"},{"name":"bad","command":"node features/steps/external-tool-review-sees-images__steps.js bad","exit":1,"output":"observer rejected\n"}]}
