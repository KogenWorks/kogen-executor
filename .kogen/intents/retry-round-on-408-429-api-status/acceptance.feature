Feature: A round that ends with a 408 or 429 API status is run again instead of failing
  This feature runs one round of the Claude Code adapter against a fake Claude binary whose
  result is an error result with an api_error_status and the generic text Request failed, and
  observes the returned error or result, the number of times the binary was started and the
  stream log events.

  Scenario: A round whose every run ends with an error result of status 429 and the text "Request failed" fails as provider unavailable
    When retry-round-on-408-429-api-status: a round runs where "every run ends with status 429 and the text Request failed"
    Then retry-round-on-408-429-api-status: the round fails as "executor/provider_unavailable" with a detail containing "429"
    And retry-round-on-408-429-api-status: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "429"
    And retry-round-on-408-429-api-status: the fake binary was started 3 times
    And retry-round-on-408-429-api-status: the stream log has 2 round retry events

  Scenario: A round whose first run ends with status 408 and the text "Request failed" and whose second run succeeds is rerun once
    When retry-round-on-408-429-api-status: a round runs where "the first run ends with status 408 and the text Request failed and the second run succeeds"
    Then retry-round-on-408-429-api-status: the stream log has a round retry event for "provider_unavailable" with attempt 2
    And retry-round-on-408-429-api-status: the fake binary was started 2 times
    And retry-round-on-408-429-api-status: the stream log has 1 round retry event
    And retry-round-on-408-429-api-status: the round returns a result with ending "finish" and no error

  Scenario: An error result with status 404 and the text "Request failed" is not rerun
    When retry-round-on-408-429-api-status: a round runs where "every run ends with status 404 and the text Request failed"
    Then retry-round-on-408-429-api-status: the round fails as "executor/failed"
    And retry-round-on-408-429-api-status: the fake binary was started 1 time
    And retry-round-on-408-429-api-status: the stream log has 0 round retry events

  Scenario: An error result with status 429 whose text is "quota exceeded" keeps its usage-limit classification
    When retry-round-on-408-429-api-status: a round runs where "every run ends with status 429 and the text quota exceeded"
    Then retry-round-on-408-429-api-status: the round fails as "executor/usage_limit"
    And retry-round-on-408-429-api-status: the fake binary was started 1 time
    And retry-round-on-408-429-api-status: the stream log has 0 round retry events
