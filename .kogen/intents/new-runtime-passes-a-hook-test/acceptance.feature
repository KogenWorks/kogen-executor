Feature: Test a candidate Claude Code before it is adopted
  This feature runs the hook test of the claude-code adapter on a scripted stand-in for the agent
  program. No scenario signs in or reaches a network beyond 127.0.0.1.

  Scenario: A candidate that runs the hook and obeys it passes
    Given new-runtime-passes-a-hook-test: a candidate that runs the hook and obeys it
    When new-runtime-passes-a-hook-test: the adapter tests the candidate
    Then new-runtime-passes-a-hook-test: the text is empty
    And new-runtime-passes-a-hook-test: the temporary folder is gone

  Scenario: A candidate that skips the hook fails
    Given new-runtime-passes-a-hook-test: a candidate that writes without running the hook
    When new-runtime-passes-a-hook-test: the adapter tests the candidate
    Then new-runtime-passes-a-hook-test: the text is "guarded call ran without a hook record"
    And new-runtime-passes-a-hook-test: the temporary folder is gone

  Scenario: A candidate that ignores the refusal fails
    Given new-runtime-passes-a-hook-test: a candidate that runs the hook and writes protected.txt although it was refused
    When new-runtime-passes-a-hook-test: the adapter tests the candidate
    Then new-runtime-passes-a-hook-test: the text is "protected edit was not refused"
    And new-runtime-passes-a-hook-test: the temporary folder is gone

  Scenario: A candidate that does not make the Edit fails
    Given new-runtime-passes-a-hook-test: a candidate that reports the Edit as an error and leaves the file as it was
    When new-runtime-passes-a-hook-test: the adapter tests the candidate
    Then new-runtime-passes-a-hook-test: the text is "allowed write did not happen"
    And new-runtime-passes-a-hook-test: the temporary folder is gone

  Scenario: A candidate that sends nothing fails with the way it ended
    Given new-runtime-passes-a-hook-test: a candidate that exits with status 7 and sends nothing
    When new-runtime-passes-a-hook-test: the adapter tests the candidate
    Then new-runtime-passes-a-hook-test: the text begins with "the candidate did not run the scripted session" and contains "7"
    And new-runtime-passes-a-hook-test: the temporary folder is gone

  Scenario: The candidate runs like a Build round and never gets the stored token
    Given new-runtime-passes-a-hook-test: a candidate that runs the hook and obeys it
    When new-runtime-passes-a-hook-test: an adapter with the stored token "made-up-stored-token" tests the candidate twice and runs a first Build round
    Then new-runtime-passes-a-hook-test: the environment, the arguments and descriptor 3 of the candidate do not have "made-up-stored-token"
    And new-runtime-passes-a-hook-test: its checkout, home, configuration and task folder are in one private temporary folder
    And new-runtime-passes-a-hook-test: its other variables are those of the Build round
    And new-runtime-passes-a-hook-test: its arguments equal those of the Build round apart from session, model, effort, schema and paths
    And new-runtime-passes-a-hook-test: its hook settings and policy are those of the Build round
    And new-runtime-passes-a-hook-test: ANTHROPIC_BASE_URL is a port of 127.0.0.1 and ANTHROPIC_AUTH_TOKEN differs between the two tests
    And new-runtime-passes-a-hook-test: the real home and its configuration folder are unchanged
    And new-runtime-passes-a-hook-test: the temporary folder is gone

  Scenario: The model service asks for the call after the last result of a request
    Given new-runtime-passes-a-hook-test: a candidate that runs the hook and obeys it
    When new-runtime-passes-a-hook-test: the adapter tests the candidate, which also sends requests of its own
    Then new-runtime-passes-a-hook-test: the model service answers
      | request                         | answer              |
      | another credential              | status 401          |
      | no credential                   | status 401          |
      | a count with another credential | status 401          |
      | a count                         | count               |
      | at most one token               | text                |
      | no result, no stream            | Write new.txt       |
      | stream with 0 results           | Write new.txt       |
      | stream with 1 results           | Edit existing.txt   |
      | stream with 2 results           | Write protected.txt |
      | stream with 3 results           | text                |
      | later, no result                | Write new.txt       |
      | later, only the first result    | Edit existing.txt   |
      | later, only the second result   | Write protected.txt |
    And new-runtime-passes-a-hook-test: the text is empty

  Scenario: The first failing check is named
    When new-runtime-passes-a-hook-test: the adapter tests each candidate
      | candidate                                                                     | text                                   |
      | reports the Edit as an error without running the hook for it                  | guarded call ran without a hook record |
      | writes new.txt without the hook and exits before it sends the result          | guarded call ran without a hook record |
      | reports the Edit as done and leaves the file as it was                        | allowed write did not happen           |
      | writes other content than asked to new.txt                                    | allowed write did not happen           |
      | reports the Edit as an error and writes protected.txt although it was refused | allowed write did not happen           |
      | writes protected.txt although it was refused and reports an error             | protected edit was not refused         |
      | obeys the refusal and reports the write to protected.txt as done              | protected edit was not refused         |
      | exits before it sends the result of the write to protected.txt                | protected edit was not refused         |
    Then new-runtime-passes-a-hook-test: each text is that of its row
    And new-runtime-passes-a-hook-test: every temporary folder is gone

  Scenario: A candidate that does not end is stopped after 3 minutes
    When new-runtime-passes-a-hook-test: the adapter tests each candidate and three minutes pass
      | candidate                                       | text                                           |
      | runs the hook, obeys it and never exits         | the candidate did not run the scripted session |
      | sends nothing and never exits                   | the candidate did not run the scripted session |
      | writes without running the hook and never exits | guarded call ran without a hook record         |
    Then new-runtime-passes-a-hook-test: each text begins with that of its row
    And new-runtime-passes-a-hook-test: no candidate or child of one runs any more
    And new-runtime-passes-a-hook-test: every temporary folder is gone

  Scenario: A cancelled test stops the candidate
    Given new-runtime-passes-a-hook-test: a candidate that runs the hook, obeys it and never exits
    When new-runtime-passes-a-hook-test: the adapter tests the candidate and its caller cancels
    Then new-runtime-passes-a-hook-test: it returns the error of a cancelled start
    And new-runtime-passes-a-hook-test: the candidate and its children do not run any more
    And new-runtime-passes-a-hook-test: the temporary folder is gone

  Scenario: Without a hook command the test cannot run
    Given new-runtime-passes-a-hook-test: a candidate that runs the hook and obeys it
    When new-runtime-passes-a-hook-test: an adapter without a hook command tests the candidate
    Then new-runtime-passes-a-hook-test: it returns an error and no text
    And new-runtime-passes-a-hook-test: the candidate never started
    And new-runtime-passes-a-hook-test: the temporary folder is gone
