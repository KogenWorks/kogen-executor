'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');

const mode = process.argv[2];
assert.ok(mode === 'good' || mode === 'bad');
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'antigravity-read-observer-'));
try {
  const original = path.join(__dirname, 'acceptance.feature');
  const feature = path.join(dir, 'observer.feature');
  const source = fs.readFileSync(original, 'utf8');
  const expectedPath = '"file_path":"formatter.js"';
  assert.ok(source.includes(expectedPath));
  fs.writeFileSync(feature, mode === 'good' ? source : source.replace(expectedPath, '"file_path":"other.js"'));
  const run = spawnSync(process.execPath, [path.join(process.env.KOGEN_CUCUMBER, '@cucumber/cucumber/bin/cucumber.js'),
    '--strict', '--require', 'features/steps/exec-antigravity-null-tool-error__steps.js',
    '--name', '^Omitted error emits Read evidence$', '--format', 'summary', feature], {
    encoding: 'utf8', env: {...process.env, NODE_PATH: process.env.KOGEN_CUCUMBER},
  });
  if (run.error) throw run.error;
  const output = run.stdout + run.stderr;
  if (mode === 'good') {
    assert.equal(run.status, 0, output);
    assert.match(output, /1 scenario \(1 passed\)\r?\n2 steps \(2 passed\)/);
    console.log('observer accepted the actual Read event');
  } else {
    assert.equal(run.status, 1, output);
    assert.match(output, /1 scenario \(1 failed\)\r?\n2 steps \(1 passed, 1 failed\)/);
    assert.match(output, /sink events: got .*"file_path":"formatter\.js".*want .*"file_path":"other\.js"/, output);
    console.log('observer rejected an incorrect Read event path');
    process.exitCode = 1;
  }
} finally {
  fs.rmSync(dir, {recursive: true, force: true});
}
