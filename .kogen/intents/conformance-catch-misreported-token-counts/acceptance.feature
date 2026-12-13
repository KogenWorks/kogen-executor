Feature: Conformance catches misreported token counts
  This feature runs the shared conformance runner offline against a fake executor
  whose reported usage is controlled by each scenario. Reported rounds omit a count
  with null or by leaving it out; a failure must name each offending round and field.

  Scenario: Unknown usage with all five counts absent passes
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_unknown" against a fake executor reporting these rounds:
      """
      [{"state":"unknown"}]
      """
    Then conformance-catch-misreported-token-counts: the conformance check passes

  Scenario Outline: Unknown usage with one non-null count fails
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_unknown" against a fake executor reporting these rounds:
      """
      [{"state":"unknown","<field>":<value>}]
      """
    Then conformance-catch-misreported-token-counts: the conformance check fails naming exactly these rounds and fields:
      | round | field   |
      | 1     | <field> |

    Examples:
      | field       | value |
      | input       | 1     |
      | input       | 0     |
      | cached      | 0     |
      | cache_write | 99    |
      | output      | 0     |
      | reasoning   | 2     |

  Scenario: Unknown usage with several non-null counts names every one
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_unknown" against a fake executor reporting these rounds:
      """
      [{"state":"unknown","cached":0,"cache_write":99,"reasoning":2}]
      """
    Then conformance-catch-misreported-token-counts: the conformance check fails naming exactly these rounds and fields:
      | round | field       |
      | 1     | cached      |
      | 1     | cache_write |
      | 1     | reasoning   |

  Scenario: Complete usage that matches the script passes
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_cache_write" against a fake executor reporting these rounds:
      """
      [{"state":"complete","input":1010,"cached":700,"cache_write":300,"output":5}]
      """
    Then conformance-catch-misreported-token-counts: the conformance check passes

  Scenario: Unscripted optional counts stay optional
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_zero_counts" against a fake executor reporting these rounds:
      """
      [{"state":"complete","input":0,"cached":0,"cache_write":5,"output":0,"reasoning":7}]
      """
    Then conformance-catch-misreported-token-counts: the conformance check passes

  Scenario: Explicit zeros pass when the script expects zeros
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_zero_counts" against a fake executor reporting these rounds:
      """
      [{"state":"complete","input":0,"cached":0,"output":0}]
      """
    Then conformance-catch-misreported-token-counts: the conformance check passes

  Scenario: Omitted counts fail when the script expects explicit zeros
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_zero_counts" against a fake executor reporting these rounds:
      """
      [{"state":"complete"}]
      """
    Then conformance-catch-misreported-token-counts: the conformance check fails naming exactly these rounds and fields:
      | round | field  |
      | 1     | input  |
      | 1     | cached |
      | 1     | output |

  Scenario: Complete usage with all three scripted counts absent fails
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_cache_write" against a fake executor reporting these rounds:
      """
      [{"state":"complete","cache_write":300}]
      """
    Then conformance-catch-misreported-token-counts: the conformance check fails naming exactly these rounds and fields:
      | round | field  |
      | 1     | input  |
      | 1     | cached |
      | 1     | output |

  Scenario: Complete usage with differing values names every differing field
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_cache_write" against a fake executor reporting these rounds:
      """
      [{"state":"complete","input":10,"cached":0,"cache_write":300,"output":999}]
      """
    Then conformance-catch-misreported-token-counts: the conformance check fails naming exactly these rounds and fields:
      | round | field  |
      | 1     | input  |
      | 1     | cached |
      | 1     | output |

  Scenario Outline: Complete usage with one wrong or omitted count names only it
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_cache_write" against a fake executor reporting these rounds:
      """
      [{"state":"complete","input":1010,"cached":700,"cache_write":300,"output":5,"<field>":<value>}]
      """
    Then conformance-catch-misreported-token-counts: the conformance check fails naming exactly these rounds and fields:
      | round | field   |
      | 1     | <field> |

    Examples:
      | field       | value |
      | input       | null  |
      | cached      | 0     |
      | output      | 6     |
      | cache_write | 299   |

  Scenario: Each round is matched to its own scripted values
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_per_round" against a fake executor reporting these rounds:
      """
      [
        {"state":"complete","input":10,"cached":4,"output":2},
        {"state":"complete","input":20,"cached":8,"output":6}
      ]
      """
    Then conformance-catch-misreported-token-counts: the conformance check passes

  Scenario: A later round reporting an earlier round's values fails for that round only
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_per_round" against a fake executor reporting these rounds:
      """
      [
        {"state":"complete","input":10,"cached":4,"output":2},
        {"state":"complete","input":10,"cached":4,"output":2}
      ]
      """
    Then conformance-catch-misreported-token-counts: the conformance check fails naming exactly these rounds and fields:
      | round | field  |
      | 2     | input  |
      | 2     | cached |
      | 2     | output |

  Scenario: Wrong counts in different rounds are each reported with their round
    When conformance-catch-misreported-token-counts: the shared conformance runner checks script "usage_per_round" against a fake executor reporting these rounds:
      """
      [
        {"state":"complete","input":11,"cached":4,"output":2},
        {"state":"complete","input":20,"cached":8}
      ]
      """
    Then conformance-catch-misreported-token-counts: the conformance check fails naming exactly these rounds and fields:
      | round | field  |
      | 1     | input  |
      | 2     | output |
