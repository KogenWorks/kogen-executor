'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');

const PREFIX = 'external-tool-review-sees-images: ';
const DRIVER_SRC = path.join(__dirname, 'external-tool-review-sees-images__driver/main.go');

const BASELINE_LIVE_SKIPS = [
  'TestLive/antigravity/shape',
  'TestLive/antigravity/build',
  'TestLive/antigravity/review',
  'TestLive/antigravity-claude/shape',
  'TestLive/antigravity-claude/build',
  'TestLive/antigravity-claude/review',
  'TestLive/claude-code/shape',
  'TestLive/claude-code/build',
  'TestLive/claude-code/review',
];

let cachedDriverDir = null;
let cachedDriverBin = null;

function buildDriver() {
  if (cachedDriverBin && fs.existsSync(cachedDriverBin)) {
    return cachedDriverBin;
  }
  cachedDriverDir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-images-driver-'));
  cachedDriverBin = path.join(cachedDriverDir, 'driver');
  const res = spawnSync('go', ['build', '-o', cachedDriverBin, DRIVER_SRC], {
    cwd: process.cwd(),
    encoding: 'utf8',
    timeout: 90000,
  });
  assert.equal(res.status, 0, `go build driver failed: ${res.error || ''}\n${res.stdout}${res.stderr}`);
  return cachedDriverBin;
}

function runDriver(kind) {
  const bin = buildDriver();
  const res = spawnSync(bin, [kind], {
    cwd: process.cwd(),
    encoding: 'utf8',
    timeout: 30000,
  });
  assert.equal(res.status, 0, `driver ${kind} failed: ${res.error || ''}\n${res.stdout}${res.stderr}`);
  return JSON.parse(res.stdout);
}

function assertAntigravityCapabilitiesImages(obs) {
  assert.ok(obs, 'missing Antigravity descriptor observation');
  assert.equal(obs.capabilities_images, true, `Capabilities.Images got ${obs.capabilities_images}, want true`);
}

function assertAntigravityRoleImages(obs) {
  assert.ok(obs && obs.roles, 'missing Antigravity RoleCapabilities observation');
  for (const role of ['shape', 'build', 'review']) {
    assert.equal(
      obs.roles[role],
      true,
      `RoleCapabilities[${role}].Images got ${obs.roles[role]}, want true`
    );
  }
}

function assertAntigravityForReviewImages(obs) {
  assert.ok(obs, 'missing Antigravity descriptor observation');
  assert.equal(obs.for_review_ok, true, `For(executor.RoleReview) ok got ${obs.for_review_ok}, want true`);
  assert.equal(obs.for_review_images, true, `For(executor.RoleReview).Images got ${obs.for_review_images}, want true`);
}

function assertClaudeForReviewImagesFalse(obs) {
  assert.ok(obs, 'missing Claude Code descriptor observation');
  assert.equal(obs.for_review_ok, true, `Claude Code For(executor.RoleReview) ok got ${obs.for_review_ok}, want true`);
  assert.equal(obs.for_review_images, false, `Claude Code For(executor.RoleReview).Images got ${obs.for_review_images}, want false`);
}

function assertClaudeCapabilitiesImagesFalse(obs) {
  assert.ok(obs, 'missing Claude Code descriptor observation');
  assert.equal(obs.capabilities_images, false, `Claude Code Capabilities.Images got ${obs.capabilities_images}, want false`);
}

function checkLiveTestOutput(output, status, cmdDesc, requireNewSkip) {
  assert.equal(status, 0, `${cmdDesc} exited with status ${status}\n${output}`);
  const lines = output.split(/\r?\n/);
  assert.ok(lines.includes('PASS'), `${cmdDesc} did not report PASS\n${output}`);
  const failed = [];
  const skipped = [];
  for (const line of lines) {
    const fm = line.match(/^\s*--- FAIL:\s+(\S+)\s+\(/);
    if (fm) {
      failed.push(fm[1]);
    }
    const sm = line.match(/^\s*--- SKIP:\s+(\S+)\s+\(/);
    if (sm) {
      skipped.push(sm[1]);
    }
  }
  assert.deepEqual(failed, [], `${cmdDesc} had failed tests: ${failed.join(', ')}\n${output}`);
  for (const name of BASELINE_LIVE_SKIPS) {
    assert.ok(
      skipped.includes(name),
      `${cmdDesc} missing baseline skipped test ${name}; observed skipped: ${skipped.join(', ')}\n${output}`
    );
  }
  const extraSkips = skipped.filter((name) => !BASELINE_LIVE_SKIPS.includes(name));
  if (requireNewSkip) {
    assert.ok(
      extraSkips.length > 0,
      `${cmdDesc} skipped no new live case beyond the ${BASELINE_LIVE_SKIPS.length} baseline subtests; observed skipped: ${skipped.join(', ')}\n${output}`
    );
  }
}

function envWithoutLiveSwitch() {
  const env = {...process.env};
  delete env.KOGEN_LIVE_EXECUTORS;
  return env;
}

function observerControl(mode) {
  const cmdDesc = 'go test -v -count=1 ./executor/live';
  const realRun = spawnSync('go', ['test', '-v', '-count=1', './executor/live'], {
    cwd: process.cwd(),
    env: envWithoutLiveSwitch(),
    encoding: 'utf8',
    timeout: 90000,
  });
  const realOutput = (realRun.stdout || '') + (realRun.stderr || '');
  checkLiveTestOutput(realOutput, realRun.status, cmdDesc, false);

  const goodAgy = {
    capabilities_images: true,
    roles: {shape: true, build: true, review: true},
    for_review_ok: true,
    for_review_images: true,
  };
  const goodClaude = {
    capabilities_images: false,
    for_review_ok: true,
    for_review_images: false,
  };
  assertAntigravityCapabilitiesImages(goodAgy);
  assertAntigravityRoleImages(goodAgy);
  assertAntigravityForReviewImages(goodAgy);
  assertClaudeForReviewImagesFalse(goodClaude);
  assertClaudeCapabilitiesImagesFalse(goodClaude);
  checkLiveTestOutput(
    realOutput.replace('\nPASS\n', '\n--- SKIP: TestLiveImages (0.00s)\nPASS\n'),
    0,
    cmdDesc,
    true
  );

  if (mode === 'good') {
    console.log('observer accepted');
    return;
  }
  assert.equal(mode, 'bad');
  assert.throws(() => assertAntigravityCapabilitiesImages({...goodAgy, capabilities_images: false}), assert.AssertionError);
  assert.throws(() => assertAntigravityRoleImages({...goodAgy, roles: {shape: true, build: true, review: false}}), assert.AssertionError);
  assert.throws(() => assertAntigravityForReviewImages({...goodAgy, for_review_images: false}), assert.AssertionError);
  assert.throws(() => assertClaudeForReviewImagesFalse({...goodClaude, for_review_images: true}), assert.AssertionError);
  assert.throws(() => assertClaudeCapabilitiesImagesFalse({...goodClaude, capabilities_images: true}), assert.AssertionError);
  assert.throws(() => checkLiveTestOutput(realOutput, 0, cmdDesc, true), assert.AssertionError);
  console.log('observer rejected');
  process.exitCode = 1;
}

if (require.main === module) {
  observerControl(process.argv[2]);
} else {
  const {When, Then} = require('@cucumber/cucumber');

  When(PREFIX + 'the Antigravity executor descriptor is inspected', {timeout: 100000}, function() {
    this.agyDesc = runDriver('antigravity');
  });

  Then(PREFIX + 'Antigravity Capabilities has Images true', function() {
    assertAntigravityCapabilitiesImages(this.agyDesc);
  });

  Then(PREFIX + 'Antigravity RoleCapabilities has Images true for shape, build and review', function() {
    assertAntigravityRoleImages(this.agyDesc);
  });

  Then(PREFIX + 'Antigravity descriptor lookup for review returns Images true', function() {
    assertAntigravityForReviewImages(this.agyDesc);
  });

  When(PREFIX + 'the Claude Code executor descriptor is inspected', {timeout: 100000}, function() {
    this.claudeDesc = runDriver('claudecode');
  });

  Then(PREFIX + 'Claude Code descriptor lookup for review returns Images false', function() {
    assertClaudeForReviewImagesFalse(this.claudeDesc);
  });

  Then(PREFIX + 'Claude Code Capabilities has Images false', function() {
    assertClaudeCapabilitiesImagesFalse(this.claudeDesc);
  });

  When(PREFIX + 'go vet and go test run on {string} without KOGEN_LIVE_EXECUTORS', {timeout: 100000}, function(pkg) {
    const pkgArg = `./${pkg}`;
    const env = envWithoutLiveSwitch();
    this.livePkg = pkg;
    this.vetRes = spawnSync('go', ['vet', pkgArg], {
      cwd: process.cwd(),
      env,
      encoding: 'utf8',
      timeout: 90000,
    });
    this.liveTestCmd = `go test -v -count=1 ${pkgArg}`;
    this.liveTestRes = spawnSync('go', ['test', '-v', '-count=1', pkgArg], {
      cwd: process.cwd(),
      env,
      encoding: 'utf8',
      timeout: 90000,
    });
  });

  Then(PREFIX + 'go vet succeeds for {string}', function(pkg) {
    assert.equal(this.livePkg, pkg, `expected vet result for ${pkg}, got ${this.livePkg}`);
    const out = (this.vetRes.stdout || '') + (this.vetRes.stderr || '');
    assert.equal(this.vetRes.status, 0, `go vet ./${pkg} failed with status ${this.vetRes.status}\n${out}`);
  });

  Then(PREFIX + 'go test passes and skips a new live case beyond the existing nine subtests', function() {
    const out = (this.liveTestRes.stdout || '') + (this.liveTestRes.stderr || '');
    checkLiveTestOutput(out, this.liveTestRes.status, this.liveTestCmd, true);
  });
}
