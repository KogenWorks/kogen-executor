Feature: Keep charset-styled Claude Code setup tokens off the terminal
  This feature exercises terminalEscapes through the parser and checks recognition of "Your OAuth token" through the screen.
  The transcript contains a synthetic token. JSON strings encode the actual stdout bytes.

  Scenario: Suppress the escaped heading in one write and recover the token
    Then exec-setup-token-charset-escapes: the real screen and parser produce these results
      """
      {"stdout":"Sign in\nYour \u001b(BOAuth token:\n\nsk-ant-oat01-SECRET_TOKEN_VALUE\n\nStore this token securely\n","out":"Sign in\n","token":"sk-ant-oat01-SECRET_TOKEN_VALUE"}
      """

  Scenario: Suppress the heading across both splits inside the charset escape
    Then exec-setup-token-charset-escapes: the real screen and parser produce these results
      """
      {"stdout":"Sign in\nYour \u001b(BOAuth token:\n\nsk-ant-oat01-SECRET_TOKEN_VALUE\n\nStore this token securely\n","split":true,"out":"Sign in\n","token":"sk-ant-oat01-SECRET_TOKEN_VALUE"}
      """

  Scenario: Recover the exact wrapped token with charset escapes
    Then exec-setup-token-charset-escapes: the real parser produces this result
      """
      {"stdout":"Sign in\nYour OAuth token:\n\n\u001b(Bsk-ant-\u001b(Boat01-\nSECRET_\u001b(BTOKEN_VALUE\u001b(B\n\nStore this token securely\n","token":"sk-ant-oat01-SECRET_TOKEN_VALUE"}
      """
