Feature: Refused organization ends the round without retry and max-turns reports the updated claim
  This feature runs Round of the claude-code executor against the stand-in agent program of the
  package's own tests (newHarness and fakeConfig) without sign-in or network.

  Scenario: Refused organization fails with auth_refused for shape, build and review
    When refused-organization-ends-the-round: rounds run for roles "shape", "build" and "review" with assistant error "oauth_org_not_allowed" and error result:
      """json
      {"terminal_reason":"api_error","result":"made-up answer"}
      """
    Then refused-organization-ends-the-round: every round fails as "executor/auth_refused"
    And refused-organization-ends-the-round: the detail of every error and executor_round_failed event is:
      """
      The organization disabled Claude subscription access for Claude Code (oauth_org_not_allowed). Ask the organization administrator to review access.
      """

  Scenario: Refused organization with status 503 is not retried
    When refused-organization-ends-the-round: a round runs with assistant error "oauth_org_not_allowed" and error result:
      """json
      {"terminal_reason":"api_error","api_error_status":503,"result":"made-up answer"}
      """
    Then refused-organization-ends-the-round: the round fails as "executor/auth_refused"
    And refused-organization-ends-the-round: the detail of every error and executor_round_failed event is:
      """
      The organization disabled Claude subscription access for Claude Code (oauth_org_not_allowed). Ask the organization administrator to review access.
      """
    And refused-organization-ends-the-round: every round started the agent program 1 time and emitted 0 executor_round_retry events

  Scenario: Refused organization takes precedence over other error-result classifications
    When refused-organization-ends-the-round: rounds run with these inputs:
      """json
      [
        {"role":"build","assistant_error":"oauth_org_not_allowed","result":{"is_error":true,"subtype":"success","terminal_reason":"api_error","result":"Attention Required! | Cloudflare"}},
        {"role":"build","assistant_error":"oauth_org_not_allowed","token":"sk-ant-oat01-SYNTHETIC-ORG-TOKEN","auth":"{\"loggedIn\":true,\"authMethod\":\"oauth_token\",\"apiProvider\":\"firstParty\"}","result":{"is_error":true,"subtype":"success","terminal_reason":"api_error","result":"Failed to authenticate. API Error: 401"}},
        {"role":"build","assistant_error":"oauth_org_not_allowed","result":{"is_error":true,"subtype":"success","terminal_reason":"api_error","result":"quota exceeded"}},
        {"role":"build","assistant_error":"oauth_org_not_allowed","result":{"is_error":true,"subtype":"success","terminal_reason":"blocking_limit","result":"Prompt is too long"}}
      ]
      """
    Then refused-organization-ends-the-round: every round fails as "executor/auth_refused"
    And refused-organization-ends-the-round: the detail of every error and executor_round_failed event is:
      """
      The organization disabled Claude subscription access for Claude Code (oauth_org_not_allowed). Ask the organization administrator to review access.
      """
    And refused-organization-ends-the-round: every round started the agent program 1 time and emitted 0 executor_round_retry events

  Scenario: A successful result after oauth_org_not_allowed stays a success
    When refused-organization-ends-the-round: a round runs with assistant error "oauth_org_not_allowed" and a success result
    Then refused-organization-ends-the-round: the round succeeds with ending "finish"

  Scenario: A turn-limit result ends with no_call and the new claim
    When refused-organization-ends-the-round: a round ends with subtype "error_max_turns"
    Then refused-organization-ends-the-round: the round succeeds with ending "no_call"
    And refused-organization-ends-the-round: the claim is:
      """
      Claude Code reported a turn limit for this round.
      """

  Scenario: An error result with status 503 and no oauth_org_not_allowed stays provider_unavailable
    When refused-organization-ends-the-round: a round runs without an assistant error and with error result:
      """json
      {"terminal_reason":"api_error","api_error_status":503,"result":"made-up answer"}
      """
    Then refused-organization-ends-the-round: the round fails as "executor/provider_unavailable"
