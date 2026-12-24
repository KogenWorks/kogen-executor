Feature: An antigravity round stops the detached processes of its agent program

  This feature runs real executor/antigravity rounds against a fake agent program. Its child is in a new session and starts further processes in other process groups.

  Scenario: A silent round stops a running child
    When antigravity-round-stops-detached-processes: a round with a "running" child ends by "silence"
    Then antigravity-round-stops-detached-processes: the round fails with reason "silent" and a message containing "30 minutes of silence"
    And antigravity-round-stops-detached-processes: the child and every process it started are gone when the round returns
    And antigravity-round-stops-detached-processes: the process the round did not start is still running

  Scenario: A silent round records and stops a child that stopped itself
    When antigravity-round-stops-detached-processes: a round with a "stopped" child ends by "silence"
    Then antigravity-round-stops-detached-processes: the round fails with reason "silent" and a message containing "30 minutes of silence"
    And antigravity-round-stops-detached-processes: the child and every process it started are gone when the round returns
    And antigravity-round-stops-detached-processes: the process the round did not start is still running
    And antigravity-round-stops-detached-processes: an event of the round names the child's process id, its command and its stopped state
    And antigravity-round-stops-detached-processes: every live descendant of the program is recorded with its process id, parent id, process group, session and command
    And antigravity-round-stops-detached-processes: the descendants are recorded before they are ended
    And antigravity-round-stops-detached-processes: the record of a stopped descendant names its wait channel where the system gives one
    And antigravity-round-stops-detached-processes: no event of the round holds a credential from a descendant's command line

  Scenario: A successful round stops the child
    When antigravity-round-stops-detached-processes: a round with a "running" child ends by "success"
    Then antigravity-round-stops-detached-processes: the child and every process it started are gone when the round returns
    And antigravity-round-stops-detached-processes: the round returns a successful result
    And antigravity-round-stops-detached-processes: the process the round did not start is still running

  Scenario: A failed round stops the child
    When antigravity-round-stops-detached-processes: a round with a "running" child ends by "failure"
    Then antigravity-round-stops-detached-processes: the round fails with reason "failed" and a message containing "agy exited unsuccessfully: exit status 3"
    And antigravity-round-stops-detached-processes: the child and every process it started are gone when the round returns
    And antigravity-round-stops-detached-processes: the process the round did not start is still running

  Scenario: An interrupted round stops the child
    When antigravity-round-stops-detached-processes: a round with a "running" child ends by "interrupt"
    Then antigravity-round-stops-detached-processes: the round fails with reason "interrupted" and a message containing "agy interrupted"
    And antigravity-round-stops-detached-processes: the child and every process it started are gone when the round returns

  Scenario: A round past its deadline stops the child
    When antigravity-round-stops-detached-processes: a round with a "running" child ends by "deadline"
    Then antigravity-round-stops-detached-processes: the round fails with reason "deadline" and a message containing "agy deadline passed"
    And antigravity-round-stops-detached-processes: the child and every process it started are gone when the round returns
