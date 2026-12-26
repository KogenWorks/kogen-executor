Feature: Run lean Build and Review sessions
  This feature verifies lean brief handling for Claude Code and Antigravity sessions, preservation of non-lean sessions, and Antigravity tool event reporting for edits, writes and commands.

  Scenario: Claude Code lean session uses lean flags, environment, and attribution settings
    Given run-lean-build-and-review-sessions: a fake Claude Code runtime is ready
    When run-lean-build-and-review-sessions: a lean Claude Code session runs two rounds for role "build"
    Then run-lean-build-and-review-sessions: every Claude Code round passes "--system-prompt" with the role constraints and no "--append-system-prompt"
    And run-lean-build-and-review-sessions: every Claude Code round passes "--tools" "Bash,Read,Edit,Write" and "--disable-slash-commands"
    And run-lean-build-and-review-sessions: the Claude Code child environment sets "CLAUDE_CODE_DISABLE_ATTACHMENTS=1" and "FORCE_PROMPT_CACHING_5M=1" once each
    And run-lean-build-and-review-sessions: the Claude Code settings file sets empty commit and pull request attribution

  Scenario: Non-lean Claude Code and Antigravity sessions stay unchanged
    Given run-lean-build-and-review-sessions: fake Claude Code and Antigravity runtimes are ready
    When run-lean-build-and-review-sessions: non-lean sessions run for Claude Code and Antigravity
    Then run-lean-build-and-review-sessions: the non-lean Claude Code session keeps its stock flags, environment, and settings
    And run-lean-build-and-review-sessions: the non-lean Antigravity session keeps its stock flags, settings, prompt, and writes no agent file

  Scenario: Antigravity lean session uses named agent, lean prompts, and protected path denials
    Given run-lean-build-and-review-sessions: a fake Antigravity runtime is ready
    When run-lean-build-and-review-sessions: lean Antigravity sessions run for roles "build" and "review" with protected path ".kogen/project.yaml"
    Then run-lean-build-and-review-sessions: Antigravity writes and replaces ".gemini/config/agents/kogen-build.md" and ".gemini/config/agents/kogen-review.md" with five tools and the role constraints
    And run-lean-build-and-review-sessions: every lean Antigravity streamed round passes "--disable-slash-commands" and the matching "--agent" flag
    And run-lean-build-and-review-sessions: lean Antigravity sends role constraints once in round 1 and only feedback in round 2
    And run-lean-build-and-review-sessions: lean Antigravity settings deny writes to ".kogen/project.yaml"

  Scenario: Antigravity emits tool events for edit, write, and command calls
    Given run-lean-build-and-review-sessions: a fake Antigravity runtime is ready
    When run-lean-build-and-review-sessions: an Antigravity session streams read, edit, write, and command tool calls
    Then run-lean-build-and-review-sessions: Antigravity emits executor_tool events for "Read", "Edit", "Write", and "Bash"
