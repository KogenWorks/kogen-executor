const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawnSync } = require('node:child_process');
const { Given, When, Then, After } = require('@cucumber/cucumber');

const root = path.resolve(__dirname, '../..');
const scratchDirs = [];
const SUMMARY = 'check summary:';

function lines(text) {
  return text.split('\n').filter((line) => line !== '');
}

function cleanEnv(extra) {
  const env = { ...process.env, ...extra };
  for (const name of ['GOFLAGS', 'MAKEFLAGS', 'MFLAGS', 'MAKELEVEL', 'MAKEOVERRIDES', 'GNUMAKEFLAGS']) {
    delete env[name];
  }
  return env;
}

function run(cmd, args, cwd, extra) {
  const result = spawnSync(cmd, args, { cwd, env: cleanEnv(extra), encoding: 'utf8', timeout: 60000 });
  const context = `${cmd} ${args.join(' ')} in ${cwd}: status=${result.status} signal=${result.signal} error=${result.error || ''}\nstdout:\n${result.stdout || ''}\nstderr:\n${result.stderr || ''}`;
  assert.ok(!result.error && result.signal === null, context);
  return { status: result.status, stdout: result.stdout || '', context };
}

function scratch() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'check-all-failures-'));
  scratchDirs.push(dir);
  return dir;
}

// The path under scripts/ that the Makefile calls, or null when it calls none.
function runnerScript() {
  const makefile = fs.readFileSync(path.join(root, 'Makefile'), 'utf8');
  const match = makefile.match(/scripts\/[A-Za-z0-9_.-]+/);
  return match ? match[0] : null;
}

function copyRepoPieces(dir) {
  fs.copyFileSync(path.join(root, 'Makefile'), path.join(dir, 'Makefile'));
  const scripts = path.join(root, 'scripts');
  if (fs.existsSync(scripts)) fs.cpSync(scripts, path.join(dir, 'scripts'), { recursive: true });
}

function describe(world) {
  return `${world.result.context}\nrecorded commands:\n${(world.recorded || []).join('\n')}`;
}

// Splits the runner's stdout into failure blocks (above the summary line) and the summary.
function parse(world) {
  const all = world.result.stdout.split('\n');
  const summaryAt = all.map((l, i) => (l === SUMMARY ? i : -1)).filter((i) => i >= 0);
  assert.equal(summaryAt.length, 1, `expected exactly one line "${SUMMARY}"\n${describe(world)}`);
  const above = all.slice(0, summaryAt[0]);
  const summary = all.slice(summaryAt[0] + 1).filter((l) => l !== '');
  const blocks = new Map();
  let current = null;
  for (const line of above) {
    if (line.startsWith('== FAIL ')) {
      current = line.slice('== FAIL '.length);
      assert.ok(!blocks.has(current), `two "== FAIL ${current}" lines\n${describe(world)}`);
      blocks.set(current, []);
    } else if (current !== null && line !== '') {
      blocks.get(current).push(line);
    }
  }
  return { blocks, summary };
}

After(function () {
  while (scratchDirs.length > 0) fs.rmSync(scratchDirs.pop(), { recursive: true, force: true });
});

Given('kogen-executor-check-all-failures: a scratch copy of the Makefile and its script with recording stand-ins for gofmt and go', function () {
  this.dir = scratch();
  this.bin = path.join(this.dir, 'bin');
  this.log = path.join(this.dir, 'calls.log');
  fs.mkdirSync(this.bin);
  copyRepoPieces(this.dir);
  fs.writeFileSync(
    path.join(this.bin, 'gofmt'),
    '#!/bin/sh\necho "gofmt $*" >> "$CHECK_LOG"\nif [ -n "$FAKE_GOFMT_OUTPUT" ]; then echo "$FAKE_GOFMT_OUTPUT"; fi\nexit 0\n',
    { mode: 0o755 },
  );
  fs.writeFileSync(
    path.join(this.bin, 'go'),
    '#!/bin/sh\necho "GOFLAGS=$GOFLAGS go $*" >> "$CHECK_LOG"\nexit 0\n',
    { mode: 0o755 },
  );
});

function runMakeCheck(world, extra) {
  fs.writeFileSync(world.log, '');
  world.result = run('make', ['check'], world.dir, {
    PATH: `${world.bin}${path.delimiter}${process.env.PATH}`,
    CHECK_LOG: world.log,
    FAKE_GOFMT_OUTPUT: '',
    ...extra,
  });
  world.recorded = lines(fs.readFileSync(world.log, 'utf8'));
}

When('kogen-executor-check-all-failures: make check is run there and every command succeeds', function () {
  runMakeCheck(this, {});
});

When('kogen-executor-check-all-failures: make check is run there and gofmt reports an unformatted file', function () {
  runMakeCheck(this, { FAKE_GOFMT_OUTPUT: 'unformatted.go' });
});

Given('kogen-executor-check-all-failures: a scratch directory and the runner script that the Makefile calls', function () {
  this.dir = scratch();
  copyRepoPieces(this.dir);
  this.script = runnerScript();
});

When('kogen-executor-check-all-failures: the runner script is run there on these commands, one per line:', function (docString) {
  if (this.script === null) {
    this.result = { status: null, stdout: '', context: 'the Makefile calls no script under scripts/' };
    return;
  }
  this.result = run('sh', [this.script, ...lines(docString)], this.dir, {});
});

Then('kogen-executor-check-all-failures: the command exits zero', function () {
  assert.equal(this.result.status, 0, describe(this));
});

Then('kogen-executor-check-all-failures: the command exits non-zero', function () {
  assert.ok(Number.isInteger(this.result.status) && this.result.status !== 0, describe(this));
});

Then('kogen-executor-check-all-failures: the recorded commands are:', function (docString) {
  assert.deepEqual(this.recorded, lines(docString), describe(this));
});

Then('kogen-executor-check-all-failures: the lines after the summary line are exactly:', function (docString) {
  assert.deepEqual(parse(this).summary, lines(docString), describe(this));
});

Then('kogen-executor-check-all-failures: the output above the summary under the fail line for {string} is exactly:', function (command, docString) {
  const { blocks } = parse(this);
  assert.ok(blocks.has(command), `no line "== FAIL ${command}" above the summary\n${describe(this)}`);
  assert.deepEqual(blocks.get(command), lines(docString), describe(this));
});

Then('kogen-executor-check-all-failures: no fail line appears above the summary for the command {string}', function (command) {
  const { blocks } = parse(this);
  assert.ok(!blocks.has(command), `unexpected "== FAIL ${command}"\n${describe(this)}`);
});
