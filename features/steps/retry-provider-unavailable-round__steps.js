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

func TestRetryProviderUnavailableCapture(t *testing.T) {
	old := blockedBackoff
	blockedBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { blockedBackoff = old }()
	var in struct{ Mode string }
	if err := json.Unmarshal([]byte(os.Getenv("RPU_INPUT")), &in); err != nil {
		t.Fatal(err)
	}
	cfg := fakeConfig{Script: oneRound(finishRound), Result: map[string]any{"is_error": true, "terminal_reason": "api_error", "result": "API Error: 529 overloaded_error"}}
	switch in.Mode {
	case "recover":
		cfg.ResultOn = []int{1}
	case "always":
	case "unanswered":
		cfg.UnfinishedTool = true
	default:
		t.Fatal("unknown mode " + in.Mode)
	}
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
	fmt.Println("RPU_CAPTURE=" + string(b))
}
`;

const MODES = {
  'the first run ends overloaded and the second run succeeds': 'recover',
  'every run ends overloaded': 'always',
  'the first run ends overloaded after leaving a tool call unanswered': 'unanswered',
};

function capture(mode) {
  const dir = fs.mkdtempSync(path.join(process.cwd(), '.retry-unavailable-capture-'));
  const pkg = './' + path.basename(dir), name = 'TestRetryProviderUnavailableCapture';
  try {
    for (const n of fs.readdirSync('executor/claudecode').filter(n => n.endsWith('.go'))) fs.copyFileSync('executor/claudecode/' + n, path.join(dir, n));
    fs.writeFileSync(path.join(dir, 'retry_unavailable_capture_test.go'), source);
    const args = ['test', '-count=1', '-v', '-run', '^' + name + '$', pkg];
    const r = spawnSync('go', args, { encoding: 'utf8', timeout: 110000, env: { ...process.env, RPU_INPUT: JSON.stringify({ Mode: mode }) } });
    const out = r.stdout + r.stderr, diagnostic = `${name}: go ${args.join(' ')} outcome ${r.status}: ${r.error || ''}\n${out}`;
    assert.equal(r.status, 0, diagnostic);
    assert.ok(out.includes('--- PASS: ' + name + ' ('), diagnostic + ' absent, skipped or ran zero times');
    const rows = r.stdout.split('\n').filter(l => l.startsWith('RPU_CAPTURE='));
    assert.equal(rows.length, 1, diagnostic + ' missing capture');
    return JSON.parse(rows[0].slice('RPU_CAPTURE='.length));
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}

const ctx = row => '\n' + JSON.stringify(row);
function succeeded(row, ending) {
  assert.equal(row.error, '', 'round returns no error' + ctx(row));
  assert.equal(row.ending, ending, 'ending' + ctx(row));
}
function failedAs(row, want, diagnostic) {
  assert.equal(row.class + '/' + row.reason, want, 'error classification' + ctx(row));
  assert.ok(row.detail.includes(diagnostic), `detail keeps the diagnostic ${diagnostic}` + ctx(row));
}
function started(row, n) { assert.equal(row.starts, String(n), `fake binary starts` + ctx(row)); }
function retryCount(row, n) { assert.equal(row.retries.length, n, 'round retry events' + ctx(row)); }
function retryFor(row, reason, attempt) {
  assert.ok(row.retries.some(e => e.reason === reason && e.attempt === attempt), `a round retry event for ${reason} with attempt ${attempt}` + ctx(row));
}
function failedEvents(row, n, reason) {
  assert.equal(row.failed.length, n, 'round failed events' + ctx(row));
  for (const e of row.failed) assert.equal(e.reason, reason, 'failed event reason' + ctx(row));
}

if (require.main !== module) {
  const { When, Then } = require('@cucumber/cucumber');
  const P = 'retry-provider-unavailable-round: ';
  When(P + 'a round runs where {string}', { timeout: 120000 }, function (what) {
    assert.ok(MODES[what], 'known fixture ' + what);
    this.rpuRow = capture(MODES[what]);
  });
  Then(P + 'the round returns a result with ending {string} and no error', function (ending) { succeeded(this.rpuRow, ending); });
  Then(P + 'the round fails as {string} with the diagnostic {string}', function (want, diagnostic) { failedAs(this.rpuRow, want, diagnostic); });
  Then(P + 'the fake binary was started {int} time(s)', function (n) { started(this.rpuRow, n); });
  Then(P + 'the stream log has {int} round retry event(s)', function (n) { retryCount(this.rpuRow, n); });
  Then(P + 'the stream log has a round retry event for {string} with attempt {int}', function (reason, attempt) { retryFor(this.rpuRow, reason, attempt); });
  Then(P + 'the stream log has {int} round failed event(s) with reason {string}', function (n, reason) { failedEvents(this.rpuRow, n, reason); });
} else {
  // Observer controls: the same assertions accept a known-good row and reject each mutation.
  const retry = a => ({ reason: 'provider_unavailable', attempt: a, detail: undefined });
  const good = {
    error: 'executor/provider_unavailable: Claude Code provider unavailable: API Error: 529 overloaded_error',
    class: 'executor', reason: 'provider_unavailable', detail: 'Claude Code provider unavailable: API Error: 529 overloaded_error',
    ending: '', starts: '3', retries: [retry(2), retry(3)],
    failed: [{ reason: 'provider_unavailable', detail: 'Claude Code provider unavailable: API Error: 529 overloaded_error' }],
  };
  const check = r => {
    failedAs(r, 'executor/provider_unavailable', '529');
    started(r, 3); retryCount(r, 2); retryFor(r, 'provider_unavailable', 2); retryFor(r, 'provider_unavailable', 3);
    failedEvents(r, 1, 'provider_unavailable');
  };
  check(good);
  succeeded({ error: '', ending: 'finish' }, 'finish');
  if (process.argv[2] === 'good') console.log('observer accepted');
  else {
    const mutations = [
      r => r.starts = '4', r => r.starts = '1', r => r.reason = 'failed', r => r.class = 'candidate', r => r.detail = 'x',
      r => r.retries.pop(), r => r.retries[0].reason = 'provider_blocked', r => r.retries[0].attempt = 3,
      r => r.failed.push(r.failed[0]), r => r.failed = [], r => r.failed[0].reason = 'failed',
    ];
    for (const m of mutations) { const bad = structuredClone(good); m(bad); assert.throws(() => check(bad)); }
    assert.throws(() => succeeded({ error: 'executor/provider_unavailable', ending: '' }, 'finish'));
    assert.throws(() => succeeded({ error: '', ending: 'other' }, 'finish'));
    console.log('observer rejected'); process.exitCode = 1;
  }
}
