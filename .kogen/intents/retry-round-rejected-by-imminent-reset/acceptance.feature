Feature: A round whose rate limit resets within the retry backoff is run again instead of failing as a usage limit
  This feature runs one round of the Claude Code adapter against a fake Claude binary whose
  stream carries an assistant rate_limit error, a rejected rate-limit event with a reset time
  in epoch seconds and an error result, and observes the returned error or result, the number
  of times the binary was started and the stream log events.

  Scenario: A round ends with the api_error result after a rejected rate-limit event whose reset is 30 seconds ahead, and the second run succeeds
    When retry-round-rejected-by-imminent-reset: a round runs where "the first run ends with the api_error result after a rejected rate-limit event whose reset is 30 seconds ahead and the second run succeeds"
    Then retry-round-rejected-by-imminent-reset: the stream log has a round retry event for "provider_unavailable" with attempt 2
    And retry-round-rejected-by-imminent-reset: the fake binary was started 2 times
    And retry-round-rejected-by-imminent-reset: the stream log has 1 round retry event
    And retry-round-rejected-by-imminent-reset: the round returns a result with ending "finish" and no error

  Scenario: Every run of a round ends with the api_error result after a rejected rate-limit event whose reset time is already in the past
    When retry-round-rejected-by-imminent-reset: a round runs where "every run ends with the api_error result after a rejected rate-limit event whose reset time is already in the past"
    Then retry-round-rejected-by-imminent-reset: the round fails as "executor/provider_unavailable"
    And retry-round-rejected-by-imminent-reset: the fake binary was started 3 times
    And retry-round-rejected-by-imminent-reset: the stream log has 2 round retry events
    And retry-round-rejected-by-imminent-reset: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "rate limit" and "rejected"

  Scenario: A round ends with the api_error result after a rejected rate-limit event whose reset is one hour ahead
    When retry-round-rejected-by-imminent-reset: a round runs where "every run ends with the api_error result after a rejected rate-limit event whose reset is one hour ahead"
    Then retry-round-rejected-by-imminent-reset: the round fails as "executor/usage_limit"
    And retry-round-rejected-by-imminent-reset: the fake binary was started 1 time
    And retry-round-rejected-by-imminent-reset: the stream log has 0 round retry events
    And retry-round-rejected-by-imminent-reset: the stream log has 1 round failed event with reason "usage_limit"
    When retry-round-rejected-by-imminent-reset: a round runs where "every run ends with the api_error result after a rejected rate-limit event whose reset is 150 seconds ahead"
    Then retry-round-rejected-by-imminent-reset: the round fails as "executor/usage_limit"
    And retry-round-rejected-by-imminent-reset: the fake binary was started 1 time
    And retry-round-rejected-by-imminent-reset: the stream log has 0 round retry events
    When retry-round-rejected-by-imminent-reset: a round runs where "every run ends with the api_error result after a rejected rate-limit event without a reset time"
    Then retry-round-rejected-by-imminent-reset: the round fails as "executor/usage_limit"
    And retry-round-rejected-by-imminent-reset: the fake binary was started 1 time
    And retry-round-rejected-by-imminent-reset: the stream log has 0 round retry events

  Scenario: A round ends with a rejected rate-limit event whose reset is 30 seconds ahead and the result text `Claude AI usage limit reached`
    When retry-round-rejected-by-imminent-reset: a round runs where "every run ends with a rejected rate-limit event whose reset is 30 seconds ahead and the result text Claude AI usage limit reached"
    Then retry-round-rejected-by-imminent-reset: the round fails as "executor/usage_limit"
    And retry-round-rejected-by-imminent-reset: the fake binary was started 1 time
    And retry-round-rejected-by-imminent-reset: the stream log has 0 round retry events
    And retry-round-rejected-by-imminent-reset: the stream log has 1 round failed event with reason "usage_limit"
