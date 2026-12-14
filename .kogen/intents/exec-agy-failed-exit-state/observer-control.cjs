'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const controls = require('./controls.json');
const mode = process.argv[2];
assert.ok(mode === 'good' || mode === 'bad');
const root = path.resolve(__dirname, '../../..');
const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-observer-'));
try {
  const feature = path.relative(root, path.join(__dirname, 'acceptance.feature'));
  const step = 'features/steps/exec-agy-failed-exit-state__steps.js';
  for (const file of ['go.mod', 'go.sum', 'executor', feature, step, 'features/steps/exec-agy-failed-exit-state__driver']) {
    const dest = path.join(scratch, file);
    fs.mkdirSync(path.dirname(dest), {recursive: true});
    fs.cpSync(path.join(root, file), dest, {recursive: true});
  }
  const missingEvent = controls.wrong.find((entry) => entry.name === 'suppress_failed_event');
  const patches = [controls.correct];
  if (mode === 'bad') patches.push(missingEvent);
  for (const control of patches) {
    for (const {patch} of Object.values(control.files)) {
      const r = spawnSync('git', ['apply', '-'], {cwd: scratch, encoding: 'utf8', input: patch});
      assert.equal(r.status, 0, `scratch patch: got ${r.error || r.status}; want exit 0\n${r.stderr}`);
    }
  }
  const r = spawnSync(process.execPath, [path.join(process.env.KOGEN_CUCUMBER, '@cucumber/cucumber/bin/cucumber.js'),
    '--strict', '--require', step, '--name', missingEvent.scenario, '--format', 'summary', feature], {
    cwd: scratch, encoding: 'utf8', env: {...process.env, NODE_PATH: process.env.KOGEN_CUCUMBER},
  });
  if (r.error) throw r.error;
  const output = r.stdout + r.stderr;
  if (mode === 'good') {
    assert.equal(r.status, 0, `got exit ${r.status}; want exit 0\n${output}`);
    assert.match(output, /1 scenario \(1 passed\)\n8 steps \(8 passed\)/);
    console.log('first failed round: observer accepted retained state, rejected checkpoint, usage and event');
  } else {
    assert.equal(r.status, 1, `got exit ${r.status}; want exit 1\n${output}`);
    assert.match(output, /1 scenario \(1 failed\)\n8 steps \(7 passed, 1 failed\)/);
    assert.ok(output.includes(missingEvent.step) && output.includes('failure events: got [], want'), output);
    console.log('first failed round: observer rejected missing failure event after checking usage');
    process.exitCode = 1;
  }
} finally {
  fs.rmSync(scratch, {recursive: true, force: true});
}
