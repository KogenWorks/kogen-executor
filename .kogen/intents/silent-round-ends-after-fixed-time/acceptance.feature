Feature: Silent agent rounds end after a fixed time
  This feature verifies that an agent round producing no event for 30 minutes
  is ended by stopping the stand-in and its child processes with a distinct
  reason naming the open tool call and its command or path, while busy rounds
  complete normally, every stream-reading executor is covered, and task
  deadlines keep their own reason.

  Scenario: A silent round is ended
    Given silent-round-ends-after-fixed-time: a stand-in agent that starts a tool call with a child process and goes silent
    When silent-round-ends-after-fixed-time: the silent round runs against the test clock
    Then silent-round-ends-after-fixed-time: the silent round fails after 30 minutes with a non-deadline reason and stops the stand-in and its children

  Scenario: The failure says what it was waiting on
    Given silent-round-ends-after-fixed-time: stand-in agents that go silent while waiting on a command tool call or a path tool call
    When silent-round-ends-after-fixed-time: the silent detail rounds run against the test clock
    Then silent-round-ends-after-fixed-time: each failure message states the 30-minute silent time and names the last open tool call with its command or path

  Scenario: A busy round is left alone
    Given silent-round-ends-after-fixed-time: a stand-in agent that emits events at 20-minute intervals on the test clock
    When silent-round-ends-after-fixed-time: the busy round runs past 30 minutes total on the test clock
    Then silent-round-ends-after-fixed-time: the busy round completes with the stand-in result after more than 30 minutes on the test clock

  Scenario: Every executor is covered
    Given silent-round-ends-after-fixed-time: stand-in agents for both claude-code and antigravity executors
    When silent-round-ends-after-fixed-time: silent and busy rounds run on every stream-reading executor
    Then silent-round-ends-after-fixed-time: both executors end a silent round with the shared reason and leave a busy round alone

  Scenario: The deadline behaves as before
    Given silent-round-ends-after-fixed-time: stand-in agents that keep emitting events while a short task deadline passes
    When silent-round-ends-after-fixed-time: the active rounds run past their task deadline
    Then silent-round-ends-after-fixed-time: both executors fail with the deadline reason when the task deadline passes during active output
