Feature: Claude tool argument display masks escaped quotes in header and cookie values
  This feature renders synthetic tool commands through the Claude Code adapter's logged tool-argument form, offline and without credentials.

  Scenario: An escaped quote does not cut a double-quoted header value
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl -H "X-Api-Key: abc\"fixtureTail" h
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl -H "X-Api-Key: [redacted]" h
      """

  Scenario: An escaped quote does not cut a double-quoted cookie value
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      echo "Cookie: theme=\"dark\"; session=fixtureTail" > out
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      echo "Cookie: [redacted]" > out
      """

  Scenario: An equals-form header with an escaped quote is masked whole
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl --header="X-Auth: abc\"fixtureTail" h
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl --header="X-Auth: [redacted]" h
      """

  Scenario: A space-separated Set-Cookie header with escaped quotes is masked whole
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl --header "Set-Cookie: id=\"a\"; fixtureTail" h
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl --header "Set-Cookie: [redacted]" h
      """

  Scenario: An equals-form Set-Cookie header with escaped quotes is masked whole
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl --header="Set-Cookie: id=\"a\"; fixtureTail" h
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl --header="Set-Cookie: [redacted]" h
      """

  Scenario: A truncated header value is masked through the end of the input
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl -H "X-Api-Key: abc\"fixtureTail
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl -H "X-Api-Key: [redacted]
      """

  Scenario: A truncated equals-form header value is masked through the end of the input
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl --header="X-Auth: abc\"fixtureTail
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl --header="X-Auth: [redacted]
      """

  Scenario: A truncated cookie value is masked through the end of the input
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      echo "Cookie: theme=\"dark\"; session=fixtureTail
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      echo "Cookie: [redacted]
      """

  Scenario: A header value ending in an even number of backslashes keeps its closing quote and following text
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl -H "X-Auth: abc\\" fixtureNext
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl -H "X-Auth: [redacted]" fixtureNext
      """

  Scenario: A header value with an odd number of backslashes before a quote treats the quote as data
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl -H "X-Auth: abc\\\"fixtureTail" h
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl -H "X-Auth: [redacted]" h
      """

  Scenario: A cookie value ending in an even number of backslashes keeps its closing quote
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      echo "Cookie: a=\\" > out
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      echo "Cookie: [redacted]" > out
      """

  Scenario: A cookie value with an odd number of backslashes before a quote treats the quote as data
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      echo "Cookie: a=\\\"fixtureTail" > out
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      echo "Cookie: [redacted]" > out
      """

  Scenario: A single-quoted header still ends at the next single quote
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl -H 'X-Auth: abc\"fixtureTail' h
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl -H 'X-Auth: [redacted]' h
      """

  Scenario: A single-quoted cookie still ends at the next single quote
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      echo 'Cookie: a=\"fixtureTail' c
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      echo 'Cookie: [redacted]' c
      """

  Scenario: An unquoted cookie is masked up to the end of its line
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      a
      Cookie: theme=dark; session=fixtureTail
      b
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      a
      Cookie: [redacted]
      b
      """

  Scenario: A nonsecret Content-Type header stays unchanged
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl -H "Content-Type: application/json" h
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl -H "Content-Type: application/json" h
      """

  Scenario: A nonsecret equals-form header containing escaped quotes stays unchanged
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl --header="Content-Type: text/plain; note=\"x\"" h
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl --header="Content-Type: text/plain; note=\"x\"" h
      """

  Scenario: Basic auth is still redacted
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      curl -u admin:fixtureTail h
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      curl -u admin:[redacted] h
      """

  Scenario: A token count option stays unchanged
    When mask-escaped-header-and-cookie-values: the Claude tool command is logged:
      """
      tool --token-count 35 run
      """
    Then mask-escaped-header-and-cookie-values: the logged command is exactly:
      """
      tool --token-count 35 run
      """
