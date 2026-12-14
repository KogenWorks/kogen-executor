'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');

const mode = process.argv[2];
assert.ok(mode === 'good' || mode === 'bad');
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-terminal-observer-'));
try {
  const feature = path.join(dir, 'observer.feature');
  const original = fs.readFileSync(path.join(__dirname, 'acceptance.feature'), 'utf8');
  let fixture = original.split('\n').filter(line => !/^\s*\| (compact_null|padded_null)\s*\|/.test(line)).join('\n');
  if (mode === 'bad') {
    fixture = fixture.replace(/(\| valid_object[^\n]*\| )([^|]+)(\|[^\n]*\|)/, '$1{} $3')
      .replace(/(\| no_result_field[^\n]*)protocol( \|)/, '$1failed$2');
  }
  fs.writeFileSync(feature, fixture);
  const run = spawnSync(process.execPath, [path.join(process.env.KOGEN_CUCUMBER, '@cucumber/cucumber/bin/cucumber.js'),
    '--strict', '--require', 'features/steps/exec-antigravity-reject-null-result__steps.js', '--format', 'summary', feature], {
    encoding: 'utf8', env: {...process.env, NODE_PATH: process.env.KOGEN_CUCUMBER},
  });
  if (run.error) throw run.error;
  const output = run.stdout + run.stderr;
  const test = 'TestAntigravityTerminalResultAcceptance';
  if (mode === 'good') {
    assert.equal(run.status, 0, output);
    assert.match(output, /1 scenario \(1 passed\)\r?\n1 step \(1 passed\)/, output);
    console.log(`${test} observer accepted baseline result objects and protocol errors`);
  } else {
    assert.equal(run.status, 1, output);
    assert.match(output, /1 scenario \(1 failed\)\r?\n1 step \(1 failed\)/, output);
    assert.ok(output.includes(`--- FAIL: ${test}/valid_object (`), output);
    assert.ok(output.includes('want result {} and no error'), output);
    assert.ok(output.includes(`--- FAIL: ${test}/no_result_field (`), output);
    assert.ok(output.includes('want nil result and reason "failed"'), output);
    console.log(`${test} observer rejected a wrong object and a wrong error reason`);
    process.exitCode = 1;
  }
} finally {
  fs.rmSync(dir, {recursive: true, force: true});
}
