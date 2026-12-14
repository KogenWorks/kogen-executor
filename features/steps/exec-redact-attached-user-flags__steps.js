'use strict';

const assert = require('node:assert/strict');
const {execFileSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {isDeepStrictEqual} = require('node:util');

const cwd = path.resolve(__dirname, '../..');
const pkg = './executor/claudecode';
const test = 'TestAttachedUserFlagsAcceptance';

function verify(rows) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'exec-redact-attached-user-flags-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const binary = path.join(dir, 'redact.test');
    const output = path.join(dir, 'redacted.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {
      'executor/claudecode/zz_attached_user_flags_acceptance_test.go': path.join(__dirname, 'exec-redact-attached-user-flags__driver/redact_test.go.txt'),
    }}));
    execFileSync('go', ['test', '-c', '-overlay', overlay, '-o', binary, pkg], {cwd, stdio: 'pipe'});
    execFileSync(binary, [`-test.run=^${test}$`, '--', JSON.stringify(rows.map(row => row.input)), output], {cwd, stdio: 'pipe'});
    assert.ok(fs.existsSync(output), `${test} in ${pkg}: got no redaction output, want results from the executed observer`);
    const got = JSON.parse(fs.readFileSync(output, 'utf8'));
    const want = rows.map(row => row.want);
    assert.ok(isDeepStrictEqual(got, want), `${test} in ${pkg}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

if (require.main === module) {
  try {
    verify(JSON.parse(process.argv[2]));
    console.log('matched redacted commands');
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
} else {
  const {Then} = require('@cucumber/cucumber');
  for (const kind of ['basic-auth', 'proxy-auth', 'colon-free or credential']) {
    Then(`exec-redact-attached-user-flags: each ${kind} command returns the expected text:`, {timeout: 120000}, function (table) {
      verify(table.hashes());
    });
  }
}
