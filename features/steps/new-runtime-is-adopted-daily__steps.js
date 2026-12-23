'use strict';

const assert = require('node:assert/strict');
const {spawn, spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const SLUG = 'new-runtime-is-adopted-daily';
const PREFIX = `${SLUG}: `;

let work;
let driver;
function build() {
  if (driver) return driver;
  work = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'daily-')));
  process.on('exit', () => fs.rmSync(work, {recursive: true, force: true}));
  const bin = path.join(work, 'driver');
  const run = spawnSync('go', ['build', '-o', bin, `./features/steps/${SLUG}__driver`], {encoding: 'utf8'});
  assert.equal(run.status, 0, `go build of the driver: got exit ${run.status}, want 0\n${run.error || ''}${run.stdout}${run.stderr}`);
  return (driver = bin);
}

// drive starts the sessions of one spec in a home of its own.
async function drive(spec) {
  const bin = build();
  const dir = fs.mkdtempSync(path.join(work, 'case-'));
  const full = JSON.stringify({latest: '2.1.318', daily: [true], ...spec});
  return new Promise((resolve, reject) => {
    const child = spawn(bin, ['start', dir, full], {stdio: ['ignore', 'pipe', 'pipe']});
    let out = '';
    let err = '';
    child.stdout.on('data', d => { out += d; });
    child.stderr.on('data', d => { err += d; });
    child.on('error', reject);
    child.on('close', code => {
      if (code === 0) resolve(JSON.parse(out));
      else reject(new Error(`driver ${full}: got exit ${code}, want 0\n${out}${err}`));
    });
  });
}

const show = v => JSON.stringify(v);
const checkedAt = hours => show({checked_at: new Date(Date.now() - hours * 3600000).toISOString(), last_result: 'an earlier check', failed: {}});

function ended(r) {
  assert.ok(r, 'start: got none, want one');
  assert.equal(r.option, true, 'claudecode.Options: got no field DailyUpdate, want one');
  assert.equal(r.stuck, false, 'Start: got no return in time, want one');
}

function checkRuns(r, version) {
  ended(r);
  assert.equal(r.error, '', `error of Start: got ${show(r.error)}, want none`);
  assert.equal(r.version.split(' ')[0], version, `version of the session: got ${show(r.version)}, want ${version}`);
}

function checkStderr(r, want) {
  ended(r);
  assert.equal(r.stderr, want, `Stderr: got ${show(r.stderr)}, want ${show(want)}`);
}

function checkRequests(r, want) {
  ended(r);
  assert.deepEqual(r.requests, want, `requests: got ${show(r.requests)}, want ${show(want)}`);
}

function checkLatestOnce(r, file) {
  ended(r);
  const got = r.requests.filter(q => q === `GET ${file}`);
  assert.equal(got.length, 1, `GET of ${file}: got ${got.length} in ${show(r.requests)}, want 1`);
}

function checkLastResult(r, begin) {
  ended(r);
  const text = r.harness === null ? null : JSON.parse(r.harness).last_result;
  assert.ok(typeof text === 'string' && text.startsWith(begin), `last_result: got ${show(text)}, want it to begin with ${show(begin)}`);
}

function checkError(r, want) {
  ended(r);
  assert.equal(r.error, want, `error of Start: got ${show(r.error)}, want ${want}`);
}

function checkNoHarness(r) {
  ended(r);
  assert.equal(r.harness, null, `harness.json: got ${show(r.harness)}, want none`);
}

// checkDocument wants one part of the document under one heading that has every name.
function checkDocument(text, names) {
  const best = text.split(/^(?=#+ )/m).map(s => names.filter(n => !s.replace(/\s+/g, ' ').includes(n))).sort((a, b) => a.length - b.length)[0];
  assert.deepEqual(best, [], `one section of the document with all of ${names}: got one without ${best}, want it complete`);
}

// control runs the checks on what the driver saw of correct starts, and in bad mode on one defect
// per check.
function control(mode) {
  const good = () => ({option: true, stuck: false, error: '', version: '2.1.319 (Claude Code)', stderr: 'line\n', requests: ['GET /latest'],
    harness: '{"last_result":"unreachable: x"}'});
  const cancelled = () => ({...good(), error: 'executor/interrupted', version: '', stderr: '', harness: null});
  const checks = [
    [good, r => checkRuns(r, '2.1.319'), r => { r.version = '2.1.318 (Claude Code)'; }],
    [good, r => checkRuns(r, '2.1.319'), r => { r.error = 'executor/unavailable'; }],
    [good, r => checkRuns(r, '2.1.319'), r => { r.stuck = true; }],
    [good, r => checkRuns(r, '2.1.319'), r => { r.option = false; }],
    [good, r => checkStderr(r, 'line\n'), r => { r.stderr = ''; }],
    [good, r => checkStderr(r, 'line\n'), r => { r.stderr = 'kogen: installing\nline\n'; }],
    [cancelled, r => checkStderr(r, ''), r => { r.stderr = 'line\n'; }],
    [good, r => checkRequests(r, ['GET /latest']), r => { r.requests = []; }],
    [good, r => checkRequests(r, ['GET /latest']), r => { r.requests.push('GET /latest'); }],
    [good, r => checkLatestOnce(r, '/latest'), r => { r.requests.push('GET /latest'); }],
    [good, r => checkLastResult(r, 'unreachable'), r => { r.harness = '{"last_result":"timeout"}'; }],
    [good, r => checkLastResult(r, 'unreachable'), r => { r.harness = null; }],
    [cancelled, r => checkError(r, 'executor/interrupted'), r => { r.error = ''; }],
    [cancelled, checkNoHarness, r => { r.harness = '{}'; }],
    [() => ({text: '## A\nactive\n## B\nactive\nfailed\n'}), d => checkDocument(d.text, ['active', 'failed']), d => { d.text = '## A\nactive\n## B\nfailed\n'; }],
  ];
  for (const [i, [make, check, defect]] of checks.entries()) {
    check(make());
    if (mode === 'bad') {
      const wrong = make();
      defect(wrong);
      assert.throws(() => check(wrong), assert.AssertionError, `check ${i} accepted its defect`);
    }
  }
  console.log(mode === 'bad' ? 'observer rejected each defect' : 'observer accepted');
  process.exitCode = mode === 'bad' ? 1 : 0;
}

if (require.main === module) {
  control(process.argv[2]);
} else {
  const {Given, When, Then} = require('@cucumber/cucumber');
  const slow = {timeout: 115000};

  Given(PREFIX + 'an origin that names {string} and serves a runtime that passes the hook test', function (latest) { this.spec = {latest}; });
  Given(PREFIX + 'an origin that names {string} and serves a runtime that ignores the refusal', function (latest) { this.spec = {latest, ignores: true}; });
  Given(PREFIX + 'an origin that names {string}', function (latest) { this.spec = {latest}; });
  Given(PREFIX + 'an origin that does not answer', function () { this.spec = {origin: 'hangs'}; });
  Given(PREFIX + 'there is no harness.json', function () { delete this.spec.harness; });
  Given(PREFIX + 'harness.json has a checked_at {int} hours old', function (hours) { this.spec.harness = checkedAt(hours); });
  Given(PREFIX + 'install.lock is held until the session has started', function () { this.spec.locked = true; });

  async function starts(world, spec) { [world.first, world.second] = await drive({...world.spec, ...spec}); }
  When(PREFIX + 'a session starts with DailyUpdate', slow, async function () { await starts(this, {}); });
  When(PREFIX + 'two sessions start one after the other with DailyUpdate', slow, async function () { await starts(this, {daily: [true, true]}); });
  When(PREFIX + 'a session starts without DailyUpdate and then one with it in the same home', slow, async function () { await starts(this, {daily: [false, true]}); });
  When(PREFIX + 'a session starts with DailyUpdate and its caller cancels during the check', slow, async function () { await starts(this, {cancel: true}); });

  Then(PREFIX + 'the session runs {string}', function (version) { checkRuns(this.first, version); });
  Then(PREFIX + 'the first session runs {string}', function (version) { checkRuns(this.first, version); });
  Then(PREFIX + 'the second session runs {string}', function (version) { checkRuns(this.second, version); });
  Then(PREFIX + 'Stderr is the line {string}', function (line) { checkStderr(this.first, `${line}\n`); });
  Then(PREFIX + 'Stderr of the first one is the line {string}', function (line) { checkStderr(this.first, `${line}\n`); });
  Then(PREFIX + 'it sent no request and wrote nothing to Stderr', function () { checkRequests(this.first, []); checkStderr(this.first, ''); });
  Then(PREFIX + 'the second one sent no request and wrote nothing to Stderr', function () { checkRequests(this.second, []); checkStderr(this.second, ''); });
  Then(PREFIX + 'the first one sent no request', function () { checkRequests(this.first, []); });
  Then(PREFIX + 'the second one asked for {string} once', function (file) { checkRequests(this.second, [`GET ${file}`]); });
  Then(PREFIX + 'the start ends with the error {string}', function (want) { checkError(this.first, want); });
  Then(PREFIX + 'there is still no harness.json', function () { checkNoHarness(this.first); });

  // judge drives every row of a table in a home of its own.
  async function judge(world, table, column, known, daily) {
    const rows = table.hashes();
    const seen = await Promise.all(rows.map(row => {
      assert.ok(Object.hasOwn(known, row[column]), `${column} "${row[column]}": got none, want one of ${Object.keys(known)}`);
      return drive({...known[row[column]], daily});
    }));
    world.rows = rows.map((row, i) => ({row, name: row[column], seen: seen[i]}));
  }
  function every(world, check) {
    const wrong = [];
    for (const {row, name, seen} of world.rows) {
      try {
        check(seen, row);
      } catch (error) {
        wrong.push(`${name}: ${error.message}`);
      }
    }
    assert.deepEqual(wrong, [], 'rows with another outcome than stated');
  }
  When(PREFIX + 'for each harness.json two sessions start one after the other with DailyUpdate', slow, async function (table) {
    await judge(this, table, 'harness.json', {
      'is missing': this.spec,
      'is not JSON': {...this.spec, harness: '{"checked_at":'},
      'has no checked_at': {...this.spec, harness: '{"last_result":"an earlier check","failed":{}}'},
      'has a checked_at 25 hours old': {...this.spec, harness: checkedAt(25)},
      'has a checked_at 23 hours old': {...this.spec, harness: checkedAt(23)},
      'has a checked_at 1 hour in advance': {...this.spec, harness: checkedAt(-1)},
    }, [true, true]);
  });
  const REFUSES = 'the origin refuses connections';
  When(PREFIX + 'for each case a session starts with DailyUpdate', slow, async function (table) {
    const latest = '2.1.319';
    await judge(this, table, 'case', {
      [REFUSES]: {latest, origin: 'refuses'},
      'the runtime does not match the SHA-256 of its manifest': {latest, wrong_sum: true},
      'harness.json is a folder and cannot be written': {latest, folder: true},
      'the new version is recorded as failed': {latest, harness: show({failed: {[latest]: 'an earlier check'}})},
    }, [true]);
  });
  Then(PREFIX + 'each first session sent the requests of its row, all of them GET of {string}', function (file) {
    every(this, ([first], row) => checkRequests(first, Array(Number(row['requests of the first'])).fill(`GET ${file}`)));
  });
  Then(PREFIX + 'no second session sent a request', function () { every(this, ([, second]) => checkRequests(second, [])); });
  Then(PREFIX + 'last_result begins with {string} when the origin refuses connections', function (begin) {
    const refused = this.rows.filter(r => r.name === REFUSES);
    assert.equal(refused.length, 1, `cases with "${REFUSES}": got ${refused.length}, want 1`);
    checkLastResult(refused[0].seen[0], begin);
  });
  Then(PREFIX + 'in each other case the session asked for {string} once', function (file) {
    every({rows: this.rows.filter(r => r.name !== REFUSES)}, ([first]) => checkLatestOnce(first, file));
  });
  Then(PREFIX + 'each session runs {string} and wrote nothing to Stderr', function (version) {
    every(this, seen => seen.forEach(r => { checkRuns(r, version); checkStderr(r, ''); }));
  });

  When(PREFIX + '{string} is read', function (file) { this.text = fs.readFileSync(file, 'utf8'); });
  Then(PREFIX + 'one section names', function (table) { checkDocument(this.text, table.raw().map(r => r[0])); });
}
