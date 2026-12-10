'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const PREFIX = 'protect-open-claude-code-transcripts: ';
const DRIVER = path.join(__dirname, 'protect-open-claude-code-transcripts__driver/main.go');

function command(bin, args, timeout) {
  const r = spawnSync(bin, args, {cwd: process.cwd(), encoding: 'utf8', timeout});
  assert.equal(r.status, 0, `${bin} ${args.join(' ')} failed: ${r.error || ''}\n${r.stdout}${r.stderr}`);
  return r.stdout;
}
function prepare(world, age) {
  world.transcripts = {dir: fs.mkdtempSync(path.join(os.tmpdir(), 'open-transcripts-')), age};
  const t = world.transcripts;
  t.bin = path.join(t.dir, 'driver');
  command('go', ['build', '-o', t.bin, DRIVER], 90000);
}
function run(world, mode) {
  const t = world.transcripts;
  t.observation = JSON.parse(command(t.bin, [mode, t.dir, String(t.age)], 25000));
}
function observe(present, expected) {
  assert.equal(present, expected,
    `first session aged transcript must be ${expected ? 'present' : 'absent'} after later Start`);
}

// Reach both file-outcome assertions independently of missing-feature red.
// This Boolean is a helper-local filesystem observation, not an adapter field.
function observerControl(mode) {
  observe(true, true);
  observe(false, false);
  if (mode === 'good') {
    console.log('observer good');
    return;
  }
  assert.equal(mode, 'bad');
  for (const [actual, expected] of [[false, true], [true, false], [undefined, true], [null, false]]) {
    assert.throws(() => observe(actual, expected), assert.AssertionError);
  }
  console.log('observer rejected bad controls');
  process.exitCode = 1;
}

if (require.main === module) {
  observerControl(process.argv[2]);
} else {
  const {Given, When, Then, After} = require('@cucumber/cucumber');
  Given(PREFIX + 'a local fake runtime with a transcript aged {int} hours', {timeout: 100000}, function(age) {
    prepare(this, age);
  });
  When(PREFIX + 'another adapter starts while the first session remains open', {timeout: 30000}, function() {
    run(this, 'open');
  });
  When(PREFIX + 'the first session closes before another adapter starts', {timeout: 30000}, function() {
    run(this, 'closed');
  });
  Then(PREFIX + 'the first session aged transcript is present', function() {
    observe(this.transcripts.observation, true);
  });
  Then(PREFIX + 'the first session aged transcript is absent', function() {
    observe(this.transcripts.observation, false);
  });
  After(function() {
    if (this.transcripts) fs.rmSync(this.transcripts.dir, {recursive: true, force: true});
  });
}
