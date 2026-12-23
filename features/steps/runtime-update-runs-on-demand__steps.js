'use strict';

const assert = require('node:assert/strict');
const {spawn, spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const SLUG = 'runtime-update-runs-on-demand';
const PREFIX = `${SLUG}: `;
const COMPILED = '2.1.318';
const OTHER = '2.1.300'; // a folder of the driver's home that no check may touch
const OFFICIAL = 'https://downloads.claude.ai/claude-code-releases';

let work;
function workDir() {
  if (!work) {
    work = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'update-')));
    process.on('exit', () => fs.rmSync(work, {recursive: true, force: true}));
  }
  return work;
}

// build builds the driver. The short build lets a timer of a minute end after three seconds,
// whatever kind of timer Update uses.
const built = {};
function build(short) {
  const key = short ? 'short' : 'real';
  if (built[key]) return built[key];
  const bin = path.join(workDir(), key);
  const args = ['build', '-o', bin];
  if (short) {
    const sleep = path.join(spawnSync('go', ['env', 'GOROOT'], {encoding: 'utf8'}).stdout.trim(), 'src/time/sleep.go');
    const head = 'func when(d Duration) int64 {\n';
    const text = fs.readFileSync(sleep, 'utf8');
    assert.equal(text.split(head).length, 2, `${sleep}: got no single "${head.trim()}", want one to shorten`);
    const changed = path.join(workDir(), 'sleep.go');
    fs.writeFileSync(changed, text.replace(head, `${head}\tif d > 50*Second && d <= 60*Second {\n\t\td = 3 * Second\n\t}\n`));
    const overlay = path.join(workDir(), 'overlay.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[sleep]: changed}}));
    args.push('-overlay', overlay);
  }
  const run = spawnSync('go', [...args, `features/steps/${SLUG}__driver/main.go`], {encoding: 'utf8'});
  const output = `${run.error || ''}${run.stdout}${run.stderr}`;
  if (output.includes('undefined: claudecode.Update')) {
    return (built[key] = {missing: 'executor/claudecode: got no function Update(ctx, options, out), want one'});
  }
  return (built[key] = {bin, failed: run.status === 0 ? '' : `go build of the driver: got exit ${run.status}, want 0\n${output}`});
}

// drive runs the updates of one spec in a home of its own. Without Update the result only says so,
// and the first check of every result reports it.
async function drive(spec, short = false) {
  const driver = build(short);
  if (driver.missing) return {updates: [{missing: driver.missing}, {missing: driver.missing}]};
  assert.equal(driver.failed, '', driver.failed);
  const dir = fs.mkdtempSync(path.join(workDir(), 'case-'));
  const full = JSON.stringify({latest: '2.1.319', guard: short ? 10 : 60, ...spec});
  return new Promise((resolve, reject) => {
    const child = spawn(driver.bin, ['update', dir, full], {stdio: ['ignore', 'pipe', 'pipe']});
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

function ran(u) {
  assert.equal(u.missing, undefined, u.missing);
  assert.equal(u.stuck, false, 'Update: got no return in time, want one');
}

function checkLine(u, want) {
  ran(u);
  assert.equal(u.detail, '', `error of Update: got ${show(u.detail)}, want none`);
  assert.equal(u.out, `${want}\n`, `out: got ${show(u.out)}, want the one line ${show(want)}`);
}

function checkUnfinished(u, reason) {
  ran(u);
  const got = {class: u.class, reason: u.reason, exit: u.exit};
  assert.deepEqual(got, {class: 'environment', reason, exit: 3}, `error of Update: got ${show(got)}, want environment/${reason} with exit 3`);
  assert.equal(u.out, '', `out: got ${show(u.out)}, want nothing beside the error`);
}

function checkActive(u, want) {
  ran(u);
  assert.equal(u.active === null ? null : u.active.trim(), want, `file active: got ${show(u.active)}, want ${want}`);
}

function checkRecord(u) {
  ran(u);
  const {checked_at: at, last_result: text} = u.record || {};
  assert.match(String(at), /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|\+00:00)$/, `checked_at: got ${show(at)}, want a UTC time as in RFC 3339`);
  assert.equal(u.in_time, true, `checked_at: got ${at}, want the time of this check`);
  assert.ok(typeof text === 'string' && text !== '', `last_result: got ${show(text)}, want a text`);
}

function checkResult(u, begin, end = '') {
  checkRecord(u);
  const text = u.record.last_result;
  assert.ok(text.startsWith(begin), `last_result: got ${show(text)}, want it to begin with ${show(begin)}`);
  assert.ok(text.endsWith(end), `last_result: got ${show(text)}, want it to end with ${end}`);
}

function checkFailed(u, want) {
  checkRecord(u);
  assert.deepEqual(u.record.failed || {}, want, `failed: got ${show(u.record.failed)}, want ${show(want)}`);
}

function checkRequests(u, want) {
  ran(u);
  assert.deepEqual(u.requests, want, `requests: got ${show(u.requests)}, want ${show(want)}, each while the lock is held`);
}

const download = (version, base = '') => [`GET ${base}/latest`, `GET ${base}/${version}/manifest.json`, `GET ${base}/${version}/<platform>/claude`];

function checkFolders(u, want) {
  ran(u);
  assert.deepEqual([...u.folders].sort(), [OTHER, ...want].sort(), `version folders: got ${u.folders}, want ${OTHER} and ${want}`);
  assert.equal(u.others_same, true, 'folders of other versions: got a change, want none');
}

const sessions = (u, version) => u.runs.filter(r => r.startsWith(`${version} -p`));

// checkTested wants one hook test of the version, under the lock, while active held the given text.
function checkTested(u, version, active) {
  ran(u);
  const want = [`${version} -p active:${active}`];
  assert.deepEqual(sessions(u, version), want, `hook tests of ${version}: got ${show(sessions(u, version))}, want ${show(want)}`);
}

function checkNeverRan(u, version) {
  ran(u);
  const got = u.runs.filter(r => r.startsWith(`${version} `));
  assert.deepEqual(got, [], `calls of ${version}: got ${show(got)}, want none`);
}

function checkOld(u, active, failed) {
  ran(u);
  assert.equal(u.old_active.trim(), active, `the replaced file active: got ${show(u.old_active)}, want its old content ${active}`);
  assert.deepEqual(u.old_record && u.old_record.failed, failed, `the replaced harness.json: got ${show(u.old_record)}, want its old content`);
}

function checkWaited(u) {
  ran(u);
  assert.equal(u.while_held, 0, `requests while another process held install.lock: got ${u.while_held}, want 0`);
}

function checkStarted(seen, version) {
  ran(seen.updates[0]);
  assert.equal(seen.started.split(' ')[0], version, `version of the session: got ${show(seen.started)}, want ${version}`);
  assert.deepEqual(seen.start_requests, [], `requests of Start: got ${show(seen.start_requests)}, want none`);
}

// section is the part of the document under one heading that has every name.
function checkDocument(text, names) {
  const sections = text.split(/^(?=#+ )/m);
  const best = sections.map(s => names.filter(n => !s.includes(n))).sort((a, b) => a.length - b.length)[0];
  assert.deepEqual(best, [], `one section of the document with all of ${names}: got one without ${best}, want it complete`);
}

// control runs the checks on what the driver saw of a correct Update, shortened, and in bad mode on
// one defect per check.
function control(mode) {
  const good = () => ({
    out: 'line\n', class: '', reason: '', exit: 0, detail: '', stuck: false, requests: download('2.1.319'), runs: ['2.1.319 --version', '2.1.319 -p active:2.1.318'],
    while_held: 0, active: '2.1.319\n', in_time: true, folders: ['2.1.300', '2.1.318'], others_same: true, old_active: '2.1.318\n', old_record: {failed: {a: 'b'}},
    record: {checked_at: '2026-12-22T23:30:26Z', last_result: 'malformed answer: "é..."', failed: {'2.1.319': 'x'}},
  });
  const bad = () => ({...good(), out: '', class: 'environment', reason: 'r', exit: 3, detail: 'd', runs: []});
  const session = () => ({updates: [good()], started: '2.1.319 (Claude Code)', start_requests: []});
  const checks = [
    [good, u => checkLine(u, 'line'), u => { u.out += 'line\n'; }],
    [good, u => checkLine(u, 'line'), u => { u.stuck = true; }],
    [good, u => checkLine(u, 'line'), u => { u.detail = 'd'; }],
    [bad, u => checkUnfinished(u, 'r'), u => { u.exit = 1; }],
    [bad, u => checkUnfinished(u, 'r'), u => { u.out = 'line\n'; }],
    [good, u => checkActive(u, '2.1.319'), u => { u.active = null; }],
    [good, checkRecord, u => { u.in_time = false; }],
    [good, checkRecord, u => { u.record.checked_at = '2026-12-23T01:30:26+02:00'; }],
    [good, checkRecord, u => { u.record = null; }],
    [good, u => checkResult(u, 'malformed answer', '"é..."'), u => { u.record.last_result = 'malformed answer: "\ufffd..."'; }],
    [good, u => checkResult(u, 'malformed answer'), u => { u.record.last_result = 'unreachable'; }],
    [good, u => checkFailed(u, {'2.1.319': 'x'}), u => { u.record.failed = {}; }],
    [good, u => checkRequests(u, download('2.1.319')), u => { u.requests[1] += ' without the lock'; }],
    [good, u => checkRequests(u, download('2.1.319')), u => { u.requests.push('GET /latest'); }],
    [good, u => checkFolders(u, ['2.1.318']), u => { u.folders.push('2.1.319'); }],
    [good, u => checkFolders(u, ['2.1.318']), u => { u.others_same = false; }],
    [good, u => checkTested(u, '2.1.319', '2.1.318'), u => { u.runs[1] = '2.1.319 -p active:2.1.319'; }],
    [good, u => checkTested(u, '2.1.319', '2.1.318'), u => { u.runs.pop(); }],
    [bad, u => checkNeverRan(u, '2.1.319'), u => { u.runs = ['2.1.319 --version']; }],
    [good, u => checkOld(u, '2.1.318', {a: 'b'}), u => { u.old_active = '2.1.319\n'; }],
    [good, u => checkOld(u, '2.1.318', {a: 'b'}), u => { u.old_record = null; }],
    [good, checkWaited, u => { u.while_held = 1; }],
    [session, s => checkStarted(s, '2.1.319'), s => { s.started = '2.1.318 (Claude Code)'; }],
    [session, s => checkStarted(s, '2.1.319'), s => { s.start_requests = ['GET /latest']; }],
    [() => ({text: '## A\nactive\n## B\nactive failed\n'}), d => checkDocument(d.text, ['active', 'failed']), d => { d.text = '## A\nactive\n## B\nfailed\n'; }],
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

  Given(PREFIX + 'an origin that names {string} and serves a candidate that {}', function (latest, candidate) {
    const known = {
      passes: {},
      'ignores the refusal': {candidate},
      'prints two lines to stderr, sends nothing and exits with status 7': {candidate: 'sends nothing'},
      'does not match the SHA-256 of its manifest': {wrong_sum: true},
    };
    assert.ok(Object.hasOwn(known, candidate), `candidate "${candidate}": got none, want one of ${Object.keys(known)}`);
    this.spec = {latest: ` ${latest}\n`, ...known[candidate]};
  });
  Given(PREFIX + 'an origin that names {string}', function (latest) { this.spec = {latest}; });
  Given(PREFIX + 'an origin that refuses connections', function () { this.spec = {origin: 'refuses'}; });
  Given(PREFIX + 'KOGEN_CLAUDE_CODE_URL is not set', function () { this.spec.origin = 'official'; });
  Given(PREFIX + 'before that active holds {string}', function (version) { this.spec.active = `${version}\n`; });
  Given(PREFIX + 'before that active holds {string}, whose executable cannot run', function (version) {
    Object.assign(this.spec, {active: `${version}\n`, unusable: version});
  });
  Given(PREFIX + 'before that failed names {string} with {string}', function (version, check) { this.spec.record = {failed: {[version]: check}}; });
  Given(PREFIX + 'another process holds install.lock at first', function () { this.spec.locked = true; });

  When(PREFIX + 'Update runs', slow, async function () { this.seen = await drive(this.spec); this.u = this.seen.updates[0]; });
  When(PREFIX + 'Update runs and then a session starts', slow, async function () {
    this.seen = await drive({...this.spec, start: true});
    this.u = this.seen.updates[0];
  });
  When(PREFIX + 'Update runs twice', slow, async function () {
    this.seen = await drive({...this.spec, updates: 2});
    [this.u, this.second] = this.seen.updates;
  });

  Then(PREFIX + 'it writes the line {string}', function (line) { checkLine(this.u, line); });
  Then(PREFIX + 'the second one writes the line {string}', function (line) { checkLine(this.second, line); });
  Then(PREFIX + 'the second one only asks for the latest version', function () {
    checkRequests(this.second, ['GET /latest']);
    checkNeverRan(this.second, '2.1.319');
  });
  Then(PREFIX + 'it returns the error {string}', function (reason) { checkUnfinished(this.u, reason); });
  Then(PREFIX + 'active holds {string}', function (version) { checkActive(this.u, version); });
  Then(PREFIX + 'harness.json holds the time and the result of the check', function () { checkRecord(this.u); });
  Then(PREFIX + 'last_result begins with {string}', function (begin) { checkResult(this.u, begin); });
  Then(PREFIX + 'failed holds', function (table) { checkFailed(this.u, table.rowsHash()); });
  Then(PREFIX + 'failed is empty', function () { checkFailed(this.u, {}); });
  Then(PREFIX + 'it asked for the latest version, then for the manifest and the executable of {string}', function (version) { checkRequests(this.u, download(version)); });
  Then(PREFIX + 'it asked the official origin for the latest version, the manifest and the executable of {string}', function (version) {
    checkRequests(this.u, download(version, OFFICIAL));
  });
  Then(PREFIX + 'it only asked for the latest version', function () { checkRequests(this.u, ['GET /latest']); });
  Then(PREFIX + 'the version folders are {string} and {string}, and those of other versions are unchanged', function (a, b) { checkFolders(this.u, [a, b]); });
  Then(PREFIX + 'the only version folder is {string}, and those of other versions are unchanged', function (a) { checkFolders(this.u, [a]); });
  Then(PREFIX + 'the hook test of {string} ran once, while active held {string}', function (version, active) { checkTested(this.u, version, active); });
  Then(PREFIX + 'the executable of {string} never ran', function (version) { checkNeverRan(this.u, version); });
  Then(PREFIX + 'the session runs {string} and asked the origin for nothing', function (version) { checkStarted(this.seen, version); });
  Then(PREFIX + 'it asked for nothing while the other process held the lock', function () { checkWaited(this.u); });
  Then(PREFIX + 'a second name of the old files still shows active {string} and failed {string} with {string}', function (active, version, check) {
    checkOld(this.u, active, {[version]: check});
  });

  async function judge(world, table, spec, short) {
    const rows = table.hashes();
    const seen = await Promise.all(rows.map(row => drive(spec(row), short)));
    world.rows = rows.map((row, i) => ({row, u: seen[i].updates[0]}));
  }
  When(PREFIX + 'Update runs for each answer of the origin', slow, async function (table) { await judge(this, table, row => ({latest: `${row.answer}\n`}), false); });
  When(PREFIX + 'Update runs for each version in use', slow, async function (table) {
    await judge(this, table, row => ({latest: row.latest, ...(row['in use'] === COMPILED ? {} : {installed: row['in use'], active: row['in use']})}), false);
  });
  When(PREFIX + 'Update runs for each origin and a minute passes', slow, async function (table) {
    const origins = {'accepts the request and sends nothing': 'hangs', 'sends a part of the answer and stops': 'stalls'};
    await judge(this, table, row => {
      assert.ok(Object.hasOwn(origins, row.origin), `origin "${row.origin}": got none, want one of ${Object.keys(origins)}`);
      return {origin: origins[row.origin]};
    }, true);
  });

  function every(world, check) {
    const wrong = [];
    for (const {row, u} of world.rows) {
      try {
        check(u, row);
      } catch (error) {
        wrong.push(`${Object.values(row)[0]}: ${error.message}`);
      }
    }
    assert.deepEqual(wrong, [], 'rows with another outcome than stated');
  }
  Then(PREFIX + 'each returns the error {string}', function (reason) { every(this, u => checkUnfinished(u, reason)); });
  Then(PREFIX + 'each last_result begins with {string} and has the end of its row', function (begin) { every(this, (u, row) => checkResult(u, begin, row.end)); });
  Then(PREFIX + 'each last_result begins with {string}', function (begin) { every(this, u => checkResult(u, begin)); });
  Then(PREFIX + 'each writes the line of its row', function () { every(this, (u, row) => checkLine(u, row.line)); });
  Then(PREFIX + 'in each home active holds {string}', function (version) { every(this, u => checkActive(u, version)); });
  Then(PREFIX + 'in each home active holds the version of its row', function () { every(this, (u, row) => checkActive(u, row.active)); });
  Then(PREFIX + 'each only asked for the latest version', function () { every(this, u => checkRequests(u, ['GET /latest'])); });

  When(PREFIX + '{string} is read', function (file) { this.text = fs.readFileSync(file, 'utf8'); });
  Then(PREFIX + 'one section names', function (table) { checkDocument(this.text, table.raw().map(r => r[0])); });
}
