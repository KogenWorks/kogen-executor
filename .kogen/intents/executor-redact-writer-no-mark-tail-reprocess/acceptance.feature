Feature: Keep streaming redaction marks out of the input stream
  The reported HEAD reproducer, go test ./executor/claudecode -run TestReproRedactMarkTailCorruptsNextWrite -v, emitted "[redacted[redacted]" for the first scenario.
  It calls newRedactWriter(&out, "]x", "[redacted]"), then Write([]byte("]x")), then Write([]byte("x")), then Flush().

  Scenario: A replacement tail cannot match the next write
    Given executor-redact-writer-no-mark-tail-reprocess: a writer with secret "]x" and mark "[redacted]"
    When executor-redact-writer-no-mark-tail-reprocess: the chunks are written in order
      | ]x |
      | x  |
    Then executor-redact-writer-no-mark-tail-reprocess: flushing leaves exactly "[redacted]x"

  Scenario: A mark containing the secret stays literal
    Given executor-redact-writer-no-mark-tail-reprocess: a writer with secret "ab" and mark "abab"
    When executor-redact-writer-no-mark-tail-reprocess: the chunks are written in order
      | ab  |
      | ab! |
    Then executor-redact-writer-no-mark-tail-reprocess: flushing leaves exactly "abababab!"

  Scenario: A secret arriving byte by byte is still redacted
    Given executor-redact-writer-no-mark-tail-reprocess: a writer with secret "aba" and mark "[redacted]"
    When executor-redact-writer-no-mark-tail-reprocess: the chunks are written in order
      | a |
      | b |
      | a |
      | b |
      | a |
      | a |
      | b |
    Then executor-redact-writer-no-mark-tail-reprocess: flushing leaves exactly "[redacted]baab"

  Scenario: Empty secret passes through
    Given executor-redact-writer-no-mark-tail-reprocess: a writer with secret "" and mark "[x]"
    When executor-redact-writer-no-mark-tail-reprocess: the chunks are written in order
      | hello |
      | wörld |
    Then executor-redact-writer-no-mark-tail-reprocess: flushing leaves exactly "hellowörld"
