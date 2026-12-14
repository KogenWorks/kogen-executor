module setupTokenTwoByteEscape {
  type Screen = { terminal: List[str], prefix: bool, pending: bool, cut: bool }

  var cursor: int
  var captured: List[str]
  var screen: Screen

  pure val transcript = ["prompt", "marker prefix", "ESC", "7", "marker suffix", "ESC", "8", "token"]

  pure def visit(s: Screen, part: str): Screen =
    if (s.cut) s
    else if (s.pending and Set("7", "8").contains(part)) { ...s, pending: false }
    else if (part == "ESC") { ...s, pending: true }
    else if (part == "marker prefix") { ...s, prefix: true }
    else if (part == "marker suffix" and s.prefix) { ...s, cut: true }
    else { ...s, terminal: s.terminal.append(part) }

  action init = all {
    cursor' = 0,
    captured' = [],
    screen' = { terminal: [], prefix: false, pending: false, cut: false },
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

  val TerminalKeepsSuccessPrivate = screen.terminal == (if (cursor == 0) [] else ["prompt"])
  val MarkerCutsAtCompletion = screen.cut == (cursor >= 5)
  val CaptureKeepsEveryByte = captured == transcript.slice(0, cursor)
}
