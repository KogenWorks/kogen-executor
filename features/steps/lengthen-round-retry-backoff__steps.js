'use strict';
const fs = require('node:fs'), path = require('node:path'), assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');

// The Go capture runs in a scratch copy of package claudecode inside the checkout, so no tracked file changes.
// With Default set it reads the package's own backoff list; otherwise it replaces each entry of that list
// by a millisecond entry (1 ms, 2 ms, 3 ms and so on, as many as the package's list has) before running the
// real Round method against the fake Claude binary, so the number of runs is the one the shipped list allows.
const source = String.raw`package claudecode

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestBackoffCapture(t *testing.T) {
	var in struct {
		Default  bool
		Result   map[string]any
		ResultOn []int
	}
	if err := json.Unmarshal([]byte(os.Getenv("LRB_INPUT")), &in); err != nil {
		t.Fatal(err)
	}
	row := map[string]any{"error": "", "class": "", "reason": "", "detail": "", "ending": "", "starts": "", "backoff_ms": []int64{}, "retries": []map[string]any{}, "failed": []map[string]any{}}
	if in.Default {
		for _, d := range blockedBackoff {
			row["backoff_ms"] = append(row["backoff_ms"].([]int64), d.Milliseconds())
		}
	} else {
		old := blockedBackoff
		fast := make([]time.Duration, len(blockedBackoff))
		for i := range fast {
			fast[i] = time.Duration(i+1) * time.Millisecond
		}
		blockedBackoff = fast
		defer func() { blockedBackoff = old }()
		h := newHarness(t, fakeConfig{Script: oneRound(finishRound), Result: in.Result, ResultOn: in.ResultOn})
		s := h.startOK()
		res, err := s.Round(t.Context(), executor.Input{})
		calls, _ := os.ReadFile(h.f.cfg.State + "/calls")
		pick := func(name string) []map[string]any {
			out := []map[string]any{}
			for _, e := range h.eventsNamed(name) {
				m := map[string]any{}
				for _, k := range []string{"reason", "attempt", "wait_ms", "detail"} {
					if v, ok := e[k]; ok {
						m[k] = v
					}
				}
				out = append(out, m)
			}
			return out
		}
		row["ending"], row["starts"] = res.Ending, strings.TrimSpace(string(calls))
		row["retries"], row["failed"] = pick("executor_round_retry"), pick("executor_round_failed")
		if err != nil {
			e, ok := sys.AsError(err)
			if !ok {
				t.Fatal(err)
			}
			row["error"], row["class"], row["reason"], row["detail"] = err.Error(), e.Class, e.Reason, e.Detail
		}
	}
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("LRB_CAPTURE=" + string(b))
}
`;

const overloaded = { is_error: true, terminal_reason: 'api_error', result: 'API Error: 529 overloaded_error' };
const MODES = {
  'the default list': { Default: true },
  'the first four runs are overloaded and the fifth run succeeds': { Result: overloaded, ResultOn: [1, 2, 3, 4] },
  'every run is overloaded': { Result: overloaded, ResultOn: [] },
  'the first run is overloaded and the second run succeeds': { Result: overloaded, ResultOn: [1] },
};

function capture(mode) {
  const dir = fs.mkdtempSync(path.join(process.cwd(), '.backoff-capture-'));
  const pkg = './' + path.basename(dir), name = 'TestBackoffCapture';
  try {
    for (const n of fs.readdirSync('executor/claudecode').filter(n => n.endsWith('.go'))) fs.copyFileSync('executor/claudecode/' + n, path.join(dir, n));
    fs.writeFileSync(path.join(dir, 'backoff_capture_test.go'), source);
    const args = ['test', '-count=1', '-v', '-run', '^' + name + '$', pkg];
    const r = spawnSync('go', args, { encoding: 'utf8', timeout: 110000, env: { ...process.env, LRB_INPUT: JSON.stringify(mode) } });
    const out = r.stdout + r.stderr, diagnostic = `${name}: go ${args.join(' ')} outcome ${r.status}: ${r.error || ''}\n${out}`;
    assert.equal(r.status, 0, diagnostic);
    assert.ok(out.includes('--- PASS: ' + name + ' ('), diagnostic + ' absent, skipped or ran zero times');
    const rows = r.stdout.split('\n').filter(l => l.startsWith('LRB_CAPTURE='));
    assert.equal(rows.length, 1, diagnostic + ' missing capture');
    return JSON.parse(rows[0].slice('LRB_CAPTURE='.length));
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}

const ctx = row => '\n' + JSON.stringify(row);
function defaultList(row, minutes) {
  assert.deepEqual(row.backoff_ms, minutes.map(m => m * 60000), 'default backoff list in milliseconds' + ctx(row));
}
function succeeded(row, ending) {
  assert.equal(row.error, '', 'round returns no error' + ctx(row));
  assert.equal(row.ending, ending, 'ending' + ctx(row));
}
function failedAs(row, want, diagnostic) {
  assert.equal(row.class + '/' + row.reason, want, 'error classification' + ctx(row));
  assert.ok(row.detail.includes(diagnostic), `detail names ${diagnostic}` + ctx(row));
}
function started(row, n) { assert.equal(row.starts, String(n), 'fake binary starts' + ctx(row)); }
function failedEvent(row, reason, detail) {
  assert.equal(row.failed.length, 1, 'round failed events' + ctx(row));
  assert.equal(row.failed[0].reason, reason, 'failed event reason' + ctx(row));
  assert.ok(String(row.failed[0].detail).includes(detail), `failed event detail names ${detail}` + ctx(row));
}
function onlyRetry(row, reason, attempt) {
  assert.equal(row.retries.length, 1, 'round retry events' + ctx(row));
  assert.equal(row.retries[0].reason, reason, 'retry event reason' + ctx(row));
  assert.equal(row.retries[0].attempt, attempt, 'retry event attempt' + ctx(row));
}
function fourthRetry(row, attempt) {
  assert.ok(row.retries.length >= 4, 'a fourth round retry event' + ctx(row));
  assert.equal(row.retries[3].attempt, attempt, 'fourth retry event attempt' + ctx(row));
}
function waits(row, list) {
  assert.deepEqual(row.retries.map(e => e.wait_ms), list, 'retry event wait_ms in order' + ctx(row));
}

if (require.main !== module) {
  const { When, Then } = require('@cucumber/cucumber');
  const P = 'lengthen-round-retry-backoff: ';
  When(P + 'a round runs where {string}', { timeout: 120000 }, function (what) {
    assert.ok(MODES[what], 'known fixture ' + what);
    this.lrbRow = capture(MODES[what]);
  });
  Then(P + 'the default backoff list is 1, 2, 4 and 8 minutes in order', function () { defaultList(this.lrbRow, [1, 2, 4, 8]); });
  Then(P + 'the round returns a result with ending {string} and no error', function (ending) { succeeded(this.lrbRow, ending); });
  Then(P + 'the round fails as {string} with a detail containing {string}', function (want, detail) { failedAs(this.lrbRow, want, detail); });
  Then(P + 'the fake binary was started {int} time(s)', function (n) { started(this.lrbRow, n); });
  Then(P + 'the stream log has 1 round failed event with reason {string} and a detail containing {string}', function (reason, detail) { failedEvent(this.lrbRow, reason, detail); });
  Then(P + 'the stream log has exactly 1 round retry event, with reason {string} and attempt {int}', function (reason, attempt) { onlyRetry(this.lrbRow, reason, attempt); });
  Then(P + 'the stream log has a fourth round retry event with attempt {int}', function (attempt) { fourthRetry(this.lrbRow, attempt); });
  Then(P + 'the round retry events carry wait_ms {int}, {int}, {int} and {int} in order', function (a, b, c, d) { waits(this.lrbRow, [a, b, c, d]); });
} else {
  // Observer controls: the same assertions accept a known-good row and reject each mutation.
  const good = {
    error: 'executor/provider_unavailable: Claude Code provider unavailable: API Error: 529 overloaded_error',
    class: 'executor', reason: 'provider_unavailable', detail: 'Claude Code provider unavailable: API Error: 529 overloaded_error',
    ending: '', starts: '5', backoff_ms: [60000, 120000, 240000, 480000],
    retries: [2, 3, 4, 5].map(a => ({ reason: 'provider_unavailable', attempt: a, wait_ms: a - 1 })),
    failed: [{ reason: 'provider_unavailable', detail: 'Claude Code provider unavailable: API Error: 529 overloaded_error' }],
  };
  const check = r => {
    defaultList(r, [1, 2, 4, 8]);
    failedAs(r, 'executor/provider_unavailable', '529');
    failedEvent(r, 'provider_unavailable', '529');
    started(r, 5);
    fourthRetry(r, 5);
    waits(r, [1, 2, 3, 4]);
  };
  check(good);
  succeeded({ error: '', ending: 'finish' }, 'finish');
  onlyRetry({ retries: [{ reason: 'provider_unavailable', attempt: 2 }] }, 'provider_unavailable', 2);
  if (process.argv[2] === 'good') console.log('observer accepted');
  else {
    const mutations = [
      r => r.backoff_ms = [60000, 120000], r => r.backoff_ms = [60000, 120000, 180000, 240000], r => r.backoff_ms = [120000, 240000, 480000, 960000],
      r => r.reason = 'failed', r => r.class = 'candidate', r => r.detail = 'Claude Code reported an error result',
      r => r.starts = '4', r => r.starts = '6', r => r.retries.pop(), r => r.retries[3].attempt = 4,
      r => r.retries.forEach(e => e.wait_ms = 1),
      r => r.failed.push(r.failed[0]), r => r.failed = [], r => r.failed[0].reason = 'failed', r => r.failed[0].detail = 'x',
    ];
    for (const m of mutations) { const bad = structuredClone(good); m(bad); assert.throws(() => check(bad)); }
    assert.throws(() => succeeded({ error: 'executor/provider_unavailable', ending: '' }, 'finish'));
    assert.throws(() => succeeded({ error: '', ending: 'other' }, 'finish'));
    assert.throws(() => onlyRetry({ retries: [{ reason: 'provider_unavailable', attempt: 1 }] }, 'provider_unavailable', 2));
    assert.throws(() => onlyRetry({ retries: [{ reason: 'provider_blocked', attempt: 2 }] }, 'provider_unavailable', 2));
    assert.throws(() => onlyRetry({ retries: [] }, 'provider_unavailable', 2));
    assert.throws(() => onlyRetry({ retries: [{ reason: 'provider_unavailable', attempt: 2 }, { reason: 'provider_unavailable', attempt: 3 }] }, 'provider_unavailable', 2));
    console.log('observer rejected'); process.exitCode = 1;
  }
}
