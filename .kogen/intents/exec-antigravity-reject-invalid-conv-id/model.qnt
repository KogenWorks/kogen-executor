module model {
  type Baseline = { conversation: str, total: int }
  var state: Baseline
  var prior: Baseline
  var candidate: str
  var parsed: int
  var reported: int
  var protocol: bool
  var ran: bool

  pure def admissible(id: str): bool = id == "a" or id == "b"

  action init = all {
    state' = { conversation: "", total: 0 },
    prior' = { conversation: "", total: 0 },
    candidate' = "",
    parsed' = 0,
    reported' = 0,
    protocol' = false,
    ran' = false,
  }

  action step = {
    nondet id = Set("", "invalid", "a", "b").oneOf()
    nondet increase = Set(0, 1, 2).oneOf()
    val nextTotal = state.total + increase
    val accept = admissible(id) and (state.conversation == "" or state.conversation == id)
    all {
      state' = if (accept) { conversation: id, total: nextTotal } else state,
      prior' = state,
      candidate' = id,
      parsed' = nextTotal,
      reported' = if (state.conversation == "") nextTotal else increase,
      protocol' = not(accept),
      ran' = true,
    }
  }

  val InvalidIsProtocol = not(ran) or admissible(candidate) or protocol
  val RejectPreservesState = not(protocol) or state == prior
  val RejectReportsUsage = not(protocol) or reported == parsed - prior.total
  val MatchingValidCommits = not(ran) or not(admissible(candidate)) or
    (prior.conversation != "" and prior.conversation != candidate) or
    (not(protocol) and state == { conversation: candidate, total: parsed })
}
