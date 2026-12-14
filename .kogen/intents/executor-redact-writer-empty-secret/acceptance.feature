Feature: Redact writer with an empty secret
  This feature checks that the Claude Code adapter's redact writer passes bytes through unchanged when its secret is empty and still redacts non-empty secrets.

  Scenario: An empty secret does not panic and writes the input unchanged
    Given executor-redact-writer-empty-secret: a redact writer with secret "" and mark "[x]"
    When executor-redact-writer-empty-secret: the chunk "hello" is written
    Then executor-redact-writer-empty-secret: every write returned its input length with no error and no panic
    And executor-redact-writer-empty-secret: the underlying writer holds exactly "hello"

  Scenario: Flush after writes with an empty secret neither duplicates nor drops bytes
    Given executor-redact-writer-empty-secret: a redact writer with secret "" and mark "[x]"
    When executor-redact-writer-empty-secret: the chunk "hello " is written
    And executor-redact-writer-empty-secret: the chunk "wörld" is written
    And executor-redact-writer-empty-secret: the writer is flushed
    Then executor-redact-writer-empty-secret: every write returned its input length with no error and no panic
    And executor-redact-writer-empty-secret: the flush returned no error and no panic
    And executor-redact-writer-empty-secret: the underlying writer holds exactly "hello wörld"

  Scenario: A secret split across several writes is still redacted
    Given executor-redact-writer-empty-secret: a redact writer with secret "SECRETTOKEN" and mark "[x]"
    When executor-redact-writer-empty-secret: the chunk "a SECR" is written
    And executor-redact-writer-empty-secret: the chunk "ETTO" is written
    And executor-redact-writer-empty-secret: the chunk "KEN b SECRETTOKENSECRET" is written
    And executor-redact-writer-empty-secret: the chunk "TOKEN c SEC" is written
    And executor-redact-writer-empty-secret: the writer is flushed
    Then executor-redact-writer-empty-secret: every write returned its input length with no error and no panic
    And executor-redact-writer-empty-secret: the flush returned no error and no panic
    And executor-redact-writer-empty-secret: the underlying writer holds exactly "a [x] b [x][x] c SEC"
