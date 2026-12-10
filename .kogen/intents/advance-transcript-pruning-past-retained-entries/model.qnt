module model {
  // Abstract one folder: two retained entries then one expired transcript;
  // one visit is the abstract per-Start budget, not a production setting.
  var cursor: int
  var starts: int
  var expiredPresent: bool
  var retainedPresent: bool
  action init = all {
    cursor' = 0,
    starts' = 0,
    expiredPresent' = true,
    retainedPresent' = true,
  }
  action start = all {
    cursor' = if (cursor == 2) 0 else cursor + 1,
    starts' = starts + 1,
    expiredPresent' = (expiredPresent and cursor != 2),
    retainedPresent' = retainedPresent,
  }
  action step = start
  val RetainedKept = retainedPresent
  val TailReached = starts < 3 or not(expiredPresent)
  val CursorValid = cursor >= 0 and cursor <= 2
}
