Feature: Distinguish negative zero from negative Antigravity usage

  Scenario: Accept lowercase exponent negative zero
    Given exec-antigravity-nonstream-neg-zero-exp: agy returns '{"usage":{"input":-0e1,"cached":0,"output":0}}'
    When exec-antigravity-nonstream-neg-zero-exp: a schema-free Antigravity round runs
    Then exec-antigravity-nonstream-neg-zero-exp: the round outcome is '{"usage":{"input":null,"cached":null,"output":null,"state":"unknown","source":"none"}}'

  Scenario: Accept uppercase exponent negative zero
    Given exec-antigravity-nonstream-neg-zero-exp: agy returns '{"usage":{"input":-0E1,"cached":0,"output":0}}'
    When exec-antigravity-nonstream-neg-zero-exp: a schema-free Antigravity round runs
    Then exec-antigravity-nonstream-neg-zero-exp: the round outcome is '{"usage":{"input":null,"cached":null,"output":null,"state":"unknown","source":"none"}}'

  Scenario: Accept fractional mantissa negative zero
    Given exec-antigravity-nonstream-neg-zero-exp: agy returns '{"usage":{"input":-0.0e5,"cached":0,"output":0}}'
    When exec-antigravity-nonstream-neg-zero-exp: a schema-free Antigravity round runs
    Then exec-antigravity-nonstream-neg-zero-exp: the round outcome is '{"usage":{"input":null,"cached":null,"output":null,"state":"unknown","source":"none"}}'

  Scenario: Reject negative integer input
    Given exec-antigravity-nonstream-neg-zero-exp: agy returns '{"usage":{"input":-1,"cached":0,"output":0}}'
    When exec-antigravity-nonstream-neg-zero-exp: a schema-free Antigravity round runs
    Then exec-antigravity-nonstream-neg-zero-exp: the round outcome is '{"error":{"reason":"protocol","detail":"negative agy usage"}}'

  Scenario: Reject negative integer cached usage
    Given exec-antigravity-nonstream-neg-zero-exp: agy returns '{"usage":{"input":0,"cached":-1,"output":0}}'
    When exec-antigravity-nonstream-neg-zero-exp: a schema-free Antigravity round runs
    Then exec-antigravity-nonstream-neg-zero-exp: the round outcome is '{"error":{"reason":"protocol","detail":"negative agy usage"}}'

  Scenario: Reject negative integer output
    Given exec-antigravity-nonstream-neg-zero-exp: agy returns '{"usage":{"input":0,"cached":0,"output":-1}}'
    When exec-antigravity-nonstream-neg-zero-exp: a schema-free Antigravity round runs
    Then exec-antigravity-nonstream-neg-zero-exp: the round outcome is '{"error":{"reason":"protocol","detail":"negative agy usage"}}'

  Scenario: Reject negative output with a large exponent
    Given exec-antigravity-nonstream-neg-zero-exp: agy returns '{"usage":{"input":0,"cached":0,"output":-1e1000}}'
    When exec-antigravity-nonstream-neg-zero-exp: a schema-free Antigravity round runs
    Then exec-antigravity-nonstream-neg-zero-exp: the round outcome is '{"error":{"reason":"protocol","detail":"negative agy usage"}}'

  Scenario: Reject a negative fractional mantissa
    Given exec-antigravity-nonstream-neg-zero-exp: agy returns '{"usage":{"input":0,"cached":-0.1e2,"output":0}}'
    When exec-antigravity-nonstream-neg-zero-exp: a schema-free Antigravity round runs
    Then exec-antigravity-nonstream-neg-zero-exp: the round outcome is '{"error":{"reason":"protocol","detail":"negative agy usage"}}'

  Scenario: Reject negative input below the integer range
    Given exec-antigravity-nonstream-neg-zero-exp: agy returns '{"usage":{"input":-9223372036854775809,"cached":0,"output":0}}'
    When exec-antigravity-nonstream-neg-zero-exp: a schema-free Antigravity round runs
    Then exec-antigravity-nonstream-neg-zero-exp: the round outcome is '{"error":{"reason":"protocol","detail":"negative agy usage"}}'
