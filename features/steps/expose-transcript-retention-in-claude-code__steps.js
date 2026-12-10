'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const prefix = 'expose-transcript-retention-in-claude-code: ';
const source = path.join(__dirname, 'expose-transcript-retention-in-claude-code__driver/main.go');
let binary;
let buildDir;

function command(bin, args, timeout) {
  const r = spawnSync(bin, args, {cwd: process.cwd(), encoding: 'utf8', timeout, maxBuffer: 8 << 20});
  assert.equal(r.status, 0, `${bin} ${args.join(' ')}: status=${r.status}, signal=${r.signal}, error=${r.error || ''}\n${r.stdout || ''}${r.stderr || ''}`);
  return r.stdout;
}
function dependencies() {
  command('go', ['mod', 'download'], 110000);
}
function driver() {
  if (!binary) {
    buildDir = fs.mkdtempSync(path.join(os.tmpdir(), 'retention-driver-'));
    binary = path.join(buildDir, 'driver');
    command('go', ['build', '-trimpath', '-o', binary, source], 90000);
    process.on('exit', () => fs.rmSync(buildDir, {recursive: true, force: true}));
  }
  return binary;
}
function prepare(world, age) {
  cleanup(world);
  world.retentionDir = fs.mkdtempSync(path.join(os.tmpdir(), 'retention-case-'));
  command(driver(), ['prepare', world.retentionDir, String(age)], 25000);
}
function start(world, option) {
  world.retentionObservation = JSON.parse(command(driver(), ['start', world.retentionDir, option], 25000));
}
function observe(out, expected, report) {
  assert.equal(out.option_error, '', out.option_error);
  assert.equal(out.error, '', `Start or Close failed: ${out.error}`);
  assert.equal(out.started, 1, 'one successful public Start must emit executor_started');
  assert.equal(out.present, expected, `transcript must be ${expected ? 'present' : 'absent'} after Start`);
  if (report !== undefined) assert.equal(out.report, report, 'Start pruning report presence');
}
function cleanup(world) {
  if (world.retentionDir) fs.rmSync(world.retentionDir, {recursive: true, force: true});
}

function configuredChecks() {
  const config = fs.readFileSync('.kogen/project.yaml', 'utf8');
  return [...config.matchAll(/- name: ([^\n]+)\n\s+run: '([^\n]*)'/g)]
    .map(match => ({name: match[1], shell: match[2]}));
}
// Use real local Start observations to qualify both result branches, including
// assertions that the missing option would otherwise mask on the baseline.
function observerControl(mode) {
  assert.ok(mode === 'good' || mode === 'bad');
  dependencies();
  const observations = [];
  for (const [age, expected, report] of [[48, false, true], [2, true, true], [0, false, false]]) {
    const world = {};
    try {
      prepare(world, age);
      if (age === 0) fs.rmSync(path.join(world.retentionDir, 'home/.kogen/claude-code/config/projects/-w/11111111-1111-4111-8111-111111111111.jsonl'));
      start(world, 'default');
      observe(world.retentionObservation, expected, report);
      observations.push([world.retentionObservation, expected, report]);
    } finally {
      cleanup(world);
    }
  }
  if (mode === 'good') {
    console.log('retention observer good');
    return;
  }
  for (const [out, expected, report] of observations) {
    for (const change of [
      {option_error: 'missing option'}, {error: 'Start failed'},
      {started: 0}, {started: 2}, {present: !expected}, {present: null}, {report: !report},
    ]) {
      assert.throws(() => observe({...out, ...change}, expected, report), assert.AssertionError);
    }
  }
  console.log('retention observer rejected bad controls');
  process.exitCode = 1;
}

if (require.main === module) {
  observerControl(process.argv[2]);
} else {
  const {Given, When, Then, After} = require('@cucumber/cucumber');
  Given(prefix + 'the Go module dependencies are available', {timeout: 115000}, function() {
    dependencies();
  });
  Given(prefix + 'a local fake runtime and a transcript aged {int} hours', {timeout: 120000}, function(age) {
    prepare(this, age);
  });
  When(prefix + 'Start runs with the retention option omitted', {timeout: 30000}, function() {
    start(this, 'default');
  });
  When(prefix + 'Start runs with a retention period of {int} hours', {timeout: 30000}, function(hours) {
    start(this, String(hours));
  });
  When(prefix + 'Start runs with retention explicitly disabled by a zero duration', {timeout: 30000}, function() {
    start(this, '0');
  });
  Then(prefix + 'the transcript is absent after a successful Start', function() {
    observe(this.retentionObservation, false);
  });
  Then(prefix + 'the transcript is present after a successful Start', function() {
    observe(this.retentionObservation, true);
  });
  Then(prefix + 'the transcript is present after a successful Start without a pruning report', function() {
    observe(this.retentionObservation, true, false);
  });
  Then(prefix + 'the mandatory configured verification requires every project check:', function(table) {
    // Kogen runs these checks independently on the final candidate tree.
    // Do not duplicate the full suite inside the bounded Cucumber runner.
    const checks = configuredChecks().map(({name, shell}) => ({name, command: shell}));
    assert.deepEqual(checks, table.hashes(), 'every requested check must remain configured for mandatory verification');
  });
  After(function() { cleanup(this); });
}
