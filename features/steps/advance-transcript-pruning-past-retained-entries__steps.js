'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const slug = 'advance-transcript-pruning-past-retained-entries';
const prefix = slug + ': ';
const driver = path.join(__dirname, slug + '__driver/main.go');
const checks = {
  format: 'test -z "$(gofmt -l .)"',
  compile: 'go build ./...',
  vet: 'go vet ./...'
};
function command(bin, args, timeout = 110000) {
  const r = spawnSync(bin, args, {cwd:process.cwd(), encoding:'utf8', timeout, maxBuffer:16<<20});
  assert.equal(r.status, 0, `${bin} ${args.join(' ')}: ${r.error || ''}\n${r.stdout}${r.stderr}`);
  return r.stdout;
}
function prepare(world) {
  world.advance = {dir:fs.mkdtempSync(path.join(os.tmpdir(), slug + '-'))};
  world.advance.bin = path.join(world.advance.dir, 'driver');
  command('go', ['build', '-o', world.advance.bin, driver]);
}
function run(world, counts) {
  const t = world.advance;
  t.observations = counts.map(n => JSON.parse(command(t.bin, [path.join(t.dir, String(n)), String(n)], 45000)));
}
function observe(observations, bound) {
  assert.equal(observations.length, 2, 'both collection sizes must run');
  for (const o of observations) {
    assert.equal(o.reports.length, 2, 'two Start pruning reports');
    // In this fixture all entries are unprotected, valid, regular transcripts.
    // The existing event counts therefore instrument entries examined, with
    // one additional projects entry on the initial pass.
    for (const [i, r] of o.reports.entries()) {
      assert.ok(r && Number.isInteger(r.kept) && Number.isInteger(r.removed), 'numeric pruning report');
      assert.ok(r.kept + r.removed <= bound, `count ${o.count}, Start ${i+1}: pruning work exceeds existing entry bound`);
      assert.equal(r.remove_failed, 0, 'fixture removal must succeed');
    }
    assert.equal(o.reports[0].bound_reached, true, 'first Start exhausts entry budget');
    assert.equal(o.reports[0].kept, bound-1, 'first Start spends budget on retained entries');
    assert.equal(o.reports[0].removed, 0, 'first Start does not reach expired tail');
    assert.deepEqual(o.target_present, [true, false], `count ${o.count}: expired tail must survive first Start and disappear on next Start`);
    assert.equal(o.reports[1].removed, 1, 'next Start reports expired tail removal');
    assert.equal(o.retained_unchanged, true, 'retained transcripts must remain unchanged after both Starts');
  }
}

// Final-byte lifecycle controls run the real local driver against the supplied
// correct or restart-from-prefix overlay, not a fabricated runner transcript.
function control(mode) {
  const t = {dir:fs.mkdtempSync(path.join(os.tmpdir(), slug + '-observer-'))};
  try {
    const controls = JSON.parse(fs.readFileSync(path.join('.kogen/intents', slug, 'controls.json'), 'utf8'));
    const files = {...controls.correct.files};
    if (mode === 'bad') Object.assign(files, controls.wrong.find(w => w.name === 'Restart at retained prefix').files);
    else assert.equal(mode, 'good');
    const replace = {};
    for (const [name, content] of Object.entries(files)) {
      assert.equal(typeof content, 'string');
      const p = path.join(t.dir, path.basename(name)); fs.writeFileSync(p, content);
      replace[path.resolve(name)] = p;
    }
    const overlay = path.join(t.dir, 'overlay.json'); fs.writeFileSync(overlay, JSON.stringify({Replace:replace}));
    t.bin = path.join(t.dir, 'driver');
    command('go', ['build', '-overlay', overlay, '-o', t.bin, driver]);
    const world = {advance:t}; run(world, [10050, 10100]);
    try { observe(t.observations, 10000); }
    catch (e) {
      if (mode !== 'bad' || !e.message.includes('expired tail must survive first Start and disappear on next Start')) throw e;
      console.log('observer rejected restarted scan'); process.exitCode = 1; return;
    }
    assert.equal(mode, 'good', 'observer accepted restarted scan');
    console.log('observer accepted resumed scan');
  } finally { fs.rmSync(t.dir, {recursive:true, force:true}); }
}
if (require.main === module) {
  control(process.argv[2]);
} else {
  const {Given, When, Then, After} = require('@cucumber/cucumber');
  Given(prefix + 'a compiled local Start fixture', {timeout:115000}, function() { prepare(this); });
  When(prefix + 'two consecutive Starts prune collections of {int} and {int} transcripts', {timeout:115000}, function(a,b) { run(this,[a,b]); });
  Then(prefix + 'the retained prefix survives and the next Start removes the expired tail within the existing {int} entry bound', function(bound) { observe(this.advance.observations, bound); });
  Then(prefix + 'the configured {string} check passes', {timeout:115000}, function(name) {
    assert.ok(Object.hasOwn(checks, name), `unknown configured check ${name}`);
    command('/bin/sh', ['-c', checks[name]]);
  });
  Then(prefix + 'the configured Go test check passes for {string}', {timeout:115000}, function(selection) {
    const packages = command('go', ['list', './...']).trim().split(/\s+/);
    const selected = command('go', ['list', selection]).trim().split(/\s+/);
    assert.ok(selected.length > 0 && selected.every(p => packages.includes(p)), 'configured package selection');
    for (const p of selected) {
      const r = spawnSync('go', ['test', p], {cwd:process.cwd(), env:{...process.env, GOFLAGS:'-trimpath'}, encoding:'utf8', timeout:110000, maxBuffer:16<<20});
      assert.equal(r.status, 0, `GOFLAGS=-trimpath go test ${p}: ${r.error || ''}\n${r.stdout}${r.stderr}`);
    }
    this.advanceTestPackages = new Set([...(this.advanceTestPackages || []), ...selected]);
  });
  Then(prefix + 'every configured Go test package was checked', function() {
    const packages = command('go', ['list', './...']).trim().split(/\s+/);
    assert.deepEqual([...(this.advanceTestPackages || [])].sort(), packages.sort(), 'all packages from configured Go test selection must run');
  });
  After(function() { if (this.advance) fs.rmSync(this.advance.dir, {recursive:true, force:true}); });
}
