Feature: Require an object from a non-streaming Antigravity round

  Scenario: Reject non-object JSON output
    Given exec-antigravity-nonstream-json-object: agy exits successfully for these independent schema-free rounds
      | role   | stdout  |
      | review | null    |
      | build  | [1,2]   |
      | review | "text"  |
      | review | 42      |
      | review | true    |
    When exec-antigravity-nonstream-json-object: the Antigravity rounds run
    Then exec-antigravity-nonstream-json-object: every round returns executor reason "protocol"

  Scenario: Accept an empty object
    Given exec-antigravity-nonstream-json-object: agy exits successfully for this schema-free build round with stdout:
      """
      {}
      """
    When exec-antigravity-nonstream-json-object: the Antigravity rounds run
    Then exec-antigravity-nonstream-json-object: the round succeeds with this ending and usage:
      """
      {"ending":"finish","usage":{"input":null,"cached":null,"output":null,"state":"unknown","source":"none"}}
      """

  Scenario: Preserve the ending and usage from an object
    Given exec-antigravity-nonstream-json-object: agy exits successfully for this schema-free review round with stdout:
      """
       {"ending":"no_call","usage":{"input":1,"cached":2,"output":3}}
      """
    When exec-antigravity-nonstream-json-object: the Antigravity rounds run
    Then exec-antigravity-nonstream-json-object: the round succeeds with this ending and usage:
      """
      {"ending":"no_call","usage":{"input":1,"cached":2,"output":3,"state":"complete","source":"harness"}}
      """
