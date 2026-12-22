'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const SLUG = 'adopted-runtime-version-is-used';
const PREFIX = `${SLUG}: `;
const COMPILED = '2.1.318';
const NO_FIELD = 'no such field';

let work;

function workDir() {
  if (!work) {
    work = fs.mkdtempSync(path.join(os.tmpdir(), 'adopted-version-'));
    process.on('exit', () => fs.rmSync(work, {recursive: true, force: true}));
  }
  return work;
}

// build builds a helper program of this Intent once per process.
const built = {};
function build(name) {
  if (!built[name]) {
    const bin = path.join(workDir(), name);
    const run = spawnSync('go', ['build', '-o', bin, `features/steps/${SLUG}__${name}/main.go`], {encoding: 'utf8'});
    built[name] = {bin, status: run.status, output: `${run.error || ''}${run.stdout}${run.stderr}`};
  }
  return built[name];
}

function drive(mode, spec) {
  const driver = build('driver');
  assert.equal(driver.status, 0, `go build of the driver: got exit ${driver.status}, want 0\n${driver.output}`);
  const dir = fs.mkdtempSync(path.join(workDir(), 'case-'));
  const run = spawnSync(driver.bin, [mode, dir, JSON.stringify(spec)], {encoding: 'utf8'});
  assert.equal(run.status, 0, `driver ${mode} ${JSON.stringify(spec)}: got exit ${run.status}, want 0\n${run.error || ''}${run.stdout}${run.stderr}`);
  return {dir, value: JSON.parse(run.stdout)};
}

const session = spec => drive('session', spec).value;

// names is what the exported names are for a home; it asserts that the program compiles.
function names(home, ...answers) {
  const program = build('names');
  assert.equal(program.status, 0, `a program outside the package that uses the new names: got exit ${program.status} of go build, want 0\n${program.output}`);
  const run = spawnSync(program.bin, [home, ...answers], {encoding: 'utf8'});
  assert.equal(run.status, 0, `names program: got exit ${run.status}, want 0\n${run.stdout}${run.stderr}`);
  return JSON.parse(run.stdout);
}

const firstWord = text => String(text).trim().split(/\s+/)[0];

// runtimes are the folders whose executable got the given first argument, in order.
function runtimes(seen, argument) {
  return seen.calls.map(c => c.split(' ')).filter(c => c[1] === argument).map(c => c[0]);
}

const source = seen => (Object.hasOwn(seen.started, 'claude_code_source') ? seen.started.claude_code_source : NO_FIELD);

function checkStarted(seen) {
  assert.equal(seen.error, '', `error of the session: got ${seen.error}, want none`);
  assert.ok(seen.started, 'executor_started event: got none, want one');
}

function checkRuns(seen, version, rounds) {
  assert.deepEqual(runtimes(seen, 'auth'), [version], 'executables that answered the sign-in check');
  assert.deepEqual(runtimes(seen, '-p'), Array(rounds).fill(version), 'executables that ran the rounds');
}

function checkSource(seen, want) {
  assert.equal(source(seen), want, `claude_code_source: got ${source(seen)}, want ${want}`);
}

function checkVersion(seen, want) {
  const got = seen.started.claude_code_version;
  assert.equal(firstWord(got), want, `claude_code_version: got ${got}, want first word ${want}`);
}

function checkDescribe(seen, version) {
  assert.equal(seen.describe, `claude-code ${version} (Claude Code)`, 'version of Describe');
}

function checkProbe(seen, version) {
  assert.equal(firstWord(seen.probe), version, `answer of Probe: got ${seen.probe}, want first word ${version}`);
}

function checkNoCompiledFolder(seen) {
  assert.equal(seen.compiled_folder, false, `folder ${COMPILED} exists: got ${seen.compiled_folder}, want false`);
}

const homeOf = (active, more) => ({
  active, compiled: true, folder: '2.1.319', state: 'in place', answer: '2.1.319 (Claude Code)', rounds: 1, ...more,
});

// control runs the checks on real sessions of the compiled version, which behave alike before and
// after the change, and then on one defect per check.
function control(mode) {
  const seen = session(homeOf(null, {rounds: 2}));
  const checks = {
    started: [checkStarted, s => { s.error = 'executor/unavailable'; }],
    signIn: [s => checkRuns(s, COMPILED, 2), s => { s.calls = s.calls.map(c => c.replace(/^\S+ auth$/, '2.1.319 auth')); }],
    rounds: [s => checkRuns(s, COMPILED, 2), s => { s.calls.push('2.1.319 -p'); }],
    source: [s => checkSource(s, NO_FIELD), s => { s.started.claude_code_source = 'pinned'; }],
    version: [s => checkVersion(s, COMPILED), s => { s.started.claude_code_version = '2.1.319 (Claude Code)'; }],
    describe: [s => checkDescribe(s, COMPILED), s => { s.describe = 'claude-code unknown'; }],
    probe: [s => checkProbe(s, COMPILED), s => { s.probe = '2.1.319 (Claude Code)'; }],
    folder: [s => checkNoCompiledFolder({...s, compiled_folder: !s.compiled_folder}), s => { s.compiled_folder = false; }],
  };
  for (const [name, [check, defect]] of Object.entries(checks)) {
    check(structuredClone(seen));
    if (mode === 'bad') {
      const wrong = structuredClone(seen);
      defect(wrong);
      assert.throws(() => check(wrong), assert.AssertionError, `the ${name} check accepted its defect`);
    }
  }
  console.log(mode === 'bad' ? 'observer rejected each defect' : 'observer accepted');
  process.exitCode = mode === 'bad' ? 1 : 0;
}

if (require.main === module) {
  control(process.argv[2]);
} else {
  const {Given, When, Then} = require('@cucumber/cucumber');
  const slow = {timeout: 110000};

  Given(PREFIX + 'a home with the compiled version and {string} installed', function (folder) {
    this.home = homeOf(null, {folder, answer: `${folder} (Claude Code)`});
  });

  Given(PREFIX + 'a home with only {string} installed', function (folder) {
    this.home = homeOf(null, {folder, answer: `${folder} (Claude Code)`, compiled: false});
  });

  Given(PREFIX + 'the file "active" holds {string} and a line break', function (text) {
    this.home.active = `${text}\n`;
  });

  Given(PREFIX + 'there is no file "active"', function () {
    this.home.active = null;
  });

  When(PREFIX + 'Describe is asked and a session runs {int} round(s)', slow, function (rounds) {
    this.seen = session({...this.home, rounds});
  });

  When(PREFIX + 'a session runs 2 rounds and the file "active" is removed between them', slow, function () {
    this.seen = session({...this.home, rounds: 2, remove_active: true});
  });

  Then(PREFIX + 'the session starts and every round succeeds', function () {
    checkStarted(this.seen);
  });

  Then(PREFIX + 'the sign-in check and {int} round(s) ran the executable of {string}', function (rounds, version) {
    checkRuns(this.seen, version, rounds);
  });

  Then(PREFIX + 'the executor_started event has "claude_code_source" {string}', function (want) {
    checkSource(this.seen, want);
  });

  Then(PREFIX + 'the executor_started event has no field "claude_code_source"', function () {
    checkSource(this.seen, NO_FIELD);
  });

  Then(PREFIX + 'the first word of its claude_code_version is {string}', function (want) {
    checkVersion(this.seen, want);
  });

  Then(PREFIX + 'Describe names {string}', function (version) {
    checkDescribe(this.seen, version);
  });

  Then(PREFIX + 'Probe still asks the executable of {string}', function (version) {
    checkProbe(this.seen, version);
  });

  Then(PREFIX + 'the folder of the compiled version does not exist', function () {
    checkNoCompiledFolder(this.seen);
  });

  When(PREFIX + 'a session of one round runs in each of these homes', slow, function (table) {
    this.rows = table.hashes().map(row => {
      const seen = session(homeOf(row.active, {folder: row.folder, state: row.state, answer: `${row.answer} (Claude Code)`}));
      return {row, seen};
    });
  });

  Then(PREFIX + 'each session, its event and Describe use the version of its row', function () {
    const wrong = [];
    for (const {row, seen} of this.rows) {
      try {
        checkStarted(seen);
        checkRuns(seen, row.runs, 1);
        checkSource(seen, row.claude_code_source);
        checkVersion(seen, row.runs);
        checkDescribe(seen, row.runs);
      } catch (error) {
        wrong.push(`${JSON.stringify(row)}: ${error.message}`);
      }
    }
    assert.deepEqual(wrong, [], 'homes that ran another version than their row states');
  });

  When(PREFIX + 'a program outside the package is given a home whose "active" holds {string} and a line break', slow, function (version) {
    this.active = version;
    build('names');
  });

  Then(PREFIX + 'Active returns for each state of that version', slow, function (table) {
    for (const want of table.hashes()) {
      const {dir, value: home} = drive('home', homeOf(`${this.active}\n`, {state: want.state}));
      const got = names(home);
      assert.deepEqual(
        {version: got.active_version, path: path.relative(got.Root, got.active_path)},
        {version: want.version, path: want.path}, `Active with ${want.state}`);
      assert.equal(fs.existsSync(path.join(dir, 'calls')), false, `Active with ${want.state} ran an executable`);
    }
  });

  Then(PREFIX + 'the program compiles and the names are', slow, function (table) {
    const {value: home} = drive('home', homeOf(`${this.active}\n`));
    const got = names(home);
    assert.equal(got.Root, path.join(home, '.kogen', 'claude-code'), 'Root');
    got.RuntimePath = path.relative(got.Root, got.RuntimePath);
    for (const [name, want] of table.raw()) {
      assert.equal(got[name], want, `${name}: got ${got[name]}, want ${want}`);
    }
  });

  Then(PREFIX + 'FirstField returns', slow, function (table) {
    const rows = table.hashes();
    const got = names(workDir(), ...rows.map(r => r.answer)).FirstField;
    assert.deepEqual(got, Object.fromEntries(rows.map(r => [r.answer, r.word])), 'FirstField');
  });

  Then(PREFIX + 'SourcePinned is {string} and SourceUpdated is {string}', slow, function (pinned, updated) {
    const got = names(workDir());
    assert.deepEqual([got.SourcePinned, got.SourceUpdated], [pinned, updated], 'SourcePinned and SourceUpdated');
  });

  When(PREFIX + 'the sections of {string} are read', function (file) {
    this.sections = fs.readFileSync(file, 'utf8').split(/^#+ /m);
  });

  Then(PREFIX + 'a section names {string} and {string}', function (first, second) {
    const found = this.sections.filter(s => s.includes(first) && s.includes(second));
    assert.ok(found.length > 0, `sections that name ${first} and ${second}: got none, want one`);
  });
}
