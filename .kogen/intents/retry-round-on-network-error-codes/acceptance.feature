Feature: A round whose result names a DNS or socket error code is treated as provider unavailable
  This feature runs one round of the Claude Code adapter against a fake Claude binary whose
  result carries network error wording, and observes the returned error or result, the number
  of times the binary was started and the stream log events.

  Scenario: A round whose error result says `API Error: getaddrinfo EAI_AGAIN api.anthropic.com` is run again
    When retry-round-on-network-error-codes: a round runs where "the first run ends with the error API Error: getaddrinfo EAI_AGAIN api.anthropic.com and the second run succeeds"
    Then retry-round-on-network-error-codes: the round returns a result with ending "finish" and no error
    And retry-round-on-network-error-codes: the fake binary was started 2 times
    And retry-round-on-network-error-codes: the stream log has 1 round retry event
    And retry-round-on-network-error-codes: the stream log has a round retry event for "provider_unavailable" with attempt 2

  Scenario: A round whose error result says `API Error: connect ETIMEDOUT 160.79.104.10:443` is run again
    When retry-round-on-network-error-codes: a round runs where "every run ends with the error API Error: connect ETIMEDOUT 160.79.104.10:443"
    Then retry-round-on-network-error-codes: the stream log has a round retry event for "provider_unavailable" with attempt 2
    And retry-round-on-network-error-codes: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "ETIMEDOUT"
    And retry-round-on-network-error-codes: the round fails as "executor/provider_unavailable"

  Scenario: A round whose errors list holds `fetch failed`, `write EPIPE` or `getaddrinfo ENOTFOUND` is classed as provider trouble
    When retry-round-on-network-error-codes: a round runs where "every run ends with an errors list holding fetch failed"
    Then retry-round-on-network-error-codes: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "fetch failed"
    And retry-round-on-network-error-codes: the round fails as "executor/provider_unavailable"
    And retry-round-on-network-error-codes: the stream log has 2 round retry events
    When retry-round-on-network-error-codes: a round runs where "every run ends with an errors list holding write EPIPE"
    Then retry-round-on-network-error-codes: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "write EPIPE"
    And retry-round-on-network-error-codes: the round fails as "executor/provider_unavailable"
    And retry-round-on-network-error-codes: the stream log has 2 round retry events
    When retry-round-on-network-error-codes: a round runs where "every run ends with an errors list holding getaddrinfo ENOTFOUND"
    Then retry-round-on-network-error-codes: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "getaddrinfo ENOTFOUND"
    And retry-round-on-network-error-codes: the round fails as "executor/provider_unavailable"
    And retry-round-on-network-error-codes: the stream log has 2 round retry events
    When retry-round-on-network-error-codes: a round runs where "every run ends with the error API Error: fetch failed"
    Then retry-round-on-network-error-codes: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "API Error: fetch failed"
    And retry-round-on-network-error-codes: the round fails as "executor/provider_unavailable"
    And retry-round-on-network-error-codes: the stream log has 2 round retry events
    When retry-round-on-network-error-codes: a round runs where "every run ends with an errors list holding getaddrinfo eai_again"
    Then retry-round-on-network-error-codes: the stream log has 1 round failed event with reason "provider_unavailable" and a detail containing "eai_again"
    And retry-round-on-network-error-codes: the round fails as "executor/provider_unavailable"
    And retry-round-on-network-error-codes: the stream log has 2 round retry events

  Scenario: A round whose error result mentions one of these words only as part of another word or of ordinary task text, such as `EPIPEWRAP` or `my unit test for fetch failed assertions`, is not retried
    When retry-round-on-network-error-codes: a round runs where "every run ends with the error EPIPEWRAP"
    Then retry-round-on-network-error-codes: the stream log has 1 round failed event with reason "failed"
    And retry-round-on-network-error-codes: the fake binary was started 1 time
    And retry-round-on-network-error-codes: the stream log has 0 round retry events
    When retry-round-on-network-error-codes: a round runs where "every run ends with the error my unit test for fetch failed assertions"
    Then retry-round-on-network-error-codes: the round fails as "executor/failed"
    And retry-round-on-network-error-codes: the fake binary was started 1 time
    And retry-round-on-network-error-codes: the stream log has 0 round retry events
