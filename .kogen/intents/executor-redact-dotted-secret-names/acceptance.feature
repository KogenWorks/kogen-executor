Feature: Redact values of dotted secret names

  Scenario: Dotted names retain their full redaction classification
    Then executor-redact-dotted-secret-names: redacting each input gives the expected output:
      | input                         | want                         |
      | api.key=mysecretvalue         | api.key=[redacted]           |
      | private.key=secret            | private.key=[redacted]       |
      | access.key=secret             | access.key=[redacted]        |
      | --api.key mysecretvalue       | --api.key [redacted]         |
      | api.key: mysecretvalue        | api.key: [redacted]          |
      | no.token=publicval            | no.token=publicval           |
      | tool --PaSsWoRd value run     | tool --PaSsWoRd [redacted] run |
      | NO_PASSWORD=value tool        | NO_PASSWORD=value tool       |
