Feature: Keep Claude Code setup tokens off the terminal with two-byte escapes
  This feature uses synthetic tokens and JSON-encoded stdout bytes.

  Scenario: Hide and recover the reported setup token across writes
    The reported Go string is `"Signed in.\nYour\x1b7 OAuth token\x1b8:\n\x1b7sk-ant-oat01-secret123\x1b8\nStore this token securely\n"`.
    Then exec-setup-token-2byte-escape: the screen and parser yield the expected output for every partition tested
      """
      {"stdout":"Signed in.\nYour\u001b7 OAuth token\u001b8:\n\u001b7sk-ant-oat01-secret123\u001b8\nStore this token securely\n","out":"Signed in.\n","token":"sk-ant-oat01-secret123"}
      """

  Scenario: Recognize the final-byte range without consuming other escape forms
    Then exec-setup-token-2byte-escape: the screen and parser yield the expected output for every partition tested
      """
      {"stdout":"Sign in\nYour\u001b\u007f OAuth token:\n\u001b]0;Your OAuth token\u0007Continue\nYo\u001b[31mur\u001b0 OAuth\u001b]0;title\u0007 token\u001b~:\n\u001b0sk-ant-\u001b1oat01-\nsec\u001b}ret123\u001b~\nStore this token securely\n","out":"Sign in\nYour\u001b\u007f OAuth token:\n\u001b]0;Your OAuth token\u0007Continue\n","token":"sk-ant-oat01-secret123"}
      """
