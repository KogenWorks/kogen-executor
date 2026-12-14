module model {
  type Stream = { output: List[int], pending: bool }
  var raw: List[int]
  var stream: Stream
  var done: bool

  pure def consume(s: Stream, byte: int): Stream =
    if (s.pending and byte == 2) { output: s.output.append(0), pending: false }
    else {
      output: (if (s.pending) s.output.append(1) else s.output)
        .concat(if (byte == 1) List() else List(byte)),
      pending: byte == 1,
    }

  pure def finished(s: Stream): List[int] =
    if (s.pending) s.output.append(1) else s.output

  pure def replace(raw: List[int]): List[int] =
    raw.foldl(List(), (rev, byte) => List(byte).concat(rev))
      .foldl(List(), (out, byte) =>
        if (byte == 1 and out.length() > 0 and out[0] == 2)
          List(0).concat(out.slice(1, out.length()))
        else List(byte).concat(out))

  action init = all {
    raw' = List(),
    stream' = { output: List(), pending: false },
    done' = false,
  }

  action write = {
    nondet chunk = Set(List(1), List(2), List(3), List(1, 2), List(2, 1), List(1, 2, 2)).oneOf()
    all {
      not(done),
      raw' = raw.concat(chunk),
      stream' = chunk.foldl(stream, consume),
      done' = false,
    }
  }

  action flush = all {
    raw' = raw,
    stream' = { output: finished(stream), pending: false },
    done' = true,
  }

  action step = any { write, flush }
  val MatchesWholeSource = finished(stream) == replace(raw)
}
