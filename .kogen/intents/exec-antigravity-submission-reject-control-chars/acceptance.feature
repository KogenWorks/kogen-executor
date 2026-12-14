Feature: Reject malformed Antigravity submission conversation IDs

  Scenario: Reject whitespace or control characters without saving the ID
    When exec-antigravity-submission-reject-control-chars: structured submissions return these JSON conversation IDs:
      """
      [
        {"id":"conv\u001b[31m"},
        {"id":"conv\u000bid"},
        {"id":"conv\u000cid"},
        {"id":"conv\u007fid"},
        {"id":"conv\u00a01"},
        {"id":"conv\u0080id"},
        {"id":"conv\u2003id"},
        {"prior":"conv-id","id":"conv\u001b[31m"},
        {"prior":"conv-id","id":"conv\u00a01"}
      ]
      """
    Then exec-antigravity-submission-reject-control-chars: submission reports these outcomes in order:
      """
      [
        {"reason":"protocol","detail":"agy conversation id missing or changed","conversation":"","structured":null},
        {"reason":"protocol","detail":"agy conversation id missing or changed","conversation":"","structured":null},
        {"reason":"protocol","detail":"agy conversation id missing or changed","conversation":"","structured":null},
        {"reason":"protocol","detail":"agy conversation id missing or changed","conversation":"","structured":null},
        {"reason":"protocol","detail":"agy conversation id missing or changed","conversation":"","structured":null},
        {"reason":"protocol","detail":"agy conversation id missing or changed","conversation":"","structured":null},
        {"reason":"protocol","detail":"agy conversation id missing or changed","conversation":"","structured":null},
        {"reason":"protocol","detail":"agy conversation id missing or changed","conversation":"conv-id","structured":null},
        {"reason":"protocol","detail":"agy conversation id missing or changed","conversation":"conv-id","structured":null}
      ]
      """

  Scenario: Keep accepting a valid new or matching ID
    When exec-antigravity-submission-reject-control-chars: structured submissions return these JSON conversation IDs:
      """
      [
        {"id":"café-42"},
        {"prior":"café-42","id":"café-42"}
      ]
      """
    Then exec-antigravity-submission-reject-control-chars: submission reports these outcomes in order:
      """
      [
        {"reason":null,"detail":null,"conversation":"café-42","structured":{"verdict":"approve"}},
        {"reason":null,"detail":null,"conversation":"café-42","structured":{"verdict":"approve"}}
      ]
      """
