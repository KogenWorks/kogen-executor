Feature: Claude tool argument display redacts complete quoted values
  This feature renders synthetic tool commands through the Claude Code adapter's logged tool-argument form, offline and without credentials.

  Scenario: An escaped quote does not leave the tail of a quoted assignment visible
    When redact-complete-quoted-tool-values: the Claude tool command is logged:
      """
      TOKEN="abc\"fixtureTail" next
      """
    Then redact-complete-quoted-tool-values: the logged command is exactly:
      """
      TOKEN=[redacted] next
      """

  Scenario: An escaped quote does not leave the tail of a quoted option value visible
    When redact-complete-quoted-tool-values: the Claude tool command is logged:
      """
      tool --token "abc\"fixtureTail" run
      """
    Then redact-complete-quoted-tool-values: the logged command is exactly:
      """
      tool --token [redacted] run
      """

  Scenario: An equals-form user option redacts only the password
    When redact-complete-quoted-tool-values: the Claude tool command is logged:
      """
      curl --user=admin:fixtureTail h
      """
    Then redact-complete-quoted-tool-values: the logged command is exactly:
      """
      curl --user=admin:[redacted] h
      """

  Scenario: An equals-form header option redacts only the secret header value
    When redact-complete-quoted-tool-values: the Claude tool command is logged:
      """
      curl --header="X-Auth: fixtureTail" h
      """
    Then redact-complete-quoted-tool-values: the logged command is exactly:
      """
      curl --header="X-Auth: [redacted]" h
      """

  Scenario: Space-separated user and header options are still redacted
    When redact-complete-quoted-tool-values: the Claude tool command is logged:
      """
      curl --user admin:fixtureTail --header "X-Auth: fixtureTail" h
      """
    Then redact-complete-quoted-tool-values: the logged command is exactly:
      """
      curl --user admin:[redacted] --header "X-Auth: [redacted]" h
      """

  Scenario: An equals-form header that is not secret stays unchanged
    When redact-complete-quoted-tool-values: the Claude tool command is logged:
      """
      curl --header="Content-Type: text/plain" h
      """
    Then redact-complete-quoted-tool-values: the logged command is exactly:
      """
      curl --header="Content-Type: text/plain" h
      """

  Scenario: A token count option stays unchanged
    When redact-complete-quoted-tool-values: the Claude tool command is logged:
      """
      tool --token-count 35 run
      """
    Then redact-complete-quoted-tool-values: the logged command is exactly:
      """
      tool --token-count 35 run
      """
