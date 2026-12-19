const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { AfterAll, Given, When, Then } = require('@cucumber/cucumber');

let driverDir = null;
let driverBin = null;
let buildErr = null;

function buildDriver() {
  if (driverBin) {
    return { ok: true, bin: driverBin };
  }
  if (buildErr) {
    return { ok: false, error: buildErr };
  }
  driverDir = fs.mkdtempSync(path.join(os.tmpdir(), 'kogen-silent-round-'));
  const binPath = path.join(driverDir, 'driver');
  try {
    execFileSync('go', ['build', '-o', binPath, './features/steps/silent-round-ends-after-fixed-time__driver/main.go'], {
      cwd: process.cwd(),
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    driverBin = binPath;
    return { ok: true, bin: driverBin };
  } catch (err) {
    const stderr = err.stderr ? String(err.stderr) : String(err.message);
    const stdout = err.stdout ? String(err.stdout) : '';
    buildErr = `${stdout}${stderr}`.trim();
    return { ok: false, error: buildErr };
  }
}

function runDriver(mode) {
  const built = buildDriver();
  if (!built.ok) {
    return { status: 1, stdout: '', stderr: `driver build failed: ${built.error}` };
  }
  try {
    const stdout = execFileSync(built.bin, [mode], {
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

function assertSilentReason(reason, label) {
  assert.equal(typeof reason, 'string', `${label}: expected string reason, got ${typeof reason}`);
  assert.ok(reason.length > 0, `${label}: expected non-empty reason`);
  for (const forbidden of ['deadline', 'interrupted', 'failed', 'protocol', 'unavailable']) {
    assert.notEqual(reason, forbidden, `${label}: silent reason must be distinct from ${forbidden}`);
  }
}

function assertMentionsThirtyMinutes(detail, label) {
  assert.equal(typeof detail, 'string', `${label}: expected string detail`);
  const lower = detail.toLowerCase();
  const has30 = lower.includes('30m') || (lower.includes('30') && lower.includes('minute'));
  assert.ok(has30, `${label}: detail ${JSON.stringify(detail)} must state the 30-minute silent time`);
}

AfterAll(() => {
  if (driverDir) {
    fs.rmSync(driverDir, { recursive: true, force: true });
    driverDir = null;
    driverBin = null;
    buildErr = null;
  }
});

Given('silent-round-ends-after-fixed-time: a stand-in agent that starts a tool call with a child process and goes silent', function () {
  this.driverResult = null;
});

Given('silent-round-ends-after-fixed-time: stand-in agents that go silent while waiting on a command tool call or a path tool call', function () {
  this.driverResult = null;
});

Given('silent-round-ends-after-fixed-time: a stand-in agent that emits events at 20-minute intervals on the test clock', function () {
  this.driverResult = null;
});

Given('silent-round-ends-after-fixed-time: stand-in agents for both claude-code and antigravity executors', function () {
  this.driverResult = null;
});

Given('silent-round-ends-after-fixed-time: stand-in agents that keep emitting events while a short task deadline passes', function () {
  this.driverResult = null;
});

When('silent-round-ends-after-fixed-time: the silent round runs against the test clock', function () {
  this.driverResult = runDriver('silent-ended');
});

When('silent-round-ends-after-fixed-time: the silent detail rounds run against the test clock', function () {
  this.driverResult = runDriver('silent-detail');
});

When('silent-round-ends-after-fixed-time: the busy round runs past 30 minutes total on the test clock', function () {
  this.driverResult = runDriver('busy-round');
});

When('silent-round-ends-after-fixed-time: silent and busy rounds run on every stream-reading executor', function () {
  this.driverResult = runDriver('every-executor');
});

When('silent-round-ends-after-fixed-time: the active rounds run past their task deadline', function () {
  this.driverResult = runDriver('deadline-active');
});

Then('silent-round-ends-after-fixed-time: the silent round fails after 30 minutes with a non-deadline reason and stops the stand-in and its children', function () {
  assert.equal(
    this.driverResult.status,
    0,
    `silent-ended failed (exit ${this.driverResult.status}): ${this.driverResult.stderr || this.driverResult.stdout}`
  );
  const parsed = JSON.parse(this.driverResult.stdout);
  assert.equal(parsed.class, 'executor');
  assertSilentReason(parsed.reason, 'silent-ended');
  assert.equal(parsed.timeout_minutes, 30);
  assert.equal(parsed.early_return, false);
  assert.equal(parsed.agent_alive, false, 'stand-in agent process must not remain running');
  assert.equal(parsed.child_alive, false, 'child process started by stand-in must not remain running');
});

Then('silent-round-ends-after-fixed-time: each failure message states the 30-minute silent time and names the last open tool call with its command or path', function () {
  assert.equal(
    this.driverResult.status,
    0,
    `silent-detail failed (exit ${this.driverResult.status}): ${this.driverResult.stderr || this.driverResult.stdout}`
  );
  const parsed = JSON.parse(this.driverResult.stdout);

  assert.equal(parsed.command_case.class, 'executor');
  assertSilentReason(parsed.command_case.reason, 'command_case');
  assertMentionsThirtyMinutes(parsed.command_case.detail, 'command_case');
  assert.ok(parsed.command_case.detail.includes('Bash'), `command_case detail ${JSON.stringify(parsed.command_case.detail)} must name open tool Bash`);
  assert.ok(parsed.command_case.detail.includes('go test ./hung-pkg'), `command_case detail ${JSON.stringify(parsed.command_case.detail)} must include command`);
  assert.ok(!parsed.command_case.detail.includes('done.go'), `command_case detail ${JSON.stringify(parsed.command_case.detail)} must not name already-finished tool`);

  assert.equal(parsed.path_case.class, 'executor');
  assertSilentReason(parsed.path_case.reason, 'path_case');
  assertMentionsThirtyMinutes(parsed.path_case.detail, 'path_case');
  assert.ok(parsed.path_case.detail.includes('Read'), `path_case detail ${JSON.stringify(parsed.path_case.detail)} must name open tool Read`);
  assert.ok(parsed.path_case.detail.includes('pkg/slow/server.go'), `path_case detail ${JSON.stringify(parsed.path_case.detail)} must include file path`);
});

Then('silent-round-ends-after-fixed-time: the busy round completes with the stand-in result after more than 30 minutes on the test clock', function () {
  assert.equal(
    this.driverResult.status,
    0,
    `busy-round failed (exit ${this.driverResult.status}): ${this.driverResult.stderr || this.driverResult.stdout}`
  );
  const parsed = JSON.parse(this.driverResult.stdout);
  assert.equal(parsed.ending, 'finish');
  assert.ok(parsed.total_advanced_minutes > 30, `expected total_advanced_minutes > 30, got ${parsed.total_advanced_minutes}`);
  assert.equal(parsed.structured.verdict, 'claude-busy-ok');
});

Then('silent-round-ends-after-fixed-time: both executors end a silent round with the shared reason and leave a busy round alone', function () {
  assert.equal(
    this.driverResult.status,
    0,
    `every-executor failed (exit ${this.driverResult.status}): ${this.driverResult.stderr || this.driverResult.stdout}`
  );
  const parsed = JSON.parse(this.driverResult.stdout);

  for (const key of ['claudecode', 'antigravity']) {
    const entry = parsed[key];
    assert.ok(entry, `missing ${key} results`);
    assert.equal(entry.silent.class, 'executor', `${key} silent class`);
    assertSilentReason(entry.silent.reason, `${key} silent`);
    assert.equal(entry.silent.timeout_minutes, 30, `${key} silent timeout_minutes`);
    assert.equal(entry.silent.agent_alive, false, `${key} stand-in must stop`);
    assert.equal(entry.silent.child_alive, false, `${key} child process must stop`);
    assertMentionsThirtyMinutes(entry.silent.detail, `${key} silent`);

    assert.equal(entry.busy.ending, 'finish', `${key} busy ending`);
    assert.ok(entry.busy.total_advanced_minutes > 30, `${key} busy total_advanced_minutes`);
  }

  assert.equal(
    parsed.claudecode.silent.reason,
    parsed.antigravity.silent.reason,
    'both executors must report the same shared silent-round reason'
  );
  assert.ok(parsed.claudecode.silent.detail.includes('Bash'));
  assert.ok(parsed.claudecode.silent.detail.includes('./wait-local-http --claude-hang'));
  assert.ok(parsed.antigravity.silent.detail.includes('run_command'));
  assert.ok(parsed.antigravity.silent.detail.includes('./wait-local-http --agy-hang'));
  assert.equal(parsed.claudecode.busy.structured.verdict, 'claude-busy-ok');
  assert.equal(parsed.antigravity.busy.structured.verdict, 'agy-busy-ok');
});

Then('silent-round-ends-after-fixed-time: both executors fail with the deadline reason when the task deadline passes during active output', function () {
  assert.equal(
    this.driverResult.status,
    0,
    `deadline-active failed (exit ${this.driverResult.status}): ${this.driverResult.stderr || this.driverResult.stdout}`
  );
  const parsed = JSON.parse(this.driverResult.stdout);
  assert.equal(parsed.claudecode.class, 'executor');
  assert.equal(parsed.claudecode.reason, 'deadline');
  assert.equal(parsed.antigravity.class, 'executor');
  assert.equal(parsed.antigravity.reason, 'deadline');
});
