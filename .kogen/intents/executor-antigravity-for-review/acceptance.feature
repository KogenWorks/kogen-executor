Feature: Antigravity runs a Review round through the agy command

  This feature drives the Antigravity executor against a fake agy executable on PATH.

  Scenario: A Review round calls agy headless with the lineup's model and effort and reads its JSON output
    Given executor-antigravity-for-review: a fake agy that prints '{"verdict":"approve","findings":[]}'
    When executor-antigravity-for-review: a Review round runs on Antigravity with model "gemini-3-pro" and effort "high"
    Then executor-antigravity-for-review: agy was called headless with model "gemini-3-pro", effort "high", JSON output and the Review brief
    And executor-antigravity-for-review: the round result is the JSON '{"verdict":"approve","findings":[]}'

  Scenario: A missing agy fails the round and says agy is missing
    Given executor-antigravity-for-review: no agy executable on PATH
    When executor-antigravity-for-review: a Review round runs on Antigravity with model "gemini-3-pro" and effort "high"
    Then executor-antigravity-for-review: the round fails with reason "unavailable" and its detail says "agy is missing"
    And executor-antigravity-for-review: its detail does not say "not valid JSON"

  Scenario: Output that is not JSON fails the round and says the output is not valid JSON
    Given executor-antigravity-for-review: a fake agy that prints 'approved, trust me'
    When executor-antigravity-for-review: a Review round runs on Antigravity with model "gemini-3-pro" and effort "high"
    Then executor-antigravity-for-review: the round fails with reason "protocol" and its detail says "not valid JSON"
    And executor-antigravity-for-review: its detail does not say "agy is missing"

  Scenario: JSON followed by other text is not valid JSON output
    Given executor-antigravity-for-review: a fake agy that prints '{"verdict":"approve"} and more'
    When executor-antigravity-for-review: a Review round runs on Antigravity with model "gemini-3-pro" and effort "high"
    Then executor-antigravity-for-review: the round fails with reason "protocol" and its detail says "not valid JSON"

  Scenario: The Antigravity executor passes the executor conformance checks
    When executor-antigravity-for-review: a Review round runs on Antigravity with model "gemini-3-pro" and effort "high"
    Then executor-antigravity-for-review: the conformance checks "deadline,finish_after_write,interrupt_kills_children,no_call,protected_shell_write,protected_write_tool,two_rounds_feedback,usage_unknown" pass on the Antigravity executor
