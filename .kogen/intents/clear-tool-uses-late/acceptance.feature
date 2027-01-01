Feature: clear_tool_uses prunes stale tool results in build sessions

  Scenario: Build session clears stale tool results and keeps recent ones
    Given clear-tool-uses-late: a build session conversation with 5 paired tool uses and tool results
    When clear-tool-uses-late: clear_tool_uses prunes the conversation keeping the most recent 2 tool results
    Then clear-tool-uses-late: the 3 oldest tool results are cleared to the cleared placeholder
    And clear-tool-uses-late: the 2 most recent tool results retain their original content
    And clear-tool-uses-late: every tool_use block and tool_result block remains paired with its original tool_use_id
    And clear-tool-uses-late: the original input conversation is not mutated

  Scenario: Build session within keep count leaves all tool results intact
    Given clear-tool-uses-late: a build session conversation with 2 paired tool uses and tool results
    When clear-tool-uses-late: clear_tool_uses prunes the conversation keeping the most recent 2 tool results
    Then clear-tool-uses-late: all 2 tool results retain their original content
    And clear-tool-uses-late: every tool_use block and tool_result block remains paired with its original tool_use_id

  Scenario: Non-build session preserves all tool results unchanged
    Given clear-tool-uses-late: a non-build session conversation with 5 paired tool uses and tool results
    When clear-tool-uses-late: clear_tool_uses runs for role "shape" and role "review" keeping the most recent 2 tool results
    Then clear-tool-uses-late: all 5 tool results retain their original content for both roles

  Scenario: Mixed message blocks preserve non-tool content and plain items
    Given clear-tool-uses-late: a build session conversation with text blocks, tool_use blocks, tool_result blocks, and a plain non-anthropic item
    When clear-tool-uses-late: clear_tool_uses prunes the conversation keeping the most recent 1 tool result
    Then clear-tool-uses-late: the plain item and text blocks remain unchanged while only the oldest tool_result content is cleared
