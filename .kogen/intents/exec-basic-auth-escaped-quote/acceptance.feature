Feature: Redact passwords after escaped basic auth usernames
  This feature passes synthetic command text to redactSecrets with nil environment values. It does not execute curl.
  The request shows the reproducer as redactSecrets(\`curl -u "user\"name:secret123" https://example.com\`, nil).
  The corrected command text is curl -u "user\"name:[redacted]" https://example.com.

  Scenario: Redact only the basic auth password
    Then exec-basic-auth-escaped-quote: each command redacts to the expected text:
      | input                                                           | want                                                             |
      | curl -u "user\\"name:secret123" https://example.com               | curl -u "user\\"name:[redacted]" https://example.com               |
      | curl --user "user\\"name:secret123" https://example.com           | curl --user "user\\"name:[redacted]" https://example.com           |
      | curl -u "user\\\\name:secret123" https://example.com -d 'hello'   | curl -u "user\\\\name:[redacted]" https://example.com -d 'hello'   |
      | curl --user "user\\\\name:secret123" https://example.com         | curl --user "user\\\\name:[redacted]" https://example.com         |
      | curl --user="user\\"name:secret123" https://example.com           | curl --user="user\\"name:[redacted]" https://example.com           |
      | curl --user="user\\\\name:secret123" https://example.com         | curl --user="user\\\\name:[redacted]" https://example.com         |
      | curl -u admin:secret123 https://example.com                      | curl -u admin:[redacted] https://example.com                      |
      | curl --user admin:secret123 https://example.com                  | curl --user admin:[redacted] https://example.com                  |
      | curl -u 'my user:secret123' https://example.com                  | curl -u 'my user:[redacted]' https://example.com                  |
      | curl --user 'my user:secret123' https://example.com              | curl --user 'my user:[redacted]' https://example.com              |
      | curl -u "my user:secret123" https://example.com                  | curl -u "my user:[redacted]" https://example.com                  |
      | curl --user "my user:secret123" https://example.com              | curl --user "my user:[redacted]" https://example.com              |
      | curl -u :secret123 https://example.com                           | curl -u :[redacted] https://example.com                           |
      | curl --user ":secret123" https://example.com                     | curl --user ":[redacted]" https://example.com                     |
      | curl --user=:secret123 https://example.com                       | curl --user=:[redacted] https://example.com                       |
      | curl --user='my user:secret123' https://example.com              | curl --user='my user:[redacted]' https://example.com              |
