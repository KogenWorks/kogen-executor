'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {Then} = require('@cucumber/cucumber');

Then('exec-antigravity-reject-null-result: finalResult returns the listed result or failure reason:', {timeout: 120000}, function (table) {
  const rows = table.hashes();
  const test = 'TestAntigravityTerminalResultAcceptance';
  const pkg = './executor/antigravity';
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-terminal-result-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const target = path.resolve(pkg, 'zz_terminal_result_acceptance_test.go');
    const source = path.resolve('features/steps/exec-antigravity-reject-null-result__driver/stream_test.go.txt');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[target]: source}}));
    const args = ['test', '-overlay', overlay, '-count=1', '-run', `^${test}$`, '-v', pkg];
    const run = spawnSync('go', args, {encoding: 'utf8', timeout: 115000,
      env: {...process.env, AGY_TERMINAL_RESULT_CASES: JSON.stringify(rows)}});
    const report = `${test} in ${pkg} (go ${args.join(' ')}): got ${run.error || `exit ${run.status}`}\n${run.stdout || ''}${run.stderr || ''}`;
    assert.equal(run.status, 0, `${report}\nwant exit 0 and all named cases passing`);
    assert.ok(run.stdout.includes(`--- PASS: ${test} (`), `${report}\nwant a pass for ${test}`);
    for (const {name} of rows) {
      assert.ok(run.stdout.includes(`--- PASS: ${test}/${name} (`), `${report}\nwant a pass for ${test}/${name}`);
    }
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
});
