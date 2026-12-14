'use strict';

const assert = require('node:assert/strict');
const {execFileSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {isDeepStrictEqual} = require('node:util');

const pkg = './executor/claudecode';
const test = 'TestExecProxyAuthSingleQuoteAcceptance';

function redact(inputs) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'exec-proxy-auth-single-quote-'));
  try {
    const data = path.join(dir, 'commands.json');
    const overlay = path.join(dir, 'overlay.json');
    const binary = path.join(dir, 'redact.test');
    const cwd = path.resolve(__dirname, '../..');
    fs.writeFileSync(data, JSON.stringify(inputs));
    fs.writeFileSync(overlay, JSON.stringify({Replace: {
      'executor/claudecode/zz_exec_proxy_auth_single_quote_test.go': path.join(__dirname, 'exec-proxy-auth-single-quote__driver/driver_test.go.txt'),
    }}));
    execFileSync('go', ['test', '-c', '-overlay', overlay, '-o', binary, pkg], {cwd, stdio: 'pipe'});
    execFileSync(binary, [`-test.run=^${test}$`], {
      cwd,
      stdio: 'pipe',
      env: {...process.env, KOGEN_EXEC_PROXY_AUTH_COMMANDS: data},
    });
    assert.ok(fs.existsSync(`${data}.out`), `${test} in ${pkg}: got no output, want results from the executed test`);
    return JSON.parse(fs.readFileSync(`${data}.out`, 'utf8'));
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function verify(rows) {
  const got = redact(rows.map(row => row.input));
  const want = rows.map(row => row.want);
  assert.ok(isDeepStrictEqual(got, want), `${test} in ${pkg}: got ${JSON.stringify(got)} want ${JSON.stringify(want)}`);
}

if (require.main === module) {
  try {
    verify(JSON.parse(process.argv[2]));
    console.log('matched commands');
  } catch (err) {
    console.error(err.message);
    process.exitCode = 1;
  }
} else {
  const {Then} = require('@cucumber/cucumber');
  Then('exec-proxy-auth-single-quote: the proxy commands redact to the expected text:', {timeout: 120000}, function (table) {
    verify(table.hashes());
  });
}
