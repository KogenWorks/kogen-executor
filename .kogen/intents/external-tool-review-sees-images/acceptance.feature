Feature: Report image support for Antigravity executor
  This feature verifies that antigravity.New().Describe() reports Images true
  for shape, build and review in RoleCapabilities and Capabilities including
  For(executor.RoleReview), that the claudecode descriptor keeps Images false
  for review, and that executor/live vets cleanly and skips the new live image
  case when KOGEN_LIVE_EXECUTORS is unset.

  Scenario: Antigravity descriptor reports Images true for all served roles
    When external-tool-review-sees-images: the Antigravity executor descriptor is inspected
    Then external-tool-review-sees-images: Antigravity Capabilities has Images true
    And external-tool-review-sees-images: Antigravity RoleCapabilities has Images true for shape, build and review
    And external-tool-review-sees-images: Antigravity descriptor lookup for review returns Images true

  Scenario: Claude Code descriptor keeps Images false for review
    When external-tool-review-sees-images: the Claude Code executor descriptor is inspected
    Then external-tool-review-sees-images: Claude Code descriptor lookup for review returns Images false
    And external-tool-review-sees-images: Claude Code Capabilities has Images false

  Scenario: Live package vets cleanly and skips the new image case without the enable switch
    When external-tool-review-sees-images: go vet and go test run on "executor/live" without KOGEN_LIVE_EXECUTORS
    Then external-tool-review-sees-images: go vet succeeds for "executor/live"
    And external-tool-review-sees-images: go test passes and skips a new live case beyond the existing nine subtests
