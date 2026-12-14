const assert = require('node:assert/strict');
const path = require('node:path');
const { execFileSync } = require('node:child_process');

function verify(base, rows) {
  const driver = path.join(__dirname, 'executor-budget-json-stream-bytes__driver/main.go');
  const results = JSON.parse(execFileSync('go', ['run', driver], {
    cwd: path.resolve(__dirname, '../..'), encoding: 'utf8', stdio: ['pipe', 'pipe', 'pipe'],
    input: JSON.stringify(rows.map(({ encoding, record }) => ({ encoding, record }))),
  }));
  assert.equal(results.length, rows.length, `got ${results.length} observations, want ${rows.length}`);
  const failures = [];
  rows.forEach(({ encoding, record, type, message }, i) => {
    const want = [message, base.Exit, { ...base.ProviderFailure, ...JSON.parse(record) }, type];
    try {
      assert.deepEqual(results[i], want);
    } catch (error) {
      failures.push(`${encoding} ${record}: got ${JSON.stringify(results[i])}, want ${JSON.stringify(want)}`);
    }
  });
  if (failures.length) throw new Error(failures.join('\n'));
}

if (require.main === module) {
  try {
    verify(JSON.parse(process.argv[2]), JSON.parse(process.argv[3]));
    process.stdout.write('verified\n');
  } catch (error) {
    process.stderr.write(`${error.message}\n`);
    process.exitCode = 1;
  }
} else {
  const { Given, Then } = require('@cucumber/cucumber');
  Given('executor-budget-json-stream-bytes: the unchanged budget failure fields are', function (doc) {
    this.base = JSON.parse(doc);
  });
  Then('executor-budget-json-stream-bytes: budget failures report these messages and preserve the recorded diagnostics', { timeout: 120000 }, function (table) {
    verify(this.base, table.hashes());
  });
}
