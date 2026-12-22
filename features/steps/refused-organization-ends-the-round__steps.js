'use strict';
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');

const TEST = 'TestRefusedOrgCapture';
const OUTPUT = 'REFUSED_ORG_RESULT=';

// The capture runs rounds of the real claude-code adapter against the stand-in agent program
// (newHarness, roleHarness, fakeConfig, fastBackoff) and prints per-case outcomes as JSON.
// It is added with `go test -overlay`: nothing is written in the checkout.
const source = String.raw`package claudecode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/conformance"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestRefusedOrgCapture(t *testing.T) {
	fastBackoff(t)
	var cases []struct {
		Role           string         ` + "`json:\"role\"`" + `
		AssistantError string         ` + "`json:\"assistant_error\"`" + `
		Result         map[string]any ` + "`json:\"result\"`" + `
		NoCall         bool           ` + "`json:\"no_call\"`" + `
		Token          string         ` + "`json:\"token\"`" + `
		Auth           string         ` + "`json:\"auth\"`" + `
	}
	if err := json.Unmarshal([]byte(os.Getenv("REFUSED_ORG_INPUT")), &cases); err != nil {
		t.Fatal(err)
	}
	rows := make([]map[string]any, 0, len(cases))
	for _, tc := range cases {
		role := tc.Role
		if role == "" {
			role = executor.RoleBuild
		}
		rs := finishRound
		if tc.NoCall {
			rs = conformance.RoundScript{End: "no_call", Claim: "ignored model text"}
		} else if role != executor.RoleBuild {
			rs = structuredRound("{}")
		}
		cfg := fakeConfig{
			Script:         oneRound(rs),
			AssistantError: tc.AssistantError,
			Result:         tc.Result,
			Auth:           tc.Auth,
		}
		h := roleHarness(t, role, cfg)
		opts := h.f.options()
		opts.Token = tc.Token
		s, err := h.start(opts)
		if err != nil {
			t.Fatal(err)
		}
		res, rerr := s.Round(t.Context(), executor.Input{})
		s.Close()
		starts := 0
		if b, err := os.ReadFile(filepath.Join(h.f.cfg.State, "calls")); err == nil {
			starts, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
		errStr, detail := "", ""
		if rerr != nil {
			if e, ok := sys.AsError(rerr); ok {
				errStr = e.Class + "/" + e.Reason
				detail = e.Detail
			} else {
				errStr = rerr.Error()
			}
		}
		rows = append(rows, map[string]any{
			"role":          role,
			"error":         errStr,
			"detail":        detail,
			"ending":        string(res.Ending),
			"claim":         res.Claim,
			"starts":        starts,
			"retries":       len(h.eventsNamed("executor_round_retry")),
			"failed_events": h.eventsNamed("executor_round_failed"),
		})
	}
	b, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("REFUSED_ORG_RESULT=" + string(b))
}
`;

function capture(cases) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'refused-org-'));
  try {
    const file = path.join(dir, 'capture_test.go');
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(file, source);
    const target = path.resolve('executor/claudecode/refused_org_capture_test.go');
    fs.writeFileSync(overlay, JSON.stringify({ Replace: { [target]: file } }));
    const args = ['test', '-count=1', '-v', '-overlay', overlay, '-run', `^${TEST}$`, './executor/claudecode'];
    const env = { ...process.env, REFUSED_ORG_INPUT: JSON.stringify(cases) };
    const r = spawnSync('go', args, { encoding: 'utf8', timeout: 110000, env });
    const ran = `${TEST}: go ${args.join(' ')}; outcome ${r.status} ${r.error || ''}\n${r.stdout}${r.stderr}`;
    assert.equal(r.status, 0, ran);
    const rows = r.stdout.split('\n').filter(l => l.startsWith(OUTPUT));
    assert.equal(rows.length, 1, `absent, skipped or ran zero times: ${ran}`);
    return JSON.parse(rows[0].slice(OUTPUT.length));
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

const show = v => JSON.stringify(v);

function everyFailsAs(rows, want) {
  assert.ok(rows.length > 0, 'no captured rounds');
  for (const row of rows) {
    assert.equal(row.error, want, `role ${row.role}: error got ${show(row.error)}, want ${show(want)} (detail ${show(row.detail)})`);
  }
}

function everyDetailIs(rows, want) {
  assert.ok(rows.length > 0, 'no captured rounds');
  for (const row of rows) {
    assert.equal(row.detail, want, `role ${row.role}: error detail got ${show(row.detail)}, want ${show(want)}`);
    const evs = row.failed_events || [];
    assert.equal(evs.length, 1, `role ${row.role}: executor_round_failed events got ${show(evs)}, want one`);
    assert.equal(evs[0].detail, want, `role ${row.role}: event detail got ${show(evs[0].detail)}, want ${show(want)}`);
  }
}

function everyStartsAndRetries(rows, starts, retries) {
  assert.ok(rows.length > 0, 'no captured rounds');
  for (const row of rows) {
    assert.equal(row.starts, starts, `role ${row.role}: starts got ${row.starts}, want ${starts}`);
    assert.equal(row.retries, retries, `role ${row.role}: executor_round_retry events got ${row.retries}, want ${retries}`);
  }
}

function succeedsWithEnding(rows, ending) {
  assert.equal(rows.length, 1, `captured rounds got ${rows.length}, want 1`);
  const row = rows[0];
  assert.equal(row.error, '', `round error got ${show(row.error)}, want none (detail ${show(row.detail)})`);
  assert.equal(row.ending, ending, `ending got ${show(row.ending)}, want ${show(ending)}`);
}

function claimIs(rows, want) {
  assert.equal(rows.length, 1, `captured rounds got ${rows.length}, want 1`);
  assert.equal(rows[0].claim, want, `claim got ${show(rows[0].claim)}, want ${show(want)}`);
}

function errorResult(fields) {
  return { is_error: true, subtype: 'success', ...fields };
}

if (require.main !== module) {
  const { When, Then } = require('@cucumber/cucumber');
  const P = 'refused-organization-ends-the-round: ';
  const slow = { timeout: 120000 };

  When(P + 'rounds run for roles {string}, {string} and {string} with assistant error {string} and error result:', slow, function (r1, r2, r3, assistantError, doc) {
    const res = errorResult(JSON.parse(doc));
    this.refusedOrgRows = capture([r1, r2, r3].map(role => ({ role, assistant_error: assistantError, result: res })));
  });

  When(P + 'a round runs with assistant error {string} and error result:', slow, function (assistantError, doc) {
    this.refusedOrgRows = capture([{ role: 'build', assistant_error: assistantError, result: errorResult(JSON.parse(doc)) }]);
  });

  When(P + 'rounds run with these inputs:', slow, function (doc) {
    this.refusedOrgRows = capture(JSON.parse(doc));
  });

  When(P + 'a round runs with assistant error {string} and a success result', slow, function (assistantError) {
    this.refusedOrgRows = capture([{ role: 'build', assistant_error: assistantError }]);
  });

  When(P + 'a round ends with subtype {string}', slow, function (subtype) {
    assert.equal(subtype, 'error_max_turns', `unsupported subtype ${show(subtype)}`);
    this.refusedOrgRows = capture([{ role: 'build', no_call: true }]);
  });

  When(P + 'a round runs without an assistant error and with error result:', slow, function (doc) {
    this.refusedOrgRows = capture([{ role: 'build', result: errorResult(JSON.parse(doc)) }]);
  });

  Then(P + 'every round fails as {string}', function (want) { everyFailsAs(this.refusedOrgRows, want); });
  Then(P + 'the round fails as {string}', function (want) { everyFailsAs(this.refusedOrgRows, want); });
  Then(P + 'the detail of every error and executor_round_failed event is:', function (doc) { everyDetailIs(this.refusedOrgRows, doc); });
  Then(P + 'every round started the agent program {int} time and emitted {int} executor_round_retry events', function (starts, retries) {
    everyStartsAndRetries(this.refusedOrgRows, starts, retries);
  });
  Then(P + 'the round succeeds with ending {string}', function (ending) { succeedsWithEnding(this.refusedOrgRows, ending); });
  Then(P + 'the claim is:', function (doc) { claimIs(this.refusedOrgRows, doc); });
} else {
  // Observer control using real unchanged rounds plus known-good/known-bad rows for new behavior.
  const orgDetail = 'The organization disabled Claude subscription access for Claude Code (oauth_org_not_allowed). Ask the organization administrator to review access.';
  const turnClaim = 'Claude Code reported a turn limit for this round.';
  const realRows = capture([
    { role: 'build', result: errorResult({ terminal_reason: 'api_error', api_error_status: 503, result: 'made-up answer' }) },
    { role: 'build', no_call: true },
  ]);
  everyFailsAs([realRows[0]], 'executor/provider_unavailable');
  succeedsWithEnding([realRows[1]], 'no_call');

  const goodOrg = [{
    ...structuredClone(realRows[0]),
    error: 'executor/auth_refused',
    detail: orgDetail,
    starts: 1,
    retries: 0,
    failed_events: [{ event: 'executor_round_failed', reason: 'auth_refused', detail: orgDetail }],
  }];
  const goodTurn = [{ ...structuredClone(realRows[1]), claim: turnClaim }];

  everyFailsAs(goodOrg, 'executor/auth_refused');
  everyDetailIs(goodOrg, orgDetail);
  everyStartsAndRetries(goodOrg, 1, 0);
  succeedsWithEnding(goodTurn, 'no_call');
  claimIs(goodTurn, turnClaim);

  if (process.argv[2] === 'good') {
    console.log('observer accepted');
  } else {
    const rejects = fn => assert.throws(fn, assert.AssertionError);
    rejects(() => everyFailsAs([realRows[0]], 'executor/auth_refused'));
    rejects(() => everyDetailIs([{ ...goodOrg[0], detail: orgDetail + ' extra' }], orgDetail));
    rejects(() => everyDetailIs([{ ...goodOrg[0], failed_events: [] }], orgDetail));
    rejects(() => everyDetailIs([{ ...goodOrg[0], failed_events: [{ detail: 'wrong' }] }], orgDetail));
    rejects(() => everyStartsAndRetries([{ ...goodOrg[0], starts: 2 }], 1, 0));
    rejects(() => everyStartsAndRetries([{ ...goodOrg[0], retries: 1 }], 1, 0));
    rejects(() => succeedsWithEnding([{ ...goodTurn[0], error: 'executor/failed' }], 'no_call'));
    rejects(() => succeedsWithEnding([{ ...goodTurn[0], ending: 'finish' }], 'no_call'));
    rejects(() => claimIs([realRows[1]], turnClaim));
    console.log('observer rejected mutations');
    process.exitCode = 1;
  }
}
