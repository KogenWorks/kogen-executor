'use strict';
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');

const TEST = 'TestUnknownStartupEventsCapture';
const OUTPUT = 'UNKNOWN_STARTUP_EVENTS_CAPTURE=';

// The capture runs one round of the real adapter against the scripted agent program of the
// executor's own tests (fake_test.go). That program starts with init, so the stand-in runtime
// prints the events that come before init and then hands over to it. The file is added to the
// package with `go test -overlay`: nothing is written in the checkout.
const source = String.raw`package claudecode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestUnknownStartupEventsCapture(t *testing.T) {
	var in struct {
		Before string
		Init   bool
		After  []map[string]any
	}
	if err := json.Unmarshal([]byte(os.Getenv("UNKNOWN_STARTUP_EVENTS_INPUT")), &in); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound), RoundEvents: [][]map[string]any{in.After}})
	lines := filepath.Join(t.TempDir(), "before-init.jsonl")
	if err := os.WriteFile(lines, []byte(in.Before), 0o600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	end := ""
	if !in.Init {
		end = "cat > /dev/null\nexit 0\n"
	}
	bin := RuntimePath(filepath.Join(h.f.cfgDir, "home"))
	if err := os.MkdirAll(filepath.Dir(bin), 0o700); err != nil {
		t.Fatal(err)
	}
	writeStandIn(t, bin, "#!/bin/sh\nif [ \"$1\" = -p ]; then\ncat '"+lines+"'\n"+end+"fi\nexec '"+exe+"' \"$@\"\n", 0o755)
	res, err := h.startOK().Round(t.Context(), executor.Input{})
	row := map[string]any{"ending": string(res.Ending), "claim": res.Claim, "reason": "", "detail": ""}
	if err != nil {
		e, ok := sys.AsError(err)
		if !ok {
			t.Fatalf("untyped round error: %v", err)
		}
		row["reason"], row["detail"] = e.Reason, e.Detail
	}
	row["events"] = append(h.eventsNamed("executor_round_ended"), h.eventsNamed("executor_round_failed")...)
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("UNKNOWN_STARTUP_EVENTS_CAPTURE=" + string(b))
}
`;

// split reads a stream written as events, "init" (the valid init event) and "result" (the success
// result). A stream with init ends with the result; a stream without init has neither.
function split(stream) {
  const at = stream.indexOf('init');
  const init = at >= 0;
  assert.equal(stream.at(-1) === 'result', init, 'a stream has both "init" and a final "result", or neither');
  const before = init ? stream.slice(0, at) : stream;
  const after = init ? stream.slice(at + 1, -1) : [];
  for (const e of [...before, ...after]) assert.equal(typeof e, 'object', `not an event: ${JSON.stringify(e)}`);
  return { Before: before.map(e => JSON.stringify(e) + '\n').join(''), Init: init, After: after };
}

function capture(stream) {
  const input = JSON.stringify(split(stream));
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'startup-events-'));
  try {
    const file = path.join(dir, 'capture_test.go');
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(file, source);
    const target = path.resolve('executor/claudecode/unknown_startup_events_capture_test.go');
    fs.writeFileSync(overlay, JSON.stringify({ Replace: { [target]: file } }));
    const args = ['test', '-count=1', '-v', '-overlay', overlay, '-run', `^${TEST}$`, './executor/claudecode'];
    const r = spawnSync('go', args, { encoding: 'utf8', timeout: 110000, env: { ...process.env, UNKNOWN_STARTUP_EVENTS_INPUT: input } });
    const ran = `${TEST}: go ${args.join(' ')}; outcome ${r.status} ${r.error || ''}\n${r.stdout}${r.stderr}`;
    assert.equal(r.status, 0, ran);
    const rows = r.stdout.split('\n').filter(l => l.startsWith(OUTPUT));
    assert.equal(rows.length, 1, `absent, skipped or ran zero times: ${ran}`);
    return JSON.parse(rows[0].slice(OUTPUT.length));
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

function terminal(row, event) {
  assert.equal(row.events.length, 1, `exactly one terminal event: ${JSON.stringify(row)}`);
  assert.equal(row.events[0].event, event, `terminal event: ${JSON.stringify(row)}`);
  return row.events[0];
}
function succeeds(row) {
  assert.equal(row.reason, '', `the round has no error: ${JSON.stringify(row)}`);
  terminal(row, 'executor_round_ended');
  assert.equal(row.ending, 'finish', `ending: ${JSON.stringify(row)}`);
  assert.equal(row.claim, 'done', `claim of the scripted result: ${JSON.stringify(row)}`);
}
function doesNotSucceed(row) {
  assert.notEqual(row.reason, '', `the round has an error: ${JSON.stringify(row)}`);
  assert.equal(row.ending, '', `a failed round has no ending: ${JSON.stringify(row)}`);
  terminal(row, 'executor_round_failed');
}
function failsWith(row, reason, detail) {
  doesNotSucceed(row);
  assert.equal(row.reason, reason, `error reason: ${JSON.stringify(row)}`);
  assert.equal(row.detail, detail, `error detail: ${JSON.stringify(row)}`);
}
function ignored(row, want) {
  assert.equal(row.events.length, 1, `exactly one terminal event: ${JSON.stringify(row)}`);
  assert.deepStrictEqual(row.events[0].ignored_events, want, `ignored_events: ${JSON.stringify(row)}`);
}

if (require.main !== module) {
  const { When, Then } = require('@cucumber/cucumber');
  const P = 'unknown-startup-events-are-ignored: ';
  When(P + 'a claude-code round runs with this agent stream:', { timeout: 120000 }, function (doc) {
    this.startupRow = capture(JSON.parse(doc));
  });
  Then(P + 'the round succeeds', function () { succeeds(this.startupRow); });
  Then(P + 'the round does not succeed', function () { doesNotSucceed(this.startupRow); });
  Then(P + 'the round fails with reason {string} and the detail:', function (reason, detail) { failsWith(this.startupRow, reason, detail); });
  Then(P + 'its terminal event has exactly these ignored_events:', function (doc) { ignored(this.startupRow, JSON.parse(doc)); });
} else {
  // Observer control on real rounds that behave the same before and after the change: a known
  // startup event before init, an unknown event after init, and an assistant event before init.
  const assistant = { type: 'assistant', message: { content: [] } };
  const passed = capture([{ type: 'system', subtype: 'hook_started' }, 'init', { type: 'system', subtype: 'other_notice' }, assistant, 'result']);
  const refused = capture([assistant, 'init', 'result']);
  const detail = 'the first event was "assistant/", not system/init';
  const checkPassed = r => { succeeds(r); ignored(r, { 'system/other_notice': 1 }); };
  const checkRefused = r => failsWith(r, 'protocol', detail);
  checkPassed(passed);
  checkRefused(refused);
  if (process.argv[2] === 'good') console.log('observer accepted');
  else {
    const rejects = (check, row, mutations) => {
      for (const mutate of mutations) {
        const copy = structuredClone(row);
        mutate(copy);
        assert.throws(() => check(copy), assert.AssertionError, `mutation not rejected: ${mutate}`);
      }
    };
    rejects(checkPassed, passed, [
      r => { r.reason = 'protocol'; },
      r => { r.ending = 'no_call'; },
      r => { r.claim = ''; },
      r => { r.events = []; },
      r => { r.events[0].event = 'executor_round_failed'; },
      r => { delete r.events[0].ignored_events; },
      r => { r.events[0].ignored_events = { system: 1 }; },
      r => { r.events[0].ignored_events['system/other_notice'] = 2; },
      r => { r.events[0].ignored_events['system/hook_started'] = 1; },
    ]);
    rejects(checkRefused, refused, [
      r => { r.reason = ''; },
      r => { r.reason = 'failed'; },
      r => { r.detail = 'the first event was "system/dev_intent", not system/init'; },
      r => { r.ending = 'finish'; },
      r => { r.events[0].event = 'executor_round_ended'; },
    ]);
    console.log('observer rejected mutations');
    process.exitCode = 1;
  }
}
