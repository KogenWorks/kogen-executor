'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {execFileSync} = require('node:child_process');

const packagePath = './executor/claudecode';
const driverName = 'TestProxyUserAcceptanceDriver';

function run(rows) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'proxy-user-acceptance-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const input = path.join(dir, 'input.json');
    const binary = path.join(dir, 'driver.test');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {
      'executor/claudecode/zz_proxy_user_acceptance_driver_test.go': path.join(__dirname, 'executor-redact-proxy-user-basic-auth__driver/driver_test.go.txt'),
    }}));
    fs.writeFileSync(input, JSON.stringify(rows.map(row => row.input)));
    const cwd = path.resolve(__dirname, '../..');
    execFileSync('go', ['test', '-c', '-overlay', overlay, '-o', binary, packagePath], {cwd, stdio: 'pipe'});
    execFileSync(binary, [`-test.run=^${driverName}$`], {
      cwd,
      stdio: 'pipe',
      env: {...process.env, KOGEN_PROXY_USER_ACCEPTANCE_INPUT: input},
    });
    const report = input + '.out';
    assert.ok(fs.existsSync(report), `${driverName} in ${packagePath}: got no output file, want completed driver output`);
    return JSON.parse(fs.readFileSync(report, 'utf8'));
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function mismatches(rows) {
  assert.ok(rows.length > 0, `${driverName} in ${packagePath}: got an empty table, want commands`);
  const actual = run(rows);
  assert.ok(Array.isArray(actual), `${driverName} in ${packagePath}: got ${JSON.stringify(actual)}, want an array of commands`);
  const failures = [];
  if (actual.length !== rows.length) {
    failures.push(`got ${actual.length} commands, want ${rows.length}`);
  }
  for (const [i, {input, want}] of rows.entries()) {
    if (actual[i] !== want) failures.push(`${input}: got ${actual[i]}, want ${want}`);
  }
  return failures;
}

if (require.main === module) {
  const [input, want] = process.argv.slice(2);
  const failures = mismatches([{input, want}]);
  console.log(failures.length === 0 ? 'matched command' : failures.join('\n'));
  process.exitCode = failures.length === 0 ? 0 : 1;
} else {
  const {Then} = require('@cucumber/cucumber');
  Then('executor-redact-proxy-user-basic-auth: redacting each command gives the expected command:', {timeout: 120000}, function (table) {
    const failures = mismatches(table.hashes());
    assert.equal(failures.length, 0, `${driverName} in ${packagePath}:\n${failures.join('\n')}`);
  });
}
