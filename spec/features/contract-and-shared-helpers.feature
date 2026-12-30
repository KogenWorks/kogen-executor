Feature: Executor v2 contract and shared helpers

  Scenario: Descriptor validates contract version, roles, Build fallback, and RoundLimit
    Given descriptors for v2 multi-role, v2 Build-only aggregate, and wrong contract version
    When ValidateRole, For, IsRole, and RoundLimit are evaluated
    Then v2 roles validate and Build falls back to aggregate capabilities while non-Build roles do not
    And wrong contract versions and unserved roles fail with executor/unavailable
    And IsRole accepts only shape, build, and review and RoundLimit returns candidate/executor_round_limit

  Scenario: Claude Code and Antigravity descriptors declare v2 role capabilities without round caps
    Given fresh Claude Code and Antigravity executors
    When Describe runs on both executors
    Then both declare contract v2 and serve shape, build, and review with MaxRounds 0 and Resume none
    And both set Blocker true only on build and Structured true on shape and review
    And Claude Code declares pretool_hook_write_edit prevention and non-empty role limitations

  Scenario: Core JSON helpers preserve numbers for Display and escape strings accurately
    Given JSON inputs with large integers, decimals, trailing tokens, HTML characters, nil slices, and special strings
    When core.DecodeJSON, core.Display, core.EncodeJSON, core.NonNil, and core.InspectString run
    Then DecodeJSON rejects trailing JSON and Display preserves exact integer and decimal text and renders nil as empty
    And EncodeJSON omits HTML escaping and trailing newline and NonNil turns nil slices into empty slices
    And InspectString escapes quotes, interpolation markers, control bytes, and confusable codepoints

  Scenario: Thinking Strip removes stale thinking blocks without mutating input
    Given provider items containing thinking, redacted_thinking, text blocks, and thinking-only messages
    When thinking.Strip processes the items
    Then thinking and redacted_thinking blocks are removed while text blocks remain
    And thinking-only messages drop anthropic_message
    And the original input items are not mutated

  Scenario: Agent response budget and origin hint classify Build/Review failures accurately
    Given a provider client with ApplyBuildReview and unavailable errors for budget, idle, transport, and other budgets
    When BudgetEvent, ClassifyResponseFailure, and WithOriginHint run
    Then BudgetEvent reports 10 minutes after ApplyBuildReview and 30 minutes by default
    And ClassifyResponseFailure distinguishes response_budget_expired, stream_idle_expired, and transport_failure with observations while ignoring other budgets
    And WithOriginHint leaves cross-origin key refusals unchanged with empty OriginRelogin

  Scenario: Agent shared prompts, template rendering, and generic tool definitions work consistently
    Given the TestingRules prompt name, a template with known and unknown placeholders, and generic tool names
    When agent.Prompt, agent.Names, agent.Render, and agent.Defs run
    Then Prompt returns non-empty testing rules matching Names
    And Render replaces known placeholders and keeps unknown placeholders intact
    And Defs returns definitions for every requested generic tool

  Scenario: Secret redactor masks credentials, auth flags, headers, tokens, and assignments while preserving exemptions
    Given a command string containing 8-byte and 7-byte env secrets, PEM keys, URL credentials, Basic and Proxy auth flags, sensitive headers, API tokens, dotted assignments, and exempt names
    When claudecode.RedactSecrets runs
    Then every secret value, key, credential, auth password, sensitive header, token, and secret assignment is masked
    And short env values, exempt suffixes, and numeric TOKENS counts remain unmasked
