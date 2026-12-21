Feature: Executor reports tool elapsed time and rate-limit allowance utilization
  This feature verifies that executor_tool events report elapsed_ms measured by
  the adapter clock (or null when unanswered or rejected before the hook), and
  that rate_limit_info in executor_round_ended and executor_round_failed carries
  numeric utilization in [0, 1] while leaving usage unchanged.

  Scenario: Answered tool call reports elapsed milliseconds
    When executor-reports-tool-time-and-allowance: a scripted round runs a Bash call answered after 1500 ms
    Then executor-reports-tool-time-and-allowance: the Bash tool event reports elapsed_ms around 1500

  Scenario: Unanswered and rejected-before-hook tool calls report null elapsed_ms
    When executor-reports-tool-time-and-allowance: a scripted round has a rejected-before-hook Edit call and an unanswered Write call
    Then executor-reports-tool-time-and-allowance: the rejected-before-hook and unanswered tool events report null elapsed_ms

  Scenario: Rate-limit utilization in range is reported and usage stays unchanged
    When executor-reports-tool-time-and-allowance: a scripted round receives rate-limit utilization 0.38 and completes with usage
    Then executor-reports-tool-time-and-allowance: executor_round_ended reports utilization 0.38 and unchanged usage

  Scenario: Failed round also reports rate-limit utilization
    When executor-reports-tool-time-and-allowance: a scripted round receives rate-limit utilization 1 and fails
    Then executor-reports-tool-time-and-allowance: executor_round_failed reports utilization 1

  Scenario: Absent or invalid rate-limit utilization is omitted
    When executor-reports-tool-time-and-allowance: scripted rounds receive rate-limit lines with absent or invalid utilization:
      """json
      [
        {"label": "absent", "rate_limit_info": {"status": "allowed", "resetsAt": 1800000000}},
        {"label": "text", "rate_limit_info": {"status": "allowed", "resetsAt": 1800000000, "utilization": "many"}},
        {"label": "above-one", "rate_limit_info": {"status": "allowed", "resetsAt": 1800000000, "utilization": 1.5}},
        {"label": "negative", "rate_limit_info": {"status": "allowed", "resetsAt": 1800000000, "utilization": -0.1}}
      ]
      """
    Then executor-reports-tool-time-and-allowance: executor_round_ended omits utilization from rate_limit_info

  Scenario: Rate-limit utilization 0 is kept
    When executor-reports-tool-time-and-allowance: a scripted round receives rate-limit utilization 0 and completes
    Then executor-reports-tool-time-and-allowance: executor_round_ended reports utilization 0
