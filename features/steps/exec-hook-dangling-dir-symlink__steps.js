'use strict';

const assert = require('node:assert/strict');
const {execFileSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const pkg = './executor/claudecode';
const test = 'TestExecHookDanglingDirSymlinkAcceptance';
const context = `${test} in ${pkg}`;

function observe(rows) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'kogen-dangling-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const output = path.join(dir, 'results.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {
      'executor/claudecode/zz_exec_hook_dangling_dir_symlink_test.go': path.join(__dirname, 'exec-hook-dangling-dir-symlink__driver/hook_test.go.txt'),
    }}));
    execFileSync('go', ['test', '-overlay', overlay, '-run', `^${test}$`, '-count=1', pkg], {
      cwd: path.resolve(__dirname, '../..'),
      env: {...process.env, KOGEN_DANGLING_INPUT: JSON.stringify(rows), KOGEN_DANGLING_OUTPUT: output},
      stdio: 'pipe',
    });
    assert.ok(fs.existsSync(output), `${context}: got no result file (test absent or skipped), want measurements from the test`);
    return JSON.parse(fs.readFileSync(output, 'utf8'));
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function verify(rows, got) {
  const want = rows.map(row => ({
    resolved: path.join(got.root, row.resolved),
    allow: row.allow === '' ? null : row.allow === 'true',
  }));
  assert.deepEqual(got.results, want, `${context}: got ${JSON.stringify(got.results)}, want ${JSON.stringify(want)}`);
}

if (require.main === module) {
  const rows = [
    {operation: 'resolveReal', path: 'deep/sub/escape', resolved: 'deep/protected/new.txt', allow: ''},
    {operation: 'resolveReal', path: 'absolute', resolved: 'deep/protected/new.txt', allow: ''},
    {operation: 'resolveReal', path: 'link/missing/new.txt', resolved: 'deep/sub/missing/new.txt', allow: ''},
    {operation: 'resolveReal', path: 'loop', resolved: 'loop', allow: ''},
    {operation: 'decide', path: 'deep/sub/escape', protected: 'deep/protected', resolved: 'deep/protected/new.txt', allow: 'false'},
  ];
  const got = observe(rows);
  verify(rows, got);
  if (process.argv[2] === 'bad') {
    for (const [i, row] of rows.entries()) {
      const bad = structuredClone(got);
      bad.results[i].resolved = path.join(got.root, 'wrong', row.resolved);
      assert.throws(() => verify(rows, bad), {code: 'ERR_ASSERTION'}, context);
    }
    const bad = structuredClone(got);
    bad.results[4].allow = true;
    assert.throws(() => verify(rows, bad), {code: 'ERR_ASSERTION'}, context);
    console.log('rejected each wrong hook result');
    process.exitCode = 1;
  } else {
    console.log('matched known hook results');
  }
} else {
  const {Then} = require('@cucumber/cucumber');
  Then('exec-hook-dangling-dir-symlink: the hook returns these results:', {timeout: 120000}, function (table) {
    const rows = table.hashes();
    verify(rows, observe(rows));
  });
}
