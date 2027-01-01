const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { After, Given, Then, When } = require('@cucumber/cucumber');

const DRIVER_SRC = path.join('features', 'steps', 'repair-main-9721c0da__driver', 'main.go');

function ensureDriver(world) {
  if (world.repairDriverBin) {
    return world.repairDriverBin;
  }
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'repair-main-9721c0da-'));
  const bin = path.join(dir, 'driver');
  execFileSync('go', ['build', '-o', bin, DRIVER_SRC], { stdio: 'pipe' });
  world.repairDriverDir = dir;
  world.repairDriverBin = bin;
  return bin;
}

function runDriver(world, mode) {
  const bin = ensureDriver(world);
  try {
    const out = execFileSync(bin, [mode], { encoding: 'utf8', stdio: 'pipe' });
    return { status: 0, output: out.trim() };
  } catch (err) {
    const out = `${err.stdout || ''}${err.stderr || ''}`.trim();
    return { status: err.status ?? 1, output: out };
  }
}

After(function () {
  if (this.repairDriverDir) {
    fs.rmSync(this.repairDriverDir, { recursive: true, force: true });
    this.repairDriverDir = null;
    this.repairDriverBin = null;
  }
});

Given('repair-main-9721c0da: the claudecode test package exists', function () {
  assert.ok(fs.statSync(path.join('executor', 'claudecode')).isDirectory());
  assert.ok(fs.statSync(path.join('executor', 'claudecode', 'fake_test.go')).isFile());
});

When('repair-main-9721c0da: I inspect executable writes in the claudecode test files', function () {
  this.callsResult = runDriver(this, 'calls');
  this.helperResult = runDriver(this, 'helper');
});

Then('repair-main-9721c0da: no claudecode test file calls os.WriteFile with executable mode outside writeExecutable', function () {
  assert.equal(this.callsResult.status, 0, `unexpected executable os.WriteFile calls:\n${this.callsResult.output}`);
});

Then('repair-main-9721c0da: writeExecutable holds syscall.ForkLock for reading around os.WriteFile', function () {
  assert.equal(this.helperResult.status, 0, `writeExecutable guard check failed:\n${this.helperResult.output}`);
});
