Feature: Unknown startup events of the agent program do not end a claude-code round
  This feature runs rounds of the claude-code executor against the scripted agent program of the
  executor's tests. In a stream, "init" is that program's valid system init event and "result" its
  success result.

  Scenario: An unknown system event before init is ignored and counted
    When unknown-startup-events-are-ignored: a claude-code round runs with this agent stream:
      """json
      [{"type":"system","subtype":"dev_intent"},
       "init", {"type":"assistant","message":{"content":[{"type":"text","text":"working"}]}}, "result"]
      """
    Then unknown-startup-events-are-ignored: the round succeeds
    And unknown-startup-events-are-ignored: its terminal event has exactly these ignored_events:
      """json
      {"system/dev_intent":1}
      """

  Scenario: Two different unknown system subtypes before init are counted under their own keys
    When unknown-startup-events-are-ignored: a claude-code round runs with this agent stream:
      """json
      [{"type":"system","subtype":"dev_intent"}, {"type":"system","subtype":"other_notice"},
       "init", {"type":"assistant","message":{"content":[{"type":"text","text":"working"}]}}, "result"]
      """
    Then unknown-startup-events-are-ignored: the round succeeds
    And unknown-startup-events-are-ignored: its terminal event has exactly these ignored_events:
      """json
      {"system/dev_intent":1,"system/other_notice":1}
      """

  Scenario: The known startup events before init are still accepted and not counted
    When unknown-startup-events-are-ignored: a claude-code round runs with this agent stream:
      """json
      [{"type":"system","subtype":"hook_started"}, {"type":"system","subtype":"hook_response"},
       {"type":"system","subtype":"plugin_install"}, {"type":"system","subtype":"dev_intent"},
       "init", {"type":"assistant","message":{"content":[{"type":"text","text":"working"}]}}, "result"]
      """
    Then unknown-startup-events-are-ignored: the round succeeds
    And unknown-startup-events-are-ignored: its terminal event has exactly these ignored_events:
      """json
      {"system/dev_intent":1}
      """

  Scenario: An assistant event as the first event still fails the round
    When unknown-startup-events-are-ignored: a claude-code round runs with this agent stream:
      """json
      [{"type":"assistant","message":{"content":[{"type":"text","text":"working"}]}}, "init", "result"]
      """
    Then unknown-startup-events-are-ignored: the round fails with reason "protocol" and the detail:
      """
      the first event was "assistant/", not system/init
      """

  Scenario: An assistant event after an ignored event and before init fails the round
    When unknown-startup-events-are-ignored: a claude-code round runs with this agent stream:
      """json
      [{"type":"system","subtype":"dev_intent"},
       {"type":"assistant","message":{"content":[{"type":"text","text":"working"}]}}, "init", "result"]
      """
    Then unknown-startup-events-are-ignored: the round fails with reason "protocol" and the detail:
      """
      the first event was "assistant/", not system/init
      """

  Scenario: A stream that ends after an unknown system event without init does not succeed
    When unknown-startup-events-are-ignored: a claude-code round runs with this agent stream:
      """json
      [{"type":"system","subtype":"dev_intent"}]
      """
    Then unknown-startup-events-are-ignored: the round does not succeed
    And unknown-startup-events-are-ignored: its terminal event has exactly these ignored_events:
      """json
      {"system/dev_intent":1}
      """
