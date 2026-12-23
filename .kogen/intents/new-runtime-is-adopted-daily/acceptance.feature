Feature: Check for a new Claude Code once a day when a session starts
  This feature starts sessions in temporary homes. The origin is on 127.0.0.1 and every runtime is
  a script, so no scenario signs in or reaches another network. Each home has 2.1.318, the compiled
  version, installed.

  Scenario: A new version that passes runs in the same session
    Given new-runtime-is-adopted-daily: an origin that names "2.1.319" and serves a runtime that passes the hook test
    And new-runtime-is-adopted-daily: there is no harness.json
    When new-runtime-is-adopted-daily: two sessions start one after the other with DailyUpdate
    Then new-runtime-is-adopted-daily: the first session runs "2.1.319"
    And new-runtime-is-adopted-daily: Stderr of the first one is the line "kogen: Claude Code 2.1.319 passed Kogen's hook self-test; now active (was 2.1.318)"
    And new-runtime-is-adopted-daily: the second session runs "2.1.319"
    And new-runtime-is-adopted-daily: the second one sent no request and wrote nothing to Stderr

  Scenario: A new version that fails the hook test does not run
    Given new-runtime-is-adopted-daily: an origin that names "2.1.319" and serves a runtime that ignores the refusal
    And new-runtime-is-adopted-daily: there is no harness.json
    When new-runtime-is-adopted-daily: a session starts with DailyUpdate
    Then new-runtime-is-adopted-daily: the session runs "2.1.318"
    And new-runtime-is-adopted-daily: Stderr is the line "kogen: Claude Code 2.1.319 failed Kogen's hook self-test (protected edit was not refused); staying on 2.1.318"

  Scenario: The check runs only when it is due
    Given new-runtime-is-adopted-daily: an origin that names "2.1.318"
    When new-runtime-is-adopted-daily: for each harness.json two sessions start one after the other with DailyUpdate
      | harness.json                       | requests of the first |
      | is missing                         | 1                     |
      | is not JSON                        | 1                     |
      | has no checked_at                  | 1                     |
      | has a checked_at 25 hours old      | 1                     |
      | has a checked_at 23 hours old      | 0                     |
      | has a checked_at 1 hour in advance | 1                     |
    Then new-runtime-is-adopted-daily: each first session sent the requests of its row, all of them GET of "/latest"
    And new-runtime-is-adopted-daily: no second session sent a request
    And new-runtime-is-adopted-daily: each session runs "2.1.318" and wrote nothing to Stderr

  Scenario: A check without a hook test result is silent and does not stop the session
    When new-runtime-is-adopted-daily: for each case a session starts with DailyUpdate
      | case                                                   |
      | the origin refuses connections                         |
      | the runtime does not match the SHA-256 of its manifest |
      | harness.json is a folder and cannot be written         |
      | the new version is recorded as failed                  |
    Then new-runtime-is-adopted-daily: each session runs "2.1.318" and wrote nothing to Stderr
    And new-runtime-is-adopted-daily: last_result begins with "unreachable" when the origin refuses connections
    And new-runtime-is-adopted-daily: in each other case the session asked for "/latest" once

  Scenario: A session does not wait for the lock of another process
    Given new-runtime-is-adopted-daily: an origin that names "2.1.319" and serves a runtime that passes the hook test
    And new-runtime-is-adopted-daily: there is no harness.json
    And new-runtime-is-adopted-daily: install.lock is held until the session has started
    When new-runtime-is-adopted-daily: a session starts with DailyUpdate
    Then new-runtime-is-adopted-daily: the session runs "2.1.318"
    And new-runtime-is-adopted-daily: it sent no request and wrote nothing to Stderr

  Scenario: Only a session with DailyUpdate makes the check
    Given new-runtime-is-adopted-daily: an origin that names "2.1.318"
    And new-runtime-is-adopted-daily: harness.json has a checked_at 25 hours old
    When new-runtime-is-adopted-daily: a session starts without DailyUpdate and then one with it in the same home
    Then new-runtime-is-adopted-daily: the first one sent no request
    And new-runtime-is-adopted-daily: the second one asked for "/latest" once

  Scenario: A caller that cancels during the check ends the start
    Given new-runtime-is-adopted-daily: an origin that does not answer
    And new-runtime-is-adopted-daily: there is no harness.json
    When new-runtime-is-adopted-daily: a session starts with DailyUpdate and its caller cancels during the check
    Then new-runtime-is-adopted-daily: the start ends with the error "executor/interrupted"
    And new-runtime-is-adopted-daily: there is still no harness.json

  Scenario: The executor contract says when the check runs
    When new-runtime-is-adopted-daily: "docs/executor-contract.md" is read
    Then new-runtime-is-adopted-daily: one section names
      | DailyUpdate  |
      | Start        |
      | harness.json |
      | checked_at   |
      | 24 hours     |
      | install.lock |
