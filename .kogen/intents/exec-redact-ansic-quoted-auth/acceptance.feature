Feature: Redact ANSI-C quoted auth passwords
  Scenario: Preserve the command while removing ANSI-C quoted passwords
    Then exec-redact-ansic-quoted-auth: each command is logged with only its password redacted:
      | input                                                     | want                                                |
      | -u $'alice:supersecretpass'                                | -u $'alice:[redacted]'                               |
      | --user=$'alice:supersecretpass'                            | --user=$'alice:[redacted]'                           |
      | -U $'proxyuser:proxysecretpass'                            | -U $'proxyuser:[redacted]'                           |
      | --proxy-user=$'proxyuser:proxysecretpass'                  | --proxy-user=$'proxyuser:[redacted]'                 |
      | curl -u $'alice:supersecretpass' https://example.com       | curl -u $'alice:[redacted]' https://example.com      |
      | curl -u=$'alice:before\\'after' https://example.com        | curl -u=$'alice:[redacted]' https://example.com      |
      | curl -u$'alice:before\\'after' https://example.com         | curl -u$'alice:[redacted]' https://example.com       |
      | curl --user $'alice:before\\'after' https://example.com    | curl --user $'alice:[redacted]' https://example.com   |
      | curl -U=$'proxyuser:before\\'after' https://example.com    | curl -U=$'proxyuser:[redacted]' https://example.com   |
      | curl -U$'proxyuser:before\\'after' https://example.com     | curl -U$'proxyuser:[redacted]' https://example.com    |
      | curl --proxy-user $'proxyuser:before\\'after' https://example.com | curl --proxy-user $'proxyuser:[redacted]' https://example.com |
