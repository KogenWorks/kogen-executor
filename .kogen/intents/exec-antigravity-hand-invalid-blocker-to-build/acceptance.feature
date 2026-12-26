Feature: Hand invalid Antigravity Build blockers to Build
  This feature covers the recorded empty placeholder claim, every other invalid claim shape and the Build checks that stay.

  Scenario: Hand every non-null Build blocker to Build
    Given exec-antigravity-hand-invalid-blocker-to-build: these successful agy envelopes go to fresh sessions
      | case | role | agy ending | structured_output | want |
      | recorded placeholder | build | | {"summary":"wait","blocker":{"evidence":"","paths":[],"reason":""}} | {"ending":"blocker","blocker":{"paths":[],"reason":"","evidence":""},"structured":null} |
      | empty placeholder | build | | {"summary":"finished edits","blocker":{"paths":[],"reason":"","evidence":""}} | {"ending":"blocker","blocker":{"paths":[],"reason":"","evidence":""},"structured":null} |
      | empty path | build | | {"blocker":{"paths":["pkg/demo.go",""],"reason":"locked","evidence":"err"}} | {"ending":"blocker","blocker":{"paths":["pkg/demo.go",""],"reason":"locked","evidence":"err"},"structured":null} |
      | whitespace path | build | | {"blocker":{"paths":["pkg/demo.go"," \\t\\u00a0"],"reason":"locked","evidence":"err"}} | {"ending":"blocker","blocker":{"paths":["pkg/demo.go"," \\t\\u00a0"],"reason":"locked","evidence":"err"},"structured":null} |
      | whitespace reason | build | | {"blocker":{"paths":["pkg/demo.go"],"reason":"   ","evidence":"err"}} | {"ending":"blocker","blocker":{"paths":["pkg/demo.go"],"reason":"   ","evidence":"err"},"structured":null} |
      | whitespace evidence | build | | {"blocker":{"paths":["pkg/demo.go"],"reason":"locked","evidence":"\\t\\n"}} | {"ending":"blocker","blocker":{"paths":["pkg/demo.go"],"reason":"locked","evidence":"\\t\\n"},"structured":null} |
      | adjacent duplicate | build | | {"blocker":{"paths":["pkg/demo.go","pkg/demo.go"],"reason":"locked","evidence":"err"}} | {"ending":"blocker","blocker":{"paths":["pkg/demo.go","pkg/demo.go"],"reason":"locked","evidence":"err"},"structured":null} |
      | nonadjacent escaped repeat | build | | {"blocker":{"paths":["a.go","b.go","\\u0061.go"],"reason":"locked","evidence":"err"}} | {"ending":"blocker","blocker":{"paths":["a.go","b.go","\\u0061.go"],"reason":"locked","evidence":"err"},"structured":null} |
      | extra key | build | | {"blocker":{"paths":["a.go"],"reason":"locked","evidence":"err","note":"x"}} | {"ending":"blocker","blocker":{"paths":null,"reason":"","evidence":""},"structured":null} |
      | missing evidence | build | | {"blocker":{"paths":["a.go"],"reason":"locked"}} | {"ending":"blocker","blocker":{"paths":null,"reason":"","evidence":""},"structured":null} |
      | differently spelled key | build | | {"blocker":{"Paths":["a.go"],"reason":"locked","evidence":"err"}} | {"ending":"blocker","blocker":{"paths":null,"reason":"","evidence":""},"structured":null} |
      | string paths | build | | {"blocker":{"paths":"a.go","reason":"locked","evidence":"err"}} | {"ending":"blocker","blocker":{"paths":null,"reason":"","evidence":""},"structured":null} |
      | non-object | build | | {"blocker":"none"} | {"ending":"blocker","blocker":{"paths":null,"reason":"","evidence":""},"structured":null} |
      | valid claim | build | | {"blocker":{"paths":["pkg/b.go","pkg/a.go"," pkg/a.go "],"reason":" fixture conflict ","evidence":"check exited 1"}} | {"ending":"blocker","blocker":{"paths":["pkg/b.go","pkg/a.go"," pkg/a.go "],"reason":" fixture conflict ","evidence":"check exited 1"},"structured":null} |
      | invalid claim without a call | build | no_call | {"blocker":{"paths":[],"reason":"","evidence":""}} | {"ending":"blocker","blocker":{"paths":[],"reason":"","evidence":""},"structured":null} |
    Then exec-antigravity-hand-invalid-blocker-to-build: every submission returns its expected outcome and saved state

  Scenario: Keep top-level Build validation, normal finishes and other roles
    Given exec-antigravity-hand-invalid-blocker-to-build: these successful agy envelopes go to fresh sessions
      | case | role | agy ending | structured_output | want |
      | combined defect | build | | {"blocker":{"paths":["a.go","a.go"],"reason":"blocked","evidence":"err"},"extra_field":123} | {"class":"executor","reason":"protocol","detail":"invalid agy build submission"} |
      | unknown key | build | | {"summary":"done","extra_field":123} | {"class":"executor","reason":"protocol","detail":"invalid agy build submission"} |
      | key spelling is exact | build | | {"Summary":"done"} | {"class":"executor","reason":"protocol","detail":"invalid agy build submission"} |
      | numeric summary | build | | {"summary":123} | {"class":"executor","reason":"protocol","detail":"invalid agy build submission"} |
      | omitted fields | build | | {} | {"ending":"finish","blocker":null,"structured":null} |
      | null fields | build | | {"summary":null,"blocker":null} | {"ending":"finish","blocker":null,"structured":null} |
      | no call without blocker | build | no_call | {"summary":"done"} | {"ending":"no_call","blocker":null,"structured":null} |
      | review passthrough | review | | {"blocker":{"paths":[],"reason":"","evidence":""},"summary":123} | {"ending":"finish","blocker":null,"structured":{"blocker":{"paths":[],"reason":"","evidence":""},"summary":123}} |
      | shape passthrough | shape | | {"blocker":{"paths":[],"reason":"","evidence":""},"summary":123} | {"ending":"finish","blocker":null,"structured":{"blocker":{"paths":[],"reason":"","evidence":""},"summary":123}} |
    Then exec-antigravity-hand-invalid-blocker-to-build: every submission returns its expected outcome and saved state
