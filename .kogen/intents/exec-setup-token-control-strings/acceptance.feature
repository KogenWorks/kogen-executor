Feature: Ignore ANSI control strings in Claude Code setup-token stdout

  Scenario: Extract the token from the reported APC regression
    Then exec-setup-token-control-strings: the parser returns the exact token from this stdout
      """
      {"stdout":"Your OAuth token (valid for 1 year):\n\nsk-ant-\u001b_apc=1\u001b\\oat01-SECRET12345\n","token":"sk-ant-oat01-SECRET12345"}
      """

  Scenario Outline: Extract the token through a <kind> control string
    Then exec-setup-token-control-strings: the parser returns the exact token from this stdout
      """
      {"stdout":"Your OAuth token (valid for 1 year):\n\nsk-ant-\u001b<intro>payload=1\u001b\\oat01-SECRET12345\n","token":"sk-ant-oat01-SECRET12345"}
      """

    Examples:
      | kind | intro |
      | DCS  | P     |
      | SOS  | X     |
      | PM   | ^     |

  Scenario: Hide and recover the token when DCS interrupts the marker
    Then exec-setup-token-control-strings: whole and bytewise writes show only the prompt and yield the exact token from capture
      """
      {
        "prompt":"Sign in\n",
        "stdout":"Your \u001bPmarker=1\u001b\\OAuth token:\n\nsk-ant-\u001bPtoken=1\u001b\\oat01-SECRET12345\n",
        "token":"sk-ant-oat01-SECRET12345"
      }
      """

  Scenario Outline: Ignore a false marker inside <kind> and hide the token after the real marker
    Then exec-setup-token-control-strings: whole and bytewise writes show only the prompt and yield the exact token from capture
      """
      {
        "prompt":"Sign in\n\u001b<intro>Your OAuth token\u001b\\Continue\n",
        "stdout":"Your \u001b<intro>marker=1\u001b\\OAuth token:\n\nsk-ant-\u001b<intro>token=1\u001b\\oat01-SECRET12345\n",
        "token":"sk-ant-oat01-SECRET12345"
      }
      """

    Examples:
      | kind | intro |
      | DCS  | P     |
      | SOS  | X     |
      | PM   | ^     |
      | APC  | _     |
