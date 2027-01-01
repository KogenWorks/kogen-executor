Feature: Stopped child tests run python3 under overridden HOME
  This feature verifies that the stopped-child tests in executor/claudecode complete instead of hanging when claudecode overrides HOME to a temporary directory.

  Scenario: Stopped child test completes under overridden HOME
    Then repair-main-210b541c: TestStoppedChildDoesNotHangRound passes in the claudecode package

  Scenario: Briefly stopped child test completes under overridden HOME
    Then repair-main-210b541c: TestBrieflyStoppedChildNotEnded passes in the claudecode package
