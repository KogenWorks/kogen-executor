Feature: Keep setup tokens private with multi-intermediate ANSI nF escapes

  Scenario: Screen and recover the reported token in one write
    Then exec-setup-token-nf-escapes: the setup-token transcript yields the expected terminal output and token
      """
      {
        "writes": ["Sign in\nYour \u001b$(BOAuth token:\nsk-oat01-secret123\n"],
        "outAfterWrites": ["Sign in\n"],
        "outAfterFlush": "Sign in\n",
        "token": "sk-oat01-secret123"
      }
      """

  Scenario: Screen and recover the reported token across the escape
    Then exec-setup-token-nf-escapes: the setup-token transcript yields the expected terminal output and token
      """
      {
        "writes": ["Sign in\nYour \u001b", "$", "(", "BOAuth token:\nsk-oat01-secret123\n"],
        "outAfterWrites": ["Sign in\n", "Sign in\n", "Sign in\n", "Sign in\n"],
        "outAfterFlush": "Sign in\n",
        "token": "sk-oat01-secret123"
      }
      """

  Scenario: Hold an unfinished nF sequence before forwarding the prompt
    Then exec-setup-token-nf-escapes: the setup-token transcript yields the expected terminal output and token
      """
      {
        "writes": ["Sign in\n\u001b /", "$", "0\nYour \u001b /$0OAuth token:\nsk-oat01-secret123\n"],
        "outAfterWrites": ["Sign in\n", "Sign in\n", "Sign in\n\u001b /$0\n"],
        "outAfterFlush": "Sign in\n\u001b /$0\n",
        "token": "sk-oat01-secret123"
      }
      """

  Scenario: Recover a token interrupted by an nF escape
    Then exec-setup-token-nf-escapes: the setup-token transcript yields the expected terminal output and token
      """
      {
        "writes": ["Sign in\nYour OAuth token:\nsk-oat01-\u001b /$~secret123\n"],
        "outAfterWrites": ["Sign in\n"],
        "outAfterFlush": "Sign in\n",
        "token": "sk-oat01-secret123"
      }
      """
