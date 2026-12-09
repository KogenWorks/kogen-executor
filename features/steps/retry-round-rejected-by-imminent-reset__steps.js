'use strict';
const fs = require('node:fs'), path = require('node:path'), assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');

// The Go capture runs in a scratch copy of package claudecode inside the checkout, so no tracked file changes.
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

func TestRetryRejectedImminentCapture(t *testing.T) {
	old := blockedBackoff
	blockedBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { blockedBackoff = old }()
	var in struct {
		Result   map[string]any
		ResultOn []int
		Events   [][]map[string]any
	}
	if err := json.Unmarshal([]byte(os.Getenv("RRI_INPUT")), &in); err != nil {
		t.Fatal(err)
	}
	cfg := fakeConfig{Script: oneRound(finishRound), AssistantError: "rate_limit", Result: in.Result, ResultOn: in.ResultOn, RoundEvents: in.Events}
	h := newHarness(t, cfg)
	s := h.startOK()
	res, err := s.Round(t.Context(), executor.Input{})
	calls, _ := os.ReadFile(h.f.cfg.State + "/calls")
	pick := func(name string) []map[string]any {
		out := []map[string]any{}
		for _, e := range h.eventsNamed(name) {
			m := map[string]any{}
			for _, k := range []string{"reason", "attempt", "detail"} {
				if v, ok := e[k]; ok {
					m[k] = v
				}
			}
			out = append(out, m)
		}
		return out
	}
	row := map[string]any{"error": "", "class": "", "reason": "", "detail": "", "ending": res.Ending, "starts": strings.TrimSpace(string(calls)), "retries": pick("executor_round_retry"), "failed": pick("executor_round_failed")}
	if err != nil {
		e, ok := sys.AsError(err)
		if !ok {
			t.Fatal(err)
		}
		row["error"], row["class"], row["reason"], row["detail"] = err.Error(), e.Class, e.Reason, e.Detail
	}
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("RRI_CAPTURE=" + string(b))
}
`;

const apiError = (text) => ({ is_error: true, subtype: 'success', terminal_reason: 'api_error', result: text });
const now = () => Math.floor(Date.now() / 1000);
// A rejected rate-limit event; resetsAt is epoch seconds, omitted when offset is null.
const rejected = (offset) => {
  const info = { status: 'rejected', rateLimitType: 'five_hour' };
  if (offset !== null) info.resetsAt = now() + offset;
  return { type: 'rate_limit_event', rate_limit_info: info };
};
const every = (text, ...events) => ({ Result: apiError(text), ResultOn: [], Events: [events, events, events] });
const MODES = {
  'the first run ends with the api_error result after a rejected rate-limit event whose reset is 30 seconds ahead and the second run succeeds':
    () => ({ Result: apiError(''), ResultOn: [1], Events: [[rejected(30)]] }),
  'every run ends with the api_error result after a rejected rate-limit event whose reset time is already in the past':
    () => every('', rejected(-60)),
  'every run ends with the api_error result after a rejected rate-limit event whose reset is one hour ahead':
    () => every('', rejected(3600)),
  'every run ends with the api_error result after a rejected rate-limit event whose reset is 150 seconds ahead':
    () => every('', rejected(150)),
  'every run ends with the api_error result after a rejected rate-limit event without a reset time':
    () => every('', rejected(null)),
  'every run ends with a rejected rate-limit event whose reset is 30 seconds ahead and the result text Claude AI usage limit reached':
    () => every('Claude AI usage limit reached', rejected(30)),
};

function capture(mode) {
  const dir = fs.mkdtempSync(path.join(process.cwd(), '.retry-rejected-imminent-capture-'));
  const pkg = './' + path.basename(dir), name = 'TestRetryRejectedImminentCapture';
  try {
    for (const n of fs.readdirSync('executor/claudecode').filter(n => n.endsWith('.go'))) fs.copyFileSync('executor/claudecode/' + n, path.join(dir, n));
    fs.writeFileSync(path.join(dir, 'retry_rejected_imminent_capture_test.go'), source);
    const args = ['test', '-count=1', '-v', '-run', '^' + name + '$', pkg];
    const r = spawnSync('go', args, { encoding: 'utf8', timeout: 110000, env: { ...process.env, RRI_INPUT: JSON.stringify(mode) } });
    const out = r.stdout + r.stderr, diagnostic = `${name}: go ${args.join(' ')} outcome ${r.status}: ${r.error || ''}\n${out}`;
    assert.equal(r.status, 0, diagnostic);
    assert.ok(out.includes('--- PASS: ' + name + ' ('), diagnostic + ' absent, skipped or ran zero times');
    const rows = r.stdout.split('\n').filter(l => l.startsWith('RRI_CAPTURE='));
    assert.equal(rows.length, 1, diagnostic + ' missing capture');
    return JSON.parse(rows[0].slice('RRI_CAPTURE='.length));
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}

const ctx = row => '\n' + JSON.stringify(row);
function succeeded(row, ending) {
  assert.equal(row.error, '', 'round returns no error' + ctx(row));
  assert.equal(row.ending, ending, 'ending' + ctx(row));
}
function failedAs(row, want, diagnostic) {
  assert.equal(row.class + '/' + row.reason, want, 'error classification' + ctx(row));
  if (diagnostic !== undefined) assert.ok(row.detail.includes(diagnostic), `detail names ${diagnostic}` + ctx(row));
}
function started(row, n) { assert.equal(row.starts, String(n), 'fake binary starts' + ctx(row)); }
function retryCount(row, n) { assert.equal(row.retries.length, n, 'round retry events' + ctx(row)); }
function retryFor(row, reason, attempt) {
  assert.ok(row.retries.some(e => e.reason === reason && e.attempt === attempt), `a round retry event for ${reason} with attempt ${attempt}` + ctx(row));
}
function failedEvent(row, reason, ...details) {
  assert.equal(row.failed.length, 1, 'round failed events' + ctx(row));
  assert.equal(row.failed[0].reason, reason, 'failed event reason' + ctx(row));
  for (const detail of details) assert.ok(String(row.failed[0].detail).includes(detail), `failed event detail names ${detail}` + ctx(row));
}

if (require.main !== module) {
  const { When, Then } = require('@cucumber/cucumber');
  const P = 'retry-round-rejected-by-imminent-reset: ';
  When(P + 'a round runs where {string}', { timeout: 120000 }, function (what) {
    assert.ok(MODES[what], 'known fixture ' + what);
    this.rriRow = capture(MODES[what]());
  });
  Then(P + 'the round returns a result with ending {string} and no error', function (ending) { succeeded(this.rriRow, ending); });
  Then(P + 'the round fails as {string}', function (want) { failedAs(this.rriRow, want); });
  Then(P + 'the fake binary was started {int} time(s)', function (n) { started(this.rriRow, n); });
  Then(P + 'the stream log has {int} round retry event(s)', function (n) { retryCount(this.rriRow, n); });
  Then(P + 'the stream log has a round retry event for {string} with attempt {int}', function (reason, attempt) { retryFor(this.rriRow, reason, attempt); });
  Then(P + 'the stream log has 1 round failed event with reason {string} and a detail containing {string} and {string}', function (reason, d1, d2) { failedEvent(this.rriRow, reason, d1, d2); });
  Then(P + 'the stream log has 1 round failed event with reason {string}', function (reason) { failedEvent(this.rriRow, reason); });
} else {
  // Observer controls: the same assertions accept a known-good row and reject each mutation.
  const good = {
    error: 'executor/provider_unavailable: Claude Code provider unavailable: rate limit (status rejected)',
    class: 'executor', reason: 'provider_unavailable', detail: 'Claude Code provider unavailable: rate limit (status rejected)',
    ending: '', starts: '3', retries: [{ reason: 'provider_unavailable', attempt: 2 }, { reason: 'provider_unavailable', attempt: 3 }],
    failed: [{ reason: 'provider_unavailable', detail: 'Claude Code provider unavailable: rate limit (status rejected)' }],
  };
  const check = r => {
    failedAs(r, 'executor/provider_unavailable');
    failedEvent(r, 'provider_unavailable', 'rate limit', 'rejected');
    retryFor(r, 'provider_unavailable', 2);
  };
  check(good);
  succeeded({ error: '', ending: 'finish' }, 'finish');
  failedAs({ class: 'executor', reason: 'usage_limit', detail: 'x' }, 'executor/usage_limit');
  started({ starts: '1' }, 1); retryCount({ retries: [] }, 0); retryCount({ retries: [{}, {}] }, 2);
  failedAs({ class: 'executor', reason: 'failed', detail: 'x' }, 'executor/failed');
  failedEvent({ failed: [{ reason: 'failed', detail: 'x' }] }, 'failed');
  if (process.argv[2] === 'good') console.log('observer accepted');
  else {
    const mutations = [
      r => r.reason = 'failed', r => r.class = 'candidate',
      r => r.retries = [], r => r.retries[0].reason = 'provider_blocked', r => r.retries[0].attempt = 3,
      r => r.failed.push(r.failed[0]), r => r.failed = [], r => r.failed[0].reason = 'failed',
      r => r.failed[0].detail = 'Claude Code reported an error result',
      r => r.failed[0].detail = 'Claude Code provider unavailable: rate limit (status allowed)',
    ];
    for (const m of mutations) { const bad = structuredClone(good); m(bad); assert.throws(() => check(bad)); }
    assert.throws(() => succeeded({ error: 'executor/provider_unavailable', ending: '' }, 'finish'));
    assert.throws(() => succeeded({ error: '', ending: 'other' }, 'finish'));
    assert.throws(() => failedAs({ class: 'executor', reason: 'provider_unavailable', detail: 'x' }, 'executor/usage_limit'));
    assert.throws(() => started({ starts: '3' }, 1));
    assert.throws(() => failedAs({ class: 'executor', reason: 'provider_unavailable', detail: 'x' }, 'executor/failed'));
    assert.throws(() => failedEvent({ failed: [{ reason: 'provider_unavailable' }] }, 'failed'));
    assert.throws(() => retryCount({ retries: [{}] }, 2));
    assert.throws(() => retryCount({ retries: [{}] }, 0));
    console.log('observer rejected'); process.exitCode = 1;
  }
}
