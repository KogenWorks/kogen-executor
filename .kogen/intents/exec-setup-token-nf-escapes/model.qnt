module setupTokenNFEscape {
  type Screen = { terminal: List[str], prefix: bool, pending: int, cut: bool }

  var cursor: int
  var captured: List[str]
  var screen: Screen

  pure val transcript = ["prompt", "marker prefix", "ESC", "intermediate", "intermediate", "intermediate", "final", "marker suffix", "token"]

  pure def visit(s: Screen, part: str): Screen =
    if (s.cut) s
    else if (part == "ESC") { ...s, pending: 1 }
    else if (s.pending > 0 and part == "intermediate") { ...s, pending: s.pending + 1 }
    else if (s.pending > 1 and part == "final") { ...s, pending: 0 }
    else if (part == "marker prefix") { ...s, prefix: true }
    else if (part == "marker suffix" and s.prefix and s.pending == 0) { ...s, cut: true }
    else { ...s, terminal: s.terminal.append(part) }

  action init = all {
    cursor' = 0,
    captured' = [],
    screen' = { terminal: [], prefix: false, pending: 0, cut: false },
  }

  action receive = nondet boundary = (cursor + 1).to(transcript.length()).oneOf()
  all {
    cursor' = boundary,
    captured' = captured.concat(transcript.slice(cursor, boundary)),
    screen' = transcript.slice(cursor, boundary).foldl(screen, (s, part) => visit(s, part)),
  }

  action done = all {
    cursor' = cursor,
    captured' = captured,
    screen' = screen,
  }

  action step = if (cursor == transcript.length()) done else receive

  val EscapeWaitsForFinal = screen.pending == (if (cursor >= 3 and cursor <= 6) cursor - 2 else 0)
  val TerminalKeepsSuccessPrivate = screen.terminal == (if (cursor == 0) [] else ["prompt"])
  val MarkerCutsAtCompletion = screen.cut == (cursor >= 8)
  val CaptureKeepsEveryByte = captured == transcript.slice(0, cursor)
}
