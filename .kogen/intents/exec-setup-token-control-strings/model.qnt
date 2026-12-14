module setupTokenControlStrings {
  type Screen = { escaped: bool, inControl: bool, prefix: bool, cut: bool, shown: List[str] }

  var cursor: int
  var captured: List[str]
  var screen: Screen

  pure val transcript = ["prompt", "esc", "introducer", "Your ", "OAuth token", "esc", "slash", "continue",
                         "Your ", "esc", "introducer", "payload", "esc", "slash", "OAuth token", "token"]

  pure def visit(s: Screen, part: str): Screen =
    if (s.cut) s
    else if (s.inControl)
      if (s.escaped and part == "slash") { ...s, escaped: false, inControl: false }
      else { ...s, escaped: part == "esc" }
    else if (s.escaped and part == "introducer") { ...s, escaped: false, inControl: true }
    else if (part == "esc") { ...s, escaped: true }
    else if (part == "Your ") { ...s, prefix: true }
    else if (part == "OAuth token" and s.prefix) { ...s, cut: true }
    else { ...s, shown: s.shown.append(part) }

  action init = all {
    cursor' = 0,
    captured' = [],
    screen' = { escaped: false, inControl: false, prefix: false, cut: false, shown: [] },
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

  val EndsAtST = screen.inControl == ((3 <= cursor and cursor <= 6) or (11 <= cursor and cursor <= 13))
  val CutsOnlyAtRealMarker = screen.cut == (cursor >= 15)
  val ShowsOnlySafeText = screen.shown == (if (cursor == 0) [] else if (cursor < 8) ["prompt"] else ["prompt", "continue"])
  val CapturesAcrossWrites = captured == transcript.slice(0, cursor)
}
