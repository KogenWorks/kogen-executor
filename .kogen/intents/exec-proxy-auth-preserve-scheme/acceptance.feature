Feature: Preserve Proxy-Authorization schemes during redaction
  This feature covers the rePair callback reported at executor/claudecode/arguments.go:194-208.
  The reported Bearer case previously returned Proxy-Authorization: [redacted] [redacted].

  Scenario: Redact header credentials without losing a scheme
    Then exec-proxy-auth-preserve-scheme: each header redacts to the expected text:
      | input                                  | want                                  |
      | Proxy-Authorization: Bearer secret123  | Proxy-Authorization: Bearer [redacted] |
      | Proxy-Authorization: Basic secret123   | Proxy-Authorization: Basic [redacted]  |
      | Proxy-Authorization: Token secret123   | Proxy-Authorization: Token [redacted]  |
      | pRoXy-aUtHoRiZaTiOn: Bearer secret123   | pRoXy-aUtHoRiZaTiOn: Bearer [redacted]  |
      | Proxy-Authorization: secret123        | Proxy-Authorization: [redacted]        |
      | Authorization: Bearer secret123        | Authorization: Bearer [redacted]        |
