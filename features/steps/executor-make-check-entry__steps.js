const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawnSync } = require('node:child_process');
const { Given, When, Then, After } = require('@cucumber/cucumber');

const root = path.resolve(__dirname, '../..');
const scratchDirs = [];

function lines(text) {
  return text.split('\n').filter((line) => line !== '');
}

function makeEnv(extra) {
  const env = { ...process.env, ...extra };
  for (const name of ['GOFLAGS', 'MAKEFLAGS', 'MFLAGS', 'MAKELEVEL', 'MAKEOVERRIDES', 'GNUMAKEFLAGS']) {
    delete env[name];
  }
  return env;
}

function runMake(args, cwd, extra) {
  const result = spawnSync('make', args, { cwd, env: makeEnv(extra), encoding: 'utf8', timeout: 60000 });
  const context = `make ${args.join(' ')} in ${cwd}: status=${result.status} signal=${result.signal} error=${result.error || ''}\nstdout:\n${result.stdout || ''}\nstderr:\n${result.stderr || ''}`;
  assert.ok(!result.error && result.signal === null, context);
  return { status: result.status, stdout: result.stdout || '', context };
}

function scratch() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'make-check-entry-'));
  scratchDirs.push(dir);
  return dir;
}

function copyMakefile(dir) {
  const source = path.join(root, 'Makefile');
  if (fs.existsSync(source)) fs.copyFileSync(source, path.join(dir, 'Makefile'));
}

function runCheck(world, extra) {
  fs.writeFileSync(world.log, '');
  copyMakefile(world.dir);
  world.make = runMake(['check'], world.dir, {
    PATH: `${world.bin}${path.delimiter}${process.env.PATH}`,
    CHECK_LOG: world.log,
    FAKE_GOFMT_OUTPUT: '',
    FAKE_GO_FAIL: '',
    ...extra,
  });
  world.recorded = lines(fs.readFileSync(world.log, 'utf8'));
}

function describe(world) {
  return `${world.make.context}\nrecorded commands:\n${world.recorded.join('\n')}`;
}

After(function () {
  while (scratchDirs.length > 0) fs.rmSync(scratchDirs.pop(), { recursive: true, force: true });
});

When('executor-make-check-entry: make -n check is run at the repository root', function () {
  this.make = runMake(['-n', 'check'], root, {});
});

When('executor-make-check-entry: make -n check is run in a scratch directory that holds a file named check', function () {
  const dir = scratch();
  copyMakefile(dir);
  fs.writeFileSync(path.join(dir, 'check'), '');
  this.make = runMake(['-n', 'check'], dir, {});
});

Then('executor-make-check-entry: it prints exactly these commands in order:', function (docString) {
  assert.equal(this.make.status, 0, this.make.context);
  assert.deepEqual(lines(this.make.stdout), lines(docString), this.make.context);
});

Given('executor-make-check-entry: a scratch directory with recording stand-ins for gofmt and go', function () {
  this.dir = scratch();
  this.bin = path.join(this.dir, 'bin');
  this.log = path.join(this.dir, 'calls.log');
  fs.mkdirSync(this.bin);
  fs.writeFileSync(
    path.join(this.bin, 'gofmt'),
    '#!/bin/sh\necho "gofmt $*" >> "$CHECK_LOG"\nif [ -n "$FAKE_GOFMT_OUTPUT" ]; then echo "$FAKE_GOFMT_OUTPUT"; fi\nexit 0\n',
    { mode: 0o755 },
  );
  fs.writeFileSync(
    path.join(this.bin, 'go'),
    '#!/bin/sh\necho "GOFLAGS=$GOFLAGS go $*" >> "$CHECK_LOG"\nif [ "$1" = "$FAKE_GO_FAIL" ]; then exit 1; fi\nexit 0\n',
    { mode: 0o755 },
  );
});

When('executor-make-check-entry: make check is run there and gofmt reports an unformatted file', function () {
  runCheck(this, { FAKE_GOFMT_OUTPUT: 'unformatted.go' });
});

When('executor-make-check-entry: make check is run there and go vet fails', function () {
  runCheck(this, { FAKE_GO_FAIL: 'vet' });
});

When('executor-make-check-entry: make check is run there and every command succeeds', function () {
  runCheck(this, {});
});

Then('executor-make-check-entry: make exits non-zero and the recorded commands are:', function (docString) {
  assert.notEqual(this.make.status, 0, describe(this));
  assert.deepEqual(this.recorded, lines(docString), describe(this));
});

Then('executor-make-check-entry: make exits zero and the recorded commands are:', function (docString) {
  assert.equal(this.make.status, 0, describe(this));
  assert.deepEqual(this.recorded, lines(docString), describe(this));
});

Then('executor-make-check-entry: README.md tells the reader to run make check before finishing a change', function () {
  const readme = fs.readFileSync(path.join(root, 'README.md'), 'utf8');
  const paragraphs = readme.split('\n\n').filter((p) => p.includes('make check'));
  const ok = paragraphs.some((p) => /\bbefore\b/i.test(p) && /\bchange\b/i.test(p));
  assert.ok(ok, `No README.md paragraph names make check and says to run it before finishing a change. Paragraphs naming make check: ${JSON.stringify(paragraphs)}`);
});

Then('executor-make-check-entry: the file {string} has SHA-256 {string}', function (file, sha) {
  const actual = crypto.createHash('sha256').update(fs.readFileSync(path.join(root, file))).digest('hex');
  assert.equal(actual, sha, `${file} differs from the base commit`);
});
