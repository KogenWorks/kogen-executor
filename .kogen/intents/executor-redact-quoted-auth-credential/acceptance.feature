Feature: Redact quoted credentials after an Authorization scheme
  This feature checks that the Claude Code adapter's redactSecrets redacts double-quoted and single-quoted credentials after an Authorization scheme, keeps the scheme name and any text after the closing quote, and still redacts unquoted credentials.

  Scenario: Double-quoted credentials are redacted
    Then executor-redact-quoted-auth-credential: redacting each input gives its expected output:
      | input                                                    | want                                  |
      | Authorization: Bearer "my secret token"                  | Authorization: Bearer [redacted]      |
      | Authorization: Token "my secret token"                   | Authorization: Token [redacted]       |
      | Authorization: Bearer "single-word-token"                | Authorization: Bearer [redacted]      |
      | Authorization: Token "single-word-token"                 | Authorization: Token [redacted]       |
      | Authorization: Bearer "my \\"secret\\" token"            | Authorization: Bearer [redacted]      |
      | Authorization: Token "my \\"secret\\" token"             | Authorization: Token [redacted]       |

  Scenario: Single-quoted credentials are redacted
    Then executor-redact-quoted-auth-credential: redacting each input gives its expected output:
      | input                                                    | want                                  |
      | Authorization: Bearer 'my secret token'                  | Authorization: Bearer [redacted]      |
      | Authorization: Token 'my secret token'                   | Authorization: Token [redacted]       |
      | Authorization: Bearer 'single-word-token'                | Authorization: Bearer [redacted]      |
      | Authorization: Token 'single-word-token'                 | Authorization: Token [redacted]       |
      | Authorization: Bearer 'it\\'s a secret'                  | Authorization: Bearer [redacted]      |
      | Authorization: Token 'it\\'s a secret'                   | Authorization: Token [redacted]       |

  Scenario: Text after the closing quote is preserved
    Then executor-redact-quoted-auth-credential: redacting each input gives its expected output:
      | input                                                    | want                                  |
      | Authorization: Bearer "my secret token" and more         | Authorization: Bearer [redacted] and more |
      | Authorization: Token 'my secret token'; echo ok          | Authorization: Token [redacted]; echo ok |
      | Authorization: Bearer "my \\"secret\\" token" trailing   | Authorization: Bearer [redacted] trailing |
      | Authorization: Bearer 'a b' next: Token 'c d' end        | Authorization: Bearer [redacted] next: Token 'c d' end |

  Scenario: Unquoted credentials are still redacted
    Then executor-redact-quoted-auth-credential: redacting each input gives its expected output:
      | input                                                    | want                                  |
      | Authorization: Bearer my-token                           | Authorization: Bearer [redacted]      |
      | Authorization: Token my-token                            | Authorization: Token [redacted]       |
      | Authorization: Bearer abc.def and more                   | Authorization: Bearer [redacted] and more |
