module setupTokenCharsetEscapes {
  var received: int
  var terminal: List[str]
  var capture: List[str]

  pure val transcript = ["prompt", "marker prefix", "ESC", "intermediate", "escape final and marker suffix", "token"]

  action init = all { received' = 0, terminal' = [], capture' = [] }

  action receive = nondet boundary = (received + 1).to(6).oneOf()
  all {
    received < 6,
    received' = boundary,
    terminal' = if (received == 0) terminal.append("prompt") else terminal,
    capture' = capture.concat(transcript.slice(received, boundary)),
  }

  action done = all { received == 6, received' = received, terminal' = terminal, capture' = capture }
  action step = any { receive, done }

  val KeepsSuccessScreenPrivate = terminal == (if (received == 0) [] else ["prompt"])
  val CapturesAcrossSplits = capture == transcript.slice(0, received)
}
