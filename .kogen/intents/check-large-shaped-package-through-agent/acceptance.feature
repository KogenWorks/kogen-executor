Feature: Large shaped packages through the Antigravity executor
  This feature ensures that stream-json prompts up to Kogen's 524288-byte review
  ceiling complete through the Antigravity executor, oversized prompts fail
  before invoking agy with role, session and byte counts, prompts under the old
  131072-byte cap behave as before, and the limit's reason is documented next to
  its definition.

  Scenario: Large shaped package checks complete through the antigravity executor
    Given check-large-shaped-package-through-agent: a fake agy binary that records stdin and returns structured results
    When check-large-shaped-package-through-agent: read-only shape decision and literal checks run over a 200000-byte package and a 524288-byte package
    Then check-large-shaped-package-through-agent: every check completes with its structured result and delivers the full prompt over stdin

  Scenario: Prompt above the supported maximum fails with role, session and byte counts before model work
    Given check-large-shaped-package-through-agent: a fake agy binary that fails if invoked
    When check-large-shaped-package-through-agent: a read-only shape check runs with a prompt one byte above FirstPromptLimit
    Then check-large-shaped-package-through-agent: the check fails with an executor protocol error naming the role, session, prompt size and maximum without invoking agy or returning a partial result

  Scenario: Package under the old cap behaves as before
    Given check-large-shaped-package-through-agent: a fake agy binary that records stdin and returns structured results
    When check-large-shaped-package-through-agent: a read-only shape check runs with a 4096-byte package under the old 131072-byte cap
    Then check-large-shaped-package-through-agent: the check completes with its structured result and preserves read-only plan framing

  Scenario: Limit reason is documented next to its definition and TestPromptLimit passes
    Given check-large-shaped-package-through-agent: the antigravity package source is present
    When check-large-shaped-package-through-agent: the promptLimit definition is inspected and TestPromptLimit is run
    Then check-large-shaped-package-through-agent: promptLimit has a comment explaining what it protects and TestPromptLimit passes
