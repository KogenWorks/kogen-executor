Feature: A round that meets a longer provider outage is rerun up to five runs
  This feature reads the default backoff list of the Claude Code adapter and runs one round against a
  fake Claude binary whose result is a provider overload, then observes the returned error or result,
  the number of times the binary was started and the stream log events.

  Scenario: The default backoff list has four entries
    When lengthen-round-retry-backoff: a round runs where "the default list"
    Then lengthen-round-retry-backoff: the default backoff list is 1, 2, 4 and 8 minutes in order

  Scenario: An overloaded round recovers on its fifth run
    When lengthen-round-retry-backoff: a round runs where "the first four runs are overloaded and the fifth run succeeds"
    Then lengthen-round-retry-backoff: the round returns a result with ending "finish" and no error
    And lengthen-round-retry-backoff: the fake binary was started 5 times

  Scenario: A round that is overloaded on every run stops after five runs
    When lengthen-round-retry-backoff: a round runs where "every run is overloaded"
    Then lengthen-round-retry-backoff: the round fails as "executor/provider_unavailable" with a detail containing "529"
    And lengthen-round-retry-backoff: the fake binary was started 5 times
    And lengthen-round-retry-backoff: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "529"

  Scenario: Retry events carry renumbered attempts
    When lengthen-round-retry-backoff: a round runs where "the first run is overloaded and the second run succeeds"
    Then lengthen-round-retry-backoff: the stream log has exactly 1 round retry event, with reason "provider_unavailable" and attempt 2
    When lengthen-round-retry-backoff: a round runs where "every run is overloaded"
    Then lengthen-round-retry-backoff: the stream log has a fourth round retry event with attempt 5
    And lengthen-round-retry-backoff: the round retry events carry wait_ms 1, 2, 3 and 4 in order
