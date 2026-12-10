Feature: make check reports every failing check in one run

  This feature makes the check runner keep going after a failing command and print one summary of every command.

  Scenario: All pass
    Given kogen-executor-check-all-failures: a scratch copy of the Makefile and its script with recording stand-ins for gofmt and go
    When kogen-executor-check-all-failures: make check is run there and every command succeeds
    Then kogen-executor-check-all-failures: the command exits zero
    And kogen-executor-check-all-failures: the recorded commands are:
      """
      gofmt -l .
      GOFLAGS= go build ./...
      GOFLAGS= go vet ./...
      GOFLAGS=-trimpath go test ./...
      """
    And kogen-executor-check-all-failures: the lines after the summary line are exactly:
      """
      PASS test -z "$(gofmt -l .)"
      PASS go build ./...
      PASS go vet ./...
      PASS GOFLAGS=-trimpath go test ./...
      """

  Scenario: Two failures shown together
    Given kogen-executor-check-all-failures: a scratch directory and the runner script that the Makefile calls
    When kogen-executor-check-all-failures: the runner script is run there on these commands, one per line:
      """
      echo first-ok
      echo boom-one; echo err-one >&2; exit 3
      echo middle-ok
      printf boom-two; exit 1
      """
    Then kogen-executor-check-all-failures: the command exits non-zero
    And kogen-executor-check-all-failures: the lines after the summary line are exactly:
      """
      PASS echo first-ok
      FAIL echo boom-one; echo err-one >&2; exit 3
      PASS echo middle-ok
      FAIL printf boom-two; exit 1
      """
    And kogen-executor-check-all-failures: the output above the summary under the fail line for "echo boom-one; echo err-one >&2; exit 3" is exactly:
      """
      boom-one
      err-one
      """
    And kogen-executor-check-all-failures: the output above the summary under the fail line for "printf boom-two; exit 1" is exactly:
      """
      boom-two
      """
    And kogen-executor-check-all-failures: no fail line appears above the summary for the command "echo middle-ok"

  Scenario: Later commands still run
    Given kogen-executor-check-all-failures: a scratch copy of the Makefile and its script with recording stand-ins for gofmt and go
    When kogen-executor-check-all-failures: make check is run there and gofmt reports an unformatted file
    Then kogen-executor-check-all-failures: the command exits non-zero
    And kogen-executor-check-all-failures: the recorded commands are:
      """
      gofmt -l .
      GOFLAGS= go build ./...
      GOFLAGS= go vet ./...
      GOFLAGS=-trimpath go test ./...
      """
    And kogen-executor-check-all-failures: the lines after the summary line are exactly:
      """
      FAIL test -z "$(gofmt -l .)"
      PASS go build ./...
      PASS go vet ./...
      PASS GOFLAGS=-trimpath go test ./...
      """
