module model {
  type Session = { conversation: bool, total: int }
  var session: Session
  var before: Session
  var ran: bool
  var exitedOK: bool
  var parsedTotal: int
  var reportedUsage: int
  var failedEvent: bool

  action init = all {
    session' = { conversation: false, total: 0 },
    before' = { conversation: false, total: 0 },
    ran' = false,
    exitedOK' = false,
    parsedTotal' = 0,
    reportedUsage' = 0,
    failedEvent' = false,
  }

  action step = {
    nondet success = Set(false, true).oneOf()
    nondet incremental = Set(1, 2).oneOf()
    val parsed = session.total + incremental
    all {
      before' = session,
      ran' = true,
      exitedOK' = success,
      parsedTotal' = parsed,
      session' = if (success) { conversation: true, total: parsed } else session,
      reportedUsage' = if (session.conversation) parsed - session.total else parsed,
      failedEvent' = not(success),
    }
  }

  val checkpointAvailable = session.conversation
  val FailedExitPreservesState = not(ran) or exitedOK or session == before
  val CheckpointRequiresSuccess = checkpointAvailable == (before.conversation or exitedOK)
  val SuccessCommits = not(exitedOK) or session == { conversation: true, total: parsedTotal }
  val FailureStillReports = not(ran) or exitedOK or (failedEvent and reportedUsage == parsedTotal - before.total)
}
