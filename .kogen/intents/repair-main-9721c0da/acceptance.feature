Feature: Write claudecode test executables under ForkLock
  This feature ensures test files in the claudecode package write executable files through writeExecutable while holding syscall.ForkLock for reading.

  Scenario: Every claudecode test executable is written under ForkLock
    Given repair-main-9721c0da: the claudecode test package exists
    When repair-main-9721c0da: I inspect executable writes in the claudecode test files
    Then repair-main-9721c0da: no claudecode test file calls os.WriteFile with executable mode outside writeExecutable
    And repair-main-9721c0da: writeExecutable holds syscall.ForkLock for reading around os.WriteFile
