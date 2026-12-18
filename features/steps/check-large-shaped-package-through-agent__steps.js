const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { AfterAll, Given, When, Then } = require('@cucumber/cucumber');

let driverDir = null;
let driverBin = null;

function ensureDriver() {
  if (driverBin) {
    return driverBin;
  }
  driverDir = fs.mkdtempSync(path.join(os.tmpdir(), 'kogen-agy-limit-'));
  const binPath = path.join(driverDir, 'driver');
  execFileSync('go', ['build', '-o', binPath, './features/steps/check-large-shaped-package-through-agent__driver'], {
    cwd: process.cwd(),
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  driverBin = binPath;
  return driverBin;
}

function runDriver(mode) {
  const bin = ensureDriver();
  try {
    const stdout = execFileSync(bin, [mode], {
      cwd: process.cwd(),
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    return { status: 0, stdout, stderr: '' };
  } catch (err) {
    return {
      status: typeof err.status === 'number' ? err.status : 1,
      stdout: err.stdout ? String(err.stdout) : '',
      stderr: err.stderr ? String(err.stderr) : String(err.message),
    };
  }
}

AfterAll(() => {
  if (driverDir) {
    fs.rmSync(driverDir, { recursive: true, force: true });
    driverDir = null;
    driverBin = null;
  }
});

Given('check-large-shaped-package-through-agent: a fake agy binary that records stdin and returns structured results', function () {
  this.driverMode = null;
  this.driverResult = null;
  ensureDriver();
});

Given('check-large-shaped-package-through-agent: a fake agy binary that fails if invoked', function () {
  this.driverMode = null;
  this.driverResult = null;
  ensureDriver();
});

Given('check-large-shaped-package-through-agent: the antigravity package source is present', function () {
  const streamPath = path.join(process.cwd(), 'executor', 'antigravity', 'stream.go');
  assert.equal(fs.existsSync(streamPath), true, `expected ${streamPath} to exist`);
  this.streamPath = streamPath;
});

When('check-large-shaped-package-through-agent: read-only shape decision and literal checks run over a 200000-byte package and a 524288-byte package', function () {
  this.driverResult = runDriver('large');
});

When('check-large-shaped-package-through-agent: a read-only shape check runs with a prompt one byte above FirstPromptLimit', function () {
  this.driverResult = runDriver('overflow');
});

When('check-large-shaped-package-through-agent: a read-only shape check runs with a 4096-byte package under the old 131072-byte cap', function () {
  this.driverResult = runDriver('small');
});

When('check-large-shaped-package-through-agent: the promptLimit definition is inspected and TestPromptLimit is run', function () {
  this.streamSource = fs.readFileSync(this.streamPath, 'utf8');
  const args = ['test', '-v', '-run', '^TestPromptLimit$', './executor/antigravity'];
  this.testCmd = `go ${args.join(' ')}`;
  try {
    const out = execFileSync('go', args, {
      cwd: process.cwd(),
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    this.testRun = { status: 0, output: out };
  } catch (err) {
    const out = `${err.stdout ? String(err.stdout) : ''}${err.stderr ? String(err.stderr) : ''}`;
    this.testRun = { status: typeof err.status === 'number' ? err.status : 1, output: out };
  }
});

Then('check-large-shaped-package-through-agent: every check completes with its structured result and delivers the full prompt over stdin', function () {
  assert.equal(
    this.driverResult.status,
    0,
    `large-package checks failed (exit ${this.driverResult.status}): ${this.driverResult.stderr || this.driverResult.stdout}`
  );
  const parsed = JSON.parse(this.driverResult.stdout);
  assert.equal(parsed.decision.check, 'decision');
  assert.equal(parsed.decision.verdict, 'pass');
  assert.equal(parsed.literal.check, 'literal');
  assert.equal(parsed.literal.verdict, 'pass');
  assert.equal(parsed.ceiling.check, 'ceiling');
  assert.equal(parsed.ceiling.verdict, 'pass');
});

Then('check-large-shaped-package-through-agent: the check fails with an executor protocol error naming the role, session, prompt size and maximum without invoking agy or returning a partial result', function () {
  assert.equal(
    this.driverResult.status,
    0,
    `overflow check failed (exit ${this.driverResult.status}): ${this.driverResult.stderr || this.driverResult.stdout}`
  );
  const parsed = JSON.parse(this.driverResult.stdout);
  assert.equal(parsed.class, 'executor');
  assert.equal(parsed.reason, 'protocol');
  assert.equal(parsed.invoked, false);
  assert.equal(parsed.partial_structured, false);
  assert.ok(parsed.limit >= 524288, `expected FirstPromptLimit >= 524288, got ${parsed.limit}`);
  assert.ok(parsed.error.includes(parsed.role), `error ${JSON.stringify(parsed.error)} must name role ${parsed.role}`);
  assert.ok(parsed.error.includes(parsed.session_id), `error ${JSON.stringify(parsed.error)} must name session ${parsed.session_id}`);
  assert.ok(parsed.error.includes(String(parsed.size)), `error ${JSON.stringify(parsed.error)} must name prompt size ${parsed.size}`);
  assert.ok(parsed.error.includes(String(parsed.limit)), `error ${JSON.stringify(parsed.error)} must name maximum ${parsed.limit}`);
});

Then('check-large-shaped-package-through-agent: the check completes with its structured result and preserves read-only plan framing', function () {
  assert.equal(
    this.driverResult.status,
    0,
    `small-package check failed (exit ${this.driverResult.status}): ${this.driverResult.stderr || this.driverResult.stdout}`
  );
  const parsed = JSON.parse(this.driverResult.stdout);
  assert.equal(parsed.result.verdict, 'pass');
  assert.equal(parsed.read_only_instruction, true);
  assert.equal(parsed.skip_permissions, true);
  assert.equal(parsed.usage_state, 'complete');
});

Then('check-large-shaped-package-through-agent: promptLimit has a comment explaining what it protects and TestPromptLimit passes', function () {
  const lines = this.streamSource.split(/\r?\n/);
  const defIndex = lines.findIndex((line) => /^\s*const\s+promptLimit\s*=/.test(line));
  assert.ok(defIndex >= 0, 'const promptLimit definition not found in executor/antigravity/stream.go');
  const commentLines = [];
  for (let i = defIndex - 1; i >= 0; i--) {
    const trimmed = lines[i].trim();
    if (trimmed.startsWith('//')) {
      commentLines.unshift(trimmed.slice(2).trim());
      continue;
    }
    break;
  }
  const commentText = commentLines.join(' ').trim();
  assert.ok(
    commentText.length >= 20,
    `expected a comment explaining what promptLimit protects directly above its definition in executor/antigravity/stream.go, got ${JSON.stringify(commentText)}`
  );

  const testName = 'TestPromptLimit';
  const pkg = './executor/antigravity';
  const out = this.testRun.output;
  if (this.testRun.status !== 0) {
    assert.fail(`required test ${testName} in ${pkg} (${this.testCmd}) failed with exit ${this.testRun.status}:\n${out}`);
  }
  if (out.includes(`--- SKIP: ${testName}`)) {
    assert.fail(`required test ${testName} in ${pkg} (${this.testCmd}) was skipped:\n${out}`);
  }
  if (!out.includes(`--- PASS: ${testName} (`)) {
    assert.fail(`required test ${testName} in ${pkg} (${this.testCmd}) did not run or pass (absent/zero runs):\n${out}`);
  }
});
