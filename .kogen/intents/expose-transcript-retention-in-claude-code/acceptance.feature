Feature: Expose transcript retention in Claude Code
  This feature selects the existing transcript pruning age policy through public adapter options.
  Local preflight fixtures perform no model calls and use no credentials.

  Background:
    Given expose-transcript-retention-in-claude-code: the Go module dependencies are available

  Scenario: Default age policy
    Given expose-transcript-retention-in-claude-code: a local fake runtime and a transcript aged 48 hours
    When expose-transcript-retention-in-claude-code: Start runs with the retention option omitted
    Then expose-transcript-retention-in-claude-code: the transcript is absent after a successful Start

  Scenario: Supplied retention period
    Given expose-transcript-retention-in-claude-code: a local fake runtime and a transcript aged 48 hours
    When expose-transcript-retention-in-claude-code: Start runs with a retention period of 72 hours
    Then expose-transcript-retention-in-claude-code: the transcript is present after a successful Start
    Given expose-transcript-retention-in-claude-code: a local fake runtime and a transcript aged 96 hours
    When expose-transcript-retention-in-claude-code: Start runs with a retention period of 72 hours
    Then expose-transcript-retention-in-claude-code: the transcript is absent after a successful Start

  Scenario: Retention disabled
    Given expose-transcript-retention-in-claude-code: a local fake runtime and a transcript aged 720 hours
    When expose-transcript-retention-in-claude-code: Start runs with retention explicitly disabled by a zero duration
    Then expose-transcript-retention-in-claude-code: the transcript is present after a successful Start without a pruning report

  Scenario: Project checks
    Then expose-transcript-retention-in-claude-code: the mandatory configured verification requires every project check:
      | name    | command                             |
      | format  | test -z "$(gofmt -l .)"              |
      | compile | go build ./...                      |
      | vet     | go vet ./...                        |
      | go-test | GOFLAGS=-trimpath go test ./...      |
