Feature: Update the managed Claude Code on demand
  This feature runs claudecode.Update in temporary homes. The origin is on 127.0.0.1 and every
  runtime is a script, so no scenario signs in or reaches another network. Each home has the
  folders of 2.1.318, the compiled version, and of 2.1.300.

  Scenario: A candidate that passes is adopted
    Given runtime-update-runs-on-demand: an origin that names "2.1.319" and serves a candidate that passes
    When runtime-update-runs-on-demand: Update runs and then a session starts
    Then runtime-update-runs-on-demand: it writes the line "kogen: Claude Code 2.1.319 passed Kogen's hook self-test; now active (was 2.1.318)"
    And runtime-update-runs-on-demand: active holds "2.1.319"
    And runtime-update-runs-on-demand: it asked for the latest version, then for the manifest and the executable of "2.1.319"
    And runtime-update-runs-on-demand: the version folders are "2.1.318" and "2.1.319", and those of other versions are unchanged
    And runtime-update-runs-on-demand: harness.json holds the time and the result of the check
    And runtime-update-runs-on-demand: failed is empty
    And runtime-update-runs-on-demand: the session runs "2.1.319" and asked the origin for nothing

  Scenario: A candidate that ignores the refusal is removed and not downloaded again
    Given runtime-update-runs-on-demand: an origin that names "2.1.319" and serves a candidate that ignores the refusal
    When runtime-update-runs-on-demand: Update runs twice
    Then runtime-update-runs-on-demand: it writes the line "kogen: Claude Code 2.1.319 failed Kogen's hook self-test (protected edit was not refused); staying on 2.1.318"
    And runtime-update-runs-on-demand: the only version folder is "2.1.318", and those of other versions are unchanged
    And runtime-update-runs-on-demand: failed holds
      | 2.1.319 | protected edit was not refused |
    And runtime-update-runs-on-demand: active holds "2.1.318"
    And runtime-update-runs-on-demand: the second one only asks for the latest version
    And runtime-update-runs-on-demand: the second one writes the line "kogen: Claude Code 2.1.319 failed Kogen's hook self-test earlier (protected edit was not refused); staying on 2.1.318"

  Scenario: The version in use is the latest
    Given runtime-update-runs-on-demand: an origin that names "2.1.318"
    When runtime-update-runs-on-demand: Update runs
    Then runtime-update-runs-on-demand: it writes the line "kogen: Claude Code 2.1.318 is current (latest is 2.1.318)"
    And runtime-update-runs-on-demand: active holds "2.1.318"
    And runtime-update-runs-on-demand: it only asked for the latest version
    And runtime-update-runs-on-demand: harness.json holds the time and the result of the check

  Scenario: A candidate with a wrong SHA-256 never runs
    Given runtime-update-runs-on-demand: an origin that names "2.1.319" and serves a candidate that does not match the SHA-256 of its manifest
    When runtime-update-runs-on-demand: Update runs
    Then runtime-update-runs-on-demand: it returns the error "claude_code_update_unfinished"
    And runtime-update-runs-on-demand: active holds "2.1.318"
    And runtime-update-runs-on-demand: the executable of "2.1.319" never ran
    And runtime-update-runs-on-demand: the only version folder is "2.1.318", and those of other versions are unchanged
    And runtime-update-runs-on-demand: failed is empty

  Scenario: An origin that refuses connections is unreachable
    Given runtime-update-runs-on-demand: an origin that refuses connections
    When runtime-update-runs-on-demand: Update runs
    Then runtime-update-runs-on-demand: it returns the error "claude_code_update_unfinished"
    And runtime-update-runs-on-demand: last_result begins with "unreachable"
    And runtime-update-runs-on-demand: active holds "2.1.318"

  Scenario: A malformed answer is quoted, cut after 40 characters
    When runtime-update-runs-on-demand: Update runs for each answer of the origin
      | answer                                     | end                                           |
      | latest-please                              | "latest-please"                               |
      | aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaééé | "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaé..." |
      | aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaé   | "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaé"    |
      | 2.1                                        | "2.1"                                         |
      | 2.1.319-beta                               | "2.1.319-beta"                                |
    Then runtime-update-runs-on-demand: each returns the error "claude_code_update_unfinished"
    And runtime-update-runs-on-demand: each last_result begins with "malformed answer" and has the end of its row
    And runtime-update-runs-on-demand: each only asked for the latest version

  Scenario: An origin that does not finish its answer in 60 seconds is a timeout
    When runtime-update-runs-on-demand: Update runs for each origin and a minute passes
      | origin                                |
      | accepts the request and sends nothing |
      | sends a part of the answer and stops  |
    Then runtime-update-runs-on-demand: each returns the error "claude_code_update_unfinished"
    And runtime-update-runs-on-demand: each last_result begins with "timeout"
    And runtime-update-runs-on-demand: in each home active holds "2.1.318"

  Scenario: The latest version is compared as numbers with the one in use
    When runtime-update-runs-on-demand: Update runs for each version in use
      | in use  | latest   | line                                                                                | active   |
      | 2.1.318 | 2.1.99   | kogen: Claude Code 2.1.318 is current (latest is 2.1.99)                            | 2.1.318  |
      | 2.1.319 | 2.1.318  | kogen: Claude Code 2.1.319 is current (latest is 2.1.318)                           | 2.1.319  |
      | 2.1.319 | 2.1.1000 | kogen: Claude Code 2.1.1000 passed Kogen's hook self-test; now active (was 2.1.319) | 2.1.1000 |
    Then runtime-update-runs-on-demand: each writes the line of its row
    And runtime-update-runs-on-demand: in each home active holds the version of its row

  Scenario: Without a test origin the official one is asked, also for size and SHA-256
    Given runtime-update-runs-on-demand: an origin that names "2.1.319" and serves a candidate that passes
    And runtime-update-runs-on-demand: KOGEN_CLAUDE_CODE_URL is not set
    When runtime-update-runs-on-demand: Update runs
    Then runtime-update-runs-on-demand: it writes the line "kogen: Claude Code 2.1.319 passed Kogen's hook self-test; now active (was 2.1.318)"
    And runtime-update-runs-on-demand: it asked the official origin for the latest version, the manifest and the executable of "2.1.319"

  Scenario: Earlier failures stay recorded and both files are replaced whole
    Given runtime-update-runs-on-demand: an origin that names "2.1.319" and serves a candidate that ignores the refusal
    And runtime-update-runs-on-demand: before that active holds "2.1.319", whose executable cannot run
    And runtime-update-runs-on-demand: before that failed names "2.1.317" with "an earlier check"
    When runtime-update-runs-on-demand: Update runs
    Then runtime-update-runs-on-demand: the hook test of "2.1.319" ran once, while active held "2.1.318"
    And runtime-update-runs-on-demand: active holds "2.1.318"
    And runtime-update-runs-on-demand: failed holds
      | 2.1.317 | an earlier check               |
      | 2.1.319 | protected edit was not refused |
    And runtime-update-runs-on-demand: a second name of the old files still shows active "2.1.319" and failed "2.1.317" with "an earlier check"

  Scenario: A failing check of several lines is written as one line
    Given runtime-update-runs-on-demand: an origin that names "2.1.319" and serves a candidate that prints two lines to stderr, sends nothing and exits with status 7
    When runtime-update-runs-on-demand: Update runs
    Then runtime-update-runs-on-demand: it writes the line "kogen: Claude Code 2.1.319 failed Kogen's hook self-test (the candidate did not run the scripted session; it exited with status 7; stderr: first line second line); staying on 2.1.318"

  Scenario: The check waits for the installation lock and holds it
    Given runtime-update-runs-on-demand: an origin that names "2.1.319" and serves a candidate that passes
    And runtime-update-runs-on-demand: before that active holds "2.1.318"
    And runtime-update-runs-on-demand: another process holds install.lock at first
    When runtime-update-runs-on-demand: Update runs
    Then runtime-update-runs-on-demand: it asked for nothing while the other process held the lock
    And runtime-update-runs-on-demand: it asked for the latest version, then for the manifest and the executable of "2.1.319"
    And runtime-update-runs-on-demand: the hook test of "2.1.319" ran once, while active held "2.1.318"
    And runtime-update-runs-on-demand: active holds "2.1.319"

  Scenario: The executor contract describes the check
    When runtime-update-runs-on-demand: "docs/executor-contract.md" is read
    Then runtime-update-runs-on-demand: one section names
      | Update                        |
      | install.lock                  |
      | active                        |
      | harness.json                  |
      | checked_at                    |
      | last_result                   |
      | failed                        |
      | unreachable                   |
      | malformed answer              |
      | timeout                       |
      | claude_code_update_unfinished |
