Feature: Resume transcript pruning scans
  This feature prevents retained entries from starving expired transcripts beyond the read budget.

  Scenario: Retained prefix
    Given advance-transcript-pruning-past-retained-entries: a compiled local Start fixture
    When advance-transcript-pruning-past-retained-entries: two consecutive Starts prune collections of 10050 and 10100 transcripts
    Then advance-transcript-pruning-past-retained-entries: the retained prefix survives and the next Start removes the expired tail within the existing 10000 entry bound

  Scenario: Existing checks
    Then advance-transcript-pruning-past-retained-entries: the configured "format" check passes
    And advance-transcript-pruning-past-retained-entries: the configured "compile" check passes
    And advance-transcript-pruning-past-retained-entries: the configured "vet" check passes
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./agent"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./consumes/kogen-coordinator"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./consumes/kogen-loop"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./contract"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./core"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./executor"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./executor/claudecode"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./executor/conformance"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./features/steps/..."
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./internal/golden"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./testkit/clauderuntime"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./testproc"
    And advance-transcript-pruning-past-retained-entries: the configured Go test check passes for "./thinking"
    And advance-transcript-pruning-past-retained-entries: every configured Go test package was checked
