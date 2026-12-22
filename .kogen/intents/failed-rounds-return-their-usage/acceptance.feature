Feature: A failed claude-code round returns the usage it reported together with its error
  This feature runs Round of the claude-code executor against the stand-in agent program of the
  package's own tests. A configuration changes that program's result line; its default is a
  success result.

  Scenario: An error result returns its usage and delivers nothing else
    When failed-rounds-return-their-usage: a round runs against the stand-in agent program with this configuration:
      """json
      {"result":{"subtype":"success","is_error":true,"terminal_reason":"api_error","total_cost_usd":0.25,
        "usage":{"input_tokens":10,"cache_read_input_tokens":20,"cache_creation_input_tokens":5,"output_tokens":7}}}
      """
    Then failed-rounds-return-their-usage: the round returns the error "executor/failed"
    And failed-rounds-return-their-usage: the returned ending, claim, structured submission, blocker and handle are empty
    And failed-rounds-return-their-usage: the returned usage is:
      """json
      {"input":35,"cached":20,"cache_write":5,"output":7,"reasoning":null,"cost_usd":0.25,"state":"complete","source":"harness","model":"claude-sonnet-5-5"}
      """
    And failed-rounds-return-their-usage: the returned usage has the same values as the usage of the executor_round_failed event

  Scenario: A usage-limit failure returns the same usage
    When failed-rounds-return-their-usage: a round runs against the stand-in agent program with this configuration:
      """json
      {"assistant_error":"rate_limit",
       "result":{"subtype":"success","is_error":true,"terminal_reason":"api_error","total_cost_usd":0.25,
        "usage":{"input_tokens":10,"cache_read_input_tokens":20,"cache_creation_input_tokens":5,"output_tokens":7}}}
      """
    Then failed-rounds-return-their-usage: the round returns the error "executor/usage_limit"
    And failed-rounds-return-their-usage: the returned usage is:
      """json
      {"input":35,"cached":20,"cache_write":5,"output":7,"reasoning":null,"cost_usd":0.25,"state":"complete","source":"harness","model":"claude-sonnet-5-5"}
      """

  Scenario: Counts that the result did not report stay unreported in the returned usage
    When failed-rounds-return-their-usage: a round runs against the stand-in agent program with this configuration:
      """json
      {"result":{"subtype":"success","is_error":true,"terminal_reason":"api_error","total_cost_usd":null,"usage":{"output_tokens":7}}}
      """
    Then failed-rounds-return-their-usage: the round returns the error "executor/failed"
    And failed-rounds-return-their-usage: the returned usage is:
      """json
      {"input":null,"cached":null,"cache_write":null,"output":7,"reasoning":null,"cost_usd":null,"state":"partial","source":"harness","model":"claude-sonnet-5-5"}
      """
    And failed-rounds-return-their-usage: the returned usage has the same values as the usage of the executor_round_failed event

  Scenario: A failed second round returns the cost of that round only
    When failed-rounds-return-their-usage: the second round of a session runs against the stand-in agent program with this configuration:
      """json
      {"total_costs":[0.1,0.25],
       "usage_raw":{"input_tokens":10,"cache_read_input_tokens":20,"cache_creation_input_tokens":5,"output_tokens":7},
       "result_on":[2],"result":{"subtype":"success","is_error":true,"terminal_reason":"api_error"}}
      """
    Then failed-rounds-return-their-usage: the round returns the error "executor/failed"
    And failed-rounds-return-their-usage: the returned usage is:
      """json
      {"input":35,"cached":20,"cache_write":5,"output":7,"reasoning":null,"cost_usd":0.15,"state":"complete","source":"harness","model":"claude-sonnet-5-5"}
      """
    And failed-rounds-return-their-usage: the returned usage has the same values as the usage of the executor_round_failed event

  Scenario: A round that was run again returns the usage of its last run only
    When failed-rounds-return-their-usage: a round runs against the stand-in agent program with this configuration:
      """json
      {"assistant_error":"overloaded","total_costs":[0.1,0.2,0.25],
       "result":{"subtype":"success","is_error":true,"terminal_reason":"api_error",
        "usage":{"input_tokens":10,"cache_read_input_tokens":20,"cache_creation_input_tokens":5,"output_tokens":7}}}
      """
    Then failed-rounds-return-their-usage: the round returns the error "executor/provider_unavailable"
    And failed-rounds-return-their-usage: the agent program ran 3 times
    And failed-rounds-return-their-usage: the returned usage is:
      """json
      {"input":35,"cached":20,"cache_write":5,"output":7,"reasoning":null,"cost_usd":0.25,"state":"complete","source":"harness","model":"claude-sonnet-5-5"}
      """
    And failed-rounds-return-their-usage: the returned usage has the same values as the usage of the executor_round_failed event

  Scenario: An error result that reports no usage still returns an empty result
    When failed-rounds-return-their-usage: a round runs against the stand-in agent program with this configuration:
      """json
      {"result":{"subtype":"success","is_error":true,"terminal_reason":"api_error","total_cost_usd":null,"usage":null}}
      """
    Then failed-rounds-return-their-usage: the round returns the error "executor/failed"
    And failed-rounds-return-their-usage: the executor_round_failed event has no usage and the returned result is empty

  Scenario: A stream that ends without a result line still returns an empty result
    When failed-rounds-return-their-usage: a round runs against the stand-in agent program with this configuration:
      """json
      {"no_result":true}
      """
    Then failed-rounds-return-their-usage: the round returns the error "executor/protocol"
    And failed-rounds-return-their-usage: the executor_round_failed event has no usage and the returned result is empty

  Scenario: The executor contract documents the returned usage
    Then failed-rounds-return-their-usage: the section "Round usage" of the executor contract says "a failed round returns the usage it reported together with its error"
