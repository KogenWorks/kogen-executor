Feature: A round that met a transient provider overload is run again
  This feature runs one round of the Claude Code adapter against a fake Claude binary that
  ends overloaded, and observes the result, the number of times the binary was started and the
  stream log events.

  Scenario: A round whose first run ends overloaded and whose second run succeeds returns the second run's result
    When retry-provider-unavailable-round: a round runs where "the first run ends overloaded and the second run succeeds"
    Then retry-provider-unavailable-round: the round returns a result with ending "finish" and no error
    And retry-provider-unavailable-round: the fake binary was started 2 times
    And retry-provider-unavailable-round: the stream log has 1 round retry event
    And retry-provider-unavailable-round: the stream log has a round retry event for "provider_unavailable" with attempt 2
    And retry-provider-unavailable-round: the stream log has 0 round failed events with reason "provider_unavailable"

  Scenario: When every run of a round ends overloaded, the reruns stop after the third run
    When retry-provider-unavailable-round: a round runs where "every run ends overloaded"
    Then retry-provider-unavailable-round: the fake binary was started 3 times
    And retry-provider-unavailable-round: the round fails as "executor/provider_unavailable" with the diagnostic "529 overloaded_error"
    And retry-provider-unavailable-round: the stream log has 2 round retry events
    And retry-provider-unavailable-round: the stream log has a round retry event for "provider_unavailable" with attempt 2
    And retry-provider-unavailable-round: the stream log has a round retry event for "provider_unavailable" with attempt 3
    And retry-provider-unavailable-round: the stream log has 1 round failed event with reason "provider_unavailable"

  Scenario: An overloaded round that left a tool call unanswered is not rerun, while one that left none is
    When retry-provider-unavailable-round: a round runs where "the first run ends overloaded after leaving a tool call unanswered"
    Then retry-provider-unavailable-round: the fake binary was started 1 time
    And retry-provider-unavailable-round: the stream log has 0 round retry events
    And retry-provider-unavailable-round: the round fails as "executor/provider_unavailable" with the diagnostic "529 overloaded_error"
    When retry-provider-unavailable-round: a round runs where "the first run ends overloaded and the second run succeeds"
    Then retry-provider-unavailable-round: the fake binary was started 2 times
    And retry-provider-unavailable-round: the stream log has 1 round retry event
