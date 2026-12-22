Feature: Use the adopted Claude Code version
  This feature runs the public API of the Claude Code executor in temporary homes whose
  executables are a stand-in agent. No scenario signs in, calls a model or reaches the network.

  Scenario: The adopted version runs the session
    Given adopted-runtime-version-is-used: a home with the compiled version and "2.1.319" installed
    And adopted-runtime-version-is-used: the file "active" holds "2.1.319" and a line break
    When adopted-runtime-version-is-used: Describe is asked and a session runs 1 round
    Then adopted-runtime-version-is-used: the session starts and every round succeeds
    And adopted-runtime-version-is-used: the sign-in check and 1 round ran the executable of "2.1.319"
    And adopted-runtime-version-is-used: the executor_started event has "claude_code_source" "updated"
    And adopted-runtime-version-is-used: the first word of its claude_code_version is "2.1.319"
    And adopted-runtime-version-is-used: Describe names "2.1.319"
    And adopted-runtime-version-is-used: Probe still asks the executable of "2.1.318"

  Scenario: Nothing is installed when the adopted version runs
    Given adopted-runtime-version-is-used: a home with only "2.1.319" installed
    And adopted-runtime-version-is-used: the file "active" holds "2.1.319" and a line break
    When adopted-runtime-version-is-used: Describe is asked and a session runs 1 round
    Then adopted-runtime-version-is-used: the session starts and every round succeeds
    And adopted-runtime-version-is-used: the sign-in check and 1 round ran the executable of "2.1.319"
    And adopted-runtime-version-is-used: the folder of the compiled version does not exist

  Scenario: Without the file the compiled version runs as before
    Given adopted-runtime-version-is-used: a home with the compiled version and "2.1.319" installed
    And adopted-runtime-version-is-used: there is no file "active"
    When adopted-runtime-version-is-used: Describe is asked and a session runs 1 round
    Then adopted-runtime-version-is-used: the session starts and every round succeeds
    And adopted-runtime-version-is-used: the sign-in check and 1 round ran the executable of "2.1.318"
    And adopted-runtime-version-is-used: the executor_started event has no field "claude_code_source"
    And adopted-runtime-version-is-used: Describe names "2.1.318"
    And adopted-runtime-version-is-used: SourcePinned is "pinned" and SourceUpdated is "updated"

  Scenario: Only a newer, checked version is adopted
    When adopted-runtime-version-is-used: a session of one round runs in each of these homes
      | active       | folder       | state                | answer       | runs     | claude_code_source |
      | 2.1.319      | 2.1.319      | in place             | 2.1.319      | 2.1.319  | updated            |
      | 2.1.1000     | 2.1.1000     | in place             | 2.1.1000     | 2.1.1000 | updated            |
      | 2.1.1000000  | 2.1.1000000  | in place             | 2.1.1000000  | 2.1.318  | no such field      |
      | 2.1.100      | 2.1.100      | in place             | 2.1.100      | 2.1.318  | no such field      |
      | 2.1.318      | 2.1.319      | in place             | 2.1.319      | 2.1.318  | no such field      |
      | 2.1.319-beta | 2.1.319-beta | in place             | 2.1.319-beta | 2.1.318  | no such field      |
      |              | 2.1.319      | in place             | 2.1.319      | 2.1.318  | no such field      |
      | 2.1.319      | 2.1.319      | folder missing       | 2.1.319      | 2.1.318  | no such field      |
      | 2.1.319      | 2.1.319      | executable mode 0644 | 2.1.319      | 2.1.318  | no such field      |
      | 2.1.319      | 2.1.319      | executable mode 0775 | 2.1.319      | 2.1.318  | no such field      |
      | 2.1.319      | 2.1.319      | executable empty     | 2.1.319      | 2.1.318  | no such field      |
      | 2.1.319      | 2.1.319      | folder mode 0777     | 2.1.319      | 2.1.318  | no such field      |
      | 2.1.319      | 2.1.319      | in place             | 2.1.320      | 2.1.318  | no such field      |
    Then adopted-runtime-version-is-used: each session, its event and Describe use the version of its row

  Scenario: A session keeps its executable when the file is removed
    Given adopted-runtime-version-is-used: a home with the compiled version and "2.1.319" installed
    And adopted-runtime-version-is-used: the file "active" holds "2.1.319" and a line break
    When adopted-runtime-version-is-used: a session runs 2 rounds and the file "active" is removed between them
    Then adopted-runtime-version-is-used: the session starts and every round succeeds
    And adopted-runtime-version-is-used: the sign-in check and 2 rounds ran the executable of "2.1.319"

  Scenario: Active names the version without running it
    When adopted-runtime-version-is-used: a program outside the package is given a home whose "active" holds "2.1.319" and a line break
    Then adopted-runtime-version-is-used: Active returns for each state of that version
      | state                | version | path           |
      | in place             | 2.1.319 | 2.1.319/claude |
      | executable mode 0644 | 2.1.318 | 2.1.318/claude |

  Scenario: The new names compile outside the package and the old ones keep their meaning
    When adopted-runtime-version-is-used: a program outside the package is given a home whose "active" holds "2.1.319" and a line break
    Then adopted-runtime-version-is-used: the program compiles and the names are
      | ActiveFile  | active         |
      | Version     | 2.1.318        |
      | RuntimePath | 2.1.318/claude |
    And adopted-runtime-version-is-used: FirstField returns
      | answer                | word    |
      | 2.1.319 (Claude Code) | 2.1.319 |
      |                       |         |

  Scenario: The executor contract states the rule
    When adopted-runtime-version-is-used: the sections of "docs/executor-contract.md" are read
    Then adopted-runtime-version-is-used: a section names "active" and "claude_code_source"
