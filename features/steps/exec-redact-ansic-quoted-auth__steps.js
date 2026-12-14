'use strict';

const assert = require('node:assert/strict');
const {execFileSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {isDeepStrictEqual} = require('node:util');

const cwd = path.resolve(__dirname, '../..');
const pkg = './executor/claudecode';
const test = 'TestANSICQuotedAuthAcceptance';

function verify(rows) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'exec-redact-ansic-quoted-auth-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const binary = path.join(dir, 'redact.test');
    const input = path.join(dir, 'commands.json');
    const output = path.join(dir, 'redacted.json');
    fs.writeFileSync(input, JSON.stringify(rows.map(row => row.input)));
    fs.writeFileSync(overlay, JSON.stringify({Replace: {
      'executor/claudecode/zz_ansic_quoted_auth_acceptance_test.go': path.join(__dirname, 'exec-redact-ansic-quoted-auth__driver/redact_test.go.txt'),
    }}));
    execFileSync('go', ['test', '-c', '-overlay', overlay, '-o', binary, pkg], {cwd, stdio: 'pipe'});
    execFileSync(binary, [`-test.run=^${test}$`, '--', input, output], {cwd, stdio: 'pipe'});
    if (!fs.existsSync(output)) {
      throw new Error(`${test} in ${pkg}: got no redaction output, want results from the executed observer`);
    }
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
  Then('exec-redact-ansic-quoted-auth: each command is logged with only its password redacted:', {timeout: 120000}, function (table) {
    verify(table.hashes());
  });
}
