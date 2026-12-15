Feature: Redact unquoted attached curl header values
  This feature fixes the reproduction reported on 9f8cb3d with
  `go test -v ./executor/claudecode -run TestReproAttachedHeader`.
  The reported call `redactSecrets("curl -HAuthorization:Bearer\\ topsecret123456 https://example.com", nil)`
  returned `curl -HAuthorization:[redacted] topsecret123456 https://example.com`.
  The reported call `redactSecrets("curl -HAuthorization:topsecret123456 https://example.com", nil)`
  returned `curl -HAuthorization:[redacted] [redacted]`.
  The raw escaped-space command is `curl -HAuthorization:Bearer\ topsecret123456 https://example.com`;
  the table escapes its backslash for Gherkin.

  Scenario: Redact sensitive attached values without losing the URL
    Then exec-claudecode-redact-attached-curl-headers: each command returns the expected text:
      | input                                                               | want                                                       |
      | curl -HAuthorization:Bearer\\ topsecret123456 https://example.com  | curl -HAuthorization:[redacted] https://example.com        |
      | curl -HAuthorization:topsecret123456 https://example.com           | curl -HAuthorization:[redacted] https://example.com        |
      | curl -HToken:topsecret123456 https://example.com                   | curl -HToken:[redacted] https://example.com                |
      | curl -HSecret:topsecret123456 https://example.com                  | curl -HSecret:[redacted] https://example.com               |
      | curl -HAccept:application/json https://example.com                | curl -HAccept:application/json https://example.com         |
      | curl -H'X-Custom-Auth: secret val' https://example.com             | curl -H'X-Custom-Auth: [redacted]' https://example.com      |
      | curl -H"Accept: application/json"                                 | curl -H"Accept: application/json"                          |
      | curl --header="X-Auth: fixtureTail" h                              | curl --header="X-Auth: [redacted]" h                        |
