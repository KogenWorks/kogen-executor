Feature: The failure of a claude-code round names the API error of its error result
  This feature runs Round of the claude-code executor against the stand-in agent program of the
  package's own tests. Every result has is_error true, subtype success and terminal reason
  api_error; a scenario adds the fields it shows.

  Scenario: A failed round names the API error in its error and in its event
    When error-result-names-the-api-error: a round ends with an error result with these fields:
      """json
      {"result":"API Error: Connection error."}
      """
    Then error-result-names-the-api-error: the round fails as "executor/failed"
    And error-result-names-the-api-error: the detail of the error and of the executor_round_failed event is:
      """
      Claude Code reported an error result: subtype "success", terminal reason "api_error": API Error: Connection error.
      """

  Scenario: A usage limit without a rate-limit event names the API error
    When error-result-names-the-api-error: after an assistant message with the error "rate_limit" a round ends with an error result with these fields:
      """json
      {"result":"API Error: Connection error."}
      """
    Then error-result-names-the-api-error: the round fails as "executor/usage_limit"
    And error-result-names-the-api-error: the detail of the error and of the executor_round_failed event is:
      """
      Claude Code reported an error result: subtype "success", terminal reason "api_error": API Error: Connection error.
      """

  Scenario: White space before the API error is removed
    When error-result-names-the-api-error: a round ends with an error result with these fields:
      """json
      {"result":"\n  API Error: Connection error."}
      """
    Then error-result-names-the-api-error: the detail of the error and of the executor_round_failed event is:
      """
      Claude Code reported an error result: subtype "success", terminal reason "api_error": API Error: Connection error.
      """

  Scenario: An API error of two lines becomes one line
    When error-result-names-the-api-error: a round ends with an error result with these fields:
      """json
      {"result":"API Error: 499\n  try later"}
      """
    Then error-result-names-the-api-error: the detail ends with ": API Error: 499 try later"

  Scenario: A long API error is cut to 200 bytes
    When error-result-names-the-api-error: a round ends with an error result whose text is "API Error: " followed by 1000 letters "x"
    Then error-result-names-the-api-error: the detail ends with "..."
    And error-result-names-the-api-error: the detail contains "API Error: xxx"
    And error-result-names-the-api-error: the detail is shorter than 400 bytes
    And error-result-names-the-api-error: the detail keeps 200 bytes of the text that starts with "API Error: "

  Scenario: The stored token stays masked in the added text
    When error-result-names-the-api-error: with the stored token "sk-ant-oat01-SYNTHETIC-RESULT-TOKEN" a round ends with an error result with these fields:
      """json
      {"result":"API Error: 499 for sk-ant-oat01-SYNTHETIC-RESULT-TOKEN"}
      """
    Then error-result-names-the-api-error: the detail ends with ": API Error: 499 for [redacted]"

  Scenario: Ordinary result text stays out of the detail
    When error-result-names-the-api-error: a round ends with an error result with these fields:
      """json
      {"result":"the tests still fail"}
      """
    Then error-result-names-the-api-error: the round fails as "executor/failed"
    And error-result-names-the-api-error: the detail does not contain "the tests still fail"

  Scenario: Result text that only mentions an API error later stays out of the detail
    When error-result-names-the-api-error: a round ends with an error result with these fields:
      """json
      {"result":"the tests still fail with API Error: 499"}
      """
    Then error-result-names-the-api-error: the detail of the error and of the executor_round_failed event is:
      """
      Claude Code reported an error result: subtype "success", terminal reason "api_error"
      """

  Scenario: A detail that names an entry of the errors list does not change
    When error-result-names-the-api-error: a round ends with an error result with these fields:
      """json
      {"errors":["first cause"],"result":"API Error: Connection error."}
      """
    Then error-result-names-the-api-error: the detail ends with ": first cause"
    And error-result-names-the-api-error: the detail does not contain "API Error: Connection error."
