Feature: preflight-tests-text-file-busy
  This feature makes parallel test writes of executables wait for forks in progress.

  Scenario: Preflight script creation waits for active forks
    Then preflight-tests-text-file-busy: the preflight script writer waits for a fork in progress
    And preflight-tests-text-file-busy: the tests "TestRunFailureNamesExitStatus TestRunFailureKeepsStderrAfterTheStatus TestRunFailureNamesTheSignal TestRunFailureNamesAStartError TestAuthStatusFailureNamesHowTheChildEnded" each pass 20 times with no busy text file

  Scenario: Stand-in runtime creation waits for active forks
    Then preflight-tests-text-file-busy: the stand-in runtime writer waits for a fork and keeps the pinned size and mode 0755
    And preflight-tests-text-file-busy: the tests "TestInitGateFailures" each pass 10 times with no busy text file

  Scenario: Non-compiled version binaries wait for active forks
    Then preflight-tests-text-file-busy: the version binary writer waits for a fork and leaves mode 0755
    And preflight-tests-text-file-busy: the version binary writer shares the fork lock while its file is open and being written
    And preflight-tests-text-file-busy: the tests "TestAdoptedVersionRuns TestAdoptedVersionInstallsNothing TestOnlyNewerCheckedVersionIsAdopted TestSessionKeepsItsExecutable TestActiveNames" each pass 1 time with no busy text file
