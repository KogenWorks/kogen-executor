Feature: Claude Code adapter

  Scenario: Start validates preflight inputs, scrubs inherited env, and delivers stored token only on fd 3
    Given a fake Claude Code runtime with inherited provider, cloud, nested-session, Git, and benign env vars plus a stored token
    When Start runs with invalid role, bad schema, missing hook command, and refused auth status
    Then invalid inputs fail with executor/unavailable and bad auth routes fail with executor/auth_refused
    When Start and round 1 run for Shape with valid subscription auth
    Then the child receives benign vars, managed Kogen vars, and GIT_OPTIONAL_LOCKS=0 with sensitive env vars stripped
    And the stored token arrives on fd 3 and never appears in child env, emitted events, or round artifacts

  Scenario: Rounds frame roles with targets and no turn limit, resume on round 2, and support lean sessions
    Given a fake Claude Code runtime in a temporary checkout
    When round 1 and round 2 run for Build and a lean round 1 runs for Review
    Then round 1 passes --session-id, --json-schema, --disallowedTools ScheduleWakeup, and a system prompt with target framing without --max-turns
    And FirstPromptBytes matches the exact stdin bytes sent on round 1 and round 2 passes --resume
    And the lean Review round passes --system-prompt, --tools Bash,Read,Edit,Write, --disable-slash-commands, lean env vars, and empty attribution

  Scenario: Repeated identical feedback stops the session while distinct feedback continues and closed or failed sessions refuse rounds
    Given a running Claude Code session on the fake runtime
    When alternating feedbacks run across rounds and then an identical feedback repeats consecutively
    Then alternating feedbacks succeed and the consecutive repeat stops before launching with executor/repeated_failure naming the feedback
    When a session receives empty feedback on round 2 or another round after failing or closing
    Then Round fails with executor/failed without launching Claude Code

  Scenario: PreToolUse hook protects baseline, hard links, git, escapes, artifact dir, and read-only mode while PostToolUse observes
    Given a checkout with protected files, a protected directory, a hard link, an escaping symlink, an artifact directory, and a regular editable file
    When RunHook pretool runs for every denied target, an allowed target, ReadOnly mode, and invalid input, and posttool runs
    Then pretool denies every protected, hard-linked, .git, escaping, artifact-dir, missing-path, and ReadOnly target with PreToolUse deny JSON and sentinel records
    And pretool allows the regular editable file and exits 2 on invalid policy or input
    And posttool logs observed and always exits 0

  Scenario: Stream protocol enforces init gates, hook liveness, structured submissions, and Build blockers
    Given a fake Claude Code runtime scripted for bad init fields, unhooked writes, denied writes that ran, Build blockers, and Review structured output
    When Round executes each scripted stream
    Then non-none apiKeySource fails with executor/auth_refused and bad session_id, permissionMode, mcp_servers, or cwd fails with executor/protocol
    And an unhooked write or a hook-denied write that ran fails with executor/protocol
    And Build blockers return EndBlocker with typed BlockerClaim and Review returns Structured JSON while missing structured_output fails with executor/protocol

  Scenario: Usage maps token totals and cost deltas and errors classify org refusal, context limit, usage limit, and provider trouble
    Given a fake Claude Code runtime scripted for complete, partial, and unknown usage across rounds plus error streams
    When Round runs the usage and error scripts
    Then complete usage sums input, cache_read, and cache_write with CostUSD deltas while partial and unknown states stay accurate
    And oauth_org_not_allowed returns executor/auth_refused, Prompt is too long returns candidate/context_budget_exceeded, hard usage limit returns executor/usage_limit, and 5xx or overload returns executor/provider_unavailable

  Scenario: Transcript retention prunes old files, protects open sessions until Close, and skips pruning when disabled
    Given a Claude Code config directory with old, recent, non-transcript, and symlinked project files
    When Start runs with default retention while another session is open, then that session closes and Start runs again, and another Start disables retention
    Then default retention prunes old unprotected transcripts while keeping recent, non-transcript, symlink, and open-session transcripts
    And closing the open session allows a later Start to prune its old transcript
    And non-positive TranscriptRetention skips pruning without a transcripts report

  Scenario: Update adopts verified candidates, rejects failing hook self-tests, and DailyUpdate never blocks Start
    Given a loopback download origin serving passing, hook-failing, manifest-mismatch, current, and malformed candidate releases
    When claudecode.Update runs against manifest-mismatch, failing, passing, current, malformed, and unreachable origins
    Then manifest size and SHA-256 mismatches fail with environment/claude_code_update_unfinished exit 3 without changing active
    And a failing candidate is removed and recorded in harness.json failed without changing active and is not redownloaded
    And a passing candidate passes the hook self-test, updates active, and is reported by claudecode.Active while present
    And a malformed or unreachable origin returns environment/claude_code_update_unfinished exit 3
    When Start runs with DailyUpdate against an unreachable origin when harness.json is missing, fresh, and older than 24 hours
    Then Start still succeeds, checks only when missing or older than 24 hours, and records the problem in harness.json
