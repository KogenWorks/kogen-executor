Feature: One make check entry point

  This feature adds a Makefile with a check target that runs the repository's four checks in order and stops at the first failure, and a README sentence that names it.

  Scenario: `make check` runs the listed checks in order
    When executor-make-check-entry: make -n check is run at the repository root
    Then executor-make-check-entry: it prints exactly these commands in order:
      """
      test -z "$(gofmt -l .)"
      go build ./...
      go vet ./...
      GOFLAGS=-trimpath go test ./...
      """
    When executor-make-check-entry: make -n check is run in a scratch directory that holds a file named check
    Then executor-make-check-entry: it prints exactly these commands in order:
      """
      test -z "$(gofmt -l .)"
      go build ./...
      go vet ./...
      GOFLAGS=-trimpath go test ./...
      """

  Scenario: It stops at the first failure
    Given executor-make-check-entry: a scratch directory with recording stand-ins for gofmt and go
    When executor-make-check-entry: make check is run there and gofmt reports an unformatted file
    Then executor-make-check-entry: make exits non-zero and the recorded commands are:
      """
      gofmt -l .
      """
    When executor-make-check-entry: make check is run there and go vet fails
    Then executor-make-check-entry: make exits non-zero and the recorded commands are:
      """
      gofmt -l .
      GOFLAGS= go build ./...
      GOFLAGS= go vet ./...
      """
    When executor-make-check-entry: make check is run there and every command succeeds
    Then executor-make-check-entry: make exits zero and the recorded commands are:
      """
      gofmt -l .
      GOFLAGS= go build ./...
      GOFLAGS= go vet ./...
      GOFLAGS=-trimpath go test ./...
      """

  Scenario: The README names it
    Then executor-make-check-entry: README.md tells the reader to run make check before finishing a change

  Scenario: Nothing else changes
    Then executor-make-check-entry: the file ".kogen/project.yaml" has SHA-256 "5f4240670f46fa1b97fe56053f83183748783decaaf648ddb58562e34e5af0ba"
