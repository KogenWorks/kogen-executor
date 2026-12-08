Feature: A stalled runtime download is retried like any other transport failure
  This feature installs the pinned Claude Code runtime through the adapter from a scripted
  loopback server and observes the binary requests the server sees, the stderr retry lines and
  the installation result.

  Scenario: A single stall is retried
    When download-stall-retried: I install the runtime through the adapter against a server that "stalls mid-body on the first binary request and serves the full body on the second"
    Then download-stall-retried: the server saw exactly 2 binary requests
    And download-stall-retried: stderr has exactly 1 "retry after pause" line
    And download-stall-retried: the install succeeds

  Scenario: A persistent stall fails as unavailable
    When download-stall-retried: I install the runtime through the adapter against a server that "stalls mid-body on every binary request"
    Then download-stall-retried: the server saw exactly 3 binary requests
    And download-stall-retried: stderr has exactly 2 "retry after pause" lines
    And download-stall-retried: the install fails
    And download-stall-retried: the error contains "executor/unavailable"
    And download-stall-retried: the error contains "connection stalled"
    And download-stall-retried: the error names the binary URL
    And download-stall-retried: the error contains "3 attempts"

  Scenario: A corrupted body is not retried
    When download-stall-retried: I install the runtime through the adapter against a server that "sends the full body with one flipped byte"
    Then download-stall-retried: the server saw exactly 1 binary request
    And download-stall-retried: stderr has exactly 0 "retry after pause" lines
    And download-stall-retried: the install fails
    And download-stall-retried: the error contains "does not match its pinned SHA-256"

  Scenario: Cancellation during the pause stops the install
    When download-stall-retried: I install the runtime through the adapter against a server that "stalls mid-body on the first binary request while the caller's context expires during the pause"
    Then download-stall-retried: the server saw exactly 1 binary request
    And download-stall-retried: the install fails
    And download-stall-retried: the error is a context cancellation or deadline failure
    And download-stall-retried: the error does not contain "connection stalled"
    And download-stall-retried: the install returned before the retry pause ended
