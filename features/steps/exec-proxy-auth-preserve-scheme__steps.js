'use strict';

const assert = require('node:assert/strict');
const {execFileSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {isDeepStrictEqual} = require('node:util');

const cwd = path.resolve(__dirname, '../..');
const pkg = './executor/claudecode';
const test = 'TestExecProxyAuthPreserveSchemeAcceptance';

function verify(rows) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'exec-proxy-auth-scheme-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const binary = path.join(dir, 'redact.test');
    const output = path.join(dir, 'redacted.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {
      'executor/claudecode/zz_exec_proxy_auth_preserve_scheme_test.go': path.join(__dirname, 'exec-proxy-auth-preserve-scheme__driver/redact_test.go.txt'),
    }}));
    execFileSync('go', ['test', '-c', '-overlay', overlay, '-o', binary, pkg], {cwd, stdio: 'pipe'});
    execFileSync(binary, [`-test.run=^${test}$`, '--', JSON.stringify(rows.map(row => row.input)), output], {cwd, stdio: 'pipe'});
    assert.ok(fs.existsSync(output), `${test} in ${pkg}: got no results (test absent, skipped or ran zero times), want redaction output`);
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
    console.log('matched redacted headers');
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
} else {
  const {Then} = require('@cucumber/cucumber');
  Then('exec-proxy-auth-preserve-scheme: each header redacts to the expected text:', {timeout: 120000}, function (table) {
    verify(table.hashes());
  });
}
