Feature: Reject invalid Antigravity conversation IDs
  This feature uses successful streamed agy results with structured output and a clean process exit.

  Scenario: Only valid IDs establish a conversation
    Given exec-antigravity-reject-invalid-conv-id: each session starts fresh
    When exec-antigravity-reject-invalid-conv-id: agy returns each of these JSON conversation IDs with cumulative counters 30 11 5 1:
      """
      ["", "-flag", "conv id", "conv\tid", "conv\rid", "conv\nid", "conv\u0000id", "a", "conv-id"]
      """
    Then exec-antigravity-reject-invalid-conv-id: the rounds report these reasons and states:
      """
      {
        "usage": [30, 11, 5, 1, "complete", "harness"],
        "rounds": [
          ["", "protocol", "", [null, null, null, null]],
          ["-flag", "protocol", "", [null, null, null, null]],
          ["conv id", "protocol", "", [null, null, null, null]],
          ["conv\tid", "protocol", "", [null, null, null, null]],
          ["conv\rid", "protocol", "", [null, null, null, null]],
          ["conv\nid", "protocol", "", [null, null, null, null]],
          ["conv\u0000id", "protocol", "", [null, null, null, null]],
          ["a", null, "a", [30, 11, 5, 1]],
          ["conv-id", null, "conv-id", [30, 11, 5, 1]]
        ]
      }
      """

  Scenario: A rejected continuation keeps the last accepted baseline
    Given exec-antigravity-reject-invalid-conv-id: each session has accepted conversation "conv-id" with cumulative counters 20 7 3 0
    When exec-antigravity-reject-invalid-conv-id: agy returns each of these JSON conversation IDs with cumulative counters 30 11 5 1:
      """
      ["-flag", "other", "conv-id"]
      """
    Then exec-antigravity-reject-invalid-conv-id: the rounds report these reasons and states:
      """
      {
        "usage": [10, 4, 2, 1, "complete", "harness"],
        "rounds": [
          ["-flag", "protocol", "conv-id", [20, 7, 3, 0]],
          ["other", "protocol", "conv-id", [20, 7, 3, 0]],
          ["conv-id", null, "conv-id", [30, 11, 5, 1]]
        ]
      }
      """
