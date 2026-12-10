Feature: The executor's round and turn numbers are targets

  This feature covers a Build session of the Claude Code adapter on the shared fake runtime: the round and turn numbers are shown to the model as targets and end nothing, and a run ends only when the model finishes, when the same failure repeats without change, or on cancellation.

  Scenario: Progress past the old numbers
    When kogen-executor-no-hard-limit: a Build session runs one round per feedback in:
      """
      ["", "failure 2", "failure 3", "failure 4", "failure 5", "failure 6", "failure 7", "failure 8"]
      """
    Then kogen-executor-no-hard-limit: the session ran every round and returned no error:
      """
      {
        "rounds_started": 8,
        "rounds_completed": 8,
        "claims": ["attempt 1", "attempt 2", "attempt 3", "attempt 4", "attempt 5", "attempt 6", "attempt 7", "attempt 8"],
        "error_class": "",
        "error_reason": ""
      }
      """
    And kogen-executor-no-hard-limit: no round cap is declared and no round passes a turn flag:
      """
      {
        "max_rounds": {"aggregate": 0, "build": 0, "shape": 0, "review": 0},
        "rounds_with_max_turns_flag": 0
      }
      """
    And kogen-executor-no-hard-limit: the first prompt shows both numbers as targets:
      """
      {
        "first_prompt_names_round_target": true,
        "first_prompt_names_turn_target": true
      }
      """

  Scenario: Repeats stop
    When kogen-executor-no-hard-limit: a Build session runs one round per feedback in:
      """
      ["", "tests fail: TestX", "tests fail: TestX", "tests fail: TestX"]
      """
    Then kogen-executor-no-hard-limit: the session stops at the repeat and names it:
      """
      {
        "rounds_started": 2,
        "rounds_completed": 2,
        "error_class": "executor",
        "error_reason_named": true,
        "error_names_failure": true
      }
      """
    When kogen-executor-no-hard-limit: a Build session runs one round per feedback in:
      """
      ["", "failure A", "failure B", "failure A", "failure B"]
      """
    Then kogen-executor-no-hard-limit: the session keeps running while the failures differ:
      """
      {
        "rounds_started": 5,
        "rounds_completed": 5,
        "error_reason": ""
      }
      """

  Scenario: Existing checks
    When kogen-executor-no-hard-limit: the configured project checks run, with go-test narrowed to fit the step time limit
    Then kogen-executor-no-hard-limit: every one of those checks passes
