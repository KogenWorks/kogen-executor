'use strict';

const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');

const PREFIX = 'agent-reads-saved-sign-in-from-scheduler: ';
const FORCE_VAR = 'AGY_CLI_FORCE_FILE_TOKEN_STORAGE';
const DRIVER_SRC = path.join(__dirname, 'agent-reads-saved-sign-in-from-scheduler__driver/main.go');

const BASELINE_ARGS = [
  '--model', 'test-model',
  '--effort', 'low',
  '--input-format', 'stream-json',
  '--output-format', 'stream-json',
  '-p=',
  '--dangerously-skip-permissions',
  '--settings', '{"agentMode":""}',
  '--json-schema', '{"type":"object"}',
];

const EXISTING_ARGUMENT_TESTS = [
  {
    name: 'TestLongPromptAndFailedUsage',
    file: 'executor/antigravity/stream_test.go',
    sha256: 'ea5ee94b51761dc9a4e082bbaa592c0683aa76e079fc0e514a84310f89e2ab42',
  },
  {
    name: 'TestResumeShapeQuestion',
    file: 'executor/antigravity/question_test.go',
    sha256: 'a801188b85beaf81723a9a4d05ad8f0ce4f42c79cef450b001b493bdb5e76881',
  },
];

let cachedDriverDir = null;
let cachedDriverBin = null;

function buildDriver() {
  if (cachedDriverBin && fs.existsSync(cachedDriverBin)) {
    return cachedDriverBin;
  }
  cachedDriverDir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-env-driver-'));
  cachedDriverBin = path.join(cachedDriverDir, 'driver');
  const res = spawnSync('go', ['build', '-o', cachedDriverBin, DRIVER_SRC], {
    cwd: process.cwd(),
    encoding: 'utf8',
    timeout: 90000,
  });
  assert.equal(res.status, 0, `go build driver failed: ${res.error || ''}\n${res.stdout}${res.stderr}`);
  return cachedDriverBin;
}

function runDriver(args) {
  const bin = buildDriver();
  const res = spawnSync(bin, args, {
    cwd: process.cwd(),
    encoding: 'utf8',
    timeout: 30000,
  });
  assert.equal(res.status, 0, `driver ${args.join(' ')} failed: ${res.error || ''}\n${res.stdout}${res.stderr}`);
  return JSON.parse(res.stdout);
}

function envEntries(envList, key) {
  const prefix = `${key}=`;
  return envList.filter((kv) => kv.startsWith(prefix));
}

function assertEnvSetForRoles(observations, roles) {
  for (const role of roles) {
    const obs = observations[role];
    assert.ok(obs, `missing observation for role ${role}`);
    const entries = envEntries(obs.child_env, FORCE_VAR);
    assert.deepEqual(
      entries,
      [`${FORCE_VAR}=1`],
      `role ${role}: expected ${FORCE_VAR}=1, got ${JSON.stringify(entries)}`
    );
  }
}

function assertCallerValueKept(obs, expectedValue) {
  assert.ok(obs, 'missing observation');
  const entries = envEntries(obs.child_env, FORCE_VAR);
  assert.deepEqual(
    entries,
    [`${FORCE_VAR}=${expectedValue}`],
    `expected caller value ${FORCE_VAR}=${expectedValue}, got ${JSON.stringify(entries)}`
  );
}

function assertRestUnchanged(obs) {
  assert.ok(obs, 'missing observation');
  const expectedEnv = [...obs.parent_env, `${FORCE_VAR}=1`].sort();
  const actualEnv = [...obs.child_env].sort();
  assert.deepEqual(
    actualEnv,
    expectedEnv,
    `child environment must differ from parent only by ${FORCE_VAR}=1`
  );
  assert.deepEqual(
    obs.args,
    BASELINE_ARGS,
    `child arguments changed: got ${JSON.stringify(obs.args)}, want ${JSON.stringify(BASELINE_ARGS)}`
  );
}

function assertClaudecodeUntouched(obs) {
  assert.ok(obs, 'missing claudecode observation');
  const entries = envEntries(obs.child_env, FORCE_VAR);
  assert.deepEqual(
    entries,
    [],
    `claudecode must not receive ${FORCE_VAR}, got ${JSON.stringify(entries)}`
  );
}

function extractFunctionHash(filePath, fnName) {
  const src = fs.readFileSync(filePath, 'utf8');
  const start = src.indexOf(`func ${fnName}(`);
  assert.ok(start >= 0, `${filePath} is missing ${fnName}`);
  const end = src.indexOf('\n}\n', start);
  assert.ok(end >= 0, `${filePath} has malformed ${fnName}`);
  const body = src.slice(start, end + 2);
  return crypto.createHash('sha256').update(body).digest('hex');
}

function checkGoTestOutput(output, status, cmdDesc, requiredNames) {
  assert.equal(status, 0, `${cmdDesc} exited with status ${status}\n${output}`);
  const lines = output.split(/\r?\n/);
  for (const name of requiredNames) {
    const passed = lines.some((l) => l.startsWith(`--- PASS: ${name} (`));
    if (!passed) {
      let outcome = 'absent or ran zero times';
      if (lines.some((l) => l.startsWith(`--- SKIP: ${name} (`))) {
        outcome = 'skipped';
      } else if (lines.some((l) => l.startsWith(`--- FAIL: ${name} (`))) {
        outcome = 'failed';
      }
      assert.fail(`required test ${name} did not pass in ${cmdDesc}: ${outcome}\n${output}`);
    }
  }
}

function assertExistingTestsUnchanged() {
  for (const t of EXISTING_ARGUMENT_TESTS) {
    const hash = extractFunctionHash(t.file, t.name);
    assert.equal(
      hash,
      t.sha256,
      `existing argument test ${t.name} in ${t.file} was edited (sha256 got ${hash}, want ${t.sha256})`
    );
  }
  const names = EXISTING_ARGUMENT_TESTS.map((t) => t.name);
  const pattern = `^(${names.join('|')})$`;
  const args = ['test', '-count=1', '-v', './executor/antigravity', '-run', pattern];
  const cmdDesc = `go ${args.join(' ')}`;
  const res = spawnSync('go', args, {
    cwd: process.cwd(),
    encoding: 'utf8',
    timeout: 90000,
  });
  const output = (res.stdout || '') + (res.stderr || '');
  checkGoTestOutput(output, res.status, cmdDesc, names);
}

function observerControl(mode) {
  const names = EXISTING_ARGUMENT_TESTS.map((t) => t.name);
  const pattern = `^(${names.join('|')})$`;
  const args = ['test', '-count=1', '-v', './executor/antigravity', '-run', pattern];
  const cmdDesc = `go ${args.join(' ')}`;
  const realTestRun = spawnSync('go', args, {cwd: process.cwd(), encoding: 'utf8', timeout: 90000});
  const realOutput = (realTestRun.stdout || '') + (realTestRun.stderr || '');

  const parentEnv = ['PATH=/usr/bin', 'KOGEN_ACCEPTANCE_SENTINEL=keep-me'];
  const goodObs = {
    parent_env: parentEnv,
    child_env: [...parentEnv, `${FORCE_VAR}=1`],
    args: [...BASELINE_ARGS],
  };
  assertEnvSetForRoles({shape: goodObs, build: goodObs, review: goodObs}, ['shape', 'build', 'review']);
  assertCallerValueKept({child_env: [...parentEnv, `${FORCE_VAR}=0`]}, '0');
  assertRestUnchanged(goodObs);
  assertClaudecodeUntouched({child_env: parentEnv});
  checkGoTestOutput(realOutput, realTestRun.status, cmdDesc, names);

  if (mode === 'good') {
    console.log('observer accepted');
    return;
  }
  assert.equal(mode, 'bad');
  assert.throws(() => assertEnvSetForRoles({shape: goodObs, build: {child_env: parentEnv}, review: goodObs}, ['shape', 'build', 'review']), assert.AssertionError);
  assert.throws(() => assertCallerValueKept({child_env: [...parentEnv, `${FORCE_VAR}=1`]}, '0'), assert.AssertionError);
  assert.throws(() => assertRestUnchanged({...goodObs, child_env: [...goodObs.child_env, 'EXTRA=1']}), assert.AssertionError);
  assert.throws(() => assertRestUnchanged({...goodObs, args: [...BASELINE_ARGS, '--extra']}), assert.AssertionError);
  assert.throws(() => assertClaudecodeUntouched({child_env: [...parentEnv, `${FORCE_VAR}=1`]}), assert.AssertionError);
  assert.throws(() => checkGoTestOutput('=== RUN   TestResumeShapeQuestion\n--- PASS: TestResumeShapeQuestion (0.10s)\nPASS\n', 0, cmdDesc, names), assert.AssertionError);
  console.log('observer rejected');
  process.exitCode = 1;
}

if (require.main === module) {
  observerControl(process.argv[2]);
} else {
  const {Given, When, Then, After} = require('@cucumber/cucumber');

  Given(PREFIX + "Kogen's environment does not set AGY_CLI_FORCE_FILE_TOKEN_STORAGE", function() {
    this.agyEnvMode = 'unset';
  });

  Given(PREFIX + "Kogen's environment sets AGY_CLI_FORCE_FILE_TOKEN_STORAGE to {string}", function(val) {
    this.agyEnvMode = `preset:${val}`;
  });

  When(PREFIX + 'an Antigravity round runs for each of shape, build and review', {timeout: 100000}, function() {
    this.agyDirs = this.agyDirs || [];
    this.agyRoleObs = {};
    for (const role of ['shape', 'build', 'review']) {
      const dir = fs.mkdtempSync(path.join(os.tmpdir(), `agy-env-${role}-`));
      this.agyDirs.push(dir);
      this.agyRoleObs[role] = runDriver(['antigravity', role, dir, this.agyEnvMode || 'unset']);
    }
  });

  When(PREFIX + 'an Antigravity round runs for role {string}', {timeout: 100000}, function(role) {
    this.agyDirs = this.agyDirs || [];
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), `agy-env-${role}-`));
    this.agyDirs.push(dir);
    this.agyObs = runDriver(['antigravity', role, dir, this.agyEnvMode || 'unset']);
  });

  When(PREFIX + 'a Claude Code round runs with the fake binary', {timeout: 100000}, function() {
    this.agyDirs = this.agyDirs || [];
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'claude-env-'));
    this.agyDirs.push(dir);
    this.claudeObs = runDriver(['claudecode', dir]);
  });

  Then(PREFIX + 'each role records AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1', function() {
    assertEnvSetForRoles(this.agyRoleObs, ['shape', 'build', 'review']);
  });

  Then(PREFIX + 'the fake agent records AGY_CLI_FORCE_FILE_TOKEN_STORAGE={string}', function(val) {
    assertCallerValueKept(this.agyObs, val);
  });

  Then(PREFIX + 'the recorded environment differs only by AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 and the arguments match the baseline', function() {
    assertRestUnchanged(this.agyObs);
  });

  Then(PREFIX + 'the fake claude binary records no AGY_CLI_FORCE_FILE_TOKEN_STORAGE variable', function() {
    assertClaudecodeUntouched(this.claudeObs);
  });

  Then(PREFIX + 'the existing antigravity argument tests pass without edits', {timeout: 100000}, function() {
    assertExistingTestsUnchanged();
  });

  After(function() {
    if (this.agyDirs) {
      for (const dir of this.agyDirs) {
        fs.rmSync(dir, {recursive: true, force: true});
      }
      this.agyDirs = [];
    }
  });
}
