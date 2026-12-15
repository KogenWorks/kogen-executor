'use strict';

const {execFileSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const pkg = './executor/claudecode';
const test = 'TestAttachedCurlHeadersAcceptance';

function verify(rows) {
  const cwd = path.resolve(__dirname, '../..');
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'attached-curl-headers-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const binary = path.join(dir, 'redact.test');
    const result = path.join(dir, 'result.json');
    const context = `${pkg} ${test}`;
    fs.writeFileSync(overlay, JSON.stringify({Replace: {
      'executor/claudecode/zz_attached_curl_headers_acceptance_test.go': path.join(__dirname, 'exec-claudecode-redact-attached-curl-headers__driver/redact_test.go.txt'),
    }}));
    try {
      execFileSync('go', ['test', '-c', '-overlay', overlay, '-o', binary, pkg], {cwd, stdio: 'pipe'});
      execFileSync(binary, [`-test.run=^${test}$`, '--', result], {
        cwd, input: JSON.stringify(rows.map(row => row.input)),
      });
    } catch (error) {
      throw new Error(`${context}: got ${error.message}, want a successful build and test run`);
    }
    if (!fs.existsSync(result)) {
      throw new Error(`${context}: got no result (test absent or did not run), want one result per input`);
    }
    const got = JSON.parse(fs.readFileSync(result, 'utf8'));
    if (!Array.isArray(got) || got.length !== rows.length) {
      throw new Error(`${context}: got ${JSON.stringify(got)}, want ${rows.length} command results`);
    }
    const differences = rows.flatMap(({input, want}, i) => got[i] === want ? [] : [
      `${JSON.stringify(input)}: got ${JSON.stringify(got[i])}, want ${JSON.stringify(want)}`,
    ]);
    if (differences.length) throw new Error(`${context}:\n${differences.join('\n')}`);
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
  Then('exec-claudecode-redact-attached-curl-headers: each command returns the expected text:', {timeout: 120000}, function (table) {
    verify(table.hashes());
  });
}
