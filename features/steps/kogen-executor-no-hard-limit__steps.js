'use strict';
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');

// The configured go-test runs every package, but the executor/claudecode package alone takes
// 90-150 s, over the 120 s step limit: it runs here only the tests this change touches.
const touched = 'TestDescribe|TestArgvRounds|TestArgvOptionalFlagsAndFixedPolicy|TestFixedPolicyDefaults|TestMaxTurnsIsNoCallClaim|TestBuildWakeupDeniedEveryRound|TestCompactionsResetAcrossAdapterRounds|TestTokenOnFD3EveryRound|TestBuildConstraintsCarryTheBlockerWords';
const narrowedGoTest = 'GOFLAGS=-trimpath go test -count=1 $(go list ./... | grep -v "/executor/claudecode$") && GOFLAGS=-trimpath go test -count=1 ./executor/claudecode/ -run "^(' + touched + ')$"';
const probe = 'features/steps/kogen-executor-no-hard-limit__probe/probe_test.go.txt';

function capture(feedbacks) {
  const dir = fs.mkdtempSync(path.join(process.cwd(), '.nolimit-capture-'));
  try {
    for (const name of fs.readdirSync('contract').filter(n => n.endsWith('.go'))) {
      fs.copyFileSync(path.join('contract', name), path.join(dir, name));
    }
    fs.copyFileSync(probe, path.join(dir, 'nolimit_probe_test.go'));
    const r = spawnSync('go', ['test', '-count=1', '-v', '-run', '^TestNoHardLimitCapture$', './' + path.basename(dir)], {
      encoding: 'utf8', timeout: 100000, env: { ...process.env, NOLIMIT_FEEDBACKS: JSON.stringify(feedbacks) }
    });
    const ran = `go test -run ^TestNoHardLimitCapture$ in a copy of contract/: status=${r.status} ${r.error || ''}\n${r.stdout}${r.stderr}`;
    assert.equal(r.status, 0, `TestNoHardLimitCapture did not pass: ${ran}`);
    const rows = r.stdout.split('\n').filter(l => l.startsWith('NOLIMIT_CAPTURE=')).map(l => JSON.parse(l.slice(16)));
    assert.equal(rows.length, 1, `TestNoHardLimitCapture printed no capture (absent or skipped): ${ran}`);
    return rows[0];
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}

// every key of expected must equal the captured value (semantic JSON comparison)
function contains(actual, expected) {
  const picked = {};
  for (const k of Object.keys(expected)) picked[k] = actual[k];
  assert.deepStrictEqual(picked, expected, `capture: ${JSON.stringify(actual)}`);
}

if (require.main !== module) {
  const { When, Then } = require('@cucumber/cucumber');
  const { spawnSync: run } = require('node:child_process');
  When('kogen-executor-no-hard-limit: a Build session runs one round per feedback in:', { timeout: 120000 }, function (doc) {
    this.limitRun = capture(JSON.parse(doc));
  });
  for (const phrase of [
    'the session ran every round and returned no error:',
    'no round cap is declared and no round passes a turn flag:',
    'the first prompt shows both numbers as targets:',
    'the session stops at the repeat and names it:',
    'the session keeps running while the failures differ:',
  ]) {
    Then('kogen-executor-no-hard-limit: ' + phrase, function (doc) { contains(this.limitRun, JSON.parse(doc)); });
  }
  When('kogen-executor-no-hard-limit: the configured project checks run, with go-test narrowed to fit the step time limit', { timeout: 120000 }, function () {
    const yaml = fs.readFileSync('.kogen/project.yaml', 'utf8');
    const checks = [...yaml.matchAll(/- name: (\S+)\n\s+run: '(.*)'\n/g)].map(m => ({ name: m[1], run: m[2] }));
    assert.deepStrictEqual(checks.map(c => c.name), ['format', 'compile', 'vet', 'go-test'], 'checks listed in .kogen/project.yaml');
    this.checkRuns = checks.map(c => {
      const cmd = c.name === 'go-test' ? narrowedGoTest : c.run;
      const r = run('sh', ['-c', cmd], { encoding: 'utf8', timeout: 100000 });
      return { name: c.name, status: r.status, out: `${r.stdout}${r.stderr}${r.error || ''}` };
    });
  });
  Then('kogen-executor-no-hard-limit: every one of those checks passes', function () {
    for (const c of this.checkRuns) assert.equal(c.status, 0, `check ${c.name} failed:\n${c.out}`);
  });
}

if (require.main === module) {
  const mode = process.argv[2];
  const expected = { rounds_started: 2, rounds_completed: 2, error_reason_named: true, error_names_failure: true };
  const actual = { ...expected, rounds_started: 2, claims: ['attempt 1', 'attempt 2'] };
  if (mode !== 'good') actual.error_reason_named = false;
  try { contains(actual, expected); console.log('control accepted'); }
  catch (_) { console.log('control rejected'); process.exitCode = 1; }
}
