Feature: Antigravity adapter

  Scenario: Stream-JSON rounds send stdin prompt, verify init mode, compute usage deltas, and continue conversations
    Given a fake agy executable scripted for two stream-JSON Review rounds
    When Start and two rounds run with a JSON schema
    Then round 1 passes stream-json flags, --json-schema, and AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 and returns Structured output
    And round 2 passes --conversation with the round 1 ID and reports only the usage deltas
    And a non-always-proceed init permission_mode fails with executor/protocol

  Scenario: Lean Antigravity sessions write the 5-tool agent file and pass deny settings for protected paths
    Given a fake agy executable and a temporary home directory
    When Start and Round run with Brief.Lean true for Build and Review with protected paths
    Then Start creates kogen-build.md and kogen-review.md under .gemini/config/agents with the 5 fixed tools
    And Round passes --agent, --disable-slash-commands, and --settings denying write_file and edit_file on every protected path

  Scenario: Shape question checkpoint binds task metadata and ResumeQuestion verifies version and live conversation
    Given a fake agy executable supporting Shape rounds and conversations list
    When a Shape round produces a QuestionCheckpoint and ResumeQuestion restores it on matching and mismatched inputs
    Then a matching task, version, and conversation ID resumes and reports only new usage deltas on the next round
    And a mismatched task fails with executor/protocol and a missing version or conversation fails with executor/unavailable

  Scenario: Non-stream JSON mode parses valid objects and no_call while refusing malformed or negative usage output
    Given a fake agy executable without a JSON schema
    When Round runs against valid object, no_call, invalid JSON, array JSON, and negative usage outputs
    Then Round passes non-stream JSON flags with --disable-slash-commands and valid object and no_call return EndFinish and EndNoCall
    And invalid JSON, non-object JSON, and negative usage fail with executor/protocol

  Scenario: Cancellation, deadline, missing binary, and nonzero exits classify accurately
    Given a fake agy executable for slow, failing, and missing-binary cases
    When Round runs under cancelled context, expired deadline, missing agy on PATH, and nonzero exit with secret stderr
    Then cancellation returns executor/interrupted, deadline returns executor/deadline, and missing agy returns executor/unavailable
    And nonzero exit returns executor/failed with redacted stderr cause

  Scenario: Malformed conversation IDs, changed IDs, and oversized prompts fail with executor/protocol
    Given a fake agy executable for stream-JSON protocol validation
    When Round receives a dash-prefixed conversation ID, a whitespace ID, a changed ID on round 2, or an oversized prompt
    Then every one of those protocol violations fails with executor/protocol
