Feature: Keep ANSI-styled Claude Code setup tokens off the terminal
  The marker text is "Your OAuth token".

  Scenario: Suppress the reported CSI-styled success screen in one write
    Given executor-setup-token-screen-ansi-marker: this setup stdout and expected result
      """
      {
        "stdout": "Prompt\n\u001b[1mYour\u001b[0m OAuth token:\nsk-ant-oat01-secretvalue\n",
        "writes": "single",
        "prompt": "Prompt\n",
        "beforeMarker": "Prompt\n\u001b[1m",
        "token": "sk-ant-oat01-secretvalue"
      }
      """
    Then executor-setup-token-screen-ansi-marker: the screen forwards the prompt but not the success screen and the capture parses as expected

  Scenario: Suppress a CSI and OSC styled success screen across writes
    Given executor-setup-token-screen-ansi-marker: this setup stdout and expected result
      """
      {
        "stdout": "Sign in:\n\u001b]8;;https://example.test/sign-in\u0007https://example.test/sign-in\u001b]8;;\u001b\\\n\u001b[1mYo\u001b]8;;https://example.test\u001b\\ur OAuth\u001b]8;;\u0007 to\u001b[0mken:\nsk-ant-oat01-secretvalue\n",
        "writes": "split",
        "prompt": "Sign in:\n\u001b]8;;https://example.test/sign-in\u0007https://example.test/sign-in\u001b]8;;\u001b\\\n",
        "beforeMarker": "Sign in:\n\u001b]8;;https://example.test/sign-in\u0007https://example.test/sign-in\u001b]8;;\u001b\\\n\u001b[1m",
        "token": "sk-ant-oat01-secretvalue"
      }
      """
    Then executor-setup-token-screen-ansi-marker: the screen forwards the prompt but not the success screen and the capture parses as expected

  Scenario: Flush all stdout when there is no visible OAuth marker
    Given executor-setup-token-screen-ansi-marker: this setup stdout and expected result
      """
      {
        "stdout": "Prompt\n\u001b]0;Your OAuth token\u0007Continue: Your\u001b[1m OAuth tok",
        "writes": "split",
        "prompt": "Prompt\n",
        "beforeMarker": "Prompt\n\u001b]0;Your OAuth token\u0007Continue: Your\u001b[1m OAuth tok",
        "token": ""
      }
      """
    Then executor-setup-token-screen-ansi-marker: the screen forwards the prompt but not the success screen and the capture parses as expected
