Feature: Token transport timing guards tolerate a loaded host

  # model: none — two independent wall-clock bounds in one test, no shared state or ordering to model
  # behaviour must not change: "Keep every behaviour check (error classification, token non-disclosure, child start/stop)."
  # A loaded host is reproduced by delaying the stand-in child or the round by a fixed time, in a scratch copy of the package.
  # The "go test ./... passes" part of line 3 is run by the configured go-test check.

  Scenario: 1. A child that starts late does not cause a false failure
    Given the token transport child takes 4 seconds to start
    When the token transport check for a child that never reads is run
    Then the check passes

  Scenario: 2. A round that outlasts 30 seconds is still reported
    Given the token transport round returns 31 seconds late
    When the token transport check for a child that never reads is run
    Then the check fails reporting "30s"

  Scenario: 3. A child that never starts fails and names what was waited for
    Given the token transport child takes 3600 seconds to start
    When the token transport check for a child that never reads is run
    Then the check fails reporting "/started"
    And the check fails reporting "child did not start"
