Feature: Redact sensitive attached and proxy headers in command text
  Scenario: Attached double-quoted short headers
    Then exec-redact-attached-h-proxy-hdr: each command returns the expected text:
      | input                             | want                                |
      | curl -H"X-Custom-Auth: secret val" | curl -H"X-Custom-Auth: [redacted]"   |
      | curl -H"Accept: application/json" | curl -H"Accept: application/json"  |

  Scenario: Attached single-quoted short headers
    Then exec-redact-attached-h-proxy-hdr: each command returns the expected text:
      | input                                               | want                                                 |
      | curl -H'X-Custom-Auth: secret val' https://example.com | curl -H'X-Custom-Auth: [redacted]' https://example.com |
      | curl -H'Accept: application/json'                  | curl -H'Accept: application/json'                    |

  Scenario: Space-separated proxy headers
    Then exec-redact-attached-h-proxy-hdr: each command returns the expected text:
      | input                                          | want                                           |
      | curl --proxy-header "X-Custom-Auth: secret val" | curl --proxy-header "X-Custom-Auth: [redacted]"  |
      | curl --proxy-header 'X-Custom-Auth: secret val' | curl --proxy-header 'X-Custom-Auth: [redacted]'  |
      | curl --proxy-header "Accept: application/json" | curl --proxy-header "Accept: application/json" |
      | curl --proxy-header 'Accept: application/json' | curl --proxy-header 'Accept: application/json' |

  Scenario: Equals-separated proxy headers
    Then exec-redact-attached-h-proxy-hdr: each command returns the expected text:
      | input                                          | want                                           |
      | curl --proxy-header="X-Custom-Auth: secret val" | curl --proxy-header="X-Custom-Auth: [redacted]"  |
      | curl --proxy-header='X-Custom-Auth: secret val' | curl --proxy-header='X-Custom-Auth: [redacted]'  |
      | curl --proxy-header="Accept: application/json" | curl --proxy-header="Accept: application/json" |
      | curl --proxy-header='Accept: application/json' | curl --proxy-header='Accept: application/json' |
