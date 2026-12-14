Feature: Redact passwords attached to curl user flags
  Scenario: Redact basic-auth passwords without changing the command
    Then exec-redact-attached-user-flags: each basic-auth command returns the expected text:
      | input                                    | want                                         |
      | curl -uadmin:supersecret123               | curl -uadmin:[redacted]                       |
      | curl -u"admin:supersecret123"             | curl -u"admin:[redacted]"                     |
      | curl -uuser:pass                          | curl -uuser:[redacted]                         |
      | curl -u"user:pass"                        | curl -u"user:[redacted]"                      |
      | curl -u"user:secret" https://example.com | curl -u"user:[redacted]" https://example.com |
      | curl -u'user:secret' https://example.com | curl -u'user:[redacted]' https://example.com |
      | curl -u user:secret                       | curl -u user:[redacted]                        |
      | curl -u "user:secret"                    | curl -u "user:[redacted]"                     |
      | curl -u 'user:secret'                     | curl -u 'user:[redacted]'                      |

  Scenario: Redact proxy-auth passwords without changing the command
    Then exec-redact-attached-user-flags: each proxy-auth command returns the expected text:
      | input                                              | want                                                   |
      | curl -Uproxy:proxysecret456                         | curl -Uproxy:[redacted]                                 |
      | curl -U'proxy:proxysecret456'                       | curl -U'proxy:[redacted]'                               |
      | curl -Uuser:pass                                    | curl -Uuser:[redacted]                                  |
      | curl -U'user:pass'                                  | curl -U'user:[redacted]'                                |
      | curl -Uuser:secret https://example.com              | curl -Uuser:[redacted] https://example.com              |
      | curl -U"user:secret" https://example.com            | curl -U"user:[redacted]" https://example.com            |
      | curl -U'user:secret' https://example.com            | curl -U'user:[redacted]' https://example.com            |
      | curl -U user:secret                                 | curl -U user:[redacted]                                 |
      | curl -U "user:secret"                               | curl -U "user:[redacted]"                               |
      | curl -U 'user:secret'                               | curl -U 'user:[redacted]'                               |
      | curl -U=user:pass https://example.com               | curl -U=user:[redacted] https://example.com             |
      | curl -U="proxy user:proxy pass" https://example.com | curl -U="proxy user:[redacted]" https://example.com     |

  Scenario: Distinguish colon-free flags from credentials
    Then exec-redact-attached-user-flags: each colon-free or credential command returns the expected text:
      | input                                 | want                                      |
      | curl -u                               | curl -u                                   |
      | curl -U                               | curl -U                                   |
      | tool -url                             | tool -url                                 |
      | tool -UTF8                            | tool -UTF8                                |
      | curl -uuser:secret https://example.com | curl -uuser:[redacted] https://example.com |
