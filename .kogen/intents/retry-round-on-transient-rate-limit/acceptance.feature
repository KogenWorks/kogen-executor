Feature: A round that met a transient rate limit is run again instead of failing as a usage limit
  This feature runs one round of the Claude Code adapter against a fake Claude binary whose
  stream carries an assistant rate_limit error, rate-limit events and an error result, and
  observes the returned error or result, the number of times the binary was started and the
  stream log events.

  Scenario: A round whose stream has an assistant rate_limit error, a rate-limit event with status allowed_warning, and an error result with subtype success and terminal reason api_error is run again
    When retry-round-on-transient-rate-limit: a round runs where "the first run ends with the api_error result after an allowed_warning rate-limit event and the second run succeeds"
    Then retry-round-on-transient-rate-limit: the stream log has a round retry event for "provider_unavailable" with attempt 2
    And retry-round-on-transient-rate-limit: the fake binary was started 2 times
    And retry-round-on-transient-rate-limit: the stream log has 1 round retry event
    And retry-round-on-transient-rate-limit: the round returns a result with ending "finish" and no error

  Scenario: A round whose last rate-limit event has status rejected and whose result is the same api_error with subtype success ends without a retry
    When retry-round-on-transient-rate-limit: a round runs where "every run ends with the api_error result after a rejected rate-limit event"
    Then retry-round-on-transient-rate-limit: the round fails as "executor/usage_limit"
    And retry-round-on-transient-rate-limit: the fake binary was started 1 time
    And retry-round-on-transient-rate-limit: the stream log has 0 round retry events
    And retry-round-on-transient-rate-limit: the stream log has 1 round failed event with reason "usage_limit"
    When retry-round-on-transient-rate-limit: a round runs where "every run ends with the api_error result after an allowed rate-limit event and then a rejected one"
    Then retry-round-on-transient-rate-limit: the round fails as "executor/usage_limit"
    And retry-round-on-transient-rate-limit: the fake binary was started 1 time
    And retry-round-on-transient-rate-limit: the stream log has 0 round retry events
    When retry-round-on-transient-rate-limit: a round runs where "every run ends with the api_error result and no rate-limit event"
    Then retry-round-on-transient-rate-limit: the round fails as "executor/usage_limit"
    And retry-round-on-transient-rate-limit: the fake binary was started 1 time
    And retry-round-on-transient-rate-limit: the stream log has 0 round retry events

  Scenario: A round with an allowed rate-limit event whose result text says quota exceeded ends as a usage limit
    When retry-round-on-transient-rate-limit: a round runs where "every run ends with an allowed rate-limit event and the result text quota exceeded"
    Then retry-round-on-transient-rate-limit: the stream log has 1 round failed event with reason "usage_limit"
    And retry-round-on-transient-rate-limit: the round fails as "executor/usage_limit"
    And retry-round-on-transient-rate-limit: the fake binary was started 1 time
    And retry-round-on-transient-rate-limit: the stream log has 0 round retry events
    When retry-round-on-transient-rate-limit: a round runs where "every run ends with an allowed rate-limit event and the result text Usage limit reached"
    Then retry-round-on-transient-rate-limit: the round fails as "executor/usage_limit"
    And retry-round-on-transient-rate-limit: the fake binary was started 1 time
    And retry-round-on-transient-rate-limit: the stream log has 0 round retry events

  Scenario: A round that keeps meeting an allowed-status rate limit stops retrying at the same attempt limit as other provider-unavailable rounds
    When retry-round-on-transient-rate-limit: a round runs where "every run ends with an allowed rate-limit event and the result text Rate limit reached"
    Then retry-round-on-transient-rate-limit: the stream log has a round retry event for "provider_unavailable" with attempt 2
    And retry-round-on-transient-rate-limit: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "rate limit"
    And retry-round-on-transient-rate-limit: the round fails as "executor/provider_unavailable"
    And retry-round-on-transient-rate-limit: the fake binary was started 3 times
    And retry-round-on-transient-rate-limit: the stream log has 2 round retry events
