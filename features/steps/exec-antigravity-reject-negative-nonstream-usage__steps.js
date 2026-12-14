'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const prefix = 'exec-antigravity-reject-negative-nonstream-usage: ';
const root = path.resolve(__dirname, '../..');
const driver = './features/steps/exec-antigravity-reject-negative-nonstream-usage__driver';

function observe(stdout) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-usage-driver-'));
  try {
    const binary = path.join(dir, 'round');
    execFileSync('go', ['build', '-o', binary, driver], {cwd: root, stdio: 'pipe'});
    return JSON.parse(execFileSync(binary, [], {
      encoding: 'utf8', env: {...process.env, AGY_OBSERVER_OUTPUT: stdout},
    }));
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function verify(stdout, got, want) {
  assert.deepStrictEqual(got, want, `agy stdout ${stdout}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
}

function controls(mode) {
  const invalid = '{} extra';
  const valid = '{"usage":{"input":1,"cached":0,"output":5}}';
  const rejected = observe(invalid);
  const accepted = observe(valid);
  const wantError = {error: {class: 'executor', reason: 'protocol', detail: 'agy output is not valid JSON'}};
  const wantUsage = {usage: {input: 1, cached: 0, output: 5, state: 'complete', source: 'harness'}};
  if (mode === 'good') {
    verify(invalid, rejected, wantError);
    verify(valid, accepted, wantUsage);
    return;
  }
  assert.equal(mode, 'bad');
  assert.throws(() => verify(valid, accepted, wantError), assert.AssertionError);
  assert.throws(() => verify(invalid, rejected, wantUsage), assert.AssertionError);
  for (const key of Object.keys(wantError.error)) {
    assert.throws(() => verify(invalid, rejected, {error: {...wantError.error, [key]: ''}}), assert.AssertionError);
  }
  for (const key of Object.keys(wantUsage.usage)) {
    assert.throws(() => verify(valid, accepted, {usage: {...wantUsage.usage, [key]: null}}), assert.AssertionError);
  }
  console.log('observer rejected known-bad outcomes');
  process.exitCode = 1;
}

if (require.main === module) {
  controls(process.argv[2]);
} else {
  const {Given, When, Then} = require('@cucumber/cucumber');
  Given(prefix + 'agy exits successfully with this JSON stdout:', function (stdout) {
    this.stdout = stdout;
  });
  When(prefix + 'a schema-free Antigravity round runs', {timeout: 110000}, function () {
    this.outcome = observe(this.stdout);
  });
  Then(prefix + 'the round returns this outcome:', function (expected) {
    verify(this.stdout, this.outcome, JSON.parse(expected));
  });
}
