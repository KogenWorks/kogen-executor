'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {Given, Then} = require('@cucumber/cucumber');
const P = 'exec-antigravity-null-tool-error: ';
const test = 'TestAntigravityNullToolErrorAcceptance';

Given(P + 'the Antigravity event stream is:', function (stream) {
  this.stream = stream;
});

Then(P + 'finalResult emits exactly these sink events:', {timeout: 120000}, function (expected) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'antigravity-null-tool-error-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const source = path.resolve('features/steps/exec-antigravity-null-tool-error__driver/stream_test.go.txt');
    const target = path.resolve('executor/antigravity/zz_null_tool_error_acceptance_test.go');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[target]: source}}));
    const args = ['test', '-overlay', overlay, '-count=1', '-run', `^${test}$`, '-v', './executor/antigravity'];
    const run = spawnSync('go', args, {
      encoding: 'utf8', timeout: 115000, env: {...process.env, AGY_NULL_TOOL_ERROR_STREAM: this.stream},
    });
    const output = (run.stdout || '') + (run.stderr || '');
    const details = `${test} in ./executor/antigravity (go ${args.join(' ')}): got ${run.error || `exit ${run.status}`}\n${output}`;
    assert.equal(run.status, 0, `${details}\nwant exit 0`);
    assert.match(output, /^--- PASS: TestAntigravityNullToolErrorAcceptance \(/m, `${details}\nwant the named test to run and pass`);
    const prefix = 'ANTIGRAVITY_NULL_TOOL_ERROR_EVENTS ';
    const lines = output.split('\n').filter(line => line.startsWith(prefix));
    assert.equal(lines.length, 1, `${details}\ngot ${lines.length} event reports, want 1`);
    const got = JSON.parse(lines[0].slice(prefix.length));
    const want = JSON.parse(expected);
    assert.deepEqual(got, want, `${details}\nsink events: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
});
