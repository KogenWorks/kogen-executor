Feature: Reject blank Antigravity Build blocker claims
  This feature covers the reported empty path, blank reason and blank evidence cases, plus a whitespace-only path entry.

  Scenario: Reject blank blocker fields and preserve a valid claim
    When exec-antigravity-reject-blank-blocker: fresh Build sessions receive these blocker claims:
      """json
      [
        {"paths":["x",""],"reason":"locked","evidence":"change required"},
        {"paths":["x"," \t\u00a0"],"reason":"locked","evidence":"change required"},
        {"paths":["x"],"reason":"   ","evidence":"change required"},
        {"paths":["x"],"reason":"locked","evidence":"\t\n"},
        {"paths":["x"," y "],"reason":" locked ","evidence":"change required"}
      ]
      """
    Then exec-antigravity-reject-blank-blocker: the submissions return these outcomes in order:
      """json
      [
        {"ending":"blocker","blocker":{"paths":["x",""],"reason":"locked","evidence":"change required"}},
        {"ending":"blocker","blocker":{"paths":["x"," \t\u00a0"],"reason":"locked","evidence":"change required"}},
        {"ending":"blocker","blocker":{"paths":["x"],"reason":"   ","evidence":"change required"}},
        {"ending":"blocker","blocker":{"paths":["x"],"reason":"locked","evidence":"\t\n"}},
        {"ending":"blocker","blocker":{"paths":["x"," y "],"reason":" locked ","evidence":"change required"}}
      ]
      """
