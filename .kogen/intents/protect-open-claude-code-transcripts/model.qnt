module model {
  var open: Set[int]
  var transcripts: Set[int]
  var keptOpen: bool
  var prunedClosed: bool

  action init = all {
    open' = Set(),
    transcripts' = Set(),
    keptOpen' = true,
    prunedClosed' = true,
  }

  action start = {
    nondet id = Set(1, 2, 3).oneOf()
    all {
      open' = open.union(Set(id)),
      transcripts' = transcripts.intersect(open.union(Set(id))),
      keptOpen' = transcripts.intersect(open).subseteq(transcripts.intersect(open.union(Set(id)))),
      prunedClosed' = transcripts.intersect(open.union(Set(id))).subseteq(open.union(Set(id))),
    }
  }

  action writeAged = {
    nondet id = open.oneOf()
    all {
      open' = open,
      transcripts' = transcripts.union(Set(id)),
      keptOpen' = keptOpen,
      prunedClosed' = prunedClosed,
    }
  }

  action close = {
    nondet id = open.oneOf()
    all {
      open' = open.exclude(Set(id)),
      transcripts' = transcripts,
      keptOpen' = keptOpen,
      prunedClosed' = prunedClosed,
    }
  }

  action step = any { start, writeAged, close }
  val OpenKept = keptOpen
  val ClosedPrunedOnStart = prunedClosed
}
