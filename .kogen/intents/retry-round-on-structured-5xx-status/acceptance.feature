Feature: A round whose result carries a 5xx API status is treated as a provider overload
  This feature runs one round of the Claude Code adapter against a fake Claude binary whose
  error result carries a numeric api_error_status and the text "Request failed", and observes
  the returned error, the number of times the binary was started and the stream log events.

  Scenario: A round whose error result has terminal reason `api_error`, status 503 and the text `Request failed` is reported as a provider overload
    When retry-round-on-structured-5xx-status: a round runs where "every run ends with status 503 and the text Request failed"
    Then retry-round-on-structured-5xx-status: the round fails as "executor/provider_unavailable" with the diagnostic "503"
    And retry-round-on-structured-5xx-status: the stream log has 1 round failed event with reason "provider_unavailable"

  Scenario: A round whose first run ends with status 529 and text `Request failed` and whose second run succeeds is rerun once
    When retry-round-on-structured-5xx-status: a round runs where "the first run ends with status 529 and the text Request failed and the second run succeeds"
    Then retry-round-on-structured-5xx-status: the round returns a result with ending "finish" and no error
    And retry-round-on-structured-5xx-status: the fake binary was started 2 times
    And retry-round-on-structured-5xx-status: the stream log has 1 round retry event
    And retry-round-on-structured-5xx-status: the stream log has a round retry event for "provider_unavailable" with attempt 2

  Scenario: An error result with status 404 or 600 and the text `Request failed` is not treated as an overload
    When retry-round-on-structured-5xx-status: a round runs where "every run ends with status 404 and the text Request failed"
    Then retry-round-on-structured-5xx-status: the round fails as "executor/failed"
    And retry-round-on-structured-5xx-status: the fake binary was started 1 time
    And retry-round-on-structured-5xx-status: the stream log has 0 round retry events
    When retry-round-on-structured-5xx-status: a round runs where "every run ends with status 600 and the text Request failed"
    Then retry-round-on-structured-5xx-status: the round fails as "executor/failed"
    And retry-round-on-structured-5xx-status: the fake binary was started 1 time
    And retry-round-on-structured-5xx-status: the stream log has 0 round retry events

  Scenario: An error result with status 500 whose text is a usage-limit message such as `quota exceeded` keeps its earlier classification
    When retry-round-on-structured-5xx-status: a round runs where "every run ends with status 500 and the text quota exceeded"
    Then retry-round-on-structured-5xx-status: the round fails as "executor/usage_limit"
    And retry-round-on-structured-5xx-status: the fake binary was started 1 time
    And retry-round-on-structured-5xx-status: the stream log has 0 round retry events
