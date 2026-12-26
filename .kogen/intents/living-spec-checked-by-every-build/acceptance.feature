Feature: Living specification checked by every build
  This feature verifies that the repository ships the zero-dependency living
  specification under spec/ and registers the spec check in .kogen/project.yaml.

  Scenario: Living spec check script is executable, runs 21 scenarios, and passes
    Given living-spec-checked-by-every-build: the kogen-executor repository checkout
    Then living-spec-checked-by-every-build: the shell check succeeds:
      """
      test -x spec/check.sh && test "$(cat spec/features/*.feature | grep -c '^  Scenario:')" -eq 21 && sh spec/check.sh
      """
    And living-spec-checked-by-every-build: the three feature files contain 7, 8, and 6 scenarios

  Scenario: Living spec README explains why no separate Quint model runs
    Given living-spec-checked-by-every-build: the kogen-executor repository checkout
    Then living-spec-checked-by-every-build: the shell check succeeds:
      """
      grep -q 'session_quint_replay_test.go' spec/README.md
      """

  Scenario: Three prose topic files exist under spec prose
    Given living-spec-checked-by-every-build: the kogen-executor repository checkout
    Then living-spec-checked-by-every-build: the shell check succeeds:
      """
      test -f spec/prose/contract-and-shared-helpers.md && test -f spec/prose/claudecode-adapter.md && test -f spec/prose/antigravity-adapter.md
      """

  Scenario: Native Go spec runner is formatted and passes go vet
    Given living-spec-checked-by-every-build: the kogen-executor repository checkout
    Then living-spec-checked-by-every-build: the shell check succeeds:
      """
      test -f spec/spec_test.go && test -z "$(gofmt -l spec/spec_test.go)" && go vet ./spec
      """
    And living-spec-checked-by-every-build: spec_test.go imports all six tested packages

  Scenario: Project configuration registers the spec check
    Given living-spec-checked-by-every-build: the kogen-executor repository checkout
    Then living-spec-checked-by-every-build: the shell check succeeds:
      """
      grep -A1 'name: spec' .kogen/project.yaml | grep -q "run: 'sh spec/check.sh'"
      """

  Scenario: Native Go spec runner parses feature files strictly and rejects malformed features
    Given living-spec-checked-by-every-build: the kogen-executor repository checkout
    Then living-spec-checked-by-every-build: the spec runner rejects unexpected lines, missing Then steps, unbound steps, and unused bindings

  Scenario: Native Go spec runner runs offline without invoking real agent runtimes
    Given living-spec-checked-by-every-build: the kogen-executor repository checkout
    Then living-spec-checked-by-every-build: the spec runner executes and passes offline with real runtimes blocked

  Scenario: Delivered spec code contains no inline comments, docstrings, or TODOs
    Given living-spec-checked-by-every-build: the kogen-executor repository checkout
    Then living-spec-checked-by-every-build: code files under spec contain no inline comments, docstrings, or TODOs
