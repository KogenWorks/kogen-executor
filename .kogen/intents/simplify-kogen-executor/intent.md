# Simplify Antigravity role and checkpoint checks

Slug: simplify-kogen-executor
Model: not applicable — removing an unused option and redundant predicates adds no state transitions.
Acceptance:
- .kogen/intents/simplify-kogen-executor/acceptance.feature
- features/steps/simplify-kogen-executor__cleanup.js

Limit the cleanup to executor/antigravity. Leave New() and normal Shape, Build and Review operation intact. Remove the unused constructor and override entirely. Trust submission validation for the contents of private Shape checkpoints, not for the presence of required fields.

## Decisions
- The listed code is gone, the repository's own checks pass, no behaviour a test of real use covers changes. Keep the smallest thing that works; no defensive code; delete unused code; no code comments in the change. (source: request)
- Remove NewReadOnly and readOnly, leaving adapter as struct{}. Drop s.readOnly || in Round and a.readOnly || in render. Only Shape gets plan mode and no-edit instructions; other roles retain accept-edits and editing instructions. Drop the {readOnly: true} case and its assertion from TestPromptLimit, keeping all three roles and both size checks. (evidence: executor/antigravity/antigravity.go; executor/antigravity/stream.go; executor/antigravity/stream_test.go) (source: request)
- Remove the leading '-' and space or control rune tests and the negative-totals loop from questionCheckpoint.valid without relocating them. Keep empty Conversation and nil Totals rejection, task and handle checks, strict decoding, version and exact conversation matching. Keep submission.go validation intact. (evidence: executor/antigravity/question.go; executor/antigravity/submission.go) (source: request)
- ResumeQuestion also validates decoded bytes. Altered private data can therefore pass the removed checks, including a negative baseline or a nonempty malformed ID reaching lookup. Remove only the synthetic negative mutation from TestQuestionCheckpointRejectsInvalidState and obsolete fabricated control-ID rejection coverage in TestQuestionConversationIDControls; retain valid checkpoint and resume coverage through TestResumeShapeQuestion. No compatibility path. (evidence: executor/antigravity/question.go; executor/antigravity/question_test.go) (source: request)

## Source comparison
- Addressed request 1 in Role selection and TestPromptLimit. The stream receiver is a, not s. The supplied cross-repository search motivates removal, not a new checkout prerequisite.
- Addressed request 2 in Checkpoint validation. The claim that valid never sees rejected values conflicts with question_test.go and raw resume in question.go. The explicit removals supersede those synthetic assertions, not provider validation or supported use. The approximate line count is not a cap.
- Addressed acceptance with both source scenarios plus repository checks including the existing end-to-end local agy question journey under go-test (evidence: .kogen/project.yaml; executor/antigravity/question_test.go). No requested removal omitted.

## Tests
- Retire the override while keeping role selection: Role selection (scenario)
- Preserve prompt sizing and excess rejection without the retired case: update TestPromptLimit (unit)
- Remove duplicate ID and usage guards only at checkpoint validation: Checkpoint validation (scenario)
- Keep required checkpoint fields and handle validation: update TestQuestionCheckpointRejectsInvalidState (integration)
- Preserve real checkpoint generation, resume identity, plan mode and usage deltas after retiring synthetic control cases: TestResumeShapeQuestion (existing)
- Keep provider ID rejection: TestSubmissionInvalidConversationID (existing)

## Feasibility
- Go 1.27.2 ran TestResumeShapeQuestion successfully on the unchanged adapter. (probe 1: exit 0, 8.3 s)
- Generated local removal and counterexample overlays. (probe 2: exit 0, 0.2 s)
- The Antigravity package tests passed with the correct scratch overlay. (probe 3: exit 0, 8.1 s)
