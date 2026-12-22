'use strict';
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');

const TEST = 'TestErrorResultDetailCapture';
const OUTPUT = 'ERROR_RESULT_DETAIL=';

// The capture runs one round of the real adapter against the stand-in agent program of the
// package's own tests (newHarness, fakeConfig) and prints the error of the round next to its
// executor_round_failed events. It is added with `go test -overlay`: nothing is written in the
// checkout.
const source = String.raw`package claudecode

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestErrorResultDetailCapture(t *testing.T) {
	var in struct {
		Config fakeConfig
		Token  string
	}
	if err := json.Unmarshal([]byte(os.Getenv("ERROR_RESULT_INPUT")), &in); err != nil {
		t.Fatal(err)
	}
	in.Config.Script = oneRound(finishRound)
	h := newHarness(t, in.Config)
	opts := h.f.options()
	opts.Token = in.Token
	s, err := h.start(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, err = s.Round(t.Context(), executor.Input{})
	e, ok := sys.AsError(err)
	if !ok {
		t.Fatalf("got round error %v, want a typed error", err)
	}
	b, err := json.Marshal(map[string]any{"error": e.Class + "/" + e.Reason, "detail": e.Detail, "events": h.eventsNamed("executor_round_failed")})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("ERROR_RESULT_DETAIL=" + string(b))
}
`;

// Every result has is_error true, subtype success and terminal reason api_error.
function capture(result, config = {}, token = '') {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'error-result-'));
  try {
    const file = path.join(dir, 'capture_test.go');
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(file, source);
    const target = path.resolve('executor/claudecode/error_result_detail_capture_test.go');
    fs.writeFileSync(overlay, JSON.stringify({ Replace: { [target]: file } }));
    const args = ['test', '-count=1', '-v', '-overlay', overlay, '-run', `^${TEST}$`, './executor/claudecode'];
    const input = {
      Config: { ...config, result: { is_error: true, subtype: 'success', terminal_reason: 'api_error', ...result } },
      Token: token,
    };
    const env = { ...process.env, ERROR_RESULT_INPUT: JSON.stringify(input) };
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
function failsAs(row, want) {
  assert.equal(row.error, want, `error of the round: got ${row.error}, want ${want}`);
}
// The error's detail, which the one executor_round_failed event must repeat.
function detailOf(row) {
  assert.equal(row.events.length, 1, `executor_round_failed events: got ${show(row.events)}, want one`);
  assert.equal(row.events[0].detail, row.detail, `detail of the event: got ${show(row.events[0].detail)}, want ${show(row.detail)}`);
  return row.detail;
}
function detailIs(row, want) {
  const got = detailOf(row);
  assert.equal(got, want, `detail: got ${show(got)}, want ${show(want)}`);
}
function endsWith(row, want) {
  const got = detailOf(row);
  assert.ok(got.endsWith(want), `detail: got ${show(got)}, want it to end with ${show(want)}`);
}
function contains(row, want) {
  const got = detailOf(row);
  assert.ok(got.includes(want), `detail: got ${show(got)}, want it to contain ${show(want)}`);
}
function lacks(row, text) {
  const got = detailOf(row);
  assert.ok(!got.includes(text), `detail: got ${show(got)}, want it without ${show(text)}`);
}
function shorterThan(row, limit) {
  const got = Buffer.byteLength(detailOf(row));
  assert.ok(got < limit, `bytes of the detail: got ${got}, want fewer than ${limit}`);
}
function keepsBytes(row, start, want) {
  const detail = detailOf(row);
  const at = detail.indexOf(start);
  assert.ok(at >= 0 && detail.endsWith('...'), `detail: got ${show(detail)}, want text from ${show(start)} to "..."`);
  const got = Buffer.byteLength(detail.slice(at, -3));
  assert.equal(got, want, `bytes of the added text before "...": got ${got}, want ${want}`);
}

if (require.main !== module) {
  const { When, Then } = require('@cucumber/cucumber');
  const P = 'error-result-names-the-api-error: ';
  const slow = { timeout: 120000 };
  When(P + 'a round ends with an error result with these fields:', slow, function (doc) {
    this.errorResult = capture(JSON.parse(doc));
  });
  When(P + 'after an assistant message with the error {string} a round ends with an error result with these fields:', slow, function (error, doc) {
    this.errorResult = capture(JSON.parse(doc), { assistant_error: error });
  });
  When(P + 'a round ends with an error result whose text is {string} followed by {int} letters {string}', slow, function (start, count, letter) {
    this.errorResult = capture({ result: start + letter.repeat(count) });
  });
  When(P + 'with the stored token {string} a round ends with an error result with these fields:', slow, function (token, doc) {
    const auth = '{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty"}';
    this.errorResult = capture(JSON.parse(doc), { auth }, token);
  });
  Then(P + 'the round fails as {string}', function (want) { failsAs(this.errorResult, want); });
  Then(P + 'the detail of the error and of the executor_round_failed event is:', function (doc) { detailIs(this.errorResult, doc); });
  Then(P + 'the detail ends with {string}', function (want) { endsWith(this.errorResult, want); });
  Then(P + 'the detail contains {string}', function (want) { contains(this.errorResult, want); });
  Then(P + 'the detail does not contain {string}', function (text) { lacks(this.errorResult, text); });
  Then(P + 'the detail is shorter than {int} bytes', function (limit) { shorterThan(this.errorResult, limit); });
  Then(P + 'the detail keeps {int} bytes of the text that starts with {string}', function (want, start) { keepsBytes(this.errorResult, start, want); });
} else {
  // Observer control on one real failed round. Before the change no detail has the result text, so
  // the known-good rows add it to the detail of that real round.
  const base = 'Claude Code reported an error result: subtype "success", terminal reason "api_error"';
  const real = capture({ result: 'the tests still fail' });
  failsAs(real, 'executor/failed');
  detailIs(real, base);
  lacks(real, 'the tests still fail');
  const withDetail = detail => {
    const row = structuredClone(real);
    row.detail = row.events[0].detail = detail;
    return row;
  };
  const checkNamed = r => {
    failsAs(r, 'executor/failed');
    detailIs(r, base + ': API Error: 499 try later');
    endsWith(r, ': API Error: 499 try later');
  };
  const checkCut = r => {
    endsWith(r, '...');
    contains(r, 'API Error: xxx');
    keepsBytes(r, 'API Error: ', 200);
    shorterThan(r, 400);
  };
  const named = withDetail(base + ': API Error: 499 try later');
  const cut = withDetail(base + ': API Error: ' + 'x'.repeat(189) + '...');
  checkNamed(named);
  checkCut(cut);
  if (process.argv[2] === 'good') console.log('observer accepted');
  else {
    const rejects = (check, row) => assert.throws(() => check(row), assert.AssertionError, `not rejected: ${show(row)}`);
    rejects(checkNamed, real);
    rejects(checkNamed, withDetail(base + ': API Error: 499\n  try later'));
    rejects(checkNamed, { ...named, error: 'executor/usage_limit' });
    rejects(checkNamed, { ...named, events: [] });
    rejects(checkNamed, { ...named, events: real.events });
    rejects(checkCut, withDetail(base + ': API Error: ' + 'x'.repeat(189)));
    rejects(checkCut, withDetail(base + ': API Error: ' + 'x'.repeat(289) + '...'));
    rejects(r => shorterThan(r, 400), withDetail(base + ': API Error: ' + 'x'.repeat(1000) + '...'));
    rejects(r => lacks(r, 'API Error:'), named);
    console.log('observer rejected mutations');
    process.exitCode = 1;
  }
}
