const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const { Then } = require('@cucumber/cucumber');

function runNamedTest(name) {
  const pkg = './executor/claudecode';
  const args = ['test', '-timeout', '15s', '-count=1', '-v', '-run', `^${name}$`, pkg];
  const cmd = `GOFLAGS=-trimpath go ${args.join(' ')}`;
  let output = '';
  try {
    output = execFileSync('go', args, {
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'pipe'],
      env: { ...process.env, GOFLAGS: '-trimpath' },
      timeout: 45000,
    });
  } catch (err) {
    const stdout = err.stdout ? String(err.stdout) : '';
    const stderr = err.stderr ? String(err.stderr) : '';
    const combined = `${stdout}${stderr}`;
    const ran = combined.includes(`=== RUN   ${name}`);
    const timedOut = combined.includes('panic: test timed out');
    const outcome = timedOut
      ? `ran and timed out after 15s`
      : ran
        ? `ran and failed (status: ${err.status ?? 'signal'})`
        : `did not run (status: ${err.status ?? 'signal'})`;
    assert.fail(
      `required test ${name} ${outcome} in ${pkg}\ncommand: ${cmd}\n${combined}`
    );
  }
  const passLine = `--- PASS: ${name} (`;
  assert.ok(
    output.includes(passLine),
    `required test ${name} did not report passing in ${pkg}\ncommand: ${cmd}\n${output}`
  );
}

Then(
  'repair-main-210b541c: TestStoppedChildDoesNotHangRound passes in the claudecode package',
  { timeout: 60000 },
  () => {
    runNamedTest('TestStoppedChildDoesNotHangRound');
  }
);

Then(
  'repair-main-210b541c: TestBrieflyStoppedChildNotEnded passes in the claudecode package',
  { timeout: 60000 },
  () => {
    runNamedTest('TestBrieflyStoppedChildNotEnded');
  }
);
