Feature: Test executables are written safely while other tests start processes

  Scenario: Fake runtime installation waits for active forks
    Given repair-main-c794dc11: the shared fake Claude runtime installer
    When repair-main-c794dc11: it installs a runtime while a process fork is in progress
    Then repair-main-c794dc11: the executable is written only after the fork finishes, at the pinned size
