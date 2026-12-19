Feature: Force file token storage for agy rounds
  This feature ensures that Kogen sets AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 for
  Antigravity rounds when Kogen's own environment does not set it, preserves any
  caller-supplied value, leaves the rest of the environment and arguments
  unchanged, leaves the Claude Code executor untouched, and keeps existing
  Antigravity argument tests passing without edits.

  Scenario: Environment set in every role
    Given agent-reads-saved-sign-in-from-scheduler: Kogen's environment does not set AGY_CLI_FORCE_FILE_TOKEN_STORAGE
    When agent-reads-saved-sign-in-from-scheduler: an Antigravity round runs for each of shape, build and review
    Then agent-reads-saved-sign-in-from-scheduler: each role records AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1

  Scenario: Caller value kept
    Given agent-reads-saved-sign-in-from-scheduler: Kogen's environment sets AGY_CLI_FORCE_FILE_TOKEN_STORAGE to "0"
    When agent-reads-saved-sign-in-from-scheduler: an Antigravity round runs for role "shape"
    Then agent-reads-saved-sign-in-from-scheduler: the fake agent records AGY_CLI_FORCE_FILE_TOKEN_STORAGE="0"

  Scenario: Rest unchanged
    Given agent-reads-saved-sign-in-from-scheduler: Kogen's environment does not set AGY_CLI_FORCE_FILE_TOKEN_STORAGE
    When agent-reads-saved-sign-in-from-scheduler: an Antigravity round runs for role "shape"
    Then agent-reads-saved-sign-in-from-scheduler: the recorded environment differs only by AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 and the arguments match the baseline

  Scenario: Other executor untouched
    Given agent-reads-saved-sign-in-from-scheduler: Kogen's environment does not set AGY_CLI_FORCE_FILE_TOKEN_STORAGE
    When agent-reads-saved-sign-in-from-scheduler: a Claude Code round runs with the fake binary
    Then agent-reads-saved-sign-in-from-scheduler: the fake claude binary records no AGY_CLI_FORCE_FILE_TOKEN_STORAGE variable

  Scenario: Existing tests unchanged
    Then agent-reads-saved-sign-in-from-scheduler: the existing antigravity argument tests pass without edits
