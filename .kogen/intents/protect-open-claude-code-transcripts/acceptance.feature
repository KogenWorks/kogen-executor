Feature: Protect open transcripts
  This feature keeps aged transcripts available to open adapter sessions sharing
  a configuration directory, then restores normal age pruning after Close.

  Scenario: Open session transcript kept
    Given protect-open-claude-code-transcripts: a local fake runtime with a transcript aged 90 hours
    When protect-open-claude-code-transcripts: another adapter starts while the first session remains open
    Then protect-open-claude-code-transcripts: the first session aged transcript is present

  Scenario: Closed session transcript pruned
    Given protect-open-claude-code-transcripts: a local fake runtime with a transcript aged 90 hours
    When protect-open-claude-code-transcripts: the first session closes before another adapter starts
    Then protect-open-claude-code-transcripts: the first session aged transcript is absent
