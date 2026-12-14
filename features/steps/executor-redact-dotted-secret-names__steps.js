'use strict';

const assert = require('node:assert/strict');
const {execFileSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const pkg = './executor/claudecode';
const driver = 'TestDottedSecretNamesAcceptanceDriver';
const cwd = path.resolve(__dirname, '../..');
const context = `${driver} in ${pkg}`;

function run(rows) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'dotted-secret-names-'));
  try {
    const input = path.join(dir, 'input.json');
    const output = path.join(dir, 'output.json');
    const overlay = path.join(dir, 'overlay.json');
    const binary = path.join(dir, 'driver.test');
    fs.writeFileSync(input, JSON.stringify(rows.map(row => row.input)));
    fs.writeFileSync(overlay, JSON.stringify({Replace: {
      'executor/claudecode/zz_dotted_secret_names_acceptance_driver_test.go': path.join(__dirname, 'executor-redact-dotted-secret-names__driver/driver_test.go.txt'),
    }}));
    execFileSync('go', ['test', '-c', '-overlay', overlay, '-o', binary, pkg], {cwd, stdio: 'pipe'});
    execFileSync(binary, [`-test.run=^${driver}$`, '--', input, output], {cwd, stdio: 'pipe'});
    assert.ok(fs.existsSync(output), `${context}: got no result file, want completed driver output`);
    return JSON.parse(fs.readFileSync(output, 'utf8'));
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function compare(rows) {
  assert.ok(rows.length > 0, `${context}: got no inputs, want at least one`);
  const actual = run(rows);
  assert.ok(Array.isArray(actual), `${context}: got ${JSON.stringify(actual)}, want an array`);
  const failures = [];
  if (actual.length !== rows.length) {
    failures.push(`got ${actual.length} results, want ${rows.length}`);
  }
  rows.forEach(({input, want}, i) => {
    if (actual[i] !== want) failures.push(`${input}: got ${actual[i]}, want ${want}`);
  });
  return failures;
}

if (require.main === module) {
  const failures = compare(JSON.parse(process.argv[2]));
  console.log(failures.length === 0 ? 'all inputs matched' : `${context}:\n${failures.join('\n')}`);
  process.exitCode = failures.length === 0 ? 0 : 1;
} else {
  const {Then} = require('@cucumber/cucumber');
  Then('executor-redact-dotted-secret-names: redacting each input gives the expected output:', {timeout: 120000}, function (table) {
    const failures = compare(table.hashes());
    assert.equal(failures.length, 0, `${context}:\n${failures.join('\n')}`);
  });
}
