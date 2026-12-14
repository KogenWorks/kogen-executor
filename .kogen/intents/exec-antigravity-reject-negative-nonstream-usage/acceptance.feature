Feature: Reject negative non-stream Antigravity usage

  Scenario: Reject negative input
    Given exec-antigravity-reject-negative-nonstream-usage: agy exits successfully with this JSON stdout:
      """
      {"usage":{"input":-1,"cached":0,"output":5}}
      """
    When exec-antigravity-reject-negative-nonstream-usage: a schema-free Antigravity round runs
    Then exec-antigravity-reject-negative-nonstream-usage: the round returns this outcome:
      """
      {"error":{"class":"executor","reason":"protocol","detail":"negative agy usage"}}
      """

  Scenario: Reject negative cached usage
    Given exec-antigravity-reject-negative-nonstream-usage: agy exits successfully with this JSON stdout:
      """
      {"usage":{"input":1,"cached":-1,"output":5}}
      """
    When exec-antigravity-reject-negative-nonstream-usage: a schema-free Antigravity round runs
    Then exec-antigravity-reject-negative-nonstream-usage: the round returns this outcome:
      """
      {"error":{"class":"executor","reason":"protocol","detail":"negative agy usage"}}
      """

  Scenario: Reject negative output
    Given exec-antigravity-reject-negative-nonstream-usage: agy exits successfully with this JSON stdout:
      """
      {"usage":{"input":1,"cached":0,"output":-1}}
      """
    When exec-antigravity-reject-negative-nonstream-usage: a schema-free Antigravity round runs
    Then exec-antigravity-reject-negative-nonstream-usage: the round returns this outcome:
      """
      {"error":{"class":"executor","reason":"protocol","detail":"negative agy usage"}}
      """

  Scenario: Reject negative usage in an incomplete object
    Given exec-antigravity-reject-negative-nonstream-usage: agy exits successfully with this JSON stdout:
      """
      {"usage":{"input":null,"output":-1}}
      """
    When exec-antigravity-reject-negative-nonstream-usage: a schema-free Antigravity round runs
    Then exec-antigravity-reject-negative-nonstream-usage: the round returns this outcome:
      """
      {"error":{"class":"executor","reason":"protocol","detail":"negative agy usage"}}
      """

  Scenario: Preserve complete non-negative usage
    Given exec-antigravity-reject-negative-nonstream-usage: agy exits successfully with this JSON stdout:
      """
      {"usage":{"input":1,"cached":0,"output":5}}
      """
    When exec-antigravity-reject-negative-nonstream-usage: a schema-free Antigravity round runs
    Then exec-antigravity-reject-negative-nonstream-usage: the round returns this outcome:
      """
      {"usage":{"input":1,"cached":0,"output":5,"state":"complete","source":"harness"}}
      """
