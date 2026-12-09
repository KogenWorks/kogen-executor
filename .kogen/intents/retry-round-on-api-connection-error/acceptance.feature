Feature: A round whose result reports a lost API connection is treated as provider unavailable
  This feature runs one round of the Claude Code adapter against a fake Claude binary whose
  result carries connection wording, and observes the returned error or result, the number of
  times the binary was started and the stream log events.

  Scenario: An error result that says "API Error: Unable to connect to API (ECONNRESET)" on the first try is retried and the second try succeeds
    When retry-round-on-api-connection-error: a round runs where "the first run ends with the error API Error: Unable to connect to API (ECONNRESET) and the second run succeeds"
    Then retry-round-on-api-connection-error: the round returns a result with ending "finish" and no error
    And retry-round-on-api-connection-error: the fake binary was started 2 times
    And retry-round-on-api-connection-error: the stream log has 1 round retry event
    And retry-round-on-api-connection-error: the stream log has a round retry event for "provider_unavailable" with attempt 2

  Scenario: An error result whose errors list holds a connection refused or timed out message is classified as provider unavailable
    When retry-round-on-api-connection-error: a round runs where "every run ends with an errors list holding connect ECONNREFUSED 127.0.0.1:443"
    Then retry-round-on-api-connection-error: the round fails as "executor/provider_unavailable"
    And retry-round-on-api-connection-error: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "ECONNREFUSED 127.0.0.1:443"
    When retry-round-on-api-connection-error: a round runs where "every run ends with an errors list holding Request timed out after 60000ms"
    Then retry-round-on-api-connection-error: the round fails as "executor/provider_unavailable"
    And retry-round-on-api-connection-error: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "Request timed out after 60000ms"
    When retry-round-on-api-connection-error: a round runs where "every run ends with an errors list holding socket hang up"
    Then retry-round-on-api-connection-error: the round fails as "executor/provider_unavailable"
    And retry-round-on-api-connection-error: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "socket hang up"

  Scenario: A successful result whose text merely discusses ECONNRESET or a connection that was reset is not treated as trouble
    When retry-round-on-api-connection-error: a round runs where "every run succeeds with a text that discusses ECONNRESET"
    Then retry-round-on-api-connection-error: the round returns a result with ending "finish" and no error
    And retry-round-on-api-connection-error: the fake binary was started 1 time
    And retry-round-on-api-connection-error: the stream log has 0 round retry events
    When retry-round-on-api-connection-error: a round runs where "every run succeeds with a text that says the connection was reset"
    Then retry-round-on-api-connection-error: the round returns a result with ending "finish" and no error
    And retry-round-on-api-connection-error: the stream log has 0 round retry events

  Scenario: An error result that reports a usage limit and also mentions a connection reset is not retried
    When retry-round-on-api-connection-error: a round runs where "every run ends with a usage limit message that also mentions a connection reset"
    Then retry-round-on-api-connection-error: the round fails as "executor/usage_limit"
    And retry-round-on-api-connection-error: the fake binary was started 1 time
    And retry-round-on-api-connection-error: the stream log has 0 round retry events
