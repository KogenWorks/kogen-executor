'use strict';

const {execFileSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const cwd = path.resolve(__dirname, '../..');
const pkg = './executor/claudecode';
const test = 'TestAttachedAndProxyHeadersAcceptance';

function verify(rows) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'exec-redact-attached-h-proxy-hdr-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const binary = path.join(dir, 'redact.test');
    const result = path.join(dir, 'result.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {
      'executor/claudecode/zz_attached_and_proxy_headers_acceptance_test.go': path.join(__dirname, 'exec-redact-attached-h-proxy-hdr__driver/redact_test.go.txt'),
    }}));
    execFileSync('go', ['test', '-c', '-overlay', overlay, '-o', binary, pkg], {cwd, stdio: 'pipe'});
    execFileSync(binary, [`-test.run=^${test}$`, '--', JSON.stringify(rows.map(row => row.input)), result], {cwd, stdio: 'pipe'});
    if (!fs.existsSync(result)) {
      throw new Error(`${pkg} ${test}: got no result, want output from the executed test`);
    }
    const got = JSON.parse(fs.readFileSync(result, 'utf8'));
    if (!Array.isArray(got) || got.length !== rows.length) {
      throw new Error(`${pkg} ${test}: got ${JSON.stringify(got)}, want ${rows.length} command results`);
    }
    const differences = rows.flatMap(({input, want}, i) => got[i] === want ? [] : [
      `${JSON.stringify(input)}: got ${JSON.stringify(got[i])}, want ${JSON.stringify(want)}`,
    ]);
    if (differences.length) {
      throw new Error(`${pkg} ${test}:\n${differences.join('\n')}`);
    }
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
  Then('exec-redact-attached-h-proxy-hdr: each command returns the expected text:', {timeout: 120000}, function (table) {
    verify(table.hashes());
  });
}
