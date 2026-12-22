Feature: Mask every login form in command summaries
  The command text is only transformed, never run. Each table also holds commands whose
  summary is right today and has to stay the same.

  Scenario: Mask a login whose quotes stand around the whole word
    Then every-login-form-is-masked: the command summaries are exactly:
      | command                                       | summary                                       |
      | curl '-uuser:two words'                       | curl '-uuser:[redacted]'                      |
      | curl "--user=user:two words"                  | curl "--user=user:[redacted]"                 |
      | curl '-Uuser:two words'                       | curl '-Uuser:[redacted]'                      |
      | curl "-Uuser:pa\"ss word" tail                | curl "-Uuser:[redacted]" tail                 |
      | curl "--proxy-user=user:two words"            | curl "--proxy-user=user:[redacted]"           |
      | curl '--proxy-useruser:two words'             | curl '--proxy-useruser:[redacted]'            |
      | curl "-uuser:pa\"ss word" tail                | curl "-uuser:[redacted]" tail                 |
      | curl '--user=user:two words' tail             | curl '--user=user:[redacted]' tail            |
      | curl '--proxy-user=user:two words' tail       | curl '--proxy-user=user:[redacted]' tail      |
      | curl "--proxy-useruser:pa\"ss word" tail      | curl "--proxy-useruser:[redacted]" tail       |
      | curl --user=user:pass                         | curl --user=user:[redacted]                   |
      | curl --user-agent='client:version' --verbose  | curl --user-agent='client:version' --verbose  |
      | curl '--user-agent=client:version' --verbose  | curl '--user-agent=client:version' --verbose  |

  Scenario: Mask a login glued to the proxy-user flag
    Then every-login-form-is-masked: the command summaries are exactly:
      | command                                   | summary                                 |
      | curl --proxy-useruser:s3cr3t              | curl --proxy-useruser:[redacted]        |
      | curl --proxy-user'user:two words'         | curl --proxy-user'user:[redacted]'      |
      | curl --proxy-user"user:pa\"ss word" tail  | curl --proxy-user"user:[redacted]" tail |
      | curl --proxy-user user:pass tail          | curl --proxy-user user:[redacted] tail  |
      | curl --proxy-user=user:pass tail          | curl --proxy-user=user:[redacted] tail  |

  Scenario: Mask a secret header that continues over escaped spaces
    Then every-login-form-is-masked: the command summaries are exactly:
      | command                                                                     | summary                                                          |
      | curl --header=Authorization:Bearer\ topsecret123 https://example.com        | curl --header=Authorization:[redacted] https://example.com       |
      | curl --proxy-header=Authorization:Bearer\ topsecret123 https://example.com  | curl --proxy-header=Authorization:[redacted] https://example.com |
      | curl --header=Password:two\ secret\ words https://example.com               | curl --header=Password:[redacted] https://example.com            |
      | curl --header=User-Agent:my\ agent https://example.com                      | curl --header=User-Agent:my\ agent https://example.com           |
      | curl --proxy-header=User-Agent:my\ agent https://example.com                | curl --proxy-header=User-Agent:my\ agent https://example.com     |
      | curl -HUser-Agent:my\ agent https://example.com                             | curl -HUser-Agent:my\ agent https://example.com                  |
      | curl --header=Accept:application/json                                       | curl --header=Accept:application/json                            |
      | curl --header=Authorization:Bearer topsecret123                             | curl --header=Authorization:Bearer [redacted]                    |
