Feature: Validate Antigravity Shape question conversation IDs
  Scenario: Reject malformed IDs at both checkpoint boundaries and preserve valid IDs
    When exec-antigravity-question-reject-control-chars: a bound Shape session and a bound saved checkpoint supply these JSON conversation IDs:
      """
      ["abc\u000bdef", "abc\fdef", "abc\u0007def", "abc\u007fdef", "abc\u2003def", "abc\u0081def", "abc def", "abc\tdef", "abc\rdef", "abc\ndef", "abc\u0000def", "", "-saved-id", "saved-id", "caf\u00e9-id"]
      """
    Then exec-antigravity-question-reject-control-chars: saving and resuming respectively produce these results in input order:
      """
      [["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["protocol", "protocol"], ["saved-id", "saved-id"], ["caf\u00e9-id", "caf\u00e9-id"]]
      """
