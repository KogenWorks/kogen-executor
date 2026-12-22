Feature: A failed Antigravity round names agy's own message

  Scenario: The last line of standard error names the cause
    Given agent-failure-names-its-cause: agy writes these lines to standard error:
      """
      warming up
      network issue connecting to the server
      """
    When agent-failure-names-its-cause: a streamed round runs and agy exits 3
    Then agent-failure-names-its-cause: the error is "executor/failed" with the detail "agy exited unsuccessfully: exit status 3: network issue connecting to the server"
    When agent-failure-names-its-cause: a plain round runs and agy exits 3
    Then agent-failure-names-its-cause: the error is "executor/failed" with the detail "agy exited unsuccessfully: exit status 3: network issue connecting to the server"

  Scenario: The error of an unsuccessful result names the cause
    Given agent-failure-names-its-cause: agy emits this result:
      """
      {"status":"ERROR","error":"model not available","response":"partial answer","usage":{"input_tokens":30,"output_tokens":11,"cache_read_tokens":5}}
      """
    And agent-failure-names-its-cause: agy writes these lines to standard error:
      """
      shutting down
      """
    When agent-failure-names-its-cause: a streamed round runs and agy exits 1
    Then agent-failure-names-its-cause: the error is "executor/failed" with the detail "agy exited unsuccessfully: exit status 1: model not available"
    And agent-failure-names-its-cause: the failed round reports 30 input tokens
    When agent-failure-names-its-cause: a streamed round runs and agy exits 0
    Then agent-failure-names-its-cause: the error is "executor/failed" with the detail "agy did not finish successfully: model not available"
    And agent-failure-names-its-cause: the failed round reports 30 input tokens

  Scenario: The message comes from the first source with text
    Then agent-failure-names-its-cause: streamed rounds end like this:
      | result | stderr | exit | error | detail |
      | {"status":"ERROR","error":{"message":"model refused"},"response":"partial answer"} | shutting down | 1 | executor/failed | agy exited unsuccessfully: exit status 1: model refused |
      | {"status":"ERROR","error":"","response":"sign-in refused"} | shutting down | 1 | executor/failed | agy exited unsuccessfully: exit status 1: sign-in refused |
      | {"status":"ERROR","error":{"code":7},"response":" "} | sign-in expired | 0 | executor/failed | agy did not finish successfully: sign-in expired |
      | {"status":"SUCCESS","response":"all done","conversation_id":"one","structured_output":{}} | network lost | 1 | executor/failed | agy exited unsuccessfully: exit status 1: network lost |
      | {"status":"ERROR"} | | 1 | executor/failed | agy exited unsuccessfully: exit status 1 |
      | {"status":"ERROR"} | | 0 | executor/failed | agy did not finish successfully |
      | | | 3 | executor/failed | agy exited unsuccessfully: exit status 3 |
      | {"status":"SUCCESS","response":"all done","conversation_id":"one","structured_output":{}} | shutting down | 0 | | |

  Scenario: A large standard error output neither blocks agy nor stays in memory
    Given agent-failure-names-its-cause: agy first writes 5 MB to standard error
    And agent-failure-names-its-cause: agy writes these lines to standard error:
      """
      quota lookup failed
      """
    When agent-failure-names-its-cause: a streamed round runs and agy exits 1
    Then agent-failure-names-its-cause: the error is "executor/failed" and its detail ends with "quota lookup failed"
    And agent-failure-names-its-cause: the program did not hold the whole output in memory while agy was still running

  Scenario: Secrets in the message are masked
    Given agent-failure-names-its-cause: agy writes these lines to standard error:
      """
      request failed: Authorization: Bearer abc123def456
      """
    When agent-failure-names-its-cause: a streamed round runs and agy exits 1
    Then agent-failure-names-its-cause: the detail contains "request failed"
    And agent-failure-names-its-cause: the detail does not contain "abc123def456"

  Scenario: A long message becomes one bounded line and is masked before it is cut
    Given agent-failure-names-its-cause: agy emits this result:
      """
      {"status": "ERROR", "error": "model not available\nretry\u001b later\u0007. The service refused this round and asks to check the selected model before another attempt is made. The service refused this round and asks to check the selected model before another attempt is made. Reference: xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx sk-FAKEfakeFAKEfakeFAKEfakeFAKEfake The service refused this round and asks to check the selected model before another attempt is made. "}
      """
    When agent-failure-names-its-cause: a streamed round runs and agy exits 1
    Then agent-failure-names-its-cause: the message after "agy exited unsuccessfully: exit status 1: " is one line of at most 300 characters without control characters
    And agent-failure-names-its-cause: the detail contains "model not available"
    And agent-failure-names-its-cause: the detail does not contain "sk-FAKE"

  Scenario: A child that agy leaves behind does not hold the round
    Given agent-failure-names-its-cause: agy leaves a child running that holds standard error open
    And agent-failure-names-its-cause: agy writes these lines to standard error:
      """
      network issue connecting to the server
      """
    When agent-failure-names-its-cause: a streamed round runs and agy exits 3
    Then agent-failure-names-its-cause: the error is "executor/failed" with the detail "agy exited unsuccessfully: exit status 3: network issue connecting to the server"
