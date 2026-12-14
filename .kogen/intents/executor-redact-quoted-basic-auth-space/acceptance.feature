Feature: Redact quoted basic-auth credentials whose username contains spaces
  This feature checks that the Claude Code adapter's redactSecrets redacts the password of a quoted curl basic-auth argument even when the username contains spaces, and leaves other arguments as they were.

  Scenario: Double-quoted usernames containing spaces are redacted
    Then executor-redact-quoted-basic-auth-space: redacting each input gives its expected output:
      | input                                                   | want                                                    |
      | curl --user "admin user:s3cr3tpass" https://example.com | curl --user "admin user:[redacted]" https://example.com |
      | curl -u "admin user:s3cr3tpass" https://example.com     | curl -u "admin user:[redacted]" https://example.com     |
      | curl --user="admin user:s3cr3tpass" https://example.com | curl --user="admin user:[redacted]" https://example.com |
      | curl -u "my user name:long secret" https://example.com | curl -u "my user name:[redacted]" https://example.com   |

  Scenario: Single-quoted usernames containing spaces are redacted
    Then executor-redact-quoted-basic-auth-space: redacting each input gives its expected output:
      | input                                                   | want                                                    |
      | curl -u 'my user:s3cr3tpass' https://example.com        | curl -u 'my user:[redacted]' https://example.com        |
      | curl --user 'my user:s3cr3tpass' https://example.com    | curl --user 'my user:[redacted]' https://example.com    |
      | curl --user='my user:s3cr3tpass' https://example.com    | curl --user='my user:[redacted]' https://example.com    |
      | curl -u 'my user name:long secret' https://example.com | curl -u 'my user name:[redacted]' https://example.com   |

  Scenario: Existing basic-auth redaction is unchanged
    Then executor-redact-quoted-basic-auth-space: redacting each input gives its expected output:
      | input                                            | want                                             |
      | curl -u admin:s3cr3tpass https://example.com     | curl -u admin:[redacted] https://example.com     |
      | curl --user admin:s3cr3tpass https://example.com | curl --user admin:[redacted] https://example.com |
      | curl --user=admin:s3cr3tpass https://example.com | curl --user=admin:[redacted] https://example.com |
      | curl -u "admin:long secret" https://example.com  | curl -u "admin:[redacted]" https://example.com   |
      | curl -u 'admin:long secret' https://example.com  | curl -u 'admin:[redacted]' https://example.com   |
      | curl --user "admin:s3cr3tpass" h                 | curl --user "admin:[redacted]" h                 |
      | curl --user='admin:s3cr3tpass' h                 | curl --user='admin:[redacted]' h                 |
      | curl -u admin:secret; echo ok                    | curl -u admin:[redacted]; echo ok                |

  Scenario: Non-credential arguments are not altered
    Then executor-redact-quoted-basic-auth-space: redacting each input gives its expected output:
      | input                                    | want                                     |
      | curl -u "admin user" https://example.com | curl -u "admin user" https://example.com |
      | curl -u 'my user' https://example.com    | curl -u 'my user' https://example.com    |
      | echo -u "my user" "note:x"               | echo -u "my user" "note:x"               |
      | tool --user "build agent" run            | tool --user "build agent" run            |
      | git commit -m "fix user name"            | git commit -m "fix user name"            |
