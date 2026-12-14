Feature: Keep Antigravity session state on a failed process exit

  Scenario: A first failed exit cannot create a checkpoint
    Given exec-agy-failed-exit-state: fake agy prints this event and exits with status 1:
      """
      {"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-failed-exit","structured_output":{"questions":["Which?"]},"usage":{"input_tokens":30,"output_tokens":11,"cache_read_tokens":5,"thinking_tokens":1}}}
      """
    When exec-agy-failed-exit-state: the streamed Shape round runs
    Then exec-agy-failed-exit-state: the round fails without accepting a submission
    And exec-agy-failed-exit-state: the conversation is ""
    And exec-agy-failed-exit-state: the totals are:
      """
      {"input_tokens":null,"output_tokens":null,"cache_read_tokens":null,"thinking_tokens":null}
      """
    And exec-agy-failed-exit-state: QuestionCheckpoint fails without checkpoint data
    And exec-agy-failed-exit-state: the failure reports this usage:
      """
      {"input":30,"output":11,"cached":5,"reasoning":1,"cache_write":null,"state":"complete","source":"harness"}
      """
    And exec-agy-failed-exit-state: exactly one executor_round_failed event carries the reported usage

  Scenario: A later failed exit preserves the last successful baseline
    Given exec-agy-failed-exit-state: the session has a successful round with this event:
      """
      {"event":"result","result":{"status":"SUCCESS","conversation_id":"saved-id","structured_output":{"questions":["Which?"]},"usage":{"input_tokens":30,"output_tokens":11,"cache_read_tokens":5,"thinking_tokens":1}}}
      """
    And exec-agy-failed-exit-state: fake agy prints this event and exits with status 1:
      """
      {"event":"result","result":{"status":"SUCCESS","conversation_id":"saved-id","structured_output":{"files":[]},"usage":{"input_tokens":32,"output_tokens":15,"cache_read_tokens":6,"thinking_tokens":4}}}
      """
    When exec-agy-failed-exit-state: the streamed Shape round runs
    Then exec-agy-failed-exit-state: the round fails without accepting a submission
    And exec-agy-failed-exit-state: the conversation is "saved-id"
    And exec-agy-failed-exit-state: the totals are:
      """
      {"input_tokens":30,"output_tokens":11,"cache_read_tokens":5,"thinking_tokens":1}
      """
    And exec-agy-failed-exit-state: the failure reports this usage:
      """
      {"input":2,"output":4,"cached":1,"reasoning":3,"cache_write":null,"state":"complete","source":"harness"}
      """
    And exec-agy-failed-exit-state: exactly one executor_round_failed event carries the reported usage
