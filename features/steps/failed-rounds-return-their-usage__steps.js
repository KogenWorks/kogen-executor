'use strict';
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');

const TEST = 'TestFailedRoundReturnedResultCapture';
const OUTPUT = 'FAILED_ROUND_RETURNED_RESULT=';

// The capture runs rounds of the real adapter against the stand-in agent program of the package's
// own tests (newHarness, fakeConfig) and prints what the last Round call returned, next to the
// round's executor_round_failed event. It is added with `go test -overlay`: nothing is written in
// the checkout.
const source = String.raw`package claudecode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestFailedRoundReturnedResultCapture(t *testing.T) {
	var in struct {
		Config fakeConfig
		Rounds int
	}
	if err := json.Unmarshal([]byte(os.Getenv("FAILED_ROUND_INPUT")), &in); err != nil {
		t.Fatal(err)
	}
	old := blockedBackoff
	blockedBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { blockedBackoff = old }()
	in.Config.Script = oneRound(finishRound)
	h := newHarness(t, in.Config)
	s := h.startOK()
	for i := 1; i < in.Rounds; i++ {
		if _, err := s.Round(t.Context(), executor.Input{Feedback: fmt.Sprint("feedback ", i)}); err != nil {
			t.Fatalf("round %d before the last one: %v", i, err)
		}
	}
	res, err := s.Round(t.Context(), executor.Input{Feedback: "last"})
	row := map[string]any{"error": "", "events": h.eventsNamed("executor_round_failed")}
	if err != nil {
		e, ok := sys.AsError(err)
		if !ok {
			t.Fatalf("untyped round error: %v", err)
		}
		row["error"] = e.Class + "/" + e.Reason
	}
	calls, err := os.ReadFile(filepath.Join(h.f.cfg.State, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	row["runs"] = strings.TrimSpace(string(calls))
	u := res.Usage
	row["usage"] = map[string]any{"input": u.Input, "cached": u.Cached, "cache_write": u.CacheWrite, "output": u.Output,
		"reasoning": u.Reasoning, "cost_usd": u.CostUSD, "state": u.State, "source": u.Source, "model": u.Model}
	delivered := []string{}
	for _, f := range []struct {
		name string
		set  bool
	}{{"ending", res.Ending != ""}, {"claim", res.Claim != ""}, {"structured", res.Structured != nil},
		{"blocker", res.Blocker != nil}, {"handle", res.Handle != (executor.Handle{})}} {
		if f.set {
			delivered = append(delivered, f.name)
		}
	}
	row["delivered"] = delivered
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("FAILED_ROUND_RETURNED_RESULT=" + string(b))
}
`;

const EMPTY = { input: null, cached: null, cache_write: null, output: null, reasoning: null, cost_usd: null, state: '', source: '', model: '' };

function capture(config, rounds = 1) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'failed-round-'));
  try {
    const file = path.join(dir, 'capture_test.go');
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(file, source);
    const target = path.resolve('executor/claudecode/failed_round_returned_result_capture_test.go');
    fs.writeFileSync(overlay, JSON.stringify({ Replace: { [target]: file } }));
    const args = ['test', '-count=1', '-v', '-overlay', overlay, '-run', `^${TEST}$`, './executor/claudecode'];
    const env = { ...process.env, FAILED_ROUND_INPUT: JSON.stringify({ Config: config, Rounds: rounds }) };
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

const show = row => JSON.stringify(row);
function failsWith(row, want) {
  assert.equal(row.error, want, `error of the round: got ${row.error}, want ${want}: ${show(row)}`);
  assert.equal(row.events.length, 1, `exactly one executor_round_failed event: ${show(row)}`);
}
function returnsUsage(row, want) {
  assert.deepStrictEqual(row.usage, want, `returned usage: got ${show(row.usage)}, want ${show(want)}`);
}
function sameAsEvent(row) {
  assert.ok(row.events[0].usage, `the executor_round_failed event has usage: ${show(row)}`);
  assert.deepStrictEqual(row.usage, row.events[0].usage, `returned usage: got ${show(row.usage)}, want the event's ${show(row.events[0].usage)}`);
}
function deliversNothing(row) {
  assert.deepStrictEqual(row.delivered, [], `fields set besides the usage: got ${show(row.delivered)}, want none`);
}
function returnsEmpty(row) {
  assert.ok(!('usage' in row.events[0]), `the executor_round_failed event has no usage: ${show(row)}`);
  returnsUsage(row, EMPTY);
  deliversNothing(row);
}
function documented(section, sentence) {
  const lines = fs.readFileSync('docs/executor-contract.md', 'utf8').split('\n');
  const start = lines.indexOf(`## ${section}`);
  assert.ok(start >= 0, `docs/executor-contract.md has the section "${section}"`);
  const length = lines.slice(start + 1).findIndex(l => /^#{1,6} /.test(l));
  const text = lines.slice(start + 1, length < 0 ? undefined : start + 1 + length).join(' ').replace(/\s+/g, ' ');
  assert.ok(text.toLowerCase().includes(sentence.toLowerCase()), `section "${section}": got ${text}, want it to say: ${sentence}`);
}

if (require.main !== module) {
  const { When, Then } = require('@cucumber/cucumber');
  const P = 'failed-rounds-return-their-usage: ';
  When(P + 'a round runs against the stand-in agent program with this configuration:', { timeout: 120000 }, function (doc) {
    this.failedRound = capture(JSON.parse(doc));
  });
  When(P + 'the second round of a session runs against the stand-in agent program with this configuration:', { timeout: 120000 }, function (doc) {
    this.failedRound = capture(JSON.parse(doc), 2);
  });
  Then(P + 'the round returns the error {string}', function (want) { failsWith(this.failedRound, want); });
  Then(P + 'the agent program ran {int} times', function (want) {
    assert.equal(this.failedRound.runs, String(want), `runs of the agent program: got ${this.failedRound.runs}, want ${want}`);
  });
  Then(P + 'the returned usage is:', function (doc) { returnsUsage(this.failedRound, JSON.parse(doc)); });
  Then(P + 'the returned usage has the same values as the usage of the executor_round_failed event', function () { sameAsEvent(this.failedRound); });
  Then(P + 'the returned ending, claim, structured submission, blocker and handle are empty', function () { deliversNothing(this.failedRound); });
  Then(P + 'the executor_round_failed event has no usage and the returned result is empty', function () { returnsEmpty(this.failedRound); });
  Then(P + 'the section {string} of the executor contract says {string}', function (section, sentence) { documented(section, sentence); });
} else {
  // Observer control on two real failed rounds. Before the change the returned usage is empty, so
  // the known-good row takes it from the event of the same real round.
  const want = { input: 35, cached: 20, cache_write: 5, output: 7, reasoning: null, cost_usd: 0.25, state: 'complete', source: 'harness', model: 'claude-sonnet-5-5' };
  const failed = capture({ result: { subtype: 'success', is_error: true, terminal_reason: 'api_error', total_cost_usd: 0.25,
    usage: { input_tokens: 10, cache_read_input_tokens: 20, cache_creation_input_tokens: 5, output_tokens: 7 } } });
  failed.usage = structuredClone(failed.events[0].usage);
  const silent = capture({ no_result: true });
  const checkFailed = r => { failsWith(r, 'executor/failed'); returnsUsage(r, want); sameAsEvent(r); deliversNothing(r); };
  const checkSilent = r => { failsWith(r, 'executor/protocol'); returnsEmpty(r); };
  checkFailed(failed);
  checkSilent(silent);
  if (process.argv[2] === 'good') console.log('observer accepted');
  else {
    const rejects = (check, row, mutations) => {
      for (const mutate of mutations) {
        const copy = structuredClone(row);
        mutate(copy);
        assert.throws(() => check(copy), assert.AssertionError, `mutation not rejected: ${mutate}`);
      }
    };
    rejects(checkFailed, failed, [
      r => { r.error = ''; },
      r => { r.error = 'executor/usage_limit'; },
      r => { r.events = []; },
      r => { r.usage = structuredClone(EMPTY); },
      r => { r.usage.cost_usd = null; },
      r => { r.usage.cache_write = null; },
      r => { r.usage.reasoning = 0; },
      r => { r.usage.model = ''; },
      r => { r.events[0].usage.output = 8; },
      r => { r.delivered = ['handle']; },
    ]);
    rejects(checkSilent, silent, [
      r => { r.error = 'executor/failed'; },
      r => { r.usage.state = 'unknown'; },
      r => { r.usage.source = 'harness'; },
      r => { r.events[0].usage = structuredClone(EMPTY); },
      r => { r.delivered = ['claim']; },
    ]);
    console.log('observer rejected mutations');
    process.exitCode = 1;
  }
}
