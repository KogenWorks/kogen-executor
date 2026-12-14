module setupTokenScreen {
  var screen: {phase: str, visible: List[str], captured: List[str]}

  action init = screen' = {phase: "open", visible: [], captured: []}

  action prompt = all {
    screen.phase == "open",
    screen' = {phase: "prompt", visible: ["prompt"], captured: ["prompt"]},
  }

  action prefix = all {
    screen.phase == "prompt",
    screen' = {...screen, phase: "pending", captured: screen.captured.append("styled prefix")},
  }

  action completeMarker = all {
    screen.phase == "pending",
    screen' = {...screen, phase: "cut", captured: screen.captured.append("completion")},
  }

  action token = all {
    screen.phase == "cut",
    screen' = {...screen, phase: "token", captured: screen.captured.append("token")},
  }

  action flush = any {
    all {
      screen.phase == "pending",
      screen' = {...screen, phase: "flushed without marker", visible: screen.captured},
    },
    all {
      screen.phase == "token",
      screen' = {...screen, phase: "flushed after cut"},
    },
  }

  action done = all {
    screen.phase.in(Set("flushed without marker", "flushed after cut")),
    screen' = screen,
  }
  action step = any {prompt, prefix, completeMarker, token, flush, done}

  val CutKeepsOnlyPrompt = screen.phase.in(Set("cut", "token", "flushed after cut")) implies screen.visible == ["prompt"]
  val CutKeepsCapture = screen.phase.in(Set("token", "flushed after cut")) implies
    screen.captured == ["prompt", "styled prefix", "completion", "token"]
  val NoMarkerFlushes = screen.phase == "flushed without marker" implies
    screen.visible == ["prompt", "styled prefix"]
}
