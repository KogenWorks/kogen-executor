'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {Given, When, Then} = require('@cucumber/cucumber');
const P = 'executor-antigravity-for-review: ';
const STABLE = 'STABLE-BRIEF-TEXT';
const DYNAMIC = 'DYNAMIC-FILES-TEXT';

function runGo(testName, env) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'antigravity-driver-'));
  try {
    const source = path.resolve('features/steps/executor-antigravity-for-review__driver/driver_test.go.txt');
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[path.resolve('executor/antigravity/zz_acceptance_test.go')]: source}}));
    const r = spawnSync('go', ['test', '-overlay', overlay, '-count=1', '-run', `^${testName}$`, '-v', './executor/antigravity'], {
      encoding: 'utf8', timeout: 100000, env: {...process.env, ...env},
    });
    return {status: r.status, output: (r.stdout || '') + (r.stderr || '') + (r.error ? String(r.error) : '')};
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function report(world) {
  if (!world.agyReport) {
    const r = runGo('TestAGYReport', {
      AGY_ROLE: 'review', AGY_MODEL: world.model, AGY_EFFORT: world.effort, AGY_OUTPUT: world.agyOutput || '',
      AGY_MODE: world.agyMode || '', AGY_STABLE: STABLE, AGY_DYNAMIC: DYNAMIC,
    });
    const line = r.output.split('\n').find((l) => l.startsWith('AGY_REPORT '));
    assert.equal(r.status, 0, `go test of the Antigravity driver exited ${r.status}:\n${r.output}`);
    assert.ok(line, `the driver printed no report:\n${r.output}`);
    world.agyReport = JSON.parse(line.slice('AGY_REPORT '.length));
  }
  return world.agyReport;
}

function adjacent(argv, flag, value) {
  const i = argv.indexOf(flag);
  return i >= 0 && argv[i + 1] === value;
}

Given(P + 'a fake agy that prints {string}', function (output) { this.agyOutput = output; });
Given(P + 'no agy executable on PATH', function () { this.agyMode = 'missing'; });
When(P + 'a Review round runs on Antigravity with model {string} and effort {string}', function (model, effort) {
  this.model = model;
  this.effort = effort;
});

Then(P + 'agy was called headless with model {string}, effort {string}, JSON output and the Review brief', function (model, effort) {
  const r = report(this);
  assert.ok(r.Argv && r.Argv.length > 0, `agy was not called: ${JSON.stringify(r)}`);
  const flag = r.Argv.indexOf('-p');
  const attached = r.Argv.filter((a) => a.startsWith('-p='));
  const prompt = flag >= 0 ? r.Argv[flag + 1] : attached.length === 1 ? attached[0].slice(3) : undefined;
  assert.ok(prompt !== undefined, `want the -p flag carrying the prompt, got ${JSON.stringify(r.Argv)}`);
  assert.ok(prompt.includes(STABLE) && prompt.includes(DYNAMIC), `the prompt does not carry the brief: ${prompt}`);
  assert.ok(adjacent(r.Argv, '--model', model), `want --model ${model} in ${JSON.stringify(r.Argv)}`);
  assert.ok(adjacent(r.Argv, '--effort', effort), `want --effort ${effort} in ${JSON.stringify(r.Argv)}`);
  assert.ok(adjacent(r.Argv, '--output-format', 'json'), `want --output-format json in ${JSON.stringify(r.Argv)}`);
  assert.equal(r.Cwd, r.Root, 'agy must run in the task checkout');
});

Then(P + 'the round result is the JSON {string}', function (expected) {
  const r = report(this);
  assert.equal(r.Reason, '', `the round failed: ${r.Class}/${r.Reason}: ${r.Detail}`);
  assert.ok(r.Result, 'the round returned no result');
  assert.equal(r.Result.ending, 'finish');
  assert.deepEqual(r.Result.structured, JSON.parse(expected));
  assert.equal(r.Result.handle.executor, 'antigravity');
});

Then(P + 'the round fails with reason {string} and its detail says {string}', function (reason, text) {
  const r = report(this);
  assert.equal(r.Result, null, `the round must fail, got ${JSON.stringify(r.Result)}`);
  assert.equal(`${r.Class}/${r.Reason}`, `executor/${reason}`, `detail: ${r.Detail}`);
  assert.ok(r.Detail.includes(text), `the detail must say ${text}: ${r.Detail}`);
});

Then(P + 'its detail does not say {string}', function (text) {
  const r = report(this);
  assert.ok(r.Class !== '', 'the round did not fail');
  assert.ok(!r.Detail.includes(text), `the detail must not say ${text}: ${r.Detail}`);
});

Then(P + 'the conformance checks {string} pass on the Antigravity executor', {timeout: 110000}, function (names) {
  const r = runGo('TestAGYConformance', {});
  assert.equal(r.status, 0, `the conformance run exited ${r.status}:\n${r.output}`);
  for (const name of names.split(',')) {
    assert.ok(r.output.includes(`--- PASS: TestAGYConformance/${name} `), `conformance check ${name} did not pass:\n${r.output}`);
  }
  assert.ok(!r.output.includes('--- FAIL'), `a conformance check failed:\n${r.output}`);
});
